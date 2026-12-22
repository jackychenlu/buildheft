package render

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackychenlu/buildheft/internal/build"
)

const nasty = "</script><img src=x onerror=alert(1)>|`@someone`\x1b[31m\n.png"

func result() Result {
	s := &build.Snapshot{
		Name: nasty, Total: 10,
		Files: []build.File{{Path: nasty, Size: 10}},
		Items: []build.Item{{Path: nasty, Size: 10, Kind: build.Textures}},
	}
	return Result{Build: s, Tool: "buildheft test", Diff: &build.Diff{Base: "old", Old: 5, New: 10, Low: 1, High: 2,
		Changes: []build.Change{{Path: nasty, Status: "changed", Old: 5, New: 10}, {Path: "b", From: nasty, Status: "moved", Old: 1, New: 1}}}}
}

func TestHTMLKeepsNamesAsData(t *testing.T) {
	var b bytes.Buffer
	if err := HTML(&b, result()); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if strings.Contains(out, "<img") || strings.Count(out, "</script>") != 2 {
		t.Error("a file name got into the markup")
	}
	if strings.Contains(out, "{{") {
		t.Error("a placeholder is left")
	}
	_, rest, _ := strings.Cut(out, `type="application/json">`)
	data, _, _ := strings.Cut(rest, "</script>")
	var got struct{ Items []struct{ P string } }
	if err := json.Unmarshal([]byte(data), &got); err != nil || got.Items[0].P != nasty {
		t.Errorf("the data does not read back: %v", err)
	}
	for _, s := range []string{"http://", "https://", "src=\""} {
		if strings.Contains(page, s) {
			t.Errorf("the page refers to something outside itself: %s", s)
		}
	}
}

func TestTextAndMarkdownAreSafe(t *testing.T) {
	var b bytes.Buffer
	Text(&b, result())
	if strings.ContainsRune(b.String(), 0x1b) {
		t.Error("an escape code reached the terminal")
	}
	b.Reset()
	Markdown(&b, result())
	out := b.String()
	for _, s := range []string{"<img", "@someone", "\x1b"} {
		if strings.Contains(out, s) {
			t.Errorf("%q reached the comment:\n%s", s, out)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "| <code>") && strings.Count(line, "|") != 4 {
			t.Errorf("broken table row: %s", line)
		}
	}
}
