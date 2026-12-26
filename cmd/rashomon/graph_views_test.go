package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-ai/rashomon/internal/figure"
	"github.com/altrace-ai/rashomon/internal/graph"
	"github.com/altrace-ai/rashomon/internal/graph/engine"
	"github.com/altrace-ai/rashomon/internal/graph/enrich"
	"github.com/altrace-ai/rashomon/internal/graph/lexicon"
)

// webFiles is a project of one unit that needs no producer of its own: two
// files, the one symbol purgeSessions, and two symbols named run.
var webFiles = map[string]string{
	"web/package.json":  `{"name":"web"}`,
	"web/src/store.ts":  "/** purgeSessions removes the sessions past their time. */\nexport function purgeSessions(n: number): number { return n }\nexport function run() { return 1 }\n",
	"web/src/app.ts":    "import { purgeSessions } from './store'\nexport function render(n: number) { return purgeSessions(n) }\nexport function run() { return render(1) }\n",
	"web/src/README.md": "none\n",
}

// webProject is webFiles on disk, indexed when it is asked for.
func webProject(t *testing.T, dir string, indexed bool) {
	t.Helper()
	putFiles(t, dir, webFiles)
	if indexed {
		if err := graphIndex([]string{dir}, io.Discard); err != nil {
			t.Fatal(err)
		}
	}
}

// said is what a command line prints and its exit code, through run as main
// calls it.
func said(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errs bytes.Buffer
	code = run(args, strings.NewReader(""), &out, &errs)
	return out.String(), errs.String(), code
}

func has(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
}

// shopFiles is webFiles in a language whose calls are read and whose
// references are not: one unit, the symbol purgeSessions, a file that
// requires its file and calls it, and the class SessionStore, whose uses are
// references.
var shopFiles = map[string]string{
	"shop/composer.json": "{}\n",
	"shop/src/store.php": "<?php\nfunction purgeSessions($n) {\n  return $n;\n}\nclass SessionStore {}\n",
	"shop/src/app.php":   "<?php\nrequire_once __DIR__ . '/store.php';\nfunction render($n) {\n  return purgeSessions($n);\n}\n",
}

// A count that was not read is unknown, in the two figures apart, and the
// files that could have held a use are named once, though two counts rest on
// them. With no index the source is read, and nothing is written.
func TestGraphImpact_SaysUnknownAndNeverZero(t *testing.T) {
	dir := t.TempDir()
	putFiles(t, dir, shopFiles)
	out, errs, code := said(t, "graph", "impact", "SessionStore", dir)
	if code != exitOK {
		t.Fatalf("exit %d: %s", code, errs)
	}
	has(t, out, "src/store.SessionStore (class), ", "from the source as it reads now, with no saved index")
	if left, _ := filepath.Glob(filepath.Join(dir, ".rashomon", "*")); len(left) > 0 {
		t.Errorf("an answer wrote %v", left)
	}

	if err := graphIndex([]string{dir}, io.Discard); err != nil {
		t.Fatal(err)
	}
	out, errs, code = said(t, "graph", "impact", "SessionStore", dir)
	if code != exitOK {
		t.Fatalf("exit %d: %s", code, errs)
	}
	has(t, out, "used directly by: unknown proven, unknown with possible uses\n",
		"not read, so a use there is in no count:\n  2 files of a kind whose reader reads no such use (references): shop/src/app.php, shop/src/store.php\nfrom the index")
	for line := range strings.Lines(out) {
		// What the class calls was read, and is a zero.
		if !strings.HasPrefix(line, "  calls: ") && strings.Contains(line, " 0 ") {
			t.Errorf("a count that was not read is a zero:\n%s", out)
		}
	}

	// Two files refused since the index read them: what purgeSessions calls
	// rests on its own file, and who calls it on both, so the one is part of
	// the other and is not said again. The caller that was read still counts.
	s, h, err := graph.LoadFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	h.Refused, h.RefusedFiles = 2, []graph.Refusal{{Path: "shop/src/app.php", Reason: "no"}, {Path: "shop/src/store.php", Reason: "no"}}
	if err := graph.SaveFile(dir, s, h); err != nil {
		t.Fatal(err)
	}
	if out, errs, code = said(t, "graph", "impact", "purgeSessions", dir); code != exitOK {
		t.Fatalf("exit %d: %s", code, errs)
	}
	has(t, out, "used directly by: unknown proven, at least 1 with possible uses\n",
		"not read, so a use there is in no count:\n  2 files the reader refused (calls): shop/src/app.php, shop/src/store.php\nfrom the index")
}

