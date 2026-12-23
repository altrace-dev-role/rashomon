package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/graph/lexicon"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// graphUsage is the graph verb's lines on the usage screen (TRU2c: every
// sub-command and flag a disclosure paragraph names is a word here).
const graphUsage = `  rashomon graph index [DIR]     build DIR/.rashomon/graph.jsonl (default the
                               working directory) from DIR/.rashomon/graph.json:
                               the units' files through each language's
                               producer, the declared knowledge, and the rows
                               under DIR/.rashomon/knowledge/. When nothing is
                               at DIR/.rashomon/graph.json, write there once
                               the index is built, as a new file, the
                               configuration inferred from the repository's
                               manifest files; write nothing there when a
                               file, a directory or a link is already at that
                               name, when DIR/.rashomon is a link, when no unit
                               is inferred, when the configuration would be
                               over 64 KiB, or when the index cannot be built
  rashomon graph brief --prompt TEXT [--tf|--idf|--lessons] [DIR]
                               print the brief the prompt hook would deliver
                               for TEXT from DIR, with its explanation; the
                               flag picks the scorer (the hook reads
                               RASHOMON_GRAPH_SCORER)
  rashomon graph knowledge import FILE...
                               write the decisions, lessons and requirements
                               FILE... hold (a failure ledger, decision lines,
                               a directory of decision records, a truth table)
                               under .rashomon/knowledge/
                               of the index at or above the working directory,
                               each row keyed to this repository, then index
                               again; a new row is held until you trust it
  rashomon graph knowledge trust [--all] [ID...]
                               with no ID, list the rows of this repository's
                               .rashomon folder that are held: the agent is
                               not sent them until you trust them. With IDs,
                               or --all for every row held, show each row
                               whole on the terminal; they count as trusted
                               once the digest's first 8 characters are typed
                               back there, until their words or files change
  rashomon graph knowledge untrust ID...
                               take that trust back

`

// cmdGraph is the repository graph's person-typed entry (graphUsage).
func cmdGraph(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("graph takes index, brief, knowledge, view, impact or enrich")
	}
	if strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("unknown argument %q", args[0])
	}
	switch args[0] {
	case "index":
		return graphIndex(args[1:], stdout)
	case "brief":
		return graphBriefCmd(args[1:], stdout)
	case "knowledge":
		return graphKnowledge(args[1:], stdout)
	case "view":
		return graphView(args[1:], stdout)
	case "impact":
		return graphImpact(args[1:], stdout)
	case "enrich":
		return graphEnrich(args[1:], stdout)
	}
	return fmt.Errorf("unknown graph command %q", args[0])
}

