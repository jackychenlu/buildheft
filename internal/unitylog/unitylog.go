// Package unitylog reads the build report that Unity writes to Editor.log.
//
// The report starts at "Uncompressed usage by category" and lists each asset
// under "Used Assets and files from the Resources folder". Sizes are uncompressed
// and rounded to one decimal, so they never add up to the size on disk.
package unitylog

import (
	"bufio"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// ErrNoReport means the log holds no player build report.
var ErrNoReport = errors.New("no Unity build report found in this log")

// Item is one category or asset with its uncompressed size.
type Item struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Report is the last build report in a log.
type Report struct {
	Categories []Item `json:"categories"`
	UserAssets int64  `json:"userAssets"`
	Complete   int64  `json:"complete"`
	Assets     []Item `json:"assets"`
	Reports    int    `json:"reports"` // how many reports the log held
}

const size = `([\d.,]+)\s*(bytes|b|kb|mb|gb|tb)\b`

var (
	category = regexp.MustCompile(`(?i)^(\S.*?)\s+` + size + `(?:\s+[\d.,]+%)?\s*$`)
	asset    = regexp.MustCompile(`(?i)^\s*` + size + `\s+[\d.,]+%\s+(\S.*?)\s*$`)
	// Unity's -timestamps option puts "2024-05-01T10:00:00.000Z|0x1a2b|" before each line.
	stamp = regexp.MustCompile(`^\d{4}-\d\d-\d\dT[^|]*\|(?:0x[0-9a-fA-F]+\|)?`)
)

var units = map[string]float64{
	"b": 1, "bytes": 1, "kb": 1 << 10, "mb": 1 << 20, "gb": 1 << 30, "tb": 1 << 40,
}

func parseSize(num, unit string) (int64, bool) {
	// Some locales print a decimal comma.
	v, err := strconv.ParseFloat(strings.ReplaceAll(num, ",", "."), 64)
	if err != nil {
		return 0, false
	}
	return int64(v*units[strings.ToLower(unit)] + 0.5), true
}

// Parse reads a whole log and returns its last complete build report.
func Parse(r io.Reader) (*Report, error) {
	const (
		outside = iota
		categories
		assets
	)
	var last, cur *Report
	count, state := 0, outside
	keep := func() {
		// Asset bundle builds print category lists too, without this total.
		if cur != nil && cur.Complete > 0 {
			last = cur
			count++
		}
		cur, state = nil, outside
	}

	br := bufio.NewReaderSize(r, 1<<16)
	for {
		line, err := br.ReadString('\n')
		if line != "" {
			line = strings.TrimRight(stamp.ReplaceAllString(line, ""), "\r\n")
			switch {
			case strings.Contains(line, "Uncompressed usage by category"):
				keep()
				cur, state = &Report{}, categories
			case cur != nil && strings.Contains(line, "Used Assets and files from the Resources folder"):
				state = assets
			case state == categories:
				if m := category.FindStringSubmatch(line); m != nil {
					if n, ok := parseSize(m[2], m[3]); ok {
						switch m[1] {
						case "Total User Assets":
							cur.UserAssets = n
						case "Complete build size", "Complete size":
							cur.Complete = n
						default:
							cur.Categories = append(cur.Categories, Item{m[1], n})
						}
					}
				}
			case state == assets:
				if m := asset.FindStringSubmatch(line); m != nil {
					if n, ok := parseSize(m[1], m[2]); ok {
						cur.Assets = append(cur.Assets, Item{strings.ReplaceAll(m[3], "\\", "/"), n})
					}
				} else if strings.TrimSpace(line) != "" {
					keep()
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	keep()
	if last == nil {
		return nil, ErrNoReport
	}
	last.Reports = count
	return last, nil
}
