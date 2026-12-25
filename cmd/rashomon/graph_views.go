package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/figure"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/xray"
)

// xrayUsage is the usage screen's xray entry.
const xrayUsage = `  rashomon xray [--root DIR] [--out FILE] [--explorer FILE]
                [--graph-root DIR] [--transcripts DIR]... [--sample]
                               read the sessions your coding agents (Claude
                               Code, Codex, Cursor, Antigravity) left on this
                               machine for the repository at DIR (default the
                               working directory) and its code, and write one
                               page: what was known, what the agent was told
                               and did not follow, and what it was never
                               told. Needs no setup and opens nothing: it
                               prints the file to open (default
                               rashomon-xray.html, and rashomon-graph.html
                               beside it; --explorer "" writes no second page)

`

// graphViewsUsage is the graph verbs that show the graph and ask of it.
const graphViewsUsage = `  rashomon graph view [--out FILE] [DIR]
                               write the page that draws the repository's
                               projects and what uses what (default
                               rashomon-graph.html), from the index, or from
                               the source where there is none; prints the file
                               to open. The page also replays the session
                               with the most edits, so it holds your requests
                               and the agent's commands: read it before you
                               share it
  rashomon graph impact NAME [DIR]
                               who depends on one symbol, contract or table,
                               directly and in up to 3 steps: the proven count
                               and the one with possible uses apart, "unknown"
                               where the files that could hold a use were not
                               read, and which files those are
  rashomon graph enrich --request FILE [--knowledge] [--items N] [DIR]
                               write FILE, a question for a model of your
                               choice: which words people use for this code.
                               FILE holds symbol names, signatures, comments
                               and file paths, and with --knowledge the text
                               of the decisions and lessons; rashomon sends it
                               nowhere
  rashomon graph enrich --request FILE --answer FILE [DIR]
                               check the model's answer to that question
                               against the code and write the rows that hold
                               to .rashomon/lexicon.json, which the prompt
                               brief reads; every other row is named with why

`

// cmdXray is `rashomon xray`.
func cmdXray(args []string, stdout io.Writer) error { return xray.Run(args, stdout, os.Stderr) }

// graphPage is where graph view writes when it is not told.
const graphPage = "rashomon-graph.html"

// graphView is `rashomon graph view`. The page is a file: nothing is opened,
// since this program starts no process (TRU-40).
func graphView(args []string, stdout io.Writer) error {
	out, dirs := graphPage, []string(nil)
	for i := 0; i < len(args); i++ {
		// --out takes its file as the next argument or after "=", as xray's does.
		value, joined := strings.CutPrefix(args[i], "--out=")
		switch {
		case args[i] == "--out" && i+1 < len(args) && args[i+1] != "":
			i++
			out = args[i]
		case joined && value != "":
			out = value
		case args[i] == "--out" || joined:
			return errors.New("--out needs a file: the page to write")
		case strings.HasPrefix(args[i], "-"):
			return fmt.Errorf("unknown argument %q", args[i])
		default:
			dirs = append(dirs, args[i])
		}
	}
	root, err := oneDir("graph view", dirs)
	if err != nil {
		return err
	}
	if at := graph.FindIndex(root); at != "" {
		root = at
	}
	return xray.View(root, out, stdout, os.Stderr)
}

// oneDir is the directory a graph verb is given, absolute: the working one
// where none is.
func oneDir(verb string, dirs []string) (string, error) {
	switch len(dirs) {
	case 0:
		return filepath.Abs(".")
	case 1:
		return filepath.Abs(dirs[0])
	}
	return "", errors.New(verb + " takes at most one DIR")
}

// readGraph is a repository's graph as a verb reads it, and where it came
// from: the saved index at or above dir, or, with none, the source read now.
type readGraph struct {
	impactView
	from string
}

// graphAt reads the graph of the project dir is in. It writes nothing.
func graphAt(dir string) (readGraph, error) {
	if root := graph.FindIndex(dir); root != "" {
		s, h, err := graph.LoadFile(root)
		if err != nil {
			return readGraph{}, err
		}
		return readGraph{impactView{s, h, graph.RevCommit(h.Rev.Commit), root, relTo(dir, root)},
			"the index at commit " + shown(h.Rev.Commit)}, nil
	}
	root, ok := briefRoot(dir)
	if !ok {
		return readGraph{}, fmt.Errorf("%q is not a directory this process can read", dir)
	}
	commit, err := headCommit(root)
	if err != nil {
		return readGraph{}, err
	}
	r, err := index.BuildInMemory(root, commit)
	if err != nil {
		return readGraph{}, err
	}
	return readGraph{impactView{r.Store, r.Header, graph.RevCommit(commit), root, relTo(dir, root)},
		"the source as it reads now, with no saved index"}, nil
}

