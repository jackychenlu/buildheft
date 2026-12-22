// Package chunk hashes files in 1 MiB pieces and estimates how much of a new
// build would have to be uploaded and downloaded again.
//
// Valve documents that SteamPipe splits files into chunks of roughly 1 MB and
// reuses chunks that match the previous build, but not how it searches for them.
// So two models are reported and the real figure is expected to be near or
// between them:
//
//   - Low: an old chunk counts as reused wherever its bytes turn up in a file.
//   - High: an old chunk counts as reused only at a multiple of 1 MiB.
package chunk

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
)

// Size is the chunk size used by both models.
const Size = 1 << 20

const mult = 0x9E3779B97F4A7C15 // odd, so that no byte is ever lost

// outMult is mult^Size, the weight of the byte that leaves the window.
var outMult = func() uint64 {
	p, b := uint64(1), uint64(mult)
	for e := Size; e > 0; e >>= 1 {
		if e&1 == 1 {
			p *= b
		}
		b *= b
	}
	return p
}()

// Sum is the hash of one chunk.
type Sum struct {
	Weak   uint64 `json:"w,string"` // rolling hash, only a filter
	Strong string `json:"s"`        // first 128 bits of SHA-256
	Len    int    `json:"n"`
}

func weak(b []byte) uint64 {
	var h uint64
	for _, c := range b {
		h = h*mult + uint64(c) + 1
	}
	return h
}

func strong(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:16])
}

// File hashes everything in r. The ID depends only on the content.
func File(r io.Reader) (id string, sums []Sum, n int64, err error) {
	return hash(r, true)
}

// ID is File without the per-chunk result.
func ID(r io.Reader) (string, int64, error) {
	id, _, n, err := hash(r, false)
	return id, n, err
}

func hash(r io.Reader, keep bool) (string, []Sum, int64, error) {
	var (
		sums  []Sum
		n     int64
		buf   = make([]byte, Size)
		whole = sha256.New()
	)
	for {
		k, err := io.ReadFull(r, buf)
		if k > 0 {
			s := sha256.Sum256(buf[:k])
			whole.Write(s[:])
			n += int64(k)
			if keep {
				sums = append(sums, Sum{weak(buf[:k]), hex.EncodeToString(s[:16]), k})
			}
		}
		if err == io.EOF || errors.Is(err, io.ErrUnexpectedEOF) {
			break
		}
		if err != nil {
			return "", nil, n, err
		}
	}
	return hex.EncodeToString(whole.Sum(nil)[:16]), sums, n, nil
}

// Index holds the chunks of the previous build.
type Index struct {
	strong map[string]bool
	weak   map[uint64]bool
	filter []uint64 // bitmap over the top bits, checked before the map
	tails  map[int]bool
}

const filterBits = 22

// NewIndex makes an empty index.
func NewIndex() *Index {
	return &Index{
		strong: map[string]bool{},
		weak:   map[uint64]bool{},
		filter: make([]uint64, 1<<(filterBits-6)),
		tails:  map[int]bool{},
	}
}

// Add puts a file's chunks in the index.
func (x *Index) Add(sums []Sum) {
	for _, s := range sums {
		x.strong[s.Strong] = true
		if s.Len == Size {
			x.weak[s.Weak] = true
			b := s.Weak >> (64 - filterBits)
			x.filter[b>>6] |= 1 << (b & 63)
		} else {
			x.tails[s.Len] = true
		}
	}
}

// GridNew returns the bytes of the chunks that the previous build did not have,
// comparing only at multiples of Size.
func (x *Index) GridNew(sums []Sum) int64 {
	var n int64
	for _, s := range sums {
		if !x.strong[s.Strong] {
			n += int64(s.Len)
		}
	}
	return n
}

// AnywhereNew returns how many bytes of r are in no chunk of the previous build,
// at whatever offset the chunk now sits.
func (x *Index) AnywhereNew(r io.Reader) (int64, error) {
	var (
		buf      = make([]byte, 0, 8*Size)
		pos      int // start of the window in buf
		literal  int64
		eof      bool
		h        uint64
		hashed   bool
		tailRun  []byte // the last bytes that matched nothing, at most Size-1 of them
		addToRun = func(b []byte) {
			tailRun = append(tailRun, b...)
			if len(tailRun) > 4*Size {
				tailRun = append(tailRun[:0], tailRun[len(tailRun)-Size:]...)
			}
		}
	)
	fill := func() error {
		if pos > 0 {
			buf = buf[:copy(buf[:cap(buf)], buf[pos:])]
			pos = 0
		}
		for !eof && len(buf) < cap(buf) {
			n, err := r.Read(buf[len(buf):cap(buf)])
			buf = buf[:len(buf)+n]
			if err == io.EOF {
				eof = true
			} else if err != nil {
				return err
			}
		}
		return nil
	}
	if err := fill(); err != nil {
		return 0, err
	}
	for {
		if len(buf)-pos < Size+1 && !eof {
			if err := fill(); err != nil {
				return 0, err
			}
		}
		if len(buf)-pos < Size {
			break
		}
		if !hashed {
			h, hashed = weak(buf[pos:pos+Size]), true
		}
		b := h >> (64 - filterBits)
		if x.filter[b>>6]&(1<<(b&63)) != 0 && x.weak[h] && x.strong[strong(buf[pos:pos+Size])] {
			pos += Size
			hashed = false
			tailRun = tailRun[:0]
			continue
		}
		// Roll over everything that the filter rules out before leaving the loop.
		from := pos
		for {
			if pos+Size >= len(buf) {
				// No next byte yet: the window moves without a hash.
				pos++
				hashed = false
				break
			}
			// Each byte went in as c+1, so it must come out the same way.
			h = h*mult + uint64(buf[pos+Size]) + 1 - (uint64(buf[pos])+1)*outMult
			pos++
			b := h >> (64 - filterBits)
			if x.filter[b>>6]&(1<<(b&63)) != 0 {
				break
			}
		}
		literal += int64(pos - from)
		addToRun(buf[from:pos])
	}
	rest := buf[pos:]
	literal += int64(len(rest))
	addToRun(rest)
	// The last chunk of an old file is shorter than Size. Look for one at the end.
	best := 0
	for n := range x.tails {
		if n > best && n <= len(tailRun) && x.strong[strong(tailRun[len(tailRun)-n:])] {
			best = n
		}
	}
	return literal - int64(best), nil
}
