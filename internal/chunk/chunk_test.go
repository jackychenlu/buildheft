package chunk

import (
	"bytes"
	"math/rand"
	"testing"
	"testing/iotest"
)

func random(seed int64, n int) []byte {
	b := make([]byte, n)
	rand.New(rand.NewSource(seed)).Read(b)
	return b
}

func index(t *testing.T, files ...[]byte) *Index {
	t.Helper()
	x := NewIndex()
	for _, f := range files {
		_, sums, _, err := File(bytes.NewReader(f))
		if err != nil {
			t.Fatal(err)
		}
		x.Add(sums)
	}
	return x
}

func estimate(t *testing.T, x *Index, b []byte) (low, high int64) {
	t.Helper()
	_, sums, _, err := File(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	low, err = x.AnywhereNew(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return low, x.GridNew(sums)
}

func TestEstimate(t *testing.T) {
	old := random(1, 20*Size+1234)
	edit := bytes.Clone(old)
	edit[5*Size+7] ^= 1
	tail := bytes.Clone(old)
	tail[20*Size+3] ^= 1

	for _, c := range []struct {
		name      string
		b         []byte
		low, high int64
	}{
		{"identical", old, 0, 0},
		{"one byte changed costs one chunk", edit, Size, Size},
		{"change in the short last chunk", tail, 1234, 1234},
		{"ten bytes put in front", append(random(2, 10), old...), 10, 20*Size + 1244},
		{"ten bytes put in the middle", concat(old[:3*Size+5], random(3, 10), old[3*Size+5:]), Size + 10, 17*Size + 1244},
		{"first chunk dropped", old[Size:], 0, 0},
		{"chunks swapped", concat(old[Size:2*Size], old[:Size], old[2*Size:]), 0, 0},
		{"all new", random(4, 9*Size+99), 9*Size + 99, 9*Size + 99},
		{"empty", nil, 0, 0},
	} {
		low, high := estimate(t, index(t, old), c.b)
		if low != c.low || high != c.high {
			t.Errorf("%s: got %d to %d, want %d to %d", c.name, low, high, c.low, c.high)
		}
	}
}

func concat(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

// A slow, obvious version of AnywhereNew to check the fast one against.
func slow(old, b []byte) int64 {
	chunks := map[string]bool{}
	for len(old) >= Size {
		chunks[string(old[:Size])] = true
		old = old[Size:]
	}
	var literal, run int64
	for len(b) >= Size {
		if chunks[string(b[:Size])] {
			b, run = b[Size:], 0
			continue
		}
		b = b[1:]
		literal++
		run++
	}
	literal += int64(len(b))
	run += int64(len(b))
	if n := len(old); n > 0 && int64(n) <= run && bytes.HasSuffix(b, old) {
		literal -= int64(n)
	}
	return literal
}

func TestAnywhereAgainstSlowVersion(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	for i := 0; i < 6; i++ {
		// Low-entropy content, so that the rolling hash meets many near misses.
		old := make([]byte, 3*Size+r.Intn(Size))
		for j := range old {
			old[j] = byte(r.Intn(2))
		}
		at := r.Intn(len(old))
		b := concat(old[:at], random(int64(i), r.Intn(9)), old[at:])
		want := slow(old, b)
		got, err := index(t, old).AnywhereNew(iotest.HalfReader(bytes.NewReader(b)))
		if err != nil || got != want {
			t.Errorf("round %d: got %d, want %d (%v)", i, got, want, err)
		}
	}
}

func TestRepeatedBytes(t *testing.T) {
	old := make([]byte, 5*Size)
	b := concat([]byte{1, 2, 3}, make([]byte, 7*Size))
	if low, _ := estimate(t, index(t, old), b); low != 3 {
		t.Errorf("got %d, want 3", low)
	}
}

func TestIDDependsOnlyOnContent(t *testing.T) {
	b := random(9, 2*Size+5)
	a, _, n, _ := File(bytes.NewReader(b))
	c, m, _ := ID(iotest.OneByteReader(bytes.NewReader(b)))
	if a != c || n != m || n != int64(len(b)) {
		t.Errorf("%s/%d and %s/%d differ", a, n, c, m)
	}
}

func BenchmarkAnywhere(b *testing.B) {
	x := NewIndex()
	_, sums, _, _ := File(bytes.NewReader(random(1, 64*Size)))
	x.Add(sums)
	data := random(2, 64*Size)
	b.SetBytes(int64(len(data)))
	for i := 0; i < b.N; i++ {
		x.AnywhereNew(bytes.NewReader(data))
	}
}
