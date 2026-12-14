package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Rows read through the report: the first screen (report --overview) of a
// session whose Stop the fixture recorded. The report replays that Stop from
// its checkpoint (cmd/rashomon/laststop.go), so what it prints is a second
// reader of the same Stop, and a row compares it with the line the Stop
// printed.

// overview is `rashomon report --overview --session session` over the
// fixture's store, unpainted; the text is logged so a failing row shows it.
func (x *vrFx) overview(session string) string {
	x.t.Helper()
	var o, e bytes.Buffer
	if code := run([]string{"report", "--overview", "--session", session}, strings.NewReader(""), &o, &e); code != 0 {
		x.t.Fatalf("report --overview --session %s: exit %d: %s", session, code, e.String())
	}
	x.t.Logf("overview (%d bytes):\n%s", o.Len(), o.String())
	return o.String()
}

// vrFlat is s with the box's side bars dropped and every run of white space
// one space, so a sentence the box wrapped reads as one.
func vrFlat(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "│", " ")), " ")
}

var vrStopSentenceRE = regexp.MustCompile(`At the last Stop \(call [0-9]+\): (.*?)\. Gates: `)

// vrStopSentence is the sentence the overview's box prints after "At the
// last Stop (call N):", flattened; a screen with none is the arrangement
// failing, not the row.
func vrStopSentence(t *testing.T, overview string) string {
	t.Helper()
	m := vrStopSentenceRE.FindStringSubmatch(vrFlat(overview))
	if m == nil {
		t.Fatalf("arrangement: the overview holds no 'At the last Stop (call N): ... Gates:' sentence; overview:\n%s", overview)
	}
	return m[1]
}

// TestVR_T01_ReportBoxIsGreen: the report half of T01 (any history, holds
// today): an edit, then pytest with no path passes, and the report's box
// heads "GATES GREEN AFTER THE LAST EDIT".
func TestVR_T01_ReportBoxIsGreen(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bash("s", vrHomeCmd, vrPass)
		v, line := x.stop("s")
		x.show("s", v, line)
		if ov := x.overview("s"); !strings.Contains(vrFlat(ov), "GATES GREEN AFTER THE LAST EDIT") {
			t.Errorf("history %q: the report box is not green after a passing run; overview:\n%s", h, ov)
		}
	})
}

// TestVR_T04_AttentionListNamesTheRun: the attention half of T04 (any
// history; FAILS today, RC-7): an edit, then a piped pytest whose output says
// it failed. The box lists the failed gate, so NEEDS ATTENTION must not read
// "None". The list reads findings, failed calls and rewritten inputs, and a
// run whose pipe hid its exit status is none of them.
func TestVR_T04_AttentionListNamesTheRun(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/tests/test_core.py")
		x.bash("s", "python -m pytest tests -q | tail -5", vrFail)
		vrAttentionNotNone(t, x, h)
	})
}

// TestVR_T03_AttentionListNamesTheRun: the attention half of T03 (any
// history; not evaluated in the table): an edit, then pytest with its exit
// status visible fails. The call exits 1, so it is a failed call, which the
// attention list reads; it must not read "None" beside the failed run.
func TestVR_T03_AttentionListNamesTheRun(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/tests/test_core.py")
		x.bashFail("s", vrHomeCmd, vrFail)
		vrAttentionNotNone(t, x, h)
	})
}

// vrAttentionNotNone ends the turn recorded in x and fails the row when the
// report's NEEDS ATTENTION section reads "None": the session's last run failed
// and the box lists the failed gate, so the list must not say there is
// nothing. A screen with no such section is the arrangement failing.
func vrAttentionNotNone(t *testing.T, x *vrFx, h vrHistory) {
	t.Helper()
	v, line := x.stop("s")
	x.show("s", v, line)
	ov := x.overview("s")
	_, after, ok := strings.Cut(vrFlat(ov), "NEEDS ATTENTION")
	if !ok {
		t.Fatalf("arrangement: the overview has no NEEDS ATTENTION section; overview:\n%s", ov)
	}
	if strings.HasPrefix(strings.TrimSpace(after), "None") {
		t.Errorf("history %q: the attention list reads None beside a failed run; overview:\n%s", h, ov)
	}
}

