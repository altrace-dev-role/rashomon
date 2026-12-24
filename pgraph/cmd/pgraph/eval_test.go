package main

import (
	"bytes"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// eval runs `pgraph eval args` and returns its exit status, stdout and stderr.
func eval(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(append([]string{"eval"}, args...), &out, &errb)
	return code, out.String(), errb.String()
}

// fitsAndNamesNo checks that every line of text fits 80 columns and holds none
// of paths, nor the home directory.
func fitsAndNamesNo(t *testing.T, name, text string, paths ...string) {
	t.Helper()
	home, _ := os.UserHomeDir()
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		if len(line) > columns {
			t.Errorf("%s: a line of %d columns: %q", name, len(line), line)
		}
		for _, p := range append(paths, home) {
			if p != "" && strings.Contains(line, p) {
				t.Errorf("%s: %q names %s", name, line, p)
			}
		}
	}
}

// evalLabels is smallModule's one true may-call edge, under a corpus name.
const evalLabels = "pgraph-labels v0\ncorpus small-v1\nfunc:example.com/m/a.Call\tmethod:example.com/m/a.T.M\n"

// TestPL13_EvalPrintsThePublishedFigure: `pgraph eval` on the dispatch corpus
// prints the published line, whole and alone, and leaves the corpus as it was.
// Break: load without dependency bodies, and Dispatch refuses the program;
// write a .pgraph as a sync does, and the two snapshots differ.
func TestPL13_EvalPrintsThePublishedFigure(t *testing.T) {
	corpus := filepath.Join("..", "..", "testdata", "dispatch")
	before := vrPgSnap(t, corpus)
	if _, ok := before["labels.tsv"]; !ok {
		t.Fatalf("the snapshot of %s does not hold its labels: %v", corpus, before)
	}
	code, out, errs := eval(corpus)
	const published = "precision 0.368 (14 of 38 CHA edges are true), recall 1.000 (14 of 14 labelled edges found), corpus dispatch-v1: 14 labelled edges\n"
	if code != 0 || out != published || errs != "" {
		t.Errorf("eval: exit %d, stdout %q, stderr %q; want 0 and %q", code, out, errs, published)
	}
	if after := vrPgSnap(t, corpus); !maps.Equal(before, after) {
		t.Errorf("eval changed the corpus: %v", vrPgChanges(before, after))
	}
}

// TestPL13_EvalReadsTheLabelsItIsGiven: -labels names a file outside the
// corpus, and is read in place of the corpus's own, which here does not parse.
func TestPL13_EvalReadsTheLabelsItIsGiven(t *testing.T) {
	root := module(t, smallModule)
	write(t, filepath.Join(root, "labels.tsv"), "not labels\n")
	labels := filepath.Join(module(t, map[string]string{"mine.tsv": evalLabels}), "mine.tsv")
	code, out, errs := eval("-labels", labels, root)
	const want = "precision 1.000 (1 of 1 CHA edges are true), recall 1.000 (1 of 1 labelled edges found), corpus small-v1: 1 labelled edges\n"
	if code != 0 || out != want || errs != "" {
		t.Errorf("eval -labels: exit %d, stdout %q, stderr %q; want 0 and %q", code, out, errs, want)
	}
}

// TestPL13_EvalUsageIsExitTwo: no corpus, two corpora, a timeout that is not
// positive and an unknown flag are usage errors that print no figure. The
// corpus is a good one, so only the arguments can be what is refused.
func TestPL13_EvalUsageIsExitTwo(t *testing.T) {
	root := module(t, smallModule)
	write(t, filepath.Join(root, "labels.tsv"), evalLabels)
	for _, args := range [][]string{nil, {root, root}, {"-timeout", "0", root}, {"-timeout", "-1s", root}, {"-nope", root}} {
		code, out, errs := eval(args...)
		if code != 2 || out != "" || !strings.Contains(errs, "pgraph eval [-timeout d] [-labels path] <corpus>") {
			t.Errorf("eval %q: exit %d, stdout %q, stderr %q; want 2 and the usage", args, code, out, errs)
		}
		fitsAndNamesNo(t, "eval "+strings.Join(args, " "), errs, root)
	}
}

// TestPL13_AFailedEvalSaysWhyAndNamesNoPath: labels that do not parse or are
// not there, a corpus that is not there and one that does not type check exit
// 1 with the reason, no figure, no absolute path and nothing written. Break:
// print the file error as it is, and the -labels path reaches the person.
func TestPL13_AFailedEvalSaysWhyAndNamesNoPath(t *testing.T) {
	unlabelled := module(t, smallModule)
	malformed := module(t, smallModule)
	write(t, filepath.Join(malformed, "labels.tsv"), "pgraph-labels v0\ncorpus c\nonly-one-field\n")
	typeErr := module(t, map[string]string{"go.mod": "module example.com/m\n", "labels.tsv": evalLabels,
		"a/a.go": "package a\n\nvar X int = \"a string that does not fit the int this variable declares\"\n"})
	elsewhere := module(t, map[string]string{"bad.tsv": "not labels\n"})
	for _, c := range []struct {
		name, root, want string
		args             []string
	}{
		{"malformed labels", malformed, "pgraph: labels labels.tsv: line 3: 1 fields, want 2\n", []string{malformed}},
		{"malformed -labels", unlabelled, "pgraph: labels bad.tsv: bad label header\n", []string{"-labels", filepath.Join(elsewhere, "bad.tsv"), unlabelled}},
		{"no labels", unlabelled, "pgraph: labels labels.tsv: ", []string{unlabelled}},
		{"no such -labels", unlabelled, "pgraph: labels gone.tsv: ", []string{"-labels", filepath.Join(elsewhere, "gone.tsv"), unlabelled}},
		{"no such corpus", elsewhere, "pgraph: the corpus: ", []string{filepath.Join(elsewhere, "gone")}},
		{"a type error", typeErr, "pgraph: load failed: example.com/m/a: ./a/a.go:", []string{typeErr}},
	} {
		before := vrPgSnap(t, c.root)
		code, out, errs := eval(c.args...)
		if code != 1 || out != "" || !strings.HasPrefix(errs, c.want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want 1 and %q", c.name, code, out, errs, c.want)
		}
		fitsAndNamesNo(t, c.name, errs, c.root, elsewhere)
		if after := vrPgSnap(t, c.root); !maps.Equal(before, after) {
			t.Errorf("%s: a failed eval wrote: %v", c.name, vrPgChanges(before, after))
		}
	}
}