// TestBRRANK1_ImpactListsImportersApartFromCalls: the files that import the
// target's module are a section of their own, production first, whose head
// says no call site is proven; the counts of uses beside it stay unknown.
// Break: print no section, and a person reads "unknown" where the index
// holds the files to open; count the imports, and unknown reads as two.
func TestBRRANK1_ImpactListsImportersApartFromCalls(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	noStore(t)
	dir := t.TempDir()
	putFiles(t, dir, shopFiles)
	putFiles(t, dir, map[string]string{
		"shop/a/tests/purge.php": "<?php\nrequire_once __DIR__ . '/../../src/store.php';\n",
	})
	if err := graphIndex([]string{dir}, io.Discard); err != nil {
		t.Fatal(err)
	}
	out, errs, code := said(t, "graph", "impact", "SessionStore", dir)
	if code != exitOK {
		t.Fatalf("exit %d: %s", code, errs)
	}
	has(t, out, "used directly by: unknown proven, unknown with possible uses\n",
		"module imported by 2 files (imports of shop/src/store.php; call sites not proven):\n  shop/src/app.php\n  shop/a/tests/purge.php\nnot read,")
	if strings.Contains(out, "direct dependents:") {
		t.Errorf("an import is listed as a use:\n%s", out)
	}
	// The agent's tool lists the same two for the file.
	got, isErr := mcpText(t, dir, "autosteer_impact", map[string]any{"target": "shop/src/store.php"})
	if isErr || !strings.Contains(got, "package or module imported by 2:\n") {
		t.Errorf("autosteer_impact: %v\n%s", isErr, got)
	}
	if out, errs, code = said(t, "graph", "impact", "render", dir); code != exitOK || strings.Contains(out, "imported by") {
		t.Errorf("a file nothing imports: exit %d, %q, printed\n%s", code, errs, out)
	}
}

func TestGraphImpact_FiguresInWords(t *testing.T) {
	for want, f := range map[string]figure.Figure{
		"0 proven, 2 with possible uses":                   {Inclusive: 2, ProvenKnown: true, InclusiveKnown: true},
		"at least 3 proven, at least 4 with possible uses": {Proven: 3, Inclusive: 4, ProvenKnown: true, InclusiveKnown: true, Truncated: true},
		"1 proven, unknown with possible uses":             {Proven: 1, ProvenKnown: true},
		"unknown proven, unknown with possible uses":       {Truncated: true},
	} {
		if got := figureWords(f); got != want {
			t.Errorf("figureWords(%+v) = %q, want %q", f, got, want)
		}
	}
	for want, g := range map[string]engine.Gap{
		"1 file the reader refused (calls): a.x":                                          {Pred: graph.Calls, Why: engine.Refused, Files: 1, Named: []string{"a.x"}},
		"7 files edited since the index (calls): a.x, b.x, 5 more":                        {Pred: graph.Calls, Why: engine.Edited, Files: 7, Named: []string{"a.x", "b.x"}},
		"0 files of a kind whose reader reads no such use (calls)":                        {Pred: graph.Calls, Why: engine.Unread},
		"1 repository of the workspace, whose index was not read (calls): ../b":           {Pred: graph.Calls, Why: engine.Apart, Files: 1, Named: []string{"../b"}},
		"2 repositories of the workspace, whose index was not read (calls): ../b, 1 more": {Pred: graph.Calls, Why: engine.Apart, Files: 2, Named: []string{"../b"}},
		"1 file with a call through reflection, which no reader follows (calls): a.x":     {Pred: graph.Calls, Why: engine.Reflect, Files: 1, Named: []string{"a.x"}},
		"1 file of a package with a file that imports C, which was not read (calls): a.x": {Pred: graph.Calls, Why: engine.Cgo, Files: 1, Named: []string{"a.x"}},
	} {
		if got := gapWords(g); got != want {
			t.Errorf("gapWords(%+v) = %q, want %q", g, got, want)
		}
	}
}

