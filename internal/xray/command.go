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
	"unicode"

	"github.com/altrace-ai/rashomon/internal/rootio"
	"github.com/altrace-ai/rashomon/internal/ui/graphview"
	"github.com/altrace-ai/rashomon/internal/ui/pagetext"
)

type dirList []string

func (d *dirList) String() string     { return strings.Join(*d, ",") }
func (d *dirList) Set(s string) error { *d = append(*d, s); return nil }

type options struct {
	root, graphRoot, out, explorer string
	sample                         bool
	dirs                           dirList
}

// flags is xray's flags, each read into o.
func (o *options) flags() *flag.FlagSet {
	fs := flag.NewFlagSet("xray", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // the error says it, and the usage is the caller's
	fs.StringVar(&o.root, "root", ".", "repository whose sessions to read")
	fs.StringVar(&o.graphRoot, "graph-root", "", "directory holding the graph index (default: root)")
	fs.StringVar(&o.out, "out", "rashomon-xray.html", "page to write")
	fs.StringVar(&o.explorer, "explorer", "rashomon-graph.html", "graph page to write beside it (empty for none)")
	fs.BoolVar(&o.sample, "sample", false, "mark the pages as made from sample data")
	fs.Var(&o.dirs, "transcripts", "a transcript folder to read instead of the repository's own (repeatable)")
	return fs
}

// help is what a -help among other arguments prints: a bare `xray --help` is
// answered before Run, from the usage screen.
func help(stdout io.Writer) error {
	fs := new(options).flags()
	fs.SetOutput(stdout)
	_, err := fmt.Fprintln(stdout, "usage: rashomon xray [flags]")
	fs.PrintDefaults()
	return err
}

func parse(args []string) (options, error) {
	var o options
	fs := o.flags()
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unknown argument %q", fs.Arg(0))
	}
	if err := o.checkOut(); err != nil {
		return o, err
	}
	if err := o.checkExplorer(); err != nil {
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

// checkOut refuses a --out that names no file: an empty one, one that ends in
// a separator, one a directory already stands at, and one in a directory
// that is not there, which no page is written into: said now and by name,
// where the write would fail on it after every session was read. It is
// asked before anything is read or written.
func (o options) checkOut() error {
	if o.out == "" {
		return errors.New("--out is empty: give the file to write the page to")
	}
	if os.IsPathSeparator(o.out[len(o.out)-1]) {
		return fmt.Errorf("--out %q names a directory: give the file to write the page to", o.out)
	}
	if fi, err := os.Stat(o.out); err == nil && fi.IsDir() {
		return fmt.Errorf("--out %q is a directory: give the file to write the page to", o.out)
	}
	switch fi, err := os.Stat(filepath.Dir(o.out)); {
	case errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("--out %q is in a directory that is not there: make %s first", o.out, filepath.Dir(o.out))
	case err != nil:
		return fmt.Errorf("--out %q cannot be written: %w", o.out, err)
	case !fi.IsDir():
		return fmt.Errorf("--out %q cannot be written: %s is not a directory", o.out, filepath.Dir(o.out))
	}
	return nil
}

// checkExplorer refuses a --explorer that is not the name of a file of its
// own beside --out. The graph page is written beside --out and linked from it
// by name, so its name is a file's and never a path: one with a separator
// could be written anywhere, and the link to it would point somewhere else.
// "." and ".." name directories, and a control character is no part of a name
// a person can read on the page or in a listing. The name is --out's own when
// it is spelled as it in any case of letters, which a file system may fold,
// and when the two names already reach one file.
func (o options) checkExplorer() error {
	if o.explorer == "" {
		return nil
	}
	if strings.ContainsAny(o.explorer, `/\`) {
		return fmt.Errorf("--explorer %q is a path: give a file name, which is written beside --out", o.explorer)
	}
	if o.explorer == "." || o.explorer == ".." || strings.ContainsFunc(o.explorer, unicode.IsControl) {
		return fmt.Errorf("--explorer %q is not a file name: give one, which is written beside --out", o.explorer)
	}
	same := strings.EqualFold(o.explorer, filepath.Base(o.out))
	if !same {
		page, perr := os.Lstat(o.out)
		graph, gerr := os.Lstat(filepath.Join(filepath.Dir(o.out), o.explorer))
		same = perr == nil && gerr == nil && os.SameFile(page, graph)
	}
	if same {
		return fmt.Errorf("--explorer %q would overwrite --out; give a distinct file name", o.explorer)
	}
	return nil
}

// pageRoot opens what a page is written through. A page reaches the disk as
// a temporary file beside path that is renamed over it, under a root opened
// on path's directory: a link standing at path is replaced and never written
// through, and a write that fails leaves what was at path as it was. It
// returns the root and the name under it; the caller makes the write, so
// that each page's write is a call site of its own (TRU-23 counts them).
func pageRoot(path string) (*os.Root, string, error) {
	r, err := os.OpenRoot(filepath.Dir(path))
	return r, filepath.Base(path), err
}

// whole is the write of all of b.
func whole(b []byte) func(io.Writer) error {
	return func(w io.Writer) error {
		_, err := w.Write(b)
		return err
	}
}

func (o options) transcripts() (Found, error) {
	if len(o.dirs) == 0 {
		home, err := os.UserHomeDir()
		if err != nil {
			return Found{}, err
		}
		return Discover(home, o.root, Query{})
	}
	var out Found
	for _, d := range o.dirs {
		files, err := Transcripts(d)
		if err != nil {
			return Found{}, err
		}
		out.Files = append(out.Files, files...)
	}
	return out, nil
}

// Run is `rashomon xray`: it writes the pages and prints one line on stdout.
// What it could not look at and went on without is said on stderr.
func Run(args []string, stdout, stderr io.Writer) error {
	o, err := parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return help(stdout)
	}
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
	// page is not written, and this page does not link to one. Both pages are
	// made before either is written, so a page that cannot be made writes
	// nothing.
	var graphHTML []byte
	switch {
	case o.explorer == "":
	case g.Store == nil:
		fmt.Fprintf(stderr, "xray: no graph page was written (%s)\n", g.From)
	default:
		if graphHTML, err = explorerPage(o, ss, g, &m, filepath.Base(o.out)); err != nil {
			return err
		}
	}
	m.Seconds = time.Since(start).Seconds()
	html, err := Render(m)
	if err != nil {
		return err
	}
	// The X-Ray page goes first. Where none stood there before and the graph
	// page it links to then fails, it is taken away again: a run that fails
	// leaves no page of its own that points at nothing.
	_, before := os.Lstat(o.out)
	dir, name, err := pageRoot(o.out)
	if err != nil {
		return err
	}
	defer dir.Close() //nolint:errcheck // a directory opened to write under
	if err := rootio.ReplaceFile(dir, name, 0o600, int64(len(html)), whole(html)); err != nil {
		return err
	}
	if graphHTML != nil {
		if err := writeExplorer(o, graphHTML); err != nil {
			if errors.Is(before, os.ErrNotExist) {
				dir.Remove(name) //nolint:errcheck // best effort: the write's error is the one to report
			}
			return err
		}
	}
	fmt.Fprintln(stdout, summary(m, o.out))
	return nil
}

// load reads the sessions and the graph a page is made from.
func (o options) load(stderr io.Writer) (ss []Session, unread int, g Graph, err error) {
	found, err := o.transcripts()
	if err != nil {
		if len(found.Files) == 0 {
			return nil, 0, g, err
		}
		fmt.Fprintf(stderr, "xray: some sessions could not be looked for: %v\n", err)
	}
	if g, err = LoadGraph(o.graphRoot); err != nil {
		return nil, 0, g, err
	}
	ss, unread = LoadSessions(found.Files)
	return ss, unread + found.Unread, g, nil
}

// View is `rashomon graph view`: the graph page alone, of the project at
// root, written to out. A project with no graph to draw is an error that says
// why, and nothing is written.
func View(root, out string, stdout, stderr io.Writer) error {
	o := options{root: root, graphRoot: root, out: out, explorer: filepath.Base(out)}
	if err := o.checkOut(); err != nil {
		return err
	}
	ss, _, g, err := o.load(stderr)
	if err != nil {
		return err
	}
	if g.Store == nil {
		return errors.New(g.From)
	}
	m := Model{Name: pagetext.Clean(filepath.Base(root), 60)}
	html, err := explorerPage(o, ss, g, &m, "")
	if err != nil {
		return err
	}
	if err := writeExplorer(o, html); err != nil {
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

// explorerPage is the graph page, which replays the session with the most
// edits, the latest of them on a tie. back is the file name of the X-Ray page
// written beside it, which the graph page links back to, "" when the graph
// page is written alone. m is told the name the page is written under.
func explorerPage(o options, ss []Session, g Graph, m *Model, back string) ([]byte, error) {
	in := graphview.Input{Name: m.Name, Store: g.Store, Rev: g.Rev, Rows: g.Rows, From: g.From, Sample: m.Sample, Back: back, Gates: gatesOf(o.root)}
	best := 0
	for _, s := range ss {
		if n := editCount(s); n > 0 && n >= best {
			best, in.Steps, in.Root, in.Passed = n, s.Steps, s.Root, s.PassedTests
		}
	}
	for _, s := range ss {
		in.History = append(in.History, s.Steps)
	}
	html, err := graphview.Render(graphview.Build(in))
	if err != nil {
		return nil, err
	}
	m.Explorer = filepath.Base(o.explorer)
	return html, nil
}

// writeExplorer writes the graph page beside --out, as the X-Ray page is
// written (pageRoot).
func writeExplorer(o options, html []byte) error {
	dir, name, err := pageRoot(filepath.Join(filepath.Dir(o.out), o.explorer))
	if err != nil {
		return err
	}
	defer dir.Close() //nolint:errcheck // a directory opened to write under
	return rootio.ReplaceFile(dir, name, 0o600, int64(len(html)), whole(html))
}

func editCount(s Session) (n int) {
	for _, st := range s.Steps {
		if st.Call != nil && len(st.Call.Changes) > 0 {
			n++
		}
	}
	return n
}
