package xray

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/ui/graphview"
)

type dirList []string

func (d *dirList) String() string     { return strings.Join(*d, ",") }
func (d *dirList) Set(s string) error { *d = append(*d, s); return nil }

type options struct {
	root, graphRoot, out, explorer string
	sample                         bool
	dirs                           dirList
}

func parse(args []string, stderr io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("xray", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.root, "root", ".", "repository whose sessions to read")
	fs.StringVar(&o.graphRoot, "graph-root", "", "directory holding the graph index (default: root)")
	fs.StringVar(&o.out, "out", "rashomon-xray.html", "page to write")
	fs.StringVar(&o.explorer, "explorer", "rashomon-graph.html", "graph page to write beside it (empty for none)")
	fs.BoolVar(&o.sample, "sample", false, "mark the pages as made from sample data")
	fs.Var(&o.dirs, "transcripts", "a transcript folder to read instead of the repository's own (repeatable)")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	var err error
	if o.root, err = filepath.Abs(o.root); err != nil {
		return o, err
	}
	if o.graphRoot == "" {
		o.graphRoot = o.root
	}
	return o, nil
}

func (o options) transcripts() ([]File, error) {
	if len(o.dirs) == 0 {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		return Discover(home, o.root)
	}
	var out []File
	for _, d := range o.dirs {
		files, err := Transcripts(d)
		if err != nil {
			return nil, err
		}
		out = append(out, files...)
	}
	return out, nil
}

// Command runs `xray` and returns the exit code.
func Command(args []string, stdout, stderr io.Writer) int {
	o, err := parse(args, stderr)
	if err != nil {
		return 2
	}
	if err := run(o, stdout, stderr); err != nil {
		fmt.Fprintf(stderr, "xray: %v\n", err)
		return 1
	}
	return 0
}

func run(o options, stdout, stderr io.Writer) error {
	start := time.Now()
	files, err := o.transcripts()
	if err != nil {
		if len(files) == 0 {
			return err
		}
		fmt.Fprintf(stderr, "xray: some sessions could not be looked for: %v\n", err)
	}
	g, err := LoadGraph(o.graphRoot)
	if err != nil {
		return err
	}
	ss, unread := LoadSessions(files)
	m := BuildModel(o.root, ss, unread, g, time.Now(), o.sample)
	if o.explorer != "" {
		if err := writeExplorer(o, ss, g, &m); err != nil {
			return err
		}
	}
	m.Seconds = time.Since(start).Seconds()
	html, err := Render(m)
	if err != nil {
		return err
	}
	if err := os.WriteFile(o.out, html, 0o600); err != nil {
		return err
	}
	fmt.Fprintln(stdout, summary(m, o.out))
	return nil
}

// summary is the one line a person reads before the page: whose sessions were
// read, and with none, that the page shows the code alone.
func summary(m Model, out string) string {
	if m.Sessions == 0 {
		return fmt.Sprintf("No coding agent's session was found for %s, so the page shows the code alone. Open %s", m.Name, out)
	}
	by := make([]string, len(m.Agents))
	for i, a := range m.Agents {
		by[i] = fmt.Sprintf("%s %d", a.Name, a.Sessions)
	}
	s := "s"
	if m.Sessions == 1 {
		s = ""
	}
	return fmt.Sprintf("Read %d session%s (%s) in %.1fs. Open %s", m.Sessions, s, strings.Join(by, ", "), m.Seconds, out)
}

// writeExplorer writes the graph page, which replays the session with the
// most edits, the latest of them on a tie.
func writeExplorer(o options, ss []Session, g Graph, m *Model) error {
	in := graphview.Input{Name: m.Name, Store: g.Store, Rev: g.Rev, Rows: g.Rows, From: g.From}
	best := 0
	for _, s := range ss {
		if n := editCount(s); n > 0 && n >= best {
			best, in.Steps, in.Root = n, s.Steps, s.Root
		}
	}
	for _, s := range ss {
		in.History = append(in.History, s.Steps)
	}
	html, err := graphview.Render(graphview.Build(in))
	if err != nil {
		return err
	}
	path := filepath.Join(filepath.Dir(o.out), o.explorer)
	m.Explorer = filepath.Base(o.explorer)
	return os.WriteFile(path, html, 0o600)
}

func editCount(s Session) (n int) {
	for _, st := range s.Steps {
		if st.Call != nil && len(st.Call.Changes) > 0 {
			n++
		}
	}
	return n
}