// A person types the last part of a name. It is taken where the graph has one
// symbol of it, and refused with each it may be where it has more, where the
// part before it is another's, and for a file's path.
func TestGraphImpact_ANameIsNeverGuessed(t *testing.T) {
	dir := t.TempDir()
	webProject(t, dir, true)
	t.Chdir(filepath.Join(dir, "web"))
	const one, two = "\n  sym:ts:web:func:src/app.run, src/app.ts:3", "\n  sym:ts:web:func:src/store.run, src/store.ts:3"
	for name, wants := range map[string][]string{
		"run":                 {"run is not the name of one symbol", one, two},
		"other.purgeSessions": {"other.purgeSessions is not the name of one symbol", "\n  sym:ts:web:func:src/store.purgeSessions, src/store.ts:2"},
		"src/app.ts":          {"src/app.ts is not the name of one symbol", "\n  sym:ts:web:func:src/app.render, src/app.ts:2", one},
		"Nope":                {"no symbol, contract or table is named Nope in the index"},
		"--depth":             {`unknown argument "--depth"`},
	} {
		out, errs, code := said(t, "graph", "impact", name)
		if code != exitFail || out != "" {
			t.Errorf("%s: exit %d, printed %q", name, code, out)
		}
		has(t, errs, wants...)
	}
	if out, errs, code := said(t, "graph", "impact", "src/store.run"); code != exitOK || !strings.HasPrefix(out, "src/store.run (func), src/store.ts:3\n") {
		t.Errorf("a whole name: exit %d, %q %q", code, out, errs)
	}
}

// graph view and xray each write a page a person opens, with no index, no
// session and no setup, and say which file it is.
func TestPages_NeedNoSetup(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	webProject(t, dir, false)
	t.Chdir(dir)
	for _, c := range []struct {
		args        []string
		page, wants string
	}{
		{[]string{"graph", "view"}, "rashomon-graph.html", "Open rashomon-graph.html"},
		{[]string{"graph", "view", "--out", "g.html"}, "g.html", "Open g.html"},
		{[]string{"xray"}, "rashomon-xray.html", "Open rashomon-xray.html"},
	} {
		out, errs, code := said(t, c.args...)
		if code != exitOK {
			t.Fatalf("%v: exit %d: %s", c.args, code, errs)
		}
		has(t, out, c.wants)
		page, err := os.ReadFile(c.page)
		if err != nil {
			t.Fatal(err)
		}
		has(t, string(page), "<title>")
	}
	if left, _ := filepath.Glob(filepath.Join(".rashomon", "*")); len(left) > 0 {
		t.Errorf("a page wrote %v", left)
	}
	for _, args := range [][]string{{"xray", "--bogus"}, {"xray", "here"}, {"graph", "view", "--bogus"}, {"graph", "view", "a", "b"}} {
		if _, errs, code := said(t, args...); code != exitFail || errs == "" {
			t.Errorf("%v: exit %d, said %q", args, code, errs)
		}
	}
}