// graphIndex builds the index in memory first and writes after: the
// configuration it inferred (graphWriteConfig), then the index. Whatever
// fails before that, the reading of a configuration, the inference, the git
// read or the build, leaves nothing new on disk: no ignore file, no
// configuration, and from the plugin's sync hook no first-run record, as the
// hook records only a configuration it finds. The configuration is written
// before the index because an index with no configuration beside it is the
// off switch (graphOff); so when the index then cannot be saved, the
// configuration this run wrote is removed again (graphUnwrite), and only one
// this run wrote. A configuration a racing writer put at the name between the
// inference and the write is read, never overwritten, and the index is built
// again under it, so the index and the configuration beside it are the same.
// A build that fails for want of a pgraph sync is a notSyncedError.
func graphIndex(args []string, stdout io.Writer) error {
	dir := "."
	if len(args) == 1 {
		dir = args[0]
	} else if len(args) > 1 {
		return errors.New("graph index takes at most one DIR")
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	su, err := graphConfig(root, stdout)
	if err != nil {
		return err
	}
	cfg := su.cfg
	start := time.Now()
	commit, err := headCommit(root)
	if err != nil {
		return err
	}
	r, err := index.Build(root, commit, cfg)
	if err != nil {
		return indexError(root, err)
	}
	wrote := false
	unwrite := func(cause error) error {
		if wrote {
			return graphUnwrite(root, su.inf.Bytes, cause)
		}
		return cause
	}
	if su.inf != nil {
		var read index.Config
		read, wrote, err = graphWriteConfig(root, su.inf, stdout)
		if err != nil {
			return unwrite(err)
		}
		if !reflect.DeepEqual(read, cfg) {
			cfg = read
			if r, err = index.Build(root, commit, cfg); err != nil {
				return unwrite(indexError(root, err))
			}
		}
	}
	if err := graph.SaveFile(root, r.Store, r.Header); err != nil {
		return unwrite(err)
	}
	rev := graph.RevCommit(r.Header.Rev.Commit)
	for _, f := range r.Refused[:min(len(r.Refused), graph.MaxRefusedNamed)] {
		fmt.Fprint(stdout, refusalLine(f))
	}
	if n := len(r.Refused) - graph.MaxRefusedNamed; n > 0 {
		fmt.Fprintf(stdout, "warning: %d more file(s) not indexed\n", n)
	}
	for _, d := range r.Left[:min(len(r.Left), graph.MaxRefusedNamed)] {
		fmt.Fprintf(stdout, "warning: %s/ not indexed: %s\n", shown(d.Path), shown(d.Why))
	}
	if n := len(r.Left) - graph.MaxRefusedNamed; n > 0 {
		fmt.Fprintf(stdout, "warning: %d more dir(s) not indexed\n", n)
	}
	skippedLines(stdout, r.Skipped)
	for _, k := range cfg.Knowledge {
		switch err := slot.Approved(k.Clause).Validate(); {
		case k.Clause == "":
			fmt.Fprintf(stdout, "warning: %s declares no clause; its line carries none\n", k.ID)
		case err != nil:
			fmt.Fprintf(stdout, "warning: %s clause refused, its line carries none: %v\n", k.ID, err)
		}
	}
	refused := ""
	if len(r.Refused) > 0 {
		refused = fmt.Sprintf(", %d refused", len(r.Refused))
	}
	_, err = fmt.Fprintf(stdout, "indexed %d file(s)%s: %d node(s), %d edge(s) at %s in %s -> %s; repo %s\n",
		r.Files, refused, len(r.Store.Nodes(rev)), len(r.Store.Edges(rev)), rev, time.Since(start).Round(time.Millisecond), graph.GraphFile, r.Header.Repo)
	return err
}

// refusalLine is the warning line graph index prints for one refused file:
// its path, its line when it has one, and why, the path and the reason
// each as shown prints it.
func refusalLine(f graph.Refusal) string {
	if f.Line > 0 {
		return fmt.Sprintf("warning: %s:%d not indexed: %s\n", shown(f.Path), f.Line, shown(f.Reason))
	}
	return fmt.Sprintf("warning: %s not indexed: %s\n", shown(f.Path), shown(f.Reason))
}

// skippedLines prints one line for each kind of directory Build's walk
// skipped by name, dot directories, node_modules and __pycache__ in that
// order, and none for a kind it skipped none of (index.Skipped says which
// dot directories are not counted).
func skippedLines(w io.Writer, s index.Skipped) {
	for _, k := range []struct {
		n    int
		what string
	}{
		{s.Dot, "dir(s) whose name starts with a dot"},
		{s.NodeModules, "node_modules dir(s)"},
		{s.PyCache, "__pycache__ dir(s)"},
	} {
		if k.n > 0 {
			fmt.Fprintf(w, "skipped %d %s\n", k.n, k.what)
		}
	}
}

// shown is s as it is, or s as a Go quoted string when s is not valid
// UTF-8 or holds a rune unicode.IsPrint refuses, a control rune such as a
// newline or a format rune such as the right-to-left override: a file
// name then cannot write a line of its own or turn the rest of its line
// around on a terminal. Both tests are needed, for ranging over s reads a
// bad byte as U+FFFD, which is printable.
func shown(s string) string {
	if utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return s
	}
	return strconv.Quote(s)
}

