// Command buildheft shows what takes up space in a packaged game.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackychenlu/buildheft/internal/build"
	"github.com/jackychenlu/buildheft/internal/render"
)

const version = "0.1.0"

const usage = `buildheft shows what takes up space in a packaged game.

Usage:
  buildheft [options] <build>
  buildheft [options] --base <older build> <build>

<build> is a folder, an archive such as game.zip or game.apk, a single file
such as game.pck, or a Unity Editor.log.
<older build> can also be a snapshot saved earlier with --json.

Options:
  --html FILE         where to write the report (default buildheft.html, "none" for no report)
  --json FILE         save a snapshot, which can serve as --base later
  --markdown FILE     write a summary for a pull request
  --base PATH         older build to compare with
  --unity-log FILE    Unity Editor.log of this build, to list assets
  --base-unity-log FILE
                      Unity Editor.log of the older build
  --max-size SIZE     fail if the build is larger, such as 500MB
  --max-growth SIZE   fail if it grew by more than this, such as 10MB or 5%
  --max-update SIZE   fail if the high end of the update estimate is larger
  --version           print the version

Exit codes: 0 fine, 1 over a limit, 2 something went wrong.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintln(stderr, "buildheft:", err)
		return 2
	}
	fs := flag.NewFlagSet("buildheft", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	var (
		htmlOut  = fs.String("html", "buildheft.html", "")
		jsonOut  = fs.String("json", "", "")
		mdOut    = fs.String("markdown", "", "")
		basePath = fs.String("base", "", "")
		log      = fs.String("unity-log", "", "")
		baseLog  = fs.String("base-unity-log", "", "")
		showVer  = fs.Bool("version", false, "")
		limits   build.Limits
	)
	fs.StringVar(&limits.Size, "max-size", "", "")
	fs.StringVar(&limits.Growth, "max-growth", "", "")
	fs.StringVar(&limits.Update, "max-update", "", "")

	// The flag package stops at the first path, so options after it are parsed too.
	var paths []string
	for rest := args; ; {
		if err := fs.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if fs.NArg() == 0 {
			break
		}
		paths = append(paths, fs.Arg(0))
		rest = fs.Args()[1:]
	}
	if *showVer {
		fmt.Fprintln(stdout, "buildheft", version)
		return 0
	}
	if len(paths) != 1 {
		fs.Usage()
		return 2
	}
	if *htmlOut == "none" {
		*htmlOut = ""
	}
	if *basePath == "" && (limits.Growth != "" || limits.Update != "") {
		return fail(errors.New("--max-growth and --max-update need --base"))
	}
	if _, err := limits.Check(&build.Snapshot{}, nil); err != nil {
		return fail(err)
	}

	outputs := []string{*htmlOut, *jsonOut, *mdOut}
	load := func(path, log string) (*build.Snapshot, error) {
		s, err := build.Load(path, outputs...)
		if err != nil {
			return nil, err
		}
		if log != "" {
			if s.Unity, err = build.LoadUnityLog(log); err != nil {
				return nil, err
			}
		}
		return s, nil
	}
	cur, err := load(paths[0], *log)
	if err != nil {
		return fail(err)
	}
	cur.Tool = "buildheft " + version
	res := render.Result{Build: cur, Tool: cur.Tool}
	if *basePath != "" {
		old, err := load(*basePath, *baseLog)
		if err != nil {
			return fail(err)
		}
		if len(old.Files) == 0 != (len(cur.Files) == 0) {
			return fail(errors.New("a Unity log can only be compared with another Unity log"))
		}
		if res.Diff, err = cur.Compare(old); err != nil {
			return fail(err)
		}
	}
	if len(cur.Files) == 0 && limits != (build.Limits{}) {
		return fail(errors.New("limits need the build itself, not only a Unity log"))
	}
	if res.Checks, err = limits.Check(cur, res.Diff); err != nil {
		return fail(err)
	}

	// Files come first, so that piping the summary into head can't cost the report.
	var b bytes.Buffer
	if *htmlOut != "" {
		if err := render.HTML(&b, res); err != nil {
			return fail(err)
		}
		if err := write(*htmlOut, b.Bytes()); err != nil {
			return fail(err)
		}
	}
	if *mdOut != "" {
		b.Reset()
		render.Markdown(&b, res)
		if err := write(*mdOut, b.Bytes()); err != nil {
			return fail(err)
		}
	}
	if *jsonOut != "" {
		out, err := json.Marshal(cur)
		if err != nil {
			return fail(err)
		}
		if err := write(*jsonOut, append(out, '\n')); err != nil {
			return fail(err)
		}
	}
	render.Text(stdout, res)
	if *htmlOut != "" {
		fmt.Fprintf(stdout, "\nReport: %s\n", *htmlOut)
	}
	var over []string
	for _, c := range res.Checks {
		if !c.OK {
			over = append(over, strings.ToLower(c.Name))
		}
	}
	if len(over) > 0 {
		fmt.Fprintln(stderr, "buildheft: over the limit:", strings.Join(over, ", "))
		return 1
	}
	return 0
}

func write(name string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	return os.WriteFile(name, b, 0o644)
}
