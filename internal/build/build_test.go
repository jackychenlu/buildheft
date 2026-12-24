package build

import (
	"bytes"
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jackychenlu/buildheft/internal/pck"
)

const mib = 1 << 20

func random(seed int64, n int) []byte {
	b := make([]byte, n)
	rand.New(rand.NewSource(seed)).Read(b)
	return b
}

func folder(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	for name, b := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func load(t *testing.T, p string, skip ...string) *Snapshot {
	t.Helper()
	s, err := Load(p, skip...)
	if err != nil {
		t.Fatal(err)
	}
	var sum int64
	for _, it := range s.Items {
		if it.Size < 0 {
			t.Errorf("%s has size %d", it.Path, it.Size)
		}
		sum += it.Size
	}
	if sum != s.Total {
		t.Errorf("items add up to %d, the build has %d bytes", sum, s.Total)
	}
	return s
}

func TestRealPack(t *testing.T) {
	pack, err := os.ReadFile("../../testdata/godot-4.7/autoload.pck")
	if err != nil {
		t.Fatal(err)
	}
	s := load(t, folder(t, map[string][]byte{"game/index.pck": pack, "game/index.js": []byte("x")}))
	if s.Engine != "Godot 4.7.1" || len(s.Packs) != 1 || len(s.Files) != 2 {
		t.Errorf("got engine %q, packs %+v", s.Engine, s.Packs)
	}
	var paths []string
	for _, it := range s.Items {
		paths = append(paths, it.Path)
	}
	if all := strings.Join(paths, "\n"); !strings.Contains(all, "game/index.pck/project.binary") {
		t.Errorf("project.binary is missing from\n%s", all)
	}
}

// Entries that share or overlap bytes must not be counted twice.
func TestSharedBytesInPack(t *testing.T) {
	data := bytes.Repeat([]byte("abcdefgh"), 100)
	p := &pck.Pack{Entries: []pck.Entry{
		{Path: "a.png", Offset: 100, Size: 200},
		{Path: "copy.png", Offset: 100, Size: 200},
		{Path: "b.png", Offset: 250, Size: 100},
		{Path: "gone.png", Removal: true},
	}}
	items, err := packRegions(bytes.NewReader(data), "x.pck", int64(len(data)), p)
	if err != nil {
		t.Fatal(err)
	}
	var got []int64
	for _, it := range items {
		got = append(got, it.Size)
	}
	if want := []int64{200, 0, 50, 550}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestDuplicatesAndLeftovers(t *testing.T) {
	big := random(1, 5000)
	s := load(t, folder(t, map[string][]byte{
		"a/x.png": big, "b/y.png": big, "c.png": big, "empty1": nil, "empty2": nil,
		"Game_BurstDebugInformation_DoNotShip/lib.txt": []byte("1"),
		"game.pdb": []byte("22"), "fine.dll": []byte("333"),
	}))
	d := s.Duplicates()
	if len(d) != 1 || d[0].Waste != 10000 || !reflect.DeepEqual(d[0].Paths, []string{"a/x.png", "b/y.png", "c.png"}) {
		t.Errorf("duplicates: %+v", d)
	}
	l := s.Leftovers()
	if len(l) != 2 || l[0].Path != "game.pdb" {
		t.Errorf("leftovers: %+v", l)
	}
}

func TestCompare(t *testing.T) {
	keep, move, edit := random(1, 100), random(2, 200), random(3, 3*mib)
	edited := bytes.Clone(edit)
	edited[mib+5] ^= 1
	oldDir := folder(t, map[string][]byte{"keep": keep, "old/name": move, "edit": edit, "gone": random(4, 50), "grow": random(5, 10)})
	newDir := folder(t, map[string][]byte{"keep": keep, "new/name": move, "edit": edited, "fresh": random(6, 70), "grow": random(5, 25)})
	old, cur := load(t, oldDir), load(t, newDir)
	d, err := cur.Compare(old)
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{
		{Path: "fresh", Status: "added", New: 70},
		{Path: "gone", Status: "removed", Old: 50},
		{Path: "grow", Status: "changed", Old: 10, New: 25},
		{Path: "edit", Status: "changed", Old: 3 * mib, New: 3 * mib},
		{Path: "new/name", Status: "moved", Old: 200, New: 200, From: "old/name"},
	}
	if !reflect.DeepEqual(d.Changes, want) {
		t.Errorf("got  %+v\nwant %+v", d.Changes, want)
	}
	if d.Low != mib+70+25 || d.High != d.Low {
		t.Errorf("update %d to %d", d.Low, d.High)
	}

	// A saved snapshot gives the same answer as the folder it came from.
	b, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	snap := filepath.Join(t.TempDir(), "old.json")
	if err := os.WriteFile(snap, b, 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(snap)
	if err != nil {
		t.Fatal(err)
	}
	d2, err := cur.Compare(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d, d2) {
		t.Errorf("folder and snapshot differ:\n%+v\n%+v", d, d2)
	}
	if _, err := loaded.Compare(old); err == nil {
		t.Error("a snapshot was accepted as the newer build")
	}
	if d, _ := cur.Compare(cur); len(d.Changes) != 0 || d.High != 0 {
		t.Errorf("a build differs from itself: %+v", d)
	}
}

func TestLoadErrors(t *testing.T) {
	dir := folder(t, map[string][]byte{"bad.json": []byte(`{"a":1}`), "future.json": []byte(`{"schema":99}`), "x.log": []byte("no report")})
	for _, p := range []string{"missing", "bad.json", "future.json", "x.log"} {
		if _, err := Load(filepath.Join(dir, p)); err == nil {
			t.Errorf("%s was accepted", p)
		}
	}
	if _, err := Load(t.TempDir()); err == nil {
		t.Error("an empty folder was accepted")
	}
}

func TestSkip(t *testing.T) {
	dir := folder(t, map[string][]byte{"game.exe": []byte("1"), "buildheft.html": []byte("22")})
	if s := load(t, dir, filepath.Join(dir, "buildheft.html"), ""); s.Total != 1 {
		t.Errorf("the old report was counted: %d", s.Total)
	}
}

func TestKindOf(t *testing.T) {
	for p, want := range map[string]string{
		"a/B.PNG": Textures, ".godot/imported/x.wav-0a.sample": Audio, "Game_Data/level0": Packs,
		"Build/web.data.br": Packs, "libfmod.so.13": Code, "x.png.import": Other, "main.gd.remap": Code,
		"sharedassets0.assets.resS": Textures, "README": Other,
	} {
		if got := KindOf(p); got != want {
			t.Errorf("%s: got %s, want %s", p, got, want)
		}
	}
}

func TestSizes(t *testing.T) {
	for s, want := range map[string]int64{"": 0, "10": 10, "1.5kb": 1536, "500 MB": 500 * mib, "2GiB": 2 << 30, "0": 0} {
		if n, err := ParseSize(s); err != nil || n != want {
			t.Errorf("%q: got %d, %v", s, n, err)
		}
	}
	for _, s := range []string{"MB", "-5MB", "5 apples", "1e400", "NaN", "9999999999TB"} {
		if n, err := ParseSize(s); err == nil {
			t.Errorf("%q was read as %d", s, n)
		}
	}
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KB", -1536: "-1.5 KB", 500 * mib: "500 MB"} {
		if got := FormatSize(n); got != want {
			t.Errorf("%d: got %s, want %s", n, got, want)
		}
	}
}

func TestLimits(t *testing.T) {
	s := &Snapshot{Total: 110}
	d := &Diff{Old: 100, New: 110, High: 50}
	for _, c := range []struct {
		l    Limits
		want []bool
	}{
		{Limits{}, nil},
		{Limits{Size: "110"}, []bool{true}},
		{Limits{Size: "109"}, []bool{false}},
		{Limits{Growth: "10%"}, []bool{true}},
		{Limits{Growth: "9.9%"}, []bool{false}},
		{Limits{Growth: "0"}, []bool{false}},
		{Limits{Size: "1kb", Growth: "10", Update: "49"}, []bool{true, true, false}},
	} {
		checks, err := c.l.Check(s, d)
		var got []bool
		for _, x := range checks {
			got = append(got, x.OK)
		}
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v: got %v, %v", c.l, got, err)
		}
	}
	if _, err := (Limits{Growth: "x%"}).Check(s, d); err == nil {
		t.Error("x% was accepted")
	}
}