// graphKnowledge is `graph knowledge trust` and `untrust` (knowtrust.go),
// and `import`, which imports FILE... into the index at or above the working
// directory: the rows are resolved against the saved graph, keyed to the
// repository the graph is built under next (baseline.RepoIDErr, as
// index.Build keys it; the saved header's key is stale once a tree with no
// origin has moved, W-M1.36), written under .rashomon/knowledge/, and the
// graph is built again so they are in it. A refused git read is the error,
// before any row is written: a row keyed under no id would match no index.
// The import binds no row; its output ends with the rows held
// (knowImportTail), from the rows' state before it and after it.
func graphKnowledge(args []string, stdout io.Writer) error {
	if len(args) > 0 && args[0] == "trust" {
		return graphKnowledgeTrust(args[1:], stdout)
	}
	if len(args) > 0 && args[0] == "untrust" {
		return graphKnowledgeUntrust(args[1:], stdout)
	}
	if len(args) < 2 || args[0] != "import" {
		return errors.New("graph knowledge takes import FILE..., trust [--all] [ID...] or untrust ID...")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	root := graph.FindIndex(cwd)
	if root == "" {
		return errors.New("graph knowledge import: no " + graph.GraphFile + " at or above the working directory; run rashomon graph index first")
	}
	s, h, err := graph.LoadFile(root)
	if err != nil {
		return err
	}
	rev := graph.RevCommit(h.Rev.Commit)
	// The rows as they stood before: a list this import moves is the
	// person's own, which the tail binds again (ruling 95). Rows that do not
	// read are none; the import writes its own again.
	was, _ := knowledge.ReadDir(root)
	before := hook.KnowState(s, rev, was)
	rid, _, err := baseline.RepoIDErr(root)
	if err != nil {
		return err
	}
	rep, err := knowledge.Import(root, args[1:], s, rid, rev)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(stdout, rep.String()); err != nil {
		return err
	}
	if knowRowsWritten(rep) > 0 && graph.IgnoresKnowledge(root) {
		if _, err := io.WriteString(stdout, knowIgnoreNote); err != nil {
			return err
		}
	}
	if err := graphIndex([]string{root}, stdout); err != nil {
		return err
	}
	return knowImportTail(root, before, stdout)
}

// knowIgnoreNote is ruling 53's note, printed by the import after its report
// where it wrote rows and .rashomon/.gitignore holds the line knowledge/
// (graph.IgnoresKnowledge).
const knowIgnoreNote = "note: git ignores .rashomon/knowledge/, so git add leaves these rows out.\n" +
	"To share them, remove the knowledge/ line from .rashomon/.gitignore.\n"

// knowRowsWritten is how many rows the import wrote, over every source.
func knowRowsWritten(rep knowledge.Report) int {
	n := 0
	for _, s := range rep.Sources {
		n += s.Rows
	}
	return n
}

func graphBriefCmd(args []string, stdout io.Writer) error {
	dir, prompt := ".", ""
	opt := engine.Options{IDF: true}
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--prompt" && i+1 < len(args):
			prompt = args[i+1]
			i++
		case args[i] == "--idf":
			opt.IDF = true
		case args[i] == "--tf":
			opt.IDF = false
		case args[i] == "--lessons":
			opt.Lessons = true
		case strings.HasPrefix(args[i], "-"):
			return fmt.Errorf("unknown argument %q", args[i])
		default:
			dir = args[i]
		}
	}
	if prompt == "" {
		return errors.New("graph brief needs --prompt")
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	start := time.Now()
	cwd := root
	if at := graph.FindIndex(root); at != "" {
		root = at
	}
	s, h, err := graph.LoadFile(root)
	if err != nil {
		return err
	}
	// The typed brief is the prompt's: a row the person has not trusted is
	// held from it, read under the store raw as the verbs read it; with no
	// store, or bindings that do not read, every row is held.
	rev := graph.RevCommit(h.Rev.Commit)
	kh := hook.HoldKnowledge(s, rev, func() string { return baseline.Key(root) }, knowRowsAt(root), func() *hook.KnowBindings {
		st, err := openStoreForRead()
		if err != nil {
			return nil
		}
		b, _ := hook.ReadKnowBindings(st.Root())
		return b
	})
	loaded := time.Since(start)
	opt.Rel = relTo(cwd, root)
	opt.Refused = h.Refused
	terms, stale, lexErr := lexicon.Load(root, s, rev)
	opt.Lexicon = terms
	b := engine.Build(s, rev, prompt, opt)
	fmt.Fprintf(stdout, "load: %d record(s) in %s; pipeline: %s\n\n", h.Records, loaded, b.Elapsed)
	fmt.Fprintln(stdout, b.Explain())
	lexiconLine(stdout, stale, lexErr)
	if n := len(kh.Held) + len(kh.Changed); n > 0 {
		fmt.Fprintf(stdout, "held: %d row(s) of .rashomon not trusted, so not in this brief; rashomon graph knowledge trust lists them\n", n)
	}
	fmt.Fprintln(stdout, "brief:")
	if b.Empty() {
		_, err = fmt.Fprintln(stdout, "(empty)")
		return err
	}
	_, err = fmt.Fprintln(stdout, b.Text())
	return err
}

