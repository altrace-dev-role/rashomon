package xray

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/ui/graphview"
	"github.com/altrace-dev-role/rashomon/internal/ui/pagetext"
)

type dirList []string

func (d *dirList) String() string     { return strings.Join(*d, ",") }
func (d *dirList) Set(s string) error { *d = append(*d, s); return nil }

type options struct {
	root, graphRoot, out, explorer string
	sample                         bool
	dirs                           dirList
}

func parse(args []string) (options, error) {
	var o options
	fs := flag.NewFlagSet("xray", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // the error says it, and the usage is the caller's
	fs.StringVar(&o.root, "root", ".", "repository whose sessions to read")
	fs.StringVar(&o.graphRoot, "graph-root", "", "directory holding the graph index (default: root)")
	fs.StringVar(&o.out, "out", "rashomon-xray.html", "page to write")
	fs.StringVar(&o.explorer, "explorer", "rashomon-graph.html", "graph page to write beside it (empty for none)")
	fs.BoolVar(&o.sample, "sample", false, "mark the pages as made from sample data")
	fs.Var(&o.dirs, "transcripts", "a transcript folder to read instead of the repository's own (repeatable)")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unknown argument %q", fs.Arg(0))
	}
	// The graph page is written beside --out and linked from it by name, so
	// its name is a file's and never a path: one with a separator could be
	// written anywhere, and the link to it would point somewhere else.
	if strings.ContainsAny(o.explorer, `/\`) {
		return o, fmt.Errorf("--explorer %q is a path: give a file name, which is written beside --out", o.explorer)
	}
	if o.explorer != "" && o.explorer == filepath.Base(o.out) {
		return o, fmt.Errorf("--explorer %q would overwrite --out; give a distinct file name", o.explorer)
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

// Run is `rashomon xray`: it writes the pages and prints one line on stdout.
// What it could not look at and went on without is said on stderr.
func Run(args []string, stdout, stderr io.Writer) error {
	o, err := parse(args)
	if err != nil {
		return err
	}
	start := time.Now()
	ss, unread, g, err := o.load(stderr)
	if err != nil {
		return err
	}
	m := BuildModel(o.root, ss, unread, g, time.Now(), o.sample)
	// With no graph there is nothing for the graph page to draw: an empty
	// page is not written, and this page does not link to one.
	switch {
	case o.explorer == "":
	case g.Store == nil:
		fmt.Fprintf(stderr, "xray: no graph page was written (%s)\n", g.From)
	default:
		if err := writeExplorer(o, ss, g, &m, filepath.Base(o.out)); err != nil {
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

// load reads the sessions and the graph a page is made from.
func (o options) load(stderr io.Writer) (ss []Session, unread int, g Graph, err error) {
	files, err := o.transcripts()
	if err != nil {
		if len(files) == 0 {
			return nil, 0, g, err
		}
		fmt.Fprintf(stderr, "xray: some sessions could not be looked for: %v\n", err)
	}
	if g, err = LoadGraph(o.graphRoot); err != nil {
		return nil, 0, g, err
	}
	ss, unread = LoadSessions(files)
	return ss, unread, g, nil
}

// View is `rashomon graph view`: the graph page alone, of the project at
// root, written to out. A project with no graph to draw is an error that says
// why, and nothing is written.
func View(root, out string, stdout, stderr io.Writer) error {
	o := options{root: root, graphRoot: root, out: out, explorer: filepath.Base(out)}
	ss, _, g, err := o.load(stderr)
	if err != nil {
		return err
	}
	if g.Store == nil {
		return errors.New(g.From)
	}
	m := Model{Name: pagetext.Clean(filepath.Base(root), 60)}
	if err := writeExplorer(o, ss, g, &m, ""); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Drew the graph of %s (%s). Open %s\n", m.Name, g.From, out)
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
// most edits, the latest of them on a tie. back is the file name of the X-Ray
// page written beside it, which the graph page links back to, "" when the
// graph page is written alone.
func writeExplorer(o options, ss []Session, g Graph, m *Model, back string) error {
	in := graphview.Input{Name: m.Name, Store: g.Store, Rev: g.Rev, Rows: g.Rows, From: g.From, Sample: m.Sample, Back: back}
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