// graphImpact is `rashomon graph impact`: engine.Impact in words. The proven
// count and the inclusive one are never added up or blended, a count that
// was not read is "unknown" and never 0, and what was not read is named.
func graphImpact(args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] == "" {
		return errors.New("graph impact needs the NAME of a symbol, a contract or a table")
	}
	if strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("unknown argument %q", args[0])
	}
	dir, err := oneDir("graph impact", args[1:])
	if err != nil {
		return err
	}
	g, err := graphAt(dir)
	if err != nil {
		return err
	}
	b, err := g.impact(args[0])
	var refused *engine.NameRefused
	if errors.As(err, &refused) {
		only := onlySymbol(refused)
		if only == "" {
			return g.nameRefused(args[0], g.declaredIn(dir, refused))
		}
		b, err = g.impact(string(only))
	}
	if err != nil {
		return err
	}
	_, err = stdout.Write(g.impactText(b))
	return err
}

func (g readGraph) impact(name string) (engine.Blast, error) {
	return engine.Impact(g.s, g.hdr, g.rev, name, engine.ImpactOptions{
		Bound: engine.Bound{Depth: engine.ReachDepth, Nodes: engine.ReachNodes}, Uses: index.Wire().Uses()})
}

// onlySymbol is the symbol a refused name is the end of, where the graph has
// that one and no other: a person types purge for src/store.purge, and the
// answer opens with the whole name and its file. "" for every other name; the
// one near T.purge may be U.purge, which is another symbol.
func onlySymbol(e *engine.NameRefused) graph.ID {
	if len(e.Near) != 1 || e.More > 0 {
		return ""
	}
	if _, q := symName(e.Near[0]); !strings.HasSuffix(q, "."+e.Name) {
		return ""
	}
	return e.Near[0]
}

// declaredIn is e, or, for a name near nothing that is a file's path as dir
// reads it, the refusal of the file: what may have been meant is what the
// file declares.
func (g readGraph) declaredIn(dir string, e *engine.NameRefused) *engine.NameRefused {
	rel, err := filepath.Rel(g.root, filepath.Join(dir, e.Name))
	if len(e.Near) > 0 || err != nil {
		return e
	}
	var file *engine.NameRefused
	if _, err := g.impact(string(graph.FileID(filepath.ToSlash(rel)))); errors.As(err, &file) {
		return file
	}
	return e
}

