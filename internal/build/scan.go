// Package build scans a packaged game and compares it with an earlier one.
package build

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/jackychenlu/buildheft/internal/chunk"
	"github.com/jackychenlu/buildheft/internal/pck"
	"github.com/jackychenlu/buildheft/internal/unitylog"
)

// Schema is the version of the snapshot format.
const Schema = 1

// File is one real file on disk.
type File struct {
	Path   string      `json:"path"`
	Size   int64       `json:"size"`
	ID     string      `json:"id"`
	Chunks []chunk.Sum `json:"chunks,omitempty"`
}

// Item is one box in the picture: a file on disk, or a part of a pack.
// The sizes of all items add up to the size of the build.
type Item struct {
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	Kind      string `json:"kind"`
	ID        string `json:"id,omitempty"` // empty when the content can't be compared
	Leftover  string `json:"leftover,omitempty"`
	Encrypted bool   `json:"encrypted,omitempty"`
	Overhead  bool   `json:"overhead,omitempty"`
}

// PackInfo describes a Godot pack found in the build.
type PackInfo struct {
	Path      string `json:"path"`
	Format    uint32 `json:"format"`
	Engine    string `json:"engine"`
	Files     int    `json:"files"`
	Encrypted bool   `json:"encrypted,omitempty"`
}

// Snapshot is everything known about one build. Saved as JSON, it can stand in
// for the build in a later comparison.
type Snapshot struct {
	Schema   int              `json:"schema"`
	Tool     string           `json:"tool"`
	Name     string           `json:"name"`
	Engine   string           `json:"engine"`
	Total    int64            `json:"total"`
	Files    []File           `json:"files"`
	Items    []Item           `json:"items"`
	Packs    []PackInfo       `json:"packs,omitempty"`
	Unity    *unitylog.Report `json:"unity,omitempty"`
	Warnings []string         `json:"warnings,omitempty"`

	root string // where the files are, empty for a loaded snapshot
}

// Group is a set of items with the same content.
type Group struct {
	Size  int64    `json:"size"`
	Waste int64    `json:"waste"`
	Paths []string `json:"paths"`
}

// Load reads a build. The path may be a folder, a single file, a Unity log or a
// snapshot that an earlier run saved. Files in skip are left out.
func Load(p string, skip ...string) (*Snapshot, error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		switch strings.ToLower(filepath.Ext(p)) {
		case ".json":
			return loadSnapshot(p)
		case ".log", ".txt":
			u, err := LoadUnityLog(p)
			if err != nil {
				return nil, err
			}
			return &Snapshot{Schema: Schema, Name: filepath.Base(abs), Engine: "Unity", Unity: u}, nil
		}
	}
	return scan(abs, st, skip)
}

func loadSnapshot(p string) (*Snapshot, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var s Snapshot
	if err := json.Unmarshal(b, &s); err != nil || s.Schema == 0 {
		return nil, fmt.Errorf("%s is not a buildheft snapshot", p)
	}
	if s.Schema != Schema {
		return nil, fmt.Errorf("%s uses snapshot format %d, this version reads %d", p, s.Schema, Schema)
	}
	return &s, nil
}

// LoadUnityLog reads the build report from a Unity Editor.log.
func LoadUnityLog(p string) (*unitylog.Report, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	u, err := unitylog.Parse(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	return u, nil
}

type scanned struct {
	file  File
	items []Item
	pack  *PackInfo
	warn  []string
	err   error
}

func scan(abs string, st fs.FileInfo, skip []string) (*Snapshot, error) {
	s := &Snapshot{Schema: Schema, Name: filepath.Base(abs), root: abs}
	skipped := map[string]bool{}
	for _, p := range skip {
		if a, err := filepath.Abs(p); err == nil && p != "" {
			skipped[a] = true
		}
	}

	var rels []string
	if st.IsDir() {
		err := filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			// Links are not followed, so nothing is counted twice.
			if !d.Type().IsRegular() || skipped[p] {
				return nil
			}
			rel, err := filepath.Rel(abs, p)
			if err != nil {
				return err
			}
			rels = append(rels, filepath.ToSlash(rel))
			return nil
		})
		if err != nil {
			return nil, err
		}
		if len(rels) == 0 {
			return nil, fmt.Errorf("%s holds no files", abs)
		}
	} else {
		s.root = filepath.Dir(abs)
		rels = []string{filepath.Base(abs)}
	}

	results := make([]scanned, len(rels))
	each(len(rels), func(i int) { results[i] = scanFile(s.root, rels[i]) })
	for _, r := range results {
		if r.err != nil {
			return nil, r.err
		}
		s.Files = append(s.Files, r.file)
		s.Items = append(s.Items, r.items...)
		s.Total += r.file.Size
		s.Warnings = append(s.Warnings, r.warn...)
		if r.pack != nil {
			s.Packs = append(s.Packs, *r.pack)
		}
	}
	s.Engine = engine(s)
	return s, nil
}

// each runs f for 0..n-1 on a few workers.
func each(n int, f func(int)) {
	workers := min(runtime.NumCPU(), 8, n)
	next := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				f(i)
			}
		}()
	}
	for i := 0; i < n; i++ {
		next <- i
	}
	close(next)
	wg.Wait()
}

