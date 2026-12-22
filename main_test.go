package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	dir := t.TempDir()
	put := func(name, data string) string {
		p := filepath.Join(dir, name)
		if err := write(p, []byte(data)); err != nil {
			t.Fatal(err)
		}
		return p
	}
	put("v1/game.exe", strings.Repeat("a", 1000))
	put("v2/game.exe", strings.Repeat("b", 2000))
	v1, v2 := filepath.Join(dir, "v1"), filepath.Join(dir, "v2")
	html, snap, md := filepath.Join(dir, "out", "r.html"), filepath.Join(dir, "out", "s.json"), filepath.Join(dir, "out", "s.md")
	log := "testdata/unity-editor.log"

	for _, c := range []struct {
		name string
		args []string
		code int
		out  string
	}{
		{"one build", []string{v1, "--html", html, "--json", snap}, 0, "1000 B in 1 files"},
		{"options first", []string{"--html", "none", v1}, 0, "game.exe"},
		{"two folders", []string{v2, "--base", v1, "--html", html, "--markdown", md}, 0, "+1000 B (100.0%)"},
		{"snapshot as base", []string{"--base", snap, v2, "--html=none", "--max-growth", "100%"}, 0, "ok    Growth"},
		{"over a limit", []string{v2, "--base", v1, "--html=none", "--max-growth=1%"}, 1, "OVER  Growth"},
		{"total limit", []string{v2, "--html=none", "--max-size=1KB"}, 1, "OVER  Total size"},
		{"Unity log alone", []string{log, "--html", html}, 0, "Facade 1.png"},
		{"Unity log with build", []string{v1, "--unity-log", log, "--html", html}, 0, "of assets, uncompressed"},
		{"two Unity logs", []string{log, "--base", log, "--html=none"}, 0, "Unity log"},
		{"log against a build", []string{log, "--base", v1, "--html=none"}, 2, ""},
		{"limit on a log", []string{log, "--html=none", "--max-size=1"}, 2, ""},
		{"no path", nil, 2, ""},
		{"two paths", []string{v1, v2}, 2, ""},
		{"missing path", []string{filepath.Join(dir, "nope"), "--html=none"}, 2, ""},
		{"bad size", []string{v1, "--html=none", "--max-size=big"}, 2, ""},
		{"growth without base", []string{v1, "--html=none", "--max-growth=1"}, 2, ""},
		{"unknown option", []string{v1, "--nope"}, 2, ""},
		{"help", []string{"--help"}, 0, ""},
		{"version", []string{"--version"}, 0, version},
	} {
		var out, errs bytes.Buffer
		if code := run(c.args, &out, &errs); code != c.code || !strings.Contains(out.String(), c.out) {
			t.Errorf("%s: exit code %d, want %d\n%s%s", c.name, code, c.code, out.String(), errs.String())
		}
		if c.code == 2 && errs.Len() == 0 {
			t.Errorf("%s: failed without a message", c.name)
		}
	}
	for _, p := range []string{html, snap, md} {
		if st, err := os.Stat(p); err != nil || st.Size() == 0 {
			t.Errorf("%s was not written", p)
		}
	}
}