// noCommit is the commit an index is keyed at where there is none to read.
const noCommit = "C1"

// headCommit is the repository's HEAD, short, read from .git without
// running git: HEAD from the git directory, a branch ref from the common
// directory's refs or packed-refs, so a worktree names its own branch's
// commit (W-M1.8); C1 when root is not a repository. A refused read of the
// .git pointer or commondir (baseline.GitDirsErr: not a regular file, over
// baseline.MaxGitFileBytes) is the error, so graph index fails loud rather
// than index a repository at the commit of none. The HEAD and ref reads
// below are not capped and are plain reads, so a named pipe at HEAD or at
// its ref holds graph index.
func headCommit(root string) (string, error) {
	gitDir, commonDir, err := baseline.GitDirsErr(root)
	switch {
	case errors.Is(err, baseline.ErrNotRepository):
		return noCommit, nil
	case err != nil:
		return "", err
	}
	head, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return noCommit, nil
	}
	h := strings.TrimSpace(string(head))
	if ref, ok := strings.CutPrefix(h, "ref: "); ok {
		if b, err := os.ReadFile(filepath.Join(commonDir, filepath.FromSlash(ref))); err == nil {
			h = strings.TrimSpace(string(b))
		} else {
			h = packedRef(filepath.Join(commonDir, "packed-refs"), ref)
		}
	}
	if len(h) < 12 {
		return noCommit, nil
	}
	return h[:12], nil
}

// packedRef is ref's hash in packed-refs, or "".
func packedRef(path, ref string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		if hash, name, ok := strings.Cut(line, " "); ok && name == ref {
			return hash
		}
	}
	return ""
}

// cmdBriefOrGraph is the dispatch for the two person-typed read-side
// entries that share a main.go case.
func cmdBriefOrGraph(name string, args []string, stdout io.Writer) error {
	if name == "graph" {
		return cmdGraph(args, stdout)
	}
	return cmdBrief(args, stdout)
}

// graphBrief is the hook path: the brief for the prompt over the graph
// indexed under cwd, each path relative to cwd, read before the preflight
// decides whether the prompt has anything to say (GRAPH-SLOT1). ok is
// whether a message rendered. Every run that found an index, in a store
// whose record scope is v5, leaves its explanation under the store root at
// graph/<session>-<prompt>.txt (writeGraphEvidence); here the scope is the
// store's marker, read once a brief exists. Only tests call it: the
// knowledge bindings are read raw under storeRoot, as the person's verbs
// read them, and with no storeRoot every row is held; the prompt reads them
// under its TrustedRoot (preflightNote).
func graphBrief(storeRoot, cwd, sessionID, promptID string, prompt []byte) (indexBrief, bool) {
	return graphBriefWith(storeRoot, cwd, sessionID, promptID, prompt, false, nil, func() string {
		scope, _ := store.RecordScopeMarker(storeRoot)
		return scope
	}, func() (*hook.KnowBindings, bool) {
		if storeRoot == "" {
			return nil, true
		}
		b, _ := hook.ReadKnowBindings(storeRoot)
		return b, true
	})
}

