package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/learn"
)

// briefRowsFile writes twelve labelled rows, every fourth one needed and
// with strong evidence, and returns the file.
func briefRowsFile(t *testing.T) string {
	t.Helper()
	var rows strings.Builder
	for i := 0; i < 12; i++ {
		label := "0"
		ev := "0.1"
		if i%4 == 0 {
			label, ev = "1", "0.9"
		}
		rows.WriteString(`{"id":"f` + string(rune('a'+i)) + `","text":"fact","hops":1,"age_days":5,"evidence":` + ev +
			`,"authority":"earned","useful":0.5,"label":` + label + "}\n")
	}
	file := filepath.Join(t.TempDir(), "rows.ndjson")
	if err := os.WriteFile(file, []byte(rows.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// briefDir makes dir, with its parents, moves the test into it and returns
// the working directory as the command reads it.
func briefDir(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return cwd
}

// noStore points the store at a folder that is not there, and returns it:
// a brief ranker verb needs no store and makes none.
func noStore(t *testing.T) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "store")
	t.Setenv("RASHOMON_HOME", home)
	return home
}

// TestRank12_BriefFitWritesTheRepositorysWeightsAndEvalReadsThem: brief-fit
// writes its five numbers to .rashomon/rank.json of the repository, with no
// store and nothing kept under one; brief-eval says which weights it ranked
// by, ranks the rows by them and prints recall at 3 and 6 and the precision
// of the lines kept. Before a fit it ranks by the default and says so; a
// weights file that does not read is an error, never the default.
func TestRank12_BriefFitWritesTheRepositorysWeightsAndEvalReadsThem(t *testing.T) {
	home := noStore(t)
	file := briefRowsFile(t)
	cwd := briefDir(t, filepath.Join(t.TempDir(), "repo"))
	rank := filepath.Join(cwd, filepath.FromSlash(learn.FileRank))

	code, out, errOut := learnRun(t, "brief-eval", file)
	if code != 0 || !strings.Contains(out, "weights: the default; no .rashomon/rank.json in "+cwd) {
		t.Fatalf("eval before a fit: exit %d, out %q, stderr %q", code, out, errOut)
	}
	if _, err := os.Lstat(filepath.Join(cwd, ".rashomon")); err == nil {
		t.Fatal("brief-eval made the .rashomon folder")
	}

	code, out, errOut = learnRun(t, "brief-fit", file)
	if code != 0 || !strings.Contains(out, "fitted 12 rows; wrote the weights to "+rank+"\n") {
		t.Fatalf("fit: exit %d, out %q, stderr %q", code, out, errOut)
	}
	for _, want := range []string{"closeness ", "authority ", "five numbers and no text", "the prompt brief orders its related lines by it from now on", "yours to read over and commit"} {
		if !strings.Contains(out, want) {
			t.Errorf("fit's output lacks %q:\n%s", want, out)
		}
	}
	if w, kept, err := learn.LoadRankWeights(cwd); err != nil || !kept || w == learn.DefaultRankWeights() {
		t.Fatalf("the repository's weights: %v, kept %v, %v", w, kept, err)
	}
	if _, err := os.Lstat(home); err == nil {
		t.Errorf("a store was made at %s; the weights are the repository's", home)
	}

	code, out, errOut = learnRun(t, "brief-eval", file)
	if code != 0 {
		t.Fatalf("eval: exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"weights: .rashomon/rank.json of " + cwd + "\n", "recall@3 1.000", "recall@6 1.000", "precision of the 6 lines kept 0.500"} {
		if !strings.Contains(out, want) {
			t.Errorf("eval's output lacks %q:\n%s", want, out)
		}
	}

	if err := os.WriteFile(rank, []byte(`{"v":1,"w":[1,2]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := learnRun(t, "brief-eval", file); code == 0 || strings.Contains(out, "recall@") || !strings.Contains(errOut, rank) {
		t.Errorf("eval over a weights file of two numbers: exit %d, out %q, stderr %q; want an error that names the file", code, out, errOut)
	}
}

// TestRank12_TheWeightsGoWhereTheIndexIsElseTheGitRoot: from a folder below
// a git root the weights are the root's; where an index is at or above the
// working directory they sit beside it, as the lexicon does, even above
// the git root.
func TestRank12_TheWeightsGoWhereTheIndexIsElseTheGitRoot(t *testing.T) {
	noStore(t)
	file := briefRowsFile(t)
	ws := briefDir(t, filepath.Join(t.TempDir(), "ws"))
	repo := filepath.Join(ws, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	briefDir(t, filepath.Join(repo, "pkg", "deep"))
	if code, out, errOut := learnRun(t, "brief-fit", file); code != 0 {
		t.Fatalf("fit below a git root: exit %d, out %q, stderr %q", code, out, errOut)
	}
	if _, kept, err := learn.LoadRankWeights(repo); err != nil || !kept {
		t.Errorf("the git root holds no weights: kept %v, %v", kept, err)
	}
	if _, err := os.Lstat(filepath.Join(repo, "pkg", "deep", ".rashomon")); err == nil {
		t.Error("the weights were written where the command ran, below the git root")
	}

	index := filepath.Join(ws, filepath.FromSlash(graph.GraphFile))
	if err := os.MkdirAll(filepath.Dir(index), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(index, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, filepath.FromSlash(learn.FileRank))); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := learnRun(t, "brief-fit", file); code != 0 {
		t.Fatalf("fit below an index: exit %d, out %q, stderr %q", code, out, errOut)
	}
	if _, kept, err := learn.LoadRankWeights(ws); err != nil || !kept {
		t.Errorf("the folder of the index holds no weights: kept %v, %v", kept, err)
	}
	if _, kept, _ := learn.LoadRankWeights(repo); kept {
		t.Error("the weights were written at the git root, below the index")
	}
	if code, out, _ := learnRun(t, "brief-eval", file); code != 0 || !strings.Contains(out, "weights: .rashomon/rank.json of "+ws+"\n") {
		t.Errorf("eval below an index: exit %d, out %q", code, out)
	}
}

// TestBRRANK1_ABriefRanksByTheRepositorysWeights: the typed brief and the
// prompt's both score by .rashomon/rank.json where the repository keeps one,
// and the typed one says so; with none it says nothing, and one that does not
// read ranks nothing, costs no brief and is named. The weights are all zero,
// so every score they make is zero, which the shipped sum never is for a
// seed. Break: read no file on either path.
func TestBRRANK1_ABriefRanksByTheRepositorysWeights(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	noStore(t)
	dir := t.TempDir()
	webProject(t, dir, true)
	const ask = "fix purgeSessions in the web store."
	rank := filepath.Join(dir, filepath.FromSlash(learn.FileRank))
	// best is the best score of the prompt's brief.
	best := func() float64 {
		t.Helper()
		gb, _ := graphBrief("", dir, "s1", "p1", []byte(ask))
		if len(gb.Candidates) == 0 {
			t.Fatal("the prompt's brief has no candidate")
		}
		return gb.Candidates[0].Score
	}
	typed := func() string {
		t.Helper()
		out, errs, code := said(t, "graph", "brief", "--prompt", ask, dir)
		if code != exitOK {
			t.Fatalf("graph brief: exit %d: %s", code, errs)
		}
		return out
	}

	if out := typed(); strings.Contains(out, "rank weights:") || best() <= 0 {
		t.Errorf("with no weights file: best score %v, printed\n%s", best(), out)
	}
	writeFileAt(t, rank, `{"v":1,"w":[0,0,0,0,0]}`)
	has(t, typed(), "rank weights: .rashomon/rank.json orders the related lines\n")
	if got := best(); got != 0 {
		t.Errorf("under weights of zero the prompt's best score is %v, want 0", got)
	}
	writeFileAt(t, rank, "{")
	has(t, typed(), "rank weights: not used, .rashomon/rank.json does not read: ", "\nbrief:\n")
	if best() <= 0 {
		t.Error("a weights file that does not read took the shipped ranking with it")
	}
}

// TestRank12_WeightsFlagNamesTheFile:--weights OUT sends the fit's numbers
// to the file the person names and leaves the repository as it was;
// --weights IN ranks by that file, and one that is not there is an error.
// A verb refuses what it does not know.
func TestRank12_WeightsFlagNamesTheFile(t *testing.T) {
	home := noStore(t)
	file := briefRowsFile(t)
	cwd := briefDir(t, filepath.Join(t.TempDir(), "repo"))
	named := filepath.Join(t.TempDir(), "w.json")

	code, out, errOut := learnRun(t, "brief-fit", "--weights", named, file)
	if code != 0 || !strings.Contains(out, "fitted 12 rows; wrote the weights to "+named+"\n") ||
		!strings.Contains(out, "rashomon learn brief-eval FILE --weights "+named+" scores it") || strings.Contains(out, "from now on") {
		t.Fatalf("fit --weights: exit %d, out %q, stderr %q", code, out, errOut)
	}
	if w, err := learn.ReadRankWeights(named); err != nil || w == learn.DefaultRankWeights() {
		t.Fatalf("the named file: %v %v", w, err)
	}
	if left, err := os.ReadDir(cwd); err != nil || len(left) != 0 {
		t.Errorf("the repository holds %v after a fit to a named file: %v", left, err)
	}
	if _, err := os.Lstat(home); err == nil {
		t.Errorf("a store was made at %s", home)
	}
	code, out, errOut = learnRun(t, "brief-eval", file, "--weights", named)
	if code != 0 || !strings.Contains(out, "weights: "+named+"\n") || !strings.Contains(out, "recall@3 1.000") {
		t.Errorf("eval --weights: exit %d, out %q, stderr %q", code, out, errOut)
	}
	none := filepath.Join(t.TempDir(), "none")
	for _, args := range [][]string{
		{"brief-fit"}, {"brief-eval"}, {"brief-eval", "a", "b"}, {"brief-eval", none}, {"brief-eval", none, file},
		{"brief-fit", file, "--weights"}, {"brief-fit", file, "--weights", ""}, {"brief-fit", "--weights", named},
		{"brief-fit", file, "--weights", named, "--weights", named}, {"brief-fit", file, "--nope"},
		{"brief-eval", file, "--weights", none}, {"brief-fit", file, "--weights", filepath.Join(none, "w.json")},
	} {
		if code, out, _ := learnRun(t, args...); code == 0 || strings.Contains(out, "recall@") || strings.Contains(out, "fitted") {
			t.Errorf("%v: exit %d, out %q", args, code, out)
		}
	}
	if left, err := os.ReadDir(cwd); err != nil || len(left) != 0 {
		t.Errorf("the repository holds %v after the refused runs: %v", left, err)
	}
}
