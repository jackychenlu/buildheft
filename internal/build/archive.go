package build

import (
	"archive/zip"
	"bufio"
	"compress/flate"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"

	"github.com/jackychenlu/buildheft/internal/chunk"
	"github.com/jackychenlu/buildheft/internal/pck"
)

// Archives that are ZIP files under another name. Other ZIP files, such as
// documents, are left closed.
var archives = map[string]bool{
	".zip": true, ".apk": true, ".aab": true, ".apks": true, ".xapk": true, ".obb": true, ".ipa": true, ".love": true, ".pk3": true,
}

func isArchive(p string) bool { return archives[strings.ToLower(path.Ext(p))] }

// maxDepth is how far archives inside archives are followed: an .xapk holds an
// .apk, which holds a pack.
const maxDepth = 3

// maxUnpack is the largest compressed entry that is written to disk to look inside.
const maxUnpack = 16 << 30

// region is an item together with the bytes of its container that it takes.
// Items without a place of their own, such as headers, have from == to.
type region struct {
	Item
	from, to int64
}

// inside lists what a file is made of. It returns nil when the file is one thing.
// The sizes of the regions add up to size.
func inside(r io.ReaderAt, rel string, size int64, depth int) (regions []region, packs []PackInfo, warn []string, err error) {
	if isArchive(rel) && depth < maxDepth {
		return zipRegions(r, rel, size, depth)
	}
	p, err := pck.Find(r, size)
	if err != nil {
		if !errors.Is(err, pck.ErrNotPack) {
			warn = append(warn, fmt.Sprintf("%s: could not list this Godot pack: %v", rel, err))
		}
		return nil, nil, warn, nil
	}
	packs = []PackInfo{{Path: rel, Format: p.Format, Engine: p.Engine, Files: p.DeclaredFiles, Encrypted: p.DirEncrypted}}
	switch {
	case p.DirEncrypted:
		return nil, packs, []string{fmt.Sprintf("%s: the file list is encrypted, so the pack is shown as one box", rel)}, nil
	case p.Sparse:
		return nil, packs, []string{fmt.Sprintf("%s: a sparse pack, its files are stored next to it", rel)}, nil
	}
	regions, err = packRegions(r, rel, size, p)
	return regions, packs, nil, err
}

func openZip(r io.ReaderAt, size int64) (*zip.Reader, error) {
	z, err := zip.NewReader(r, size)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, err
	}
	var sum uint64
	for _, f := range z.File {
		sum += f.CompressedSize64
		if f.CompressedSize64 > uint64(size) || sum > uint64(size) {
			return nil, errors.New("its files claim more bytes than it has")
		}
	}
	return z, nil
}

// member is one file in an archive.
type member struct {
	*zip.File
	name string // cleaned up, without a folder that wraps everything
}

func members(z *zip.Reader, unwrap bool) []member {
	var out []member
	for _, f := range z.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		out = append(out, member{f, cleanPath(f.Name)})
	}
	if !unwrap {
		return out
	}
	// "MyGame-1.1/game.exe" next to "MyGame-1.0/game.exe" would look like another
	// file. A macOS app is a folder too, but that name belongs to the game.
	for len(out) > 0 {
		dir, _, ok := strings.Cut(out[0].name, "/")
		if !ok || strings.HasSuffix(dir, ".app") || strings.EqualFold(dir, "Payload") {
			break
		}
		for _, m := range out {
			ok = ok && strings.HasPrefix(m.name, dir+"/")
		}
		if !ok {
			break
		}
		for i := range out {
			out[i].name = out[i].name[len(dir)+1:]
		}
	}
	return out
}

func cleanPath(s string) string {
	parts := strings.Split(strings.ReplaceAll(s, "\\", "/"), "/")
	out := parts[:0]
	for _, p := range parts {
		if p != "" && p != "." && p != ".." {
			out = append(out, strings.ToValidUTF8(p, "\uFFFD"))
		}
	}
	if len(out) == 0 {
		return "(unnamed)"
	}
	return strings.Join(out, "/")
}