// graphBriefWith is graphBrief with cut, whether prompt is only the head
// the hook's reader took (engine.Options.PromptCut), and specOf, the
// prompt's spec read on first use, whose rules the conflict base takes
// (writeConflictBase); nil writes no base. scopeOf is the store's record
// scope, read once a brief exists and handed, as one answer, to the evidence
// file (writeGraphEvidence), the unit briefs and the conflict base, each of
// which keeps content only at v5; nil reads none and writes none of the
// three. An index the load refuses is no brief; one refused over its size
// cap (graph.MaxGraphFileBytes) says so in OverCap, for the prompt's once
// per session notice (READ-SAFE1a c5). trust is the knowledge bindings
// (knowTrust): right after the load, every row they do not trust is held
// from the store every reader below reads (hook.HoldKnowledge), the rows
// under .rashomon/knowledge are read once for the hold and the conflict
// base, and the held ids, in the order the prompt line names them
// (heldOrder), go back in Held and Changed, or Unbound where the session
// wrote under the store; nil trusts nothing.
func graphBriefWith(storeRoot, cwd, sessionID, promptID string, prompt []byte, cut bool, specOf func() *spec.Compiled, scopeOf func() string, trust knowTrust) (indexBrief, bool) {
	if cwd == "" || len(prompt) == 0 {
		return indexBrief{}, false
	}
	root := graph.FindIndex(cwd)
	if root == "" {
		return indexBrief{}, false
	}
	s, h, err := graph.LoadFile(root)
	if err != nil {
		return indexBrief{OverCap: errors.Is(err, regfile.ErrOverCap)}, false
	}
	rev := graph.RevCommit(h.Rev.Commit)
	repoKey, unbound := "", false
	kh := hook.HoldKnowledge(s, rev, func() string {
		repoKey = baseline.Key(root)
		return repoKey
	}, knowRowsAt(root), func() *hook.KnowBindings {
		if trust == nil {
			return nil
		}
		b, ok := trust()
		unbound = !ok
		return b
	})
	opt := hookScorer()
	opt.Rel = relTo(cwd, root)
	opt.PromptCut = cut
	opt.Refused = h.Refused
	opt.Lexicon, _, _ = lexicon.Load(root, s, rev) // one that does not read adds no word; graph brief says so
	b := engine.Build(s, rev, string(prompt), opt)
	v5 := storeRoot != "" && scopeOf != nil && scopeOf() == store.RecordScopeV5
	writeGraphEvidence(storeRoot, sessionID, promptID, b, v5)
	writeUnitBriefs(storeRoot, sessionID, promptID, root, h.Repo, s, rev, b, opt, v5)
	writeConflictBase(storeRoot, sessionID, root, h.Repo, s, rev, specOf, kh.Rows, v5)
	ib := indexBrief{Brief: b, Repo: h.Repo, KnowRepo: repoKey}
	switch {
	case unbound && storeRoot != "":
		ib.Unbound = true
	case kh.Any:
		ib.Held = heldOrder(kh.Held, kh.Targets, b.Lines, s, rev)
		ib.Changed = heldOrder(kh.Changed, kh.Targets, b.Lines, s, rev)
	}
	if first := b.FirstKey(); first != "" {
		n, _ := s.Node(first, rev)
		ib.First, ib.Tier = graph.GlobalID(h.Repo, first), n.Tier
		if u := unitOf(s, rev, first); u != "" && b.Lines[0].Role != engine.RoleNotKnown {
			ib.Unit = graph.GlobalID(h.Repo, u)
		}
	}
	return ib, !b.Empty()
}

// indexBrief is the brief with what names it (W-M1.7, AD19): the
// repository id the index's header carries, the global id and tier of the
// node the brief's first keyed line is keyed on (Brief.FirstKey), and the
// global id of the unit that contains that node, "" when none does or
// when the brief opens with the not-known line (W-M1.38), which claims no
// unit. OverCap is set, on the zero brief, when the index was refused for
// its size (graphBriefWith). Held and Changed are the knowledge ids the
// brief held from the agent, untrusted and trusted with a changed list of
// files (the first and third forms of the prompt line, rulings 60 and 117),
// in the order the line names them, under KnowRepo, the index root as a
// binding keys it; Unbound is the second form (ruling 61): the session wrote
// under the store, so no binding was read and every row was held.
type indexBrief struct {
	engine.Brief
	Repo     string
	First    graph.ID
	Tier     graph.Tier
	Unit     graph.ID
	OverCap  bool
	Held     []string
	Changed  []string
	KnowRepo string
	Unbound  bool
}

