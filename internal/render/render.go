// Package render writes the results as an HTML page, Markdown or plain text.
package render

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"path"
	"strings"
	"unicode"

	"github.com/jackychenlu/buildheft/internal/build"
)

//go:embed report.html
var page string

// Result is what one run found. Diff is nil when there was no older build.
type Result struct {
	Build  *build.Snapshot
	Diff   *build.Diff
	Checks []build.Check
	Tool   string
}

// safe keeps file names from breaking a terminal or a table.
func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return '\uFFFD'
	}, s)
}

type row struct {
	Path string `json:"p"`
	Size int64  `json:"s"`
	Kind string `json:"k"`
	Enc  bool   `json:"e,omitempty"`
	Full int64  `json:"u,omitempty"` // size after unpacking
}

// HTML writes one self-contained page. It loads nothing from the network.
func HTML(w io.Writer, r Result) error {
	type note struct {
		Path string `json:"p"`
		Size int64  `json:"s"`
		Why  string `json:"why"`
	}
	s := r.Build
	data := struct {
		Name     string           `json:"name"`
		Tool     string           `json:"tool"`
		Engine   string           `json:"engine"`
		Total    int64            `json:"total"`
		Unpacked int64            `json:"unpacked,omitempty"`
		Files    int              `json:"files"`
		Items    []row            `json:"items"`
		Dups     []build.Group    `json:"dups"`
		Extra    []note           `json:"extra"`
		Warnings []string         `json:"warnings"`
		Checks   []build.Check    `json:"checks"`
		Diff     *build.Diff      `json:"diff"`
		Unity    []row            `json:"unity"`
		UnityCat []map[string]any `json:"unityCat"`
		UnityAll int64            `json:"unityTotal"`
	}{
		Name: s.Name, Tool: r.Tool, Engine: s.Engine, Total: s.Total, Unpacked: s.Unpacked(), Files: len(s.Files),
		Dups: s.Duplicates(), Warnings: s.Warnings, Checks: r.Checks, Diff: r.Diff,
	}
	for _, it := range s.Items {
		data.Items = append(data.Items, row{it.Path, it.Size, it.Kind, it.Encrypted, it.Unpacked})
	}
	for _, it := range s.Leftovers() {
		data.Extra = append(data.Extra, note{it.Path, it.Size, it.Leftover})
	}
	if s.Unity != nil {
		for _, a := range s.Unity.Assets {
			data.Unity = append(data.Unity, row{Path: a.Name, Size: a.Size, Kind: unityKind(a.Name)})
			data.UnityAll += a.Size
		}
		for _, c := range s.Unity.Categories {
			data.UnityCat = append(data.UnityCat, map[string]any{"name": c.Name, "size": c.Size})
		}
	}
	// Marshal escapes <, > and &, so no file name can close the script element.
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	out := strings.Replace(page, "{{TITLE}}", html.EscapeString(safe(s.Name)), 1)
	before, after, ok := strings.Cut(out, "{{DATA}}")
	if !ok {
		return fmt.Errorf("the page template has no data slot")
	}
	for _, part := range []string{before, string(b), after} {
		if _, err := io.WriteString(w, part); err != nil {
			return err
		}
	}
	return nil
}

// unityKind also understands the built-in names in Unity's report.
func unityKind(name string) string {
	if t, ok := strings.CutPrefix(name, "Built-in "); ok {
		if strings.HasPrefix(t, "Texture") || strings.HasPrefix(t, "Sprite") {
			return build.Textures
		}
		return build.Other
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".unity", ".prefab", ".mat", ".controller", ".playable", ".shadergraph", ".compute":
		return build.Scenes
	}
	return build.KindOf(name)
}

func signed(n int64) string {
	if n > 0 {
		return "+" + build.FormatSize(n)
	}
	return build.FormatSize(n)
}

func percent(part, whole int64) string {
	if whole == 0 {
		return "n/a"
	}
	return fmt.Sprintf("%.1f%%", float64(part)*100/float64(whole))
}

func updateRange(d *build.Diff) string {
	lo, hi := build.FormatSize(d.Low), build.FormatSize(d.High)
	if lo == hi {
		return hi
	}
	return lo + " to " + hi
}

func describe(c build.Change) string {
	switch c.Status {
	case "added":
		return "new, " + build.FormatSize(c.New)
	case "removed":
		return "removed, was " + build.FormatSize(c.Old)
	case "moved":
		return "moved from " + safe(c.From)
	}
	if c.Old == c.New {
		return "same size, new content"
	}
	return build.FormatSize(c.Old) + " to " + build.FormatSize(c.New)
}

const estimateNote = "This is an estimate from 1 MB chunks, before Steam's compression. It is not Steam's own number."

