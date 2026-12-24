package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

func TestPG13_ReportLedgerPointEvaluatesCommitAndSubtaskWindows(t *testing.T) {
	f := newLW(t)
	f.file("a.go", "package a\n")
	f.land("c1", "Write", map[string]any{"file_path": filepathJoin(f.cwd, "a.go")}, nil)
	f.land("c2", "Bash", map[string]any{"command": "git commit -m 'step'"}, nil)
	f.file("a.go", "package a\nfunc B() {}\n")
	f.land("c3", "Write", map[string]any{"file_path": filepathJoin(f.cwd, "a.go")}, nil)
	f.stop()

	// Refusals: --point without --ledger and unknown point values.
	for _, args := range [][]string{
		{"--session", "s", "--point", "commit"},
		{"--session", "s", "--ledger", "--point", "bogus"},
	} {
		var out bytes.Buffer
		if err := cmdReport(append([]string{"--session", "s"}, args[2:]...), &out); err == nil {
			t.Errorf("cmdReport(%v) succeeded, want error", args)
		}
	}

	// Default and explicit --point stop match byte-for-byte.
	var defOut, stopOut bytes.Buffer
	if err := cmdReport([]string{"--session", "s", "--ledger"}, &defOut); err != nil {
		t.Fatalf("default ledger: %v", err)
	}
	if err := cmdReport([]string{"--session", "s", "--ledger", "--point", "stop"}, &stopOut); err != nil {
		t.Fatalf("stop ledger: %v", err)
	}
	if defOut.String() != stopOut.String() {
		t.Errorf("default ledger != --point stop:\n--- default ---\n%s\n--- stop ---\n%s", defOut.String(), stopOut.String())
	}

	// checkReportPoint maps all supported names.
	for in, want := range map[string]string{
		"":        verify.PointStop,
		"stop":    verify.PointStop,
		"commit":  verify.PointCommit,
		"push":    verify.PointPush,
		"pr":      verify.PointPR,
		"subtask": verify.PointSubtask,
	} {
		if got, err := checkReportPoint(true, in); err != nil || got != want {
			t.Errorf("checkReportPoint(true, %q) = %q, %v; want %q", in, got, err, want)
		}
	}

	// commit and subtask points render cleanly via cmdReport.
	for _, pt := range []string{"commit", "push", "pr", "subtask"} {
		var out bytes.Buffer
		if err := cmdReport([]string{"--session", "s", "--ledger", "--point", pt}, &out); err != nil {
			t.Errorf("cmdReport --ledger --point %s: %v", pt, err)
		}
		if !strings.Contains(out.String(), "point: seq ") {
			t.Errorf("--point %s missing ledger header:\n%s", pt, out.String())
		}
	}
}

func filepathJoin(a, b string) string { return a + "/" + b }