func scanFile(root, rel string) (out scanned) {
	f, err := os.Open(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		out.err = err
		return
	}
	defer f.Close()
	id, sums, n, err := chunk.File(f)
	if err != nil {
		out.err = fmt.Errorf("%s: %w", rel, err)
		return
	}
	out.file = File{Path: rel, Size: n, ID: id, Chunks: sums}
	whole := []Item{{Path: rel, Size: n, Kind: KindOf(rel), ID: id, Leftover: leftover(rel)}}

	p, err := pck.Find(f, n)
	if err != nil {
		if !errors.Is(err, pck.ErrNotPack) {
			out.warn = append(out.warn, fmt.Sprintf("%s: could not list this Godot pack: %v", rel, err))
		}
		out.items = whole
		return
	}
	out.pack = &PackInfo{Path: rel, Format: p.Format, Engine: p.Engine, Files: p.DeclaredFiles, Encrypted: p.DirEncrypted}
	switch {
	case p.DirEncrypted:
		out.warn = append(out.warn, fmt.Sprintf("%s: the file list is encrypted, so the pack is shown as one box", rel))
		out.items = whole
		return
	case p.Sparse:
		out.warn = append(out.warn, fmt.Sprintf("%s: a sparse pack, its files are stored next to it", rel))
		out.items = whole
		return
	}
	items, err := packItems(f, rel, n, p)
	if err != nil {
		out.err = fmt.Errorf("%s: %w", rel, err)
		return
	}
	out.items = items
	return
}

// packItems splits a file that holds a pack into boxes that add up to its size.
func packItems(f io.ReaderAt, rel string, size int64, p *pck.Pack) ([]Item, error) {
	entries := make([]pck.Entry, 0, len(p.Entries))
	for _, e := range p.Entries {
		if !e.Removal {
			entries = append(entries, e)
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Offset < entries[j].Offset })

	var items []Item
	var used, covered int64
	for _, e := range entries {
		full := rel + "/" + e.Path
		it := Item{Path: full, Kind: KindOf(e.Path), Leftover: leftover(e.Path), Encrypted: e.Encrypted}
		// Two entries may point at the same bytes. Count those bytes once.
		end := e.Offset + e.Size
		if from := max(e.Offset, covered); end > from {
			it.Size = end - from
			covered = end
		}
		used += it.Size
		switch {
		case e.Encrypted:
			// The same file encrypts differently each time, so use the checksum
			// that the pack's own directory gives for the plain content.
			if e.MD5 != [16]byte{} {
				it.ID = "md5:" + hex.EncodeToString(e.MD5[:])
			}
		default:
			id, n, err := chunk.ID(io.NewSectionReader(f, e.Offset, e.Size))
			if err != nil {
				return nil, err
			}
			if n != e.Size {
				return nil, fmt.Errorf("short read in %s", e.Path)
			}
			it.ID = id
		}
		items = append(items, it)
	}
	if p.Start > 0 {
		items = append(items, Item{Path: rel + "/[executable]", Size: p.Start, Kind: Code})
	}
	if rest := size - p.Start - used; rest > 0 {
		items = append(items, Item{Path: rel + "/[pack directory and padding]", Size: rest, Kind: Other, Overhead: true})
	}
	return items, nil
}

func engine(s *Snapshot) string {
	if len(s.Packs) > 0 {
		return "Godot " + s.Packs[0].Engine
	}
	for _, f := range s.Files {
		base := strings.ToLower(path.Base(f.Path))
		switch {
		case base == "globalgamemanagers", base == "data.unity3d", base == "unityplayer.dll", base == "unityplayer.so":
			return "Unity"
		case strings.Contains(strings.ToLower(f.Path), "content/paks/") && strings.HasSuffix(base, ".pak"):
			return "Unreal"
		}
	}
	return ""
}

// Duplicates returns the groups of identical items, most wasted bytes first.
func (s *Snapshot) Duplicates() []Group {
	byID := map[string][]Item{}
	for _, it := range s.Items {
		if it.ID != "" && it.Size > 0 {
			byID[it.ID] = append(byID[it.ID], it)
		}
	}
	var out []Group
	for _, items := range byID {
		if len(items) < 2 {
			continue
		}
		g := Group{Size: items[0].Size}
		for i, it := range items {
			if i > 0 {
				g.Waste += it.Size
			}
			g.Paths = append(g.Paths, it.Path)
		}
		sort.Strings(g.Paths)
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Waste != out[j].Waste {
			return out[i].Waste > out[j].Waste
		}
		return out[i].Paths[0] < out[j].Paths[0]
	})
	return out
}

// Largest returns up to n items, biggest first.
func (s *Snapshot) Largest(n int) []Item {
	items := append([]Item(nil), s.Items...)
	sort.SliceStable(items, func(i, j int) bool { return items[i].Size > items[j].Size })
	return items[:min(n, len(items))]
}

// Leftovers returns the items that look like they were not meant for players.
func (s *Snapshot) Leftovers() []Item {
	var out []Item
	for _, it := range s.Items {
		if it.Leftover != "" {
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	return out
}
