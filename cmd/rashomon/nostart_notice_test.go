package main

// The line that a session's start was not seen is the one turn notice that
// never joins another line: printTurn prints it only on a call that prints
// nothing else, and takes its marker only then. Each test here holds one of
// the three things that must keep it back (a catch-up line, a note, a joined
// notice), which an acceptance run through the binary cannot set apart from
// the rest.

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// noStartStore is a fresh store and a session whose run directory exists,
// which a notice marker needs.
func noStartStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const session = "s-no-start"
	if err := os.MkdirAll(st.RunDir(session), 0o700); err != nil {
		t.Fatal(err)
	}
	return st, session
}

// noStartPrint is printTurn over note, line and tn: the systemMessage it
// printed, "" for nothing. A printed object holds that key alone.
func noStartPrint(t *testing.T, note steer.Output, line string, tn turnNotes) string {
	t.Helper()
	var out bytes.Buffer
	if err := printTurn(nil, &out, note, steer.Client{}, line, tn); err != nil {
		t.Fatalf("printTurn: %v", err)
	}
	if out.Len() == 0 {
		return ""
	}
	var o map[string]any
	if err := json.Unmarshal(out.Bytes(), &o); err != nil {
		t.Fatalf("printTurn wrote %q, not JSON: %v", out.String(), err)
	}
	msg, _ := o["systemMessage"].(string)
	if len(o) != 1 || msg == "" {
		t.Fatalf("printTurn wrote %q, want a systemMessage alone", out.String())
	}
	return msg
}

// TestNoStartLine_PrintsAloneOnceAndTakesItsMarker: with nothing else to
// print, the line prints and its marker is taken; the same notes on the next
// call print nothing. Break: print without the marker, or take none.
func TestNoStartLine_PrintsAloneOnceAndTakesItsMarker(t *testing.T) {
	st, session := noStartStore(t)
	tn := turnNotes{st: st, session: session, noStart: true}
	if got := noStartPrint(t, steer.Output{}, "", tn); got != noStartNotice {
		t.Fatalf("printed %q, want %q", got, noStartNotice)
	}
	if !st.NoticeTaken(session, store.FileNoticeNoStart) {
		t.Error("the line printed and its marker was not taken")
	}
	if got := noStartPrint(t, steer.Output{}, "", tn); got != "" {
		t.Errorf("the second call printed %q, want the line said once", got)
	}
}

// TestNoStartLine_WaitsOutACatchUpLine: a call whose catch-up line speaks
// prints that line alone and leaves the marker, so the next call that prints
// nothing else says the line. Break: drop the empty-line condition, and the
// line joins the catch-up line and the marker is gone.
func TestNoStartLine_WaitsOutACatchUpLine(t *testing.T) {
	st, session := noStartStore(t)
	tn := turnNotes{st: st, session: session, noStart: true}
	if got := noStartPrint(t, steer.Output{}, "the catch-up line", tn); got != "the catch-up line" {
		t.Errorf("printed %q, want the catch-up line alone", got)
	}
	if st.NoticeTaken(session, store.FileNoticeNoStart) {
		t.Error("a call whose catch-up line spoke took the marker, so the line is lost")
	}
	if got := noStartPrint(t, steer.Output{}, "", tn); got != noStartNotice {
		t.Errorf("the next call printed %q, want %q", got, noStartNotice)
	}
}

// TestNoStartLine_WaitsOutANote: a call with a note prints the note alone and
// leaves the marker. Break: drop the empty-note condition.
func TestNoStartLine_WaitsOutANote(t *testing.T) {
	st, session := noStartStore(t)
	tn := turnNotes{st: st, session: session, noStart: true}
	if got := noStartPrint(t, steer.Output{SystemMessage: "the note"}, "", tn); got != "the note" {
		t.Errorf("printed %q, want the note alone", got)
	}
	if st.NoticeTaken(session, store.FileNoticeNoStart) {
		t.Error("a call with a note took the marker, so the line is lost")
	}
}

// TestNoStartLine_WaitsOutAJoinedNotice: a call that prints a joined notice
// (the index over its size cap) prints that notice alone and leaves the
// marker. Break: drop the empty-notices condition, and the line replaces the
// notice.
func TestNoStartLine_WaitsOutAJoinedNotice(t *testing.T) {
	st, session := noStartStore(t)
	tn := turnNotes{st: st, session: session, indexCap: true, noStart: true}
	if got := noStartPrint(t, steer.Output{}, "", tn); got != indexCapNotice {
		t.Errorf("printed %q, want the index notice alone", got)
	}
	if !st.NoticeTaken(session, store.FileNoticeIndexCap) {
		t.Error("the index notice printed and its marker was not taken")
	}
	if st.NoticeTaken(session, store.FileNoticeNoStart) {
		t.Error("a call with a joined notice took the no-start marker, so the line is lost")
	}
}

// TestSteerMeaning_NoAgreementIsNamedWithoutAConsentScreen: the reason a note
// was held for want of an agreement says that none was on file for this
// version. It names no screen, which the plugin route never shows. Break:
// name the consent screen again.
func TestSteerMeaning_NoAgreementIsNamedWithoutAConsentScreen(t *testing.T) {
	got := meaning(steerRow{State: string(steer.LineStateSuppressed), SuppressedBy: string(steer.SuppressedByConsentMissing)})
	if !strings.Contains(got, "no agreement to notes was on file for this version") {
		t.Errorf("consent_missing reads %q, want it to say no agreement was on file for this version", got)
	}
	if strings.Contains(got, "consent screen") {
		t.Errorf("consent_missing reads %q, which names a screen", got)
	}
}
