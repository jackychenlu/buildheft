package unitylog

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	kb = 1 << 10
	mb = 1 << 20
)

func TestLastPlayerReportWins(t *testing.T) {
	b, err := os.ReadFile("../../testdata/unity-editor.log")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for name, log := range map[string]string{
		"plain":      text,
		"CRLF":       strings.ReplaceAll(text, "\n", "\r\n"),
		"timestamps": "2024-05-01T10:00:00.000Z|0x1a2b|" + strings.ReplaceAll(text, "\n", "\n2024-05-01T10:00:00.000Z|0x1a2b|"),
		"no newline": strings.TrimSpace(text),
	} {
		r, err := Parse(strings.NewReader(log))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if r.Reports != 2 || len(r.Categories) != 4 || len(r.Assets) != 4 {
			t.Fatalf("%s: got %+v", name, r)
		}
		if r.Categories[3].Name != "Other Assets" || r.Complete != 3*mb*512 {
			t.Errorf("%s: got %+v", name, r)
		}
		if a := r.Assets[0]; a.Name != "Assets/Art/Facade 1.png" || a.Size != 22334669 {
			t.Errorf("%s: got %+v", name, a)
		}
		if a := r.Assets[1]; a.Size != 533197 {
			t.Errorf("%s: got %+v", name, a)
		}
	}
}

func TestDecimalComma(t *testing.T) {
	if n, ok := parseSize("1,5", "KB"); !ok || n != 1.5*kb {
		t.Errorf("got %d", n)
	}
	if _, ok := parseSize("1.2.3", "kb"); ok {
		t.Error("1.2.3 was accepted")
	}
}

func TestNoReport(t *testing.T) {
	for _, s := range []string{"", "nothing here\n", "Uncompressed usage by category\nTextures 1.0 mb 100.0%\n"} {
		if _, err := Parse(strings.NewReader(s)); !errors.Is(err, ErrNoReport) {
			t.Errorf("%q: got %v", s, err)
		}
	}
}

// Set BUILDHEFT_REAL_LOGS to a folder of real Editor.log files to check them:
// the categories have to come near the
// total that Unity printed. Unity's own percentages can fall short of 100%.
func TestReal(t *testing.T) {
	dir := os.Getenv("BUILDHEFT_REAL_LOGS")
	if dir == "" {
		t.Skip("BUILDHEFT_REAL_LOGS is not set")
	}
	names, _ := filepath.Glob(filepath.Join(dir, "*.txt"))
	for _, name := range names {
		f, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		r, err := Parse(f)
		f.Close()
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(name), err)
			continue
		}
		var sum int64
		for _, c := range r.Categories {
			sum += c.Size
		}
		t.Logf("%s: %d reports, %d assets, categories %d, total %d", filepath.Base(name), r.Reports, len(r.Assets), sum, r.UserAssets)
		if diff := sum - r.UserAssets; r.UserAssets > 0 && (diff > r.UserAssets/20 || diff < -r.UserAssets/5) {
			t.Errorf("%s: categories add up to %d, Unity says %d", filepath.Base(name), sum, r.UserAssets)
		}
	}
}
