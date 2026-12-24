package build

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/jackychenlu/buildheft/internal/chunk"
	"github.com/jackychenlu/buildheft/internal/unitylog"
)

// Change is one item that differs between two builds.
type Change struct {
	Path   string `json:"path"`
	Status string `json:"status"` // added, removed, changed or moved
	Old    int64  `json:"old"`
	New    int64  `json:"new"`
	From   string `json:"from,omitempty"` // old path of a moved item
}

// Delta is the growth in bytes.
func (c Change) Delta() int64 { return c.New - c.Old }

// FileUpdate is the estimate for one file on disk.
type FileUpdate struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Low  int64  `json:"low"`
	High int64  `json:"high"`
}

// Diff compares two builds.
type Diff struct {
	Base    string       `json:"base"`
	Old     int64        `json:"old"`
	New     int64        `json:"new"`
	Changes []Change     `json:"changes"`
	Low     int64        `json:"updateLow"`
	High    int64        `json:"updateHigh"`
	Updates []FileUpdate `json:"updates"`
	Unity   []Change     `json:"unity,omitempty"`
}

// Compare works out what changed from old to s. s must have been scanned from
// disk; old may be a saved snapshot.
func (s *Snapshot) Compare(old *Snapshot) (*Diff, error) {
	d := &Diff{Base: old.Name, Old: old.Total, New: s.Total}
	d.Changes = changes(old.Items, s.Items, s.Archive == old.Archive)
	if s.Archive != old.Archive && len(s.Files) > 0 && len(old.Files) > 0 {
		s.Warnings = append(s.Warnings, "only one of the two builds is an archive, so sizes with and without compression are compared")
	}
	if s.Unity != nil && old.Unity != nil {
		d.Unity = changes(unityItems(old.Unity), unityItems(s.Unity), true)
	}
	if len(s.Files) == 0 || len(old.Files) == 0 {
		return d, nil
	}
	if s.root == "" {
		return nil, fmt.Errorf("the newer build has to be a folder or a file, not a snapshot")
	}

	idx := chunk.NewIndex()
	same := map[string]bool{}
	for _, f := range old.Files {
		idx.Add(f.Chunks)
		if f.ID != "" { // an encrypted file, which could be anything
			same[f.ID] = true
		}
	}
	var todo []File
	for _, f := range s.Files {
		if f.Size > 0 && !same[f.ID] {
			todo = append(todo, f)
		}
	}
	d.Updates = make([]FileUpdate, len(todo))
	errs := make([]error, len(todo))
	each(len(todo), func(i int) {
		f := todo[i]
		u := FileUpdate{Path: f.Path, Size: f.Size, High: idx.GridNew(f.Chunks)}
		if len(f.Chunks) == 0 {
			// A file in an archive that could not be unpacked. Nothing says that any of it is old.
			u.Low, u.High = f.Size, f.Size
			d.Updates[i] = u
			return
		}
		u.Low, errs[i] = s.anywhere(idx, f)
		u.Low = min(u.Low, u.High)
		d.Updates[i] = u
	})
	for i, err := range errs {
		if err != nil {
			return nil, fmt.Errorf("%s: %w", todo[i].Path, err)
		}
		d.Low += d.Updates[i].Low
		d.High += d.Updates[i].High
	}
	sort.SliceStable(d.Updates, func(i, j int) bool { return d.Updates[i].High > d.Updates[j].High })
	return d, nil
}

func (s *Snapshot) anywhere(idx *chunk.Index, file File) (int64, error) {
	var f io.ReadCloser
	var err error
	if open := s.open[file.Path]; open != nil {
		f, err = open()
	} else {
		f, err = os.Open(filepath.Join(s.root, filepath.FromSlash(file.Path)))
	}
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return idx.AnywhereNew(f)
}

func unityItems(r *unitylog.Report) []Item {
	at := map[string]int{}
	var out []Item
	for _, a := range r.Assets {
		if i, ok := at[a.Name]; ok {
			out[i].Size += a.Size
			continue
		}
		at[a.Name] = len(out)
		out = append(out, Item{Path: a.Name, Size: a.Size})
	}
	return out
}

// changes compares two lists. With packing, the same content that takes more or
// less room in the archive than before counts as a change too.
func changes(old, cur []Item, packing bool) []Change {
	before := make(map[string]Item, len(old))
	for _, it := range old {
		before[it.Path] = it
	}
	var out, added []Change
	ids := map[string]string{} // new path to content
	for _, it := range cur {
		o, ok := before[it.Path]
		if !ok {
			added = append(added, Change{Path: it.Path, Status: "added", New: it.Size})
			ids[it.Path] = it.ID
			continue
		}
		delete(before, it.Path)
		// Without content to compare on both sides, only a size change shows.
		different := o.Size != it.Size || (o.ID != "" && it.ID != "" && o.ID != it.ID)
		if o.ID != "" && o.ID == it.ID {
			noise := int64(1 << 10)
			if o.Shared || it.Shared {
				noise = shareError
			}
			different = packing && abs(it.Size-o.Size) > noise
		}
		if different {
			out = append(out, Change{Path: it.Path, Status: "changed", Old: o.Size, New: it.Size})
		}
	}
	// What is left in before was removed, unless its content turned up elsewhere.
	gone := map[string][]Item{}
	for _, it := range old {
		if _, left := before[it.Path]; left && it.ID != "" && it.Size > 0 {
			gone[it.ID] = append(gone[it.ID], it)
		}
	}
	for _, c := range added {
		if from := gone[ids[c.Path]]; ids[c.Path] != "" && len(from) > 0 {
			gone[ids[c.Path]] = from[1:]
			delete(before, from[0].Path)
			c.Status, c.From, c.Old = "moved", from[0].Path, from[0].Size
		}
		out = append(out, c)
	}
	for _, it := range before {
		out = append(out, Change{Path: it.Path, Status: "removed", Old: it.Size})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := abs(out[i].Delta()), abs(out[j].Delta())
		if a != b {
			return a > b
		}
		return out[i].Path < out[j].Path
	})
	return out
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