func zipRegions(r io.ReaderAt, rel string, size int64, depth int) ([]region, []PackInfo, []string, error) {
	z, err := openZip(r, size)
	if err != nil {
		return nil, nil, []string{fmt.Sprintf("%s: could not look inside: %v", rel, err)}, nil
	}
	list := members(z, false)
	if len(list) == 0 {
		return nil, nil, nil, nil
	}
	var out []region
	var packs []PackInfo
	var warn []string
	used := int64(0)
	for _, m := range list {
		from, err := m.DataOffset()
		if err != nil {
			return nil, nil, []string{fmt.Sprintf("%s: could not look inside: %v", rel, err)}, nil
		}
		s := scanMember(r, m, rel+"/"+m.name, depth, false)
		if s.err != nil {
			return nil, nil, nil, s.err
		}
		at := from
		for _, it := range s.items {
			out = append(out, region{it, at, at + it.Size})
			at += it.Size
		}
		used += int64(m.CompressedSize64)
		packs = append(packs, s.packs...)
		warn = append(warn, s.warn...)
	}
	if rest := size - used; rest > 0 {
		out = append(out, region{Item: Item{Path: rel + "/[archive directory and padding]", Size: rest, Kind: Other, Overhead: true}})
	}
	return out, packs, warn, nil
}

// scanMember reads one file of an archive. Its items add up to the bytes it
// takes in the archive, not to its size after unpacking.
func scanMember(r io.ReaderAt, m member, rel string, depth int, chunks bool) (out scanned) {
	packed, plain := int64(m.CompressedSize64), int64(m.UncompressedSize64)
	whole := Item{Path: rel, Size: packed, Kind: KindOf(rel), Leftover: leftover(rel)}
	if plain != packed {
		whole.Unpacked = plain
	}
	out.file = File{Path: rel, Size: plain}
	giveUp := func(why string) scanned {
		// Size and checksum come from the archive's own list.
		if whole.ID == "" && !whole.Encrypted {
			whole.ID = fmt.Sprintf("crc:%08x:%d", m.CRC32, plain)
		}
		out.file.ID = whole.ID
		out.items = []Item{whole}
		if why != "" {
			out.warn = append(out.warn, fmt.Sprintf("%s: %s", rel, why))
		}
		return out
	}
	if m.Flags&1 != 0 {
		whole.Encrypted = true
		return giveUp("")
	}
	if m.Method != zip.Store && m.Method != zip.Deflate {
		return giveUp("")
	}

	content, err := m.Open()
	if err != nil {
		return giveUp(fmt.Sprintf("could not be unpacked: %v", err))
	}
	var n int64
	if chunks {
		whole.ID, out.file.Chunks, n, err = chunk.File(content)
	} else {
		whole.ID, n, err = chunk.ID(content)
	}
	content.Close()
	if err != nil || n != plain {
		whole.ID, out.file.Chunks = "", nil
		return giveUp("is damaged in the archive")
	}
	out.file.ID = whole.ID
	out.items = []Item{whole}
	if plain < 32 || !(isArchive(rel) || holdsPack(m.File)) {
		return out
	}

	// Look inside, for example at the pack of a web build.
	from, err := m.DataOffset()
	if err != nil {
		return giveUp(fmt.Sprintf("could not be unpacked: %v", err))
	}
	var body io.ReaderAt = io.NewSectionReader(r, from, packed)
	place := func(at int64) int64 { return at }
	if m.Method == zip.Deflate {
		if plain > maxUnpack {
			out.warn = append(out.warn, fmt.Sprintf("%s: too large to look inside", rel))
			return out
		}
		tmp, err := os.CreateTemp("", "buildheft-*")
		if err != nil {
			out.err = err
			return out
		}
		defer os.Remove(tmp.Name())
		defer tmp.Close()
		if place, err = inflate(tmp, body, packed, plain); err != nil {
			out.err = fmt.Errorf("%s: %w", rel, err)
			return out
		}
		body = tmp
	}
	regions, packs, warn, err := inside(body, rel, plain, depth+1)
	out.packs = packs
	out.warn = append(out.warn, warn...)
	if err != nil {
		out.err = err
		return out
	}
	if regions == nil {
		return out
	}
	out.items = shrink(regions, packed, place)
	if m.Method == zip.Store {
		for i := range out.items {
			out.items[i].Shared = regions[i].Shared // nothing was compressed here
		}
	}
	return out
}

// holdsPack tells whether a file could be a Godot pack, or a program with one in it.
func holdsPack(f *zip.File) bool {
	r, err := f.Open()
	if err != nil {
		return false
	}
	defer r.Close()
	var b [4]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return false
	}
	s := string(b[:])
	return s == "GDPC" || s == "\x7fELF" || s[:2] == "MZ"
}

// shareError is how far the size of a shared item can be off.
const shareError = 64 << 10

