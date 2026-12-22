package pck

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These packs are made here from the layout in Godot's source. Run the tests with
// BUILDHEFT_REAL_PCKS set to a folder of exported .pck files to check real ones.

type file struct {
	path  string
	data  string
	flags uint32
}

type w struct{ bytes.Buffer }

func (b *w) u32(v ...uint32) {
	for _, x := range v {
		binary.Write(b, binary.LittleEndian, x)
	}
}
func (b *w) u64(v uint64) { binary.Write(b, binary.LittleEndian, v) }

func stored(f file) string {
	if f.flags&fileRemoval != 0 {
		return ""
	}
	if f.flags&fileEncrypted != 0 {
		return strings.Repeat("e", encHeader+(len(f.data)+15)/16*16)
	}
	return f.data
}

// makePack writes a pack of the given format that starts at offset start.
func makePack(format uint32, flags uint32, start int, files []file) []byte {
	var body w
	var offs []int
	for _, f := range files {
		for body.Len()%32 != 0 {
			body.WriteByte(0)
		}
		offs = append(offs, body.Len())
		body.WriteString(stored(f))
	}

	dir := func(base uint64) []byte {
		var d w
		d.u32(uint32(len(files)))
		for i, f := range files {
			name := f.path
			for len(name)%4 != 0 {
				name += "\x00"
			}
			d.u32(uint32(len(name)))
			d.WriteString(name)
			d.u64(base + uint64(offs[i]))
			d.u64(uint64(len(f.data)))
			sum := md5.Sum([]byte(f.data))
			d.Write(sum[:])
			if format > 1 {
				d.u32(f.flags)
			}
		}
		return d.Bytes()
	}

	var b w
	switch format {
	case 1:
		b.u32(magic, 1, 3, 6, 0)
		b.Write(make([]byte, 64))
		b.Write(dir(uint64(start + b.Len() + len(dir(0)))))
		b.Write(body.Bytes())
	case 2:
		b.u32(magic, 2, 4, 4, 1, flags)
		base := 32 + 64 + len(dir(0))
		if flags&relFilebase == 0 {
			base += start
		}
		b.u64(uint64(base))
		b.Write(make([]byte, 64))
		b.Write(dir(0))
		b.Write(body.Bytes())
	default:
		b.u32(magic, format, 4, 7, 0, flags)
		b.u64(40 + 64)
		b.u64(uint64(40 + 64 + body.Len()))
		b.Write(make([]byte, 64))
		b.Write(body.Bytes())
		b.Write(dir(0))
	}
	return b.Bytes()
}

var sample = []file{
	{path: "res://a.txt", data: "hello"},
	{path: "art/圖.png", data: strings.Repeat("x", 100)},
	{path: "empty.gd", data: ""},
}

func check(t *testing.T, b []byte, p *Pack) {
	t.Helper()
	if len(p.Entries) != len(sample) {
		t.Fatalf("got %d entries", len(p.Entries))
	}
	for i, e := range p.Entries {
		if want := strings.TrimPrefix(sample[i].path, "res://"); e.Path != want {
			t.Errorf("path %q, want %q", e.Path, want)
		}
		if got := string(b[e.Offset : e.Offset+e.Size]); got != sample[i].data {
			t.Errorf("%s holds %q", e.Path, got)
		}
	}
}

func TestFormats(t *testing.T) {
	for _, c := range []struct{ format, flags uint32 }{{1, 0}, {2, 0}, {2, relFilebase}, {3, relFilebase}, {4, relFilebase}} {
		b := makePack(c.format, c.flags, 0, sample)
		p, err := Find(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			t.Fatalf("format %d: %v", c.format, err)
		}
		if p.Format != c.format || p.Start != 0 {
			t.Errorf("format %d: got %+v", c.format, p)
		}
		check(t, b, p)
	}
}

func TestEmbedded(t *testing.T) {
	exe := append([]byte("MZ"), make([]byte, 998)...)
	for _, c := range []struct{ format, flags uint32 }{{1, 0}, {2, relFilebase}, {4, relFilebase}} {
		pack := makePack(c.format, c.flags, len(exe), sample)
		b := &w{}
		b.Write(exe)
		b.Write(pack)
		b.u64(uint64(len(pack)))
		b.u32(magic)
		p, err := Find(bytes.NewReader(b.Bytes()), int64(b.Len()))
		if err != nil {
			t.Fatalf("format %d: %v", c.format, err)
		}
		if p.Start != 1000 {
			t.Errorf("start %d", p.Start)
		}
		check(t, b.Bytes(), p)
	}
}

