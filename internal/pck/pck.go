// Package pck lists the contents of Godot PCK archives.
//
// The layout follows the engine's own reader, PackedSourcePCK::try_open_pack in
// core/io/file_access_pack.cpp, for pack format 1 (Godot 3), 2 (4.0 to 4.4),
// 3 (4.5 and 4.6) and 4 (4.7). Only the directory is read here. Encrypted packs
// are reported as encrypted; nothing is ever decrypted.
package pck

import (
	"bufio"
	"debug/elf"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	magic = 0x43504447 // "GDPC", little endian

	dirEncrypted = 1 << 0
	relFilebase  = 1 << 1
	sparseBundle = 1 << 2

	fileEncrypted = 1 << 0
	fileRemoval   = 1 << 1
	fileDelta     = 1 << 2

	maxPathLen = 1 << 16
	// encHeader is what FileAccessEncrypted writes before the data: MD5, length, IV.
	encHeader = 16 + 8 + 16
)

// ErrNotPack means the file holds no PCK. It is the normal answer for most files.
var ErrNotPack = errors.New("not a Godot pack")

// Entry is one file listed in the pack directory.
type Entry struct {
	Path      string
	Offset    int64 // absolute offset in the containing file
	Size      int64 // bytes it takes in the pack
	MD5       [16]byte
	Encrypted bool
	Removal   bool // patch packs: marks a file as deleted
	Delta     bool // patch packs: holds a binary delta, not the whole file
}

// Pack describes an archive found in a file.
type Pack struct {
	Start         int64 // 0 for a standalone .pck, the embed offset otherwise
	End           int64 // end of the pack data
	Format        uint32
	Engine        string // version written in the header, such as "4.5.1"
	DirEncrypted  bool   // the file list itself is encrypted, so Entries is empty
	Sparse        bool   // file data lives outside the pack
	Entries       []Entry
	DeclaredFiles int
}

// Find locates and reads a pack in r, which holds size bytes. It looks for a
// standalone pack, then a pack appended to an executable, then a "pck" section
// (where a signature may follow the pack).
func Find(r io.ReaderAt, size int64) (*Pack, error) {
	if size < 8 {
		return nil, ErrNotPack
	}
	first, err := u32(r, 0)
	if err != nil {
		return nil, err
	}
	if first == magic {
		return read(r, 0, size)
	}
	if size > 12 {
		last, err := u32(r, size-4)
		if err != nil {
			return nil, err
		}
		if last == magic {
			var b [8]byte
			if _, err := r.ReadAt(b[:], size-12); err != nil {
				return nil, err
			}
			ds := binary.LittleEndian.Uint64(b[:])
			if ds <= uint64(size-12) {
				start := size - 12 - int64(ds)
				if m, err := u32(r, start); err == nil && m == magic {
					return read(r, start, size)
				}
			}
		}
	}
	if start, end, ok := section(r, first); ok && end <= size {
		for i := int64(0); i < 8 && start+i+4 <= end; i++ {
			if m, err := u32(r, start+i); err == nil && m == magic {
				return read(r, start+i, end)
			}
		}
	}
	return nil, ErrNotPack
}

// section returns the bounds of a section named "pck" in a PE or ELF executable.
func section(r io.ReaderAt, first uint32) (start, end int64, ok bool) {
	switch {
	case first&0xffff == 0x5a4d: // "MZ"
		f, err := pe.NewFile(r)
		if err != nil {
			return 0, 0, false
		}
		for _, s := range f.Sections {
			if s.Name == "pck" {
				return int64(s.Offset), int64(s.Offset) + int64(s.Size), true
			}
		}
	case first == 0x464c457f: // "\x7fELF"
		f, err := elf.NewFile(r)
		if err != nil {
			return 0, 0, false
		}
		for _, s := range f.Sections {
			if s.Name == "pck" && s.Type != elf.SHT_NOBITS {
				if s.Offset > 1<<62 || s.FileSize > 1<<62 {
					return 0, 0, false
				}
				return int64(s.Offset), int64(s.Offset) + int64(s.FileSize), true
			}
		}
	}
	return 0, 0, false
}

func u32(r io.ReaderAt, off int64) (uint32, error) {
	var b [4]byte
	if _, err := r.ReadAt(b[:], off); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b[:]), nil
}