// TestVR_T26_ReportQuotesTheStopNotTheTreeNow: a finished session whose
// edited file changes after the Stop, then the report is generated (T26;
// FAILS today, RC-8): the sentence after "At the last Stop" is the one that
// Stop printed, or the report says the state was read now. Run under history
// none, where the replay and the live Stop agree on the unchanged tree, so
// the row does not depend on the label of T29; that agreement is asserted
// first, as the arrangement.
func TestVR_T26_ReportQuotesTheStopNotTheTreeNow(t *testing.T) {
	x := vrArranged(t, vrNone)
	x.edit("s", x.cwd+"/app/core.py")
	x.bash("s", vrHomeCmd, vrPass)
	v, line := x.stop("s")
	x.show("s", v, line)
	before := vrStopSentence(t, x.overview("s"))
	if !strings.Contains(vrFlat(line), before) {
		t.Fatalf("arrangement: on the unchanged tree the report sentence %q is not in the Stop line:\n%s", before, line)
	}
	if err := os.WriteFile(filepath.Join(x.cwd, "app", "core.py"), []byte("def add(a, b):\n    return a - b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ov := x.overview("s")
	after := vrStopSentence(t, ov)
	if !strings.Contains(vrFlat(line), after) && !strings.Contains(vrFlat(ov), "read now") {
		t.Errorf("after a change to an edited file the report quotes %q, which the Stop did not print, and does not say it was read now; Stop line:\n%s", after, line)
	}
}

// TestVR_T29_StopLabelsInferredGateByHistory pins what the Stop prints for
// the same gate under each history (T02, T08, T19 saw it): "(inferred)" under
// none, none under home established. The pm's ruling of 4:01 PM: the label
// names where the command came from, so it may differ with history; both
// sides are pinned as they print.
func TestVR_T29_StopLabelsInferredGateByHistory(t *testing.T) {
	for _, h := range []struct {
		h       vrHistory
		labeled bool
	}{{vrNone, true}, {vrHome, false}} {
		t.Run("history="+strings.ReplaceAll(string(h.h), " ", "-"), func(t *testing.T) {
			x := vrArranged(t, h.h)
			x.edit("s", x.cwd+"/app/core.py")
			x.bash("s", vrHomeCmd, vrPass)
			v, line := x.stop("s")
			x.show("s", v, line)
			if got := strings.Contains(line, "(inferred)"); got != h.labeled {
				t.Errorf("history %q: the Stop line has the (inferred) label = %v, pinned %v; line:\n%s", h.h, got, h.labeled, line)
			}
		})
	}
}

// TestVR_T29_ReportQuotesTheGateAsTheStopNamedIt: the report quotes the gate
// as the Stop named it (T29, any history; FAILS today under home established
// at least): where the Stop's line carried no "(inferred)" label the report
// carries none, and where it did the report does. The reading, from the code
// and not yet run: the replay reads the project index only when the session
// has no checkpoint (laststop.go), so with a checkpoint the gate's trust is
// the inferred default and the label returns.
func TestVR_T29_ReportQuotesTheGateAsTheStopNamedIt(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bash("s", vrHomeCmd, vrPass)
		v, line := x.stop("s")
		x.show("s", v, line)
		ov := x.overview("s")
		stop, report := strings.Contains(line, "(inferred)"), strings.Contains(vrFlat(ov), "(inferred)")
		if stop != report {
			t.Errorf("history %q: the Stop line has the (inferred) label = %v and the report has it = %v; Stop line:\n%s", h, stop, report, line)
		}
	})
}