// graph view takes --out's file as the next argument or after "=", as xray
// does. A --out with no file is refused as that, by name, and not as an
// argument the verb does not know; neither it nor a --out in a directory
// that is not there writes anything.
func TestGraphView_OutNamesItsFileOrIsRefusedByName(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	webProject(t, dir, false)
	t.Chdir(dir)
	out, errs, code := said(t, "graph", "view", "--out=joined.html")
	if code != exitOK {
		t.Fatalf("graph view --out=joined.html: exit %d: %s", code, errs)
	}
	has(t, out, "Open joined.html")
	if page, err := os.ReadFile("joined.html"); err != nil || !bytes.HasPrefix(page, []byte("<!doctype html>")) {
		t.Errorf("--out=joined.html wrote no page there (%v)", err)
	}
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"--out and nothing after it":      {[]string{"--out"}, "--out needs a file"},
		"--out and an empty word":         {[]string{"--out", ""}, "--out needs a file"},
		"--out= and nothing after it":     {[]string{"--out="}, "--out needs a file"},
		"a --out in a directory not made": {[]string{"--out", filepath.Join("absent", "g.html")}, "--out"},
		"a --out under a file":            {[]string{"--out=" + filepath.Join("joined.html", "g.html")}, "--out"},
	} {
		_, errs, code := said(t, append([]string{"graph", "view"}, c.args...)...)
		if code != exitFail || !strings.Contains(errs, c.want) || strings.Contains(errs, "unknown argument") {
			t.Errorf("%s: exit %d, said %q; want it refused by a line that says %q", name, code, errs, c.want)
		}
	}
	left, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range left {
		names = append(names, e.Name())
	}
	if strings.Join(names, " ") != "joined.html web" {
		t.Errorf("the directory holds %v, want the one page beside the project", names)
	}
}

// The lexicon a model's answer gives is one the prompt brief reads: a request
// in a word the code does not use names the code. A row the code does not bear
// out is named and left out, and an answer with none that holds changes
// nothing.
func TestGraphEnrich_TheAnswerReachesTheBrief(t *testing.T) {
	e := newLessonEnv(t)
	webProject(t, e.cwd, true)
	t.Chdir(e.cwd)
	const ask = "make the cleanup respect the per organisation timeout override"
	e.start("s1")
	if out := e.prompt("s1", "p1", ask); strings.Contains(out.context, "purgeSessions") {
		t.Fatalf("the brief names the code with no lexicon:\n%s", out.context)
	}

	req, ans := filepath.Join(t.TempDir(), "req.json"), filepath.Join(t.TempDir(), "ans.json")
	out, errs, code := said(t, "graph", "enrich", "--request", req)
	if code != exitOK {
		t.Fatalf("exit %d: %s", code, errs)
	}
	has(t, out, "symbol names, signatures, comments and file paths)", "rashomon sends it nowhere")
	if _, errs, code := said(t, "graph", "enrich", "--request", req); code != exitFail || !strings.Contains(errs, "exists") {
		t.Errorf("a request was written over one that is out: exit %d, %q", code, errs)
	}

	answer := func(rows ...enrich.Proposal) {
		t.Helper()
		b, err := json.Marshal(enrich.Answer{Schema: enrich.Schema, Model: "m", Entries: rows})
		if err != nil {
			t.Fatal(err)
		}
		writeFileAt(t, ans, string(b))
	}
	from := []graph.ID{"sym:ts:web:func:src/store.purgeSessions"}
	bad := enrich.Proposal{Term: "zap", ExpandsTo: []string{"nowhere"}, Conf: 0.9, From: from}
	answer(enrich.Proposal{Term: "cleanup", ExpandsTo: []string{"purge"}, Conf: 0.8, From: from}, bad)
	if out, errs, code = said(t, "graph", "enrich", "--request", req, "--answer", ans); code != exitOK {
		t.Fatalf("exit %d: %s", code, errs)
	}
	has(t, out, "row 2 is left out: ", ": 1 row. The prompt brief reads it")
	file := filepath.Join(e.cwd, filepath.FromSlash(lexicon.File))
	wrote, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	answer(bad)
	if _, errs, code = said(t, "graph", "enrich", "--request", req, "--answer", ans); code != exitFail || !strings.Contains(errs, "left as it was") {
		t.Errorf("an answer with no row that holds: exit %d, %q", code, errs)
	}
	if now, _ := os.ReadFile(file); !bytes.Equal(now, wrote) {
		t.Errorf("the lexicon changed to\n%s", now)
	}

	has(t, e.prompt("s1", "p2", ask).context, "'web/src/store.ts' declares 'purgeSessions'")
	if out, _, _ = said(t, "graph", "brief", "--prompt", ask); !strings.Contains(out, "lexicon: cleanup -> purg\n") {
		t.Errorf("graph brief does not say what the lexicon added:\n%s", out)
	}
	writeFileAt(t, file, "{")
	if out, _, code = said(t, "graph", "brief", "--prompt", ask); code != exitOK || !strings.Contains(out, "lexicon: not used, it does not read: ") {
		t.Errorf("a lexicon that does not read: exit %d\n%s", code, out)
	}
}