// shrink gives every region the bytes that it takes in the compressed file.
func shrink(regions []region, packed int64, place func(int64) int64) []Item {
	out := make([]Item, 0, len(regions)+1)
	var used int64
	rest := -1
	for _, x := range regions {
		it := x.Item
		if x.Overhead && x.from == x.to {
			rest = len(out)
			it.Size = 0
		} else if x.to > x.from {
			size := place(x.to) - place(x.from)
			if it.Unpacked == 0 && size != it.Size {
				it.Unpacked = it.Size
			}
			it.Size = size
			it.Shared = true
		}
		used += it.Size
		out = append(out, it)
	}
	if left := packed - used; rest >= 0 {
		out[rest].Size = left
	} else if left > 0 {
		out = append(out, Item{Path: path.Dir(out[0].Path) + "/[padding]", Size: left, Kind: Other, Overhead: true})
	}
	return out
}

// counter is a byte reader that knows how much has been read. The flate package
// takes no more bytes than it needs from one of these.
type counter struct {
	*bufio.Reader
	n int64
}

func (c *counter) ReadByte() (byte, error) {
	b, err := c.Reader.ReadByte()
	if err == nil {
		c.n++
	}
	return b, err
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	c.n += int64(n)
	return n, err
}

// inflate unpacks r into w. The function it returns turns a position in the
// unpacked file into the position in the packed one, to within a few kilobytes.
func inflate(w io.Writer, r io.ReaderAt, packed, plain int64) (func(int64) int64, error) {
	in := &counter{Reader: bufio.NewReaderSize(io.NewSectionReader(r, 0, packed), 1<<16)}
	f := flate.NewReader(in)
	defer f.Close()
	type mark struct{ out, in int64 }
	marks := []mark{{0, 0}}
	buf := make([]byte, 1<<15)
	var done int64
	for {
		n, err := f.Read(buf)
		if n > 0 {
			if _, err := w.Write(buf[:n]); err != nil {
				return nil, err
			}
			done += int64(n)
			marks = append(marks, mark{done, in.n})
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if done != plain {
		return nil, fmt.Errorf("unpacks to %d bytes instead of %d", done, plain)
	}
	marks = append(marks, mark{plain, packed})
	return func(at int64) int64 {
		i := sort.Search(len(marks), func(i int) bool { return marks[i].out >= at })
		if i == 0 {
			return 0
		}
		if i == len(marks) {
			return packed
		}
		a, b := marks[i-1], marks[i]
		if at == b.out {
			return b.in
		}
		return a.in + int64(float64(b.in-a.in)*float64(at-a.out)/float64(b.out-a.out))
	}, nil
}

// scanArchive reads a build that is a single archive as if it were the folder
// inside it, because that is what the player ends up with.
func scanArchive(s *Snapshot, abs string, size int64) error {
	f, err := os.Open(abs)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := openZip(f, size)
	if err != nil {
		return fmt.Errorf("%s: could not look inside: %w", abs, err)
	}
	list := members(z, strings.EqualFold(path.Ext(abs), ".zip"))
	if len(list) == 0 {
		return fmt.Errorf("%s holds no files", abs)
	}
	s.Archive = true
	s.open = map[string]func() (io.ReadCloser, error){}
	results := make([]scanned, len(list))
	each(len(list), func(i int) { results[i] = scanMember(f, list[i], list[i].name, 0, true) })
	used := int64(0)
	for i, r := range results {
		if r.err != nil {
			return r.err
		}
		used += int64(list[i].CompressedSize64)
		s.add(r)
		index := i
		s.open[r.file.Path] = func() (io.ReadCloser, error) { return reopen(abs, list[index].FileHeader) }
	}
	s.Total = size
	if rest := size - used; rest > 0 {
		s.Items = append(s.Items, Item{Path: "[archive directory and padding]", Size: rest, Kind: Other, Overhead: true})
	}
	return nil
}

// reopen opens one file of an archive again, for the update estimate.
func reopen(abs string, h zip.FileHeader) (io.ReadCloser, error) {
	z, err := zip.OpenReader(abs)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, err
	}
	for _, f := range z.File {
		if f.Name == h.Name && f.CRC32 == h.CRC32 && f.CompressedSize64 == h.CompressedSize64 {
			r, err := f.Open()
			if err != nil {
				z.Close()
				return nil, err
			}
			return both{r, z}, nil
		}
	}
	z.Close()
	return nil, fmt.Errorf("%s is no longer in the archive", h.Name)
}

type both struct {
	io.ReadCloser
	outer io.Closer
}

func (b both) Close() error {
	return errors.Join(b.ReadCloser.Close(), b.outer.Close())
}