// unitOf is the unit that contains id, found by walking up the containing
// and declaring edges, or, for a knowledge node, through the first node it
// applies to; "" when no unit is reached within four steps.
func unitOf(s *graph.Store, rev graph.Rev, id graph.ID) graph.ID {
	for step := 0; step < 4 && id != ""; step++ {
		if strings.HasPrefix(string(id), "unit:") {
			return id
		}
		if _, ok := s.Node(id, rev); !ok {
			return ""
		}
		next := graph.ID("")
		if in := s.In(id, rev, graph.Contains, graph.Declares); len(in) > 0 {
			next = in[0].Src
		} else if out := s.Out(id, rev, graph.AppliesTo); len(out) > 0 {
			next = out[0].Dst
		}
		id = next
	}
	return ""
}

// relTo maps a path as the graph holds it, relative to root, to its form
// relative to cwd, slashed: the path the agent opens from where it runs.
func relTo(cwd, root string) func(string) string {
	return func(p string) string {
		r, err := filepath.Rel(cwd, filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			return p
		}
		return filepath.ToSlash(r)
	}
}

// keyGraph is the graph brief's key among the prompt's task-preflight
// findings, beside the request's note (intent's note and brief keys).
const keyGraph = "graph"

// graphFinding is the prompt's graph brief as a task-preflight finding
// under key (keyGraph), routed in preflightNote's one Route call beside the
// request's note: its message, and its record form (Brief.Record) where the
// record scope keeps digests (digest set).
func graphFinding(b indexBrief, key string, afterSeq int64, digest func(string) string) (steer.Finding, bool) {
	if b.Empty() {
		return steer.Finding{}, false
	}
	var rec render.Message
	if digest != nil {
		r, err := b.Record(digest)
		if err != nil {
			return steer.Finding{}, false
		}
		rec = r
	}
	return briefFinding(b, b.Message, rec, key, afterSeq), true
}

// briefFinding is a brief's message as a task-preflight finding under key:
// the prompt's graph brief (graphFinding) and a unit's brief at the post of
// an edit in it (unitBriefJoin, under the unit's head). A nudge with no stop
// form, rec its record form where the record scope keeps digests (the
// message itself where rec is empty); its source the graph row its first
// keyed line is keyed on and its unit that row's unit (AD19), none when the
// brief says its unit is not known.
func briefFinding(b indexBrief, m, rec render.Message, key string, afterSeq int64) steer.Finding {
	prio, _ := pattern.Priority(pattern.TaskPreflight)
	return steer.Finding{Pattern: pattern.TaskPreflight, Key: key, Priority: prio, MaxLevel: steer.LevelNudge,
		StopForm: steer.StopFormNone, Message: m, Record: rec, AfterSeq: afterSeq, Unit: string(b.Unit),
		Source: steer.Source{Kind: steer.SourceGraph, ID: string(b.First), Tier: string(b.Tier)}}
}

// writeGraphEvidence writes b's evidence and text under storeRoot at
// graph/<session>-<prompt>.txt where the store's record scope is v5. The
// file names the brief's ids and paths in clear; at v4 the steer line keeps
// the same brief only as keyed digests and counts (Brief.Record), so at v4
// nothing is written. v5 is the store's record scope at v5, which
// graphBriefWith reads once, a brief built, for the three writers.
func writeGraphEvidence(storeRoot, sessionID, promptID string, b engine.Brief, v5 bool) {
	if storeRoot == "" || !v5 {
		return
	}
	dir := filepath.Join(storeRoot, graph.StoreDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	name := graph.EvidenceFileName(sessionID, promptID, time.Now())
	text := b.Evidence() + "\nbrief:\n" + b.Text() + "\n"
	_ = os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600)
}

// hookScorer is the scorer the hook path uses: the inverse-document-
// frequency weights, unless RASHOMON_GRAPH_SCORER=tf asks for the plain
// count. The variable exists for the comparison runs.
func hookScorer() engine.Options {
	scorer := os.Getenv("RASHOMON_GRAPH_SCORER")
	return engine.Options{IDF: scorer != "tf", Lessons: scorer == "lessons"}
}