// Text writes a short summary for a terminal.
func Text(w io.Writer, r Result) {
	s := r.Build
	fmt.Fprintf(w, "%s", safe(s.Name))
	if s.Engine != "" {
		fmt.Fprintf(w, "  (%s)", s.Engine)
	}
	fmt.Fprintln(w)
	if len(s.Files) > 0 {
		fmt.Fprintf(w, "\n  Size        %s in %d files\n", build.FormatSize(s.Total), len(s.Files))
		if s.Archive {
			fmt.Fprintf(w, "  Unpacked    %s\n", build.FormatSize(s.Unpacked()))
		}
	}
	if s.Unity != nil {
		fmt.Fprintf(w, "\n  Unity log   %s of assets, uncompressed, %d listed\n", build.FormatSize(s.Unity.UserAssets), len(s.Unity.Assets))
	}
	if d := r.Diff; d != nil && d.Old > 0 && len(s.Files) > 0 {
		fmt.Fprintf(w, "  Change      %s (%s) since %s\n", signed(d.New-d.Old), percent(d.New-d.Old, d.Old), safe(d.Base))
		fmt.Fprintf(w, "  Update      about %s\n              %s\n", updateRange(d), estimateNote)
	}
	if dups := s.Duplicates(); len(dups) > 0 {
		var waste int64
		for _, g := range dups {
			waste += g.Waste
		}
		fmt.Fprintf(w, "  Duplicates  %s in %d groups\n", build.FormatSize(waste), len(dups))
	}
	if ex := s.Leftovers(); len(ex) > 0 {
		var n int64
		for _, it := range ex {
			n += it.Size
		}
		fmt.Fprintf(w, "  Check       %d files (%s) may not be meant for players\n", len(ex), build.FormatSize(n))
	}
	if len(s.Items) > 0 {
		fmt.Fprintln(w, "\n  Largest")
		for _, it := range s.Largest(8) {
			fmt.Fprintf(w, "  %10s  %s\n", build.FormatSize(it.Size), safe(it.Path))
		}
	} else if s.Unity != nil {
		fmt.Fprintln(w, "\n  Largest")
		for _, a := range s.Unity.Assets[:min(8, len(s.Unity.Assets))] {
			fmt.Fprintf(w, "  %10s  %s\n", build.FormatSize(a.Size), safe(a.Name))
		}
	}
	if d := r.Diff; d != nil {
		list := d.Changes
		if len(s.Files) == 0 {
			list = d.Unity
		}
		if len(list) > 0 {
			fmt.Fprintln(w, "\n  Biggest changes")
			for _, c := range list[:min(8, len(list))] {
				fmt.Fprintf(w, "  %10s  %s (%s)\n", signed(c.Delta()), safe(c.Path), describe(c))
			}
		}
	}
	for _, x := range s.Warnings {
		fmt.Fprintf(w, "\n  Note: %s\n", safe(x))
	}
	if len(r.Checks) > 0 {
		fmt.Fprintln(w, "\n  Limits")
		for _, c := range r.Checks {
			fmt.Fprintf(w, "  %-5s %s: %s, limit %s\n", verdict(c), c.Name, build.FormatSize(c.Actual), build.FormatSize(c.Limit))
		}
	}
}

func verdict(c build.Check) string {
	if c.OK {
		return "ok"
	}
	return "OVER"
}

// code makes a file name safe inside a Markdown table.
func code(s string) string {
	s = html.EscapeString(safe(s))
	return "<code>" + strings.NewReplacer("|", "&#124;", "`", "&#96;", "*", "&#42;", "_", "&#95;", "@", "&#64;").Replace(s) + "</code>"
}

// Markdown writes a summary for a pull request comment.
func Markdown(w io.Writer, r Result) {
	s := r.Build
	fmt.Fprintf(w, "### Build size: %s\n\n", build.FormatSize(s.Total))
	if s.Archive {
		fmt.Fprintf(w, "%s after unpacking. The sizes below are inside the archive.\n\n", build.FormatSize(s.Unpacked()))
	}
	for _, c := range r.Checks {
		mark := "✅"
		if !c.OK {
			mark = "❌"
		}
		fmt.Fprintf(w, "%s %s: %s, limit %s\n\n", mark, c.Name, build.FormatSize(c.Actual), build.FormatSize(c.Limit))
	}
	d := r.Diff
	if d == nil {
		fmt.Fprint(w, "There was no earlier build to compare with.\n\n| Largest | Size |\n|---|---:|\n")
		for _, it := range s.Largest(10) {
			fmt.Fprintf(w, "| %s | %s |\n", code(it.Path), build.FormatSize(it.Size))
		}
		return
	}
	fmt.Fprintf(w, "| Before | After | Change | Estimated update |\n|---:|---:|---:|---:|\n| %s | %s | %s (%s) | %s |\n\n",
		build.FormatSize(d.Old), build.FormatSize(d.New), signed(d.New-d.Old), percent(d.New-d.Old, d.Old), updateRange(d))
	if len(d.Changes) == 0 {
		fmt.Fprint(w, "Nothing changed.\n")
		return
	}
	fmt.Fprint(w, "| Biggest changes | Change | |\n|---|---:|---|\n")
	const top = 10
	for _, c := range d.Changes[:min(top, len(d.Changes))] {
		what := describe(c)
		if c.Status == "moved" {
			what = "moved from " + code(c.From)
		}
		fmt.Fprintf(w, "| %s | %s | %s |\n", code(c.Path), signed(c.Delta()), what)
	}
	if n := len(d.Changes) - top; n > 0 {
		fmt.Fprintf(w, "\n%d more in the full report.\n", n)
	}
	fmt.Fprintf(w, "\n<sub>%s</sub>\n", estimateNote)
}
