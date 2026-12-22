package build

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Check is one size limit and how the build did against it.
type Check struct {
	Name   string `json:"name"`
	Limit  int64  `json:"limit"`
	Actual int64  `json:"actual"`
	OK     bool   `json:"ok"`
}

// Limits holds the limits as the user typed them. An empty one is not checked.
type Limits struct {
	Size, Growth, Update string
}

// Check applies the limits. d may be nil when there is nothing to compare with,
// and then only the total size is checked.
func (l Limits) Check(s *Snapshot, d *Diff) ([]Check, error) {
	var out []Check
	add := func(name string, limit, actual int64) {
		out = append(out, Check{name, limit, actual, actual <= limit})
	}
	size, err := ParseSize(l.Size)
	if err != nil {
		return nil, fmt.Errorf("--max-size: %w", err)
	}
	update, err := ParseSize(l.Update)
	if err != nil {
		return nil, fmt.Errorf("--max-update: %w", err)
	}
	pct, percent := strings.CutSuffix(strings.TrimSpace(l.Growth), "%")
	var growth int64
	if percent {
		p, err := strconv.ParseFloat(strings.TrimSpace(pct), 64)
		if err != nil || p < 0 || math.IsInf(p, 0) || math.IsNaN(p) {
			return nil, fmt.Errorf("--max-growth: %q is not a percentage", l.Growth)
		}
		if d != nil {
			growth = int64(float64(d.Old) * p / 100)
		}
	} else if growth, err = ParseSize(l.Growth); err != nil {
		return nil, fmt.Errorf("--max-growth: %w", err)
	}

	if l.Size != "" {
		add("Total size", size, s.Total)
	}
	if d != nil && l.Growth != "" {
		add("Growth", growth, d.New-d.Old)
	}
	if d != nil && l.Update != "" {
		add("Estimated update, high end", update, d.High)
	}
	return out, nil
}

// ParseSize reads a size such as "500MB" or "1.5 GB". 1 KB is 1024 bytes, as in
// Windows Explorer and Unity's build report. An empty string is 0.
func ParseSize(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	t := strings.ToUpper(strings.TrimSpace(s))
	i := strings.LastIndexAny(t, "0123456789.") + 1
	unit := map[string]float64{
		"": 1, "B": 1, "K": 1 << 10, "KB": 1 << 10, "KIB": 1 << 10, "M": 1 << 20, "MB": 1 << 20, "MIB": 1 << 20,
		"G": 1 << 30, "GB": 1 << 30, "GIB": 1 << 30, "T": 1 << 40, "TB": 1 << 40, "TIB": 1 << 40,
	}[strings.TrimSpace(t[i:])]
	v, err := strconv.ParseFloat(strings.TrimSpace(t[:i]), 64)
	if err != nil || unit == 0 || v < 0 || v*unit >= 1<<62 {
		return 0, fmt.Errorf("%q is not a size, write it like 500MB", s)
	}
	return int64(v * unit), nil
}

// FormatSize is the reverse, rounded for reading.
func FormatSize(n int64) string {
	sign := ""
	v := float64(n)
	if n < 0 {
		sign, v = "-", -v
	}
	if v < 1024 {
		return fmt.Sprintf("%s%d B", sign, int64(v))
	}
	units := []string{"KB", "MB", "GB", "TB"}
	i := -1
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	digits := 1
	if v >= 100 {
		digits = 0
	}
	return fmt.Sprintf("%s%.*f %s", sign, digits, v, units[i])
}
