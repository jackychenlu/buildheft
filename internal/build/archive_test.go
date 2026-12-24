package build

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type put struct {
	name  string
	data  []byte
	store bool
}

func zipped(t *testing.T, files ...put) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.name, Method: zip.Deflate}
		if f.store {
			h.Method = zip.Store
		}
		e, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.Write(f.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func realPack(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../../testdata/godot-4.7/autoload.pck")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A made-up pack in format 1, with the files one after the other.
func madePack(files ...put) []byte {
	var dir, data bytes.Buffer
	le := binary.LittleEndian
	head := 84 + 4
	for _, f := range files {
		head += 4 + len(f.name) + 8 + 8 + 16
	}
	for _, f := range files {
		dir.Write(le.AppendUint32(nil, uint32(len(f.name))))
		dir.WriteString(f.name)
		dir.Write(le.AppendUint64(nil, uint64(head+data.Len())))
		dir.Write(le.AppendUint64(nil, uint64(len(f.data))))
		dir.Write(make([]byte, 16))
		data.Write(f.data)
	}
	out := []byte("GDPC")
	for _, v := range []uint32{1, 3, 5, 0} {
		out = le.AppendUint32(out, v)
	}
	out = append(out, make([]byte, 64)...)
	out = le.AppendUint32(out, uint32(len(files)))
	return append(append(out, dir.Bytes()...), data.Bytes()...)
}

func file(t *testing.T, name string, b []byte) string {
	t.Helper()
	return filepath.Join(folder(t, map[string][]byte{name: b}), name)
}

func find(t *testing.T, s *Snapshot, p string) Item {
	t.Helper()
	for _, it := range s.Items {
		if it.Path == p {
			return it
		}
	}
	var all []string
	for _, it := range s.Items {
		all = append(all, it.Path)
	}
	t.Fatalf("no %s in\n%s", p, strings.Join(all, "\n"))
	return Item{}
}

func TestZipReadsLikeAFolder(t *testing.T) {
	text := bytes.Repeat([]byte("hello "), 20000)
	files := []put{{"MyGame-1.0/game.exe", text, false}, {"MyGame-1.0/data/noise.bin", random(1, 3*mib), true}, {"MyGame-1.0/", nil, true}}
	b := zipped(t, files...)
	s := load(t, file(t, "MyGame-1.0.zip", b))
	if !s.Archive || s.Total != int64(len(b)) || len(s.Files) != 2 {
		t.Fatalf("archive %v, total %d of %d, %d files", s.Archive, s.Total, len(b), len(s.Files))
	}
	if want := int64(len(text) + 3*mib); s.Unpacked() != want {
		t.Errorf("unpacked %d, want %d", s.Unpacked(), want)
	}
	exe := find(t, s, "game.exe")
	if exe.Unpacked != int64(len(text)) || exe.Size >= exe.Unpacked/10 || exe.Kind != Code {
		t.Errorf("game.exe: %+v", exe)
	}
	if noise := find(t, s, "data/noise.bin"); noise.Size != 3*mib || noise.Unpacked != 0 {
		t.Errorf("noise.bin: %+v", noise)
	}
	// The same files as a folder have the same names and the same content.
	plain := load(t, folder(t, map[string][]byte{"game.exe": text, "data/noise.bin": random(1, 3*mib)}))
	d, err := s.Compare(plain)
	if err != nil {
		t.Fatal(err)
	}
	if d.High != 0 || len(d.Changes) != 1 || d.Changes[0].Path != "[archive directory and padding]" || len(s.Warnings) != 1 {
		t.Errorf("against the folder: %+v, warnings %q", d, s.Warnings)
	}
}

func TestCompareZips(t *testing.T) {
	edit := random(2, 4*mib)
	edited := bytes.Clone(edit)
	edited[mib+5] ^= 1
	v1 := load(t, file(t, "Game-1.0.zip", zipped(t, put{"Game-1.0/keep.png", random(1, 5000), false}, put{"Game-1.0/big.bin", edit, false})))
	v2 := load(t, file(t, "Game-1.1.zip", zipped(t, put{"Game-1.1/keep.png", random(1, 5000), true}, put{"Game-1.1/big.bin", edited, false}, put{"Game-1.1/new.txt", []byte("new"), false})))
	d, err := v2.Compare(v1)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range d.Changes {
		got[c.Path] = c.Status
	}
	delete(got, "[archive directory and padding]")
	if len(got) != 2 || got["big.bin"] != "changed" || got["new.txt"] != "added" {
		t.Errorf("changes %v", got)
	}
	// The estimate looks at the files, not at the compressed bytes of the archive.
	if d.Low != mib+3 || d.High != mib+3 {
		t.Errorf("update %d to %d", d.Low, d.High)
	}
}

func TestPackInsideAnArchive(t *testing.T) {
	pack := realPack(t)
	for name, store := range map[string]bool{"stored": true, "compressed": false} {
		b := zipped(t, put{"index.html", []byte("<html>"), false}, put{"index.pck", pack, store})
		s := load(t, file(t, "web.zip", b))
		if s.Engine != "Godot 4.7.1" || len(s.Packs) != 1 {
			t.Errorf("%s: engine %q, packs %+v", name, s.Engine, s.Packs)
		}
		if it := find(t, s, "index.pck/project.binary"); it.ID == "" {
			t.Errorf("%s: %+v", name, it)
		}
	}
	// The same through a folder that holds the archive.
	s := load(t, folder(t, map[string][]byte{"out/web.zip": zipped(t, put{"index.pck", pack, false})}))
	find(t, s, "out/web.zip/index.pck/project.binary")
	if s.Archive || len(s.Files) != 1 {
		t.Errorf("a folder with an archive in it: %+v", s.Files)
	}
}

// Text shrinks and noise does not, so the boxes have to show that.
func TestSharesOfACompressedPack(t *testing.T) {
	text, noise := bytes.Repeat([]byte("all work and no play. "), 100000), random(3, 2*mib)
	pack := madePack(put{name: "a.txt", data: text}, put{name: "b.png", data: noise}, put{name: "c.txt", data: text})
	s := load(t, file(t, "g.zip", zipped(t, put{"g.pck", pack, false})))
	alone := func(b []byte) int64 {
		var out bytes.Buffer
		w, _ := flate.NewWriter(&out, flate.DefaultCompression)
		w.Write(b)
		w.Close()
		return int64(out.Len())
	}
	for p, b := range map[string][]byte{"g.pck/a.txt": text, "g.pck/b.png": noise, "g.pck/c.txt": text} {
		it := find(t, s, p)
		if diff := abs(it.Size - alone(b)); diff > 40<<10 {
			t.Errorf("%s takes %d, on its own it would take %d", p, it.Size, alone(b))
		}
		if it.Unpacked != int64(len(b)) {
			t.Errorf("%s unpacks to %d, want %d", p, it.Unpacked, len(b))
		}
	}
}

func TestArchivesInArchives(t *testing.T) {
	apk := zipped(t, put{"lib/arm64-v8a/libunity.so", bytes.Repeat([]byte("x"), 9000), false}, put{"assets/bin/Data/level0", random(1, 9000), true})
	b := zipped(t, put{"base.apk", apk, true}, put{"extra.obb", zipped(t, put{"video.ogv", random(2, 7000), true}), false})
	s := load(t, file(t, "game.xapk", b))
	if s.Engine != "Unity" {
		t.Errorf("engine %q", s.Engine)
	}
	if it := find(t, s, "base.apk/assets/bin/Data/level0"); it.Size != 9000 {
		t.Errorf("%+v", it)
	}
	if it := find(t, s, "extra.obb/video.ogv"); it.Size < 6900 || it.Size > 7100 {
		t.Errorf("%+v", it)
	}
}

func TestDamagedArchives(t *testing.T) {
	good := zipped(t, put{"a.txt", bytes.Repeat([]byte("abc"), 5000), false}, put{"b.png", random(1, 3000), true})
	broken := bytes.Clone(good)
	broken[bytes.Index(good, random(1, 3000))+5] ^= 0xff
	s := load(t, file(t, "x.zip", broken))
	if len(s.Warnings) != 1 || !strings.Contains(s.Warnings[0], "b.png") {
		t.Errorf("warnings %q", s.Warnings)
	}
	if it := find(t, s, "b.png"); it.Size != 3000 || it.ID == "" {
		t.Errorf("%+v", it)
	}
	if _, err := Load(file(t, "x.zip", []byte("this is not an archive"))); err == nil {
		t.Error("a file that is not an archive was read")
	}
	// In a folder it is a box like any other.
	s = load(t, folder(t, map[string][]byte{"x.zip": []byte("this is not an archive"), "y.apk": good[:len(good)-30]}))
	if len(s.Items) != 2 || len(s.Warnings) != 2 {
		t.Errorf("items %+v, warnings %q", s.Items, s.Warnings)
	}
	if _, err := Load(file(t, "empty.zip", zipped(t))); err == nil {
		t.Error("an empty archive was read")
	}
}

func TestEncryptedAndUnknownMembers(t *testing.T) {
	b := zipped(t, put{"secret.png", random(1, 3000), true}, put{"odd.bin", random(2, 2000), true})
	// Set the encryption flag of the first file and a made-up method on the second, in both lists.
	for _, sig := range []string{"PK\x03\x04", "PK\x01\x02"} {
		flags, method := 6, 8
		if sig == "PK\x01\x02" {
			flags, method = 8, 10
		}
		first := bytes.Index(b, []byte(sig))
		b[first+flags] |= 1
		second := first + 4 + bytes.Index(b[first+4:], []byte(sig))
		b[second+method] = 93
	}
	s := load(t, file(t, "x.zip", b))
	if it := find(t, s, "secret.png"); !it.Encrypted || it.ID != "" || it.Size != 3000 {
		t.Errorf("%+v", it)
	}
	if it := find(t, s, "odd.bin"); !strings.HasPrefix(it.ID, "crc:") {
		t.Errorf("%+v", it)
	}
	d, err := s.Compare(load(t, folder(t, map[string][]byte{"a": []byte("a")})))
	if err != nil || d.High != 5000 {
		t.Errorf("files that can't be read count in full: %+v, %v", d, err)
	}
}

func TestCompareEncryptedAndRepacked(t *testing.T) {
	lock := func(b []byte) string {
		for _, sig := range []string{"PK\x03\x04", "PK\x01\x02"} {
			b[bytes.Index(b, []byte(sig))+map[string]int{"PK\x03\x04": 6, "PK\x01\x02": 8}[sig]] |= 1
		}
		return file(t, "x.zip", b)
	}
	v1 := load(t, lock(zipped(t, put{"secret.bin", random(1, 3000), true})))
	v2 := load(t, lock(zipped(t, put{"secret.bin", random(2, 4000), true})))
	if d, err := v2.Compare(v1); err != nil || d.High != 4000 {
		t.Errorf("another encrypted file: %+v, %v", d, err)
	}
	text := bytes.Repeat([]byte("hello "), 5000)
	small := load(t, file(t, "x.zip", zipped(t, put{"a.txt", text, false})))
	large := load(t, file(t, "x.zip", zipped(t, put{"a.txt", text, true})))
	d, err := large.Compare(small)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Changes) == 0 || d.Changes[0].Path != "a.txt" || d.Changes[0].New != 30000 || d.High != 0 {
		t.Errorf("the same file without compression: %+v", d)
	}
}

// Every position has to come out between the two ends and in order.
func TestInflatePositions(t *testing.T) {
	plain := append(bytes.Repeat([]byte("ab"), 200000), random(1, 300000)...)
	var packed bytes.Buffer
	w, _ := flate.NewWriter(&packed, 6)
	w.Write(plain)
	w.Close()
	place, err := inflate(io.Discard, bytes.NewReader(packed.Bytes()), int64(packed.Len()), int64(len(plain)))
	if err != nil {
		t.Fatal(err)
	}
	last := int64(0)
	for at := int64(0); at <= int64(len(plain)); at += 997 {
		p := place(at)
		if p < last || p > int64(packed.Len()) {
			t.Fatalf("position %d is at %d after %d", at, p, last)
		}
		last = p
	}
	if place(0) != 0 || place(int64(len(plain))) != int64(packed.Len()) {
		t.Errorf("ends at %d and %d, want 0 and %d", place(0), place(int64(len(plain))), packed.Len())
	}
}