// reader keeps the first error, so that a run of reads needs one check.
type reader struct {
	r   *bufio.Reader
	n   int64
	err error
}

func newReader(r io.ReaderAt, off, end int64) *reader {
	return &reader{r: bufio.NewReaderSize(io.NewSectionReader(r, off, end-off), 1<<16), n: off}
}

func (r *reader) bytes(b []byte) {
	if r.err != nil {
		return
	}
	n, err := io.ReadFull(r.r, b)
	r.n += int64(n)
	if err != nil {
		r.err = fmt.Errorf("pack ends early at byte %d", r.n)
	}
}

func (r *reader) u32() uint32 {
	var b [4]byte
	r.bytes(b[:])
	return binary.LittleEndian.Uint32(b[:])
}

func (r *reader) u64() uint64 {
	var b [8]byte
	r.bytes(b[:])
	return binary.LittleEndian.Uint64(b[:])
}

func read(r io.ReaderAt, start, end int64) (*Pack, error) {
	h := newReader(r, start+4, end)
	p := &Pack{Start: start, End: end, Format: h.u32()}
	major, minor, patch := h.u32(), h.u32(), h.u32()
	if h.err != nil {
		return nil, h.err
	}
	p.Engine = fmt.Sprintf("%d.%d.%d", major, minor, patch)

	var base uint64
	dir := start
	switch p.Format {
	case 1:
		// Magic, format, three version numbers, 16 reserved words. Offsets are absolute.
		dir = start + 20 + 64
	case 2, 3, 4:
		flags := h.u32()
		base = h.u64()
		p.DirEncrypted = flags&dirEncrypted != 0
		p.Sparse = flags&sparseBundle != 0
		if p.Format > 2 || flags&relFilebase != 0 {
			base += uint64(start)
		}
		if p.Format == 2 {
			dir = start + 32 + 64
		} else {
			off := h.u64()
			if h.err == nil && off > uint64(end-start) {
				return nil, fmt.Errorf("pack directory lies outside the file")
			}
			dir = start + int64(off)
		}
	default:
		return nil, fmt.Errorf("pack format %d is not supported (Godot %s)", p.Format, p.Engine)
	}
	if h.err != nil {
		return nil, h.err
	}

	d := newReader(r, dir, end)
	count := d.u32()
	if d.err != nil {
		return nil, d.err
	}
	p.DeclaredFiles = int(count)
	if p.DirEncrypted {
		return p, nil
	}
	if min := int64(36); int64(count) > (end-dir)/min {
		return nil, fmt.Errorf("pack directory claims %d files, more than fit", count)
	}

	p.Entries = make([]Entry, 0, count)
	for i := uint32(0); i < count; i++ {
		n := d.u32()
		if d.err == nil && n > maxPathLen {
			return nil, fmt.Errorf("pack entry %d has a %d-byte path", i, n)
		}
		name := make([]byte, n)
		d.bytes(name)
		off, size := d.u64(), d.u64()
		var e Entry
		d.bytes(e.MD5[:])
		var flags uint32
		if p.Format >= 2 {
			flags = d.u32()
		}
		if d.err != nil {
			return nil, d.err
		}
		e.Path = clean(string(name))
		e.Encrypted = flags&fileEncrypted != 0
		e.Removal = flags&fileRemoval != 0
		e.Delta = flags&fileDelta != 0
		if e.Encrypted && !e.Removal && size < 1<<62 {
			// The directory holds the plain size; the pack holds header and padding too.
			size = encHeader + (size+15)/16*16
		}
		if !p.Sparse && !e.Removal {
			abs := base + off
			if abs < base || abs > uint64(end) || size > uint64(end)-abs {
				return nil, fmt.Errorf("pack entry %q lies outside the file", e.Path)
			}
			e.Offset = int64(abs)
		}
		if size > 1<<62 {
			return nil, fmt.Errorf("pack entry %q has an impossible size", e.Path)
		}
		e.Size = int64(size)
		p.Entries = append(p.Entries, e)
	}
	return p, nil
}

// clean drops the padding and the res:// prefix, and keeps the path relative.
func clean(s string) string {
	s = strings.TrimRight(s, "\x00")
	s = strings.TrimPrefix(s, "res://")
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