func TestFlags(t *testing.T) {
	b := makePack(4, relFilebase, 0, []file{
		{path: "secret.gd", data: "12345", flags: fileEncrypted},
		{path: "old.png", flags: fileRemoval},
		{path: "patch.scn", data: "abc", flags: fileDelta},
	})
	p, err := Find(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	e := p.Entries
	if !e[0].Encrypted || e[0].Size != 40+16 || !e[1].Removal || !e[2].Delta {
		t.Errorf("got %+v", e)
	}

	b = makePack(4, relFilebase|dirEncrypted, 0, sample)
	p, err = Find(bytes.NewReader(b), int64(len(b)))
	if err != nil || !p.DirEncrypted || p.Entries != nil {
		t.Errorf("encrypted directory: %+v, %v", p, err)
	}
}

func TestDamaged(t *testing.T) {
	good := makePack(4, relFilebase, 0, sample)
	find := func(b []byte) error {
		_, err := Find(bytes.NewReader(b), int64(len(b)))
		return err
	}
	for n := 8; n < len(good); n++ {
		if find(good[:n]) == nil {
			t.Fatalf("a pack cut to %d bytes was accepted", n)
		}
	}
	edit := func(off int, v uint32) []byte {
		b := bytes.Clone(good)
		binary.LittleEndian.PutUint32(b[off:], v)
		return b
	}
	dir := int(binary.LittleEndian.Uint64(good[32:]))
	for name, b := range map[string][]byte{
		"unknown format":    edit(4, 99),
		"huge file count":   edit(dir, 0xffffffff),
		"huge path":         edit(dir+4, 0xfffffff0),
		"directory outside": edit(36, 0x7fffffff),
		"file base outside": edit(28, 0xffffffff),
	} {
		if err := find(b); err == nil || errors.Is(err, ErrNotPack) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	for _, s := range []string{"", "tiny", "just some ordinary text in a file", "MZ not really an executable"} {
		if err := find([]byte(s)); !errors.Is(err, ErrNotPack) {
			t.Errorf("%q: got %v", s, err)
		}
	}
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"res://a/b.png\x00\x00": "a/b.png",
		"../../etc/passwd":      "etc/passwd",
		`a\b`:                   "a/b",
		"":                      "(unnamed)",
		"bad\xff":               "bad\uFFFD",
	} {
		if got := clean(in); got != want {
			t.Errorf("clean(%q) = %q, want %q", in, got, want)
		}
	}
}

func FuzzFind(f *testing.F) {
	for _, v := range []uint32{1, 2, 3, 4} {
		f.Add(makePack(v, relFilebase, 0, sample))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		p, err := Find(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return
		}
		for _, e := range p.Entries {
			if !p.Sparse && !e.Removal && (e.Offset < 0 || e.Size < 0 || e.Offset+e.Size > int64(len(b))) {
				t.Fatalf("entry out of bounds: %+v", e)
			}
		}
	})
}

// TestReal checks every file's bytes against the MD5 that Godot itself stored.
func TestReal(t *testing.T) {
	dir := os.Getenv("BUILDHEFT_REAL_PCKS")
	if dir == "" {
		t.Skip("BUILDHEFT_REAL_PCKS is not set")
	}
	names, _ := filepath.Glob(filepath.Join(dir, "*"))
	for _, name := range names {
		f, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		st, _ := f.Stat()
		p, err := Find(f, st.Size())
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(name), err)
			f.Close()
			continue
		}
		ok, bad, skipped := 0, 0, 0
		for _, e := range p.Entries {
			if e.Encrypted || e.Removal || e.MD5 == [16]byte{} {
				skipped++
				continue
			}
			h := md5.New()
			io.Copy(h, io.NewSectionReader(f, e.Offset, e.Size))
			if [16]byte(h.Sum(nil)) == e.MD5 {
				ok++
			} else {
				bad++
			}
		}
		f.Close()
		t.Logf("%s: format %d, Godot %s, %d files match, %d differ, %d skipped, encrypted list %v",
			filepath.Base(name), p.Format, p.Engine, ok, bad, skipped, p.DirEncrypted)
		if bad > 0 {
			t.Errorf("%s: %d files differ", filepath.Base(name), bad)
		}
	}
}