// nameRefused is the answer to a name that is not one node's: the ones it may
// have meant, each with where it is.
func (g readGraph) nameRefused(name string, e *engine.NameRefused) error {
	if len(e.Near) == 0 {
		if p, ok := g.placeFromPlatform(name); ok {
			return fmt.Errorf("no symbol, contract or table is named %s in %s (pgraph sync has %s at %s:%d; run rashomon graph index)", shown(name), g.from, shown(p.ID), shown(p.File), p.Line)
		}
		if cands := g.moreFromPlatform(name, nil); len(cands) > 0 {
			var b strings.Builder
			fmt.Fprintf(&b, "%s is not the name of one symbol, contract or table; pgraph sync has these, each a NAME to give:", shown(name))
			for _, cand := range cands {
				fmt.Fprintf(&b, "\n  %s", shown(cand))
			}
			return errors.New(b.String())
		}
		return fmt.Errorf("no symbol, contract or table is named %s in %s", shown(name), g.from)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s is not the name of one symbol, contract or table; it may be one of these, each a NAME to give:", shown(name))
	for _, id := range e.Near {
		fmt.Fprintf(&b, "\n  %s%s", shown(string(id)), g.at(id))
	}
	if e.More > 0 {
		// The sync's ids of the Go symbols not listed above, then how many
		// nodes are still unnamed: the sync holds one language's symbols, so
		// what it adds is not all that was cut (PL8-1). Nor is all it adds a
		// node that was cut: only the ids that are (cutNamed) leave the count.
		extra := g.moreFromPlatform(name, e.Near)
		if len(extra) > 0 {
			b.WriteString("\n  pgraph sync has these too, by its own ids, which are no NAME to give:")
		}
		for _, cand := range extra {
			fmt.Fprintf(&b, "\n  %s", shown(cand))
		}
		if rest := e.More - g.cutNamed(name, extra, e.Near); rest > 0 {
			fmt.Fprintf(&b, "\n  and %d more", rest)
		}
	}
	return errors.New(b.String())
}

// at is where a node is, after a comma, "" for one that is in no file.
func (g readGraph) at(id graph.ID) string {
	if g.fileOf(id) == "" {
		return ""
	}
	return ", " + g.place(id)
}

// impactDirect is how many direct dependents are named.
const impactDirect = 25

func (g readGraph) impactText(b engine.Blast) []byte {
	var w bytes.Buffer
	fmt.Fprintf(&w, "%s%s\n", nodeWords(b.Target), g.at(b.Target))
	fmt.Fprintf(&w, "  used directly by: %s\n", figureWords(b.FanIn))
	if _, q := symName(b.Target); q != "" {
		fmt.Fprintf(&w, "  calls: %s\n", figureWords(b.FanOut))
	}
	fmt.Fprintf(&w, "  reached in up to %d steps: %s\n", engine.ReachDepth, figureWords(b.Reach))
	if len(b.Repos) > 0 {
		fmt.Fprintf(&w, "  in other repositories too, each with dependents of its own there: %s\n", shown(strings.Join(b.Repos, ", ")))
	}
	if len(b.Direct) > 0 {
		fmt.Fprintln(&w, "direct dependents:")
	}
	for _, d := range b.Direct[:min(len(b.Direct), impactDirect)] {
		fmt.Fprintf(&w, "  %s%s: %s\n", nodeWords(d.ID), g.at(d.ID), dependentWords(d))
	}
	if more := len(b.Direct) - impactDirect; more > 0 {
		fmt.Fprintf(&w, "  and %d more\n", more)
	}
	g.importerLines(&w, b)
	gaps := slices.DeleteFunc(slices.Clone(b.Gaps), func(a engine.Gap) bool {
		return slices.ContainsFunc(b.Gaps, func(of engine.Gap) bool { return partOf(a, of) })
	})
	if len(gaps) > 0 {
		fmt.Fprintln(&w, "not read, so a use there is in no count:")
	}
	for _, gap := range gaps {
		fmt.Fprintf(&w, "  %s\n", gapWords(gap))
	}
	fmt.Fprintf(&w, "from %s\n", g.from)
	return w.Bytes()
}

// importerLines is who imports the target's module, apart from who uses the
// target: an import is no call, so its file is in no count above and the head
// says so. Nothing is printed for none, since the files not read for imports
// are not known here.
func (g readGraph) importerLines(w *bytes.Buffer, b engine.Blast) {
	if len(b.Importers) == 0 {
		return
	}
	fmt.Fprintf(w, "module imported by %s (imports of %s; call sites not proven):\n", counted(len(b.Importers), "file"), shown(g.rel(g.fileOf(b.Target))))
	for _, d := range b.Importers[:min(len(b.Importers), impactDirect)] {
		name := g.place(d.ID)
		if d.File == "" {
			name = nodeWords(d.ID)
		}
		if d.Stale {
			name += "; edited since the index, so the import may be gone"
		}
		fmt.Fprintf(w, "  %s\n", name)
	}
	if more := len(b.Importers) - impactDirect; more > 0 {
		fmt.Fprintf(w, "  and %d more importers\n", more)
	}
}

// nodeWords is a node's name as a person says it, with the repository of one
// that is another's.
func nodeWords(id graph.ID) string {
	rid, local, foreign := graph.SplitGlobal(id)
	if !foreign {
		local = id
	}
	name := string(local)
	if kind, q := symName(local); q != "" {
		name = q + " (" + kind + ")"
	} else if i := strings.IndexByte(name, ':'); i > 0 {
		name = name[i+1:]
		if strings.HasPrefix(string(local), "tbl:") {
			name = "table " + name
		}
	}
	if foreign {
		name += " in " + rid
	}
	return shown(name)
}

// figureWords is a figure's two counts apart: "unknown" for one that was not
// read, "at least" where the walk stopped or a file was not read.
func figureWords(f figure.Figure) string {
	num := func(n int, known bool) string {
		switch {
		case !known:
			return "unknown"
		case f.Truncated:
			return "at least " + strconv.Itoa(n)
		}
		return strconv.Itoa(n)
	}
	return num(f.Proven, f.ProvenKnown) + " proven, " + num(f.Inclusive, f.InclusiveKnown) + " with possible uses"
}

func dependentWords(d engine.Dependent) string {
	how := "possible, "
	if d.Proven {
		how = "proven, "
	}
	how += strings.ReplaceAll(string(d.Pred), "_", " ")
	if d.Via != "" {
		how += " " + nodeWords(d.Via)
	}
	if d.Stale {
		how += "; its file was edited since, so it is in no count"
	}
	return how
}

// partOf is whether every file of a is one that of names, for one kind of use
// and one cause: the files behind one count are often some of another's.
func partOf(a, of engine.Gap) bool {
	return a.Pred == of.Pred && a.Why == of.Why && a.Files == len(a.Named) && a.Files < of.Files &&
		!slices.ContainsFunc(a.Named, func(f string) bool { return !slices.Contains(of.Named, f) })
}

func gapWords(g engine.Gap) string {
	why := map[engine.Cause]string{
		engine.Refused: "the reader refused",
		engine.Edited:  "edited since the index",
		engine.Unread:  "of a kind whose reader reads no such use",
		engine.Apart:   "of the workspace, whose index was not read",
		engine.Reflect: "with a call through reflection, which no reader follows",
		engine.Cgo:     "of a package with a file that imports C, which was not read",
	}[g.Why]
	n := counted(g.Files, "file")
	if g.Why == engine.Apart {
		n = strconv.Itoa(g.Files) + " repositories"
		if g.Files == 1 {
			n = "1 repository"
		}
	}
	named := make([]string, len(g.Named))
	for i, f := range g.Named {
		named[i] = shown(f)
	}
	if more := g.Files - len(named); more > 0 && len(named) > 0 {
		named = append(named, strconv.Itoa(more)+" more")
	}
	s := n + " " + why + " (" + strings.ReplaceAll(string(g.Pred), "_", " ") + ")"
	if len(named) > 0 {
		s += ": " + strings.Join(named, ", ")
	}
	return s
}