func TestGraphEnrich_RefusesWhatItCannotDo(t *testing.T) {
	dir, bare := t.TempDir(), t.TempDir()
	webProject(t, dir, true)
	t.Chdir(dir)
	req := filepath.Join(t.TempDir(), "r.json")
	for want, args := range map[string][]string{
		"no index at":                       {"--request", req, bare},
		"graph enrich needs --request FILE": {"--answer", "a"},
		"--items needs a number of items":   {"--request", req, "--items", "0"},
		"are for writing a request":         {"--request", req, "--answer", "a", "--knowledge"},
		`unknown argument "--send"`:         {"--request", req, "--send"},
		"takes at most one DIR":             {"--request", req, "a", "b"},
		"--request needs a value":           {"--request"},
		"--answer needs a value":            {"--request", req, "--answer", ""},
	} {
		_, errs, code := said(t, append([]string{"graph", "enrich"}, args...)...)
		if code != exitFail || !strings.Contains(errs, want) {
			t.Errorf("%v: exit %d, %q; want %q", args, code, errs, want)
		}
	}
	if _, err := os.Stat(req); err == nil {
		t.Error("a refused request left a file")
	}
}

// A flag graph index does not know is no folder's name, a --prompt with no text
// is said to need one, and a second DIR is refused where the last one was read.
func TestGraphIndexAndBrief_RefuseWhatTheyCannotRead(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for want, args := range map[string][]string{
		`unknown argument "--help"`:         {"index", "--help"},
		`unknown argument "-x"`:             {"index", "-x", "a"},
		"--prompt needs a value":            {"brief", "--prompt"},
		"graph brief needs --prompt":        {"brief", "--prompt", ""},
		"graph brief takes at most one DIR": {"brief", "--prompt", "fix it", "a", "b"},
		"graph index takes at most one DIR": {"index", "a", "b"},
	} {
		if _, errs, code := said(t, append([]string{"graph"}, args...)...); code != exitFail || !strings.Contains(errs, want) {
			t.Errorf("graph %v: exit %d, %q; want %q", args, code, errs, want)
		}
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
		t.Errorf("a refused verb left %v (%v)", left, err)
	}
}

// xray's -help among its flags is an answer and no failure, and reads nothing.
func TestXray_HelpAmongFlagsIsAnswered(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"xray", "-help"}, {"xray", "--sample", "--help"}} {
		out, errs, code := said(t, args...)
		if code != exitOK || errs != "" {
			t.Errorf("%v: exit %d, said %q", args, code, errs)
		}
		has(t, out, "usage: rashomon xray", "-transcripts")
	}
}

// The page graph view writes holds a session's words, and its help says so.
func TestGraphView_HelpSaysWhatThePageHolds(t *testing.T) {
	out, _, _ := said(t, "graph", "--help")
	has(t, strings.Join(strings.Fields(out), " "), "holds your requests and the agent's commands: read it before you share it")
}

// Every verb a person can type is one the usage screen names.
func TestUsage_NamesTheGraphVerbsAndXray(t *testing.T) {
	out, _, _ := said(t, "help", "--all")
	has(t, out, "\n  rashomon xray [", "\n  rashomon graph view [", "\n  rashomon graph impact NAME", "\n  rashomon graph enrich --request FILE", "\n  rashomon graph workspace [--write] [DIR]")
	out, _, _ = said(t, "xray", "--help")
	has(t, out, "rashomon xray [--root DIR]")
}
