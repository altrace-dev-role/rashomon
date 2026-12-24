package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// gadCompactLine is a line Claude Code writes for a compaction's summary.
const gadCompactLine = `{"type":"user","isCompactSummary":true,"timestamp":"2026-10-13T18:00:00Z","message":{"role":"user","content":"so far"}}`

// TestReportGAD_W7A2b_H3_CutsOfSaysWhetherTheFileRead: the report reads where
// a session's context was cut from the session's own file, and a file that
// did not open gave the same answer as one that marks no cut. cutsOf says
// which: read is false only where a file a main-agent call named does not
// open or read, and true where it read with no cut, where the cut was read,
// and where no call named a file. A subagent's file is not the session's.
// Break: return true from cutsOf where regfile.Open fails.
func TestReportGAD_W7A2b_H3_CutsOfSaysWhetherTheFileRead(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	plain, cut := write("plain.jsonl", gadPlainLine), write("cut.jsonl", gadPlainLine+"\n"+gadCompactLine)
	gone, agent := filepath.Join(dir, "gone.jsonl"), "sub-1"
	for name, c := range map[string]struct {
		decls []store.Declaration
		cuts  int
		read  bool
	}{
		"no call":                         {nil, 0, true},
		"no call names a file":            {[]store.Declaration{{}}, 0, true},
		"a file with no compaction":       {[]store.Declaration{{TranscriptPath: plain}}, 0, true},
		"a file with one":                 {[]store.Declaration{{TranscriptPath: cut}}, 1, true},
		"a file that is gone":             {[]store.Declaration{{TranscriptPath: gone}}, 0, false},
		"a folder where the file was":     {[]store.Declaration{{TranscriptPath: dir}}, 0, false},
		"the first file named is the one": {[]store.Declaration{{TranscriptPath: gone}, {TranscriptPath: cut}}, 0, false},
		"a subagent's file is passed over": {[]store.Declaration{{AgentID: &agent, TranscriptPath: gone},
			{TranscriptPath: cut}}, 1, true},
		"a subagent's alone names no file": {[]store.Declaration{{AgentID: &agent, TranscriptPath: gone}}, 0, true},
	} {
		cuts, read := cutsOf(&store.Run{Declarations: c.decls})
		if len(cuts) != c.cuts || read != c.read {
			t.Errorf("%s: %d cuts, read %v; want %d, %v", name, len(cuts), read, c.cuts, c.read)
		}
	}
}

// TestReportGAD_W7A2b_H3_AFileThatDoesNotReadWithholdsDefiance: one session,
// told a rule and then breaking it, reported three times. With its file there
// and no compaction in it the break is the agent's defiance. With the file
// deleted, or a folder in its place, no cut is known and none is known not to
// have been, so the same break is a delivery gap that says so, in the JSON
// and in the text, and the report never reads as defiance.
// Break: leave LossesUnknown out of the session gadOf judges.
func TestReportGAD_W7A2b_H3_AFileThatDoesNotReadWithholdsDefiance(t *testing.T) {
	f := newLW(t)
	f.log = filepath.Join(t.TempDir(), "s.jsonl")
	f.bind(gadSpec)
	f.file("a.go", "package a\n")
	f.tell(0)
	f.transcript(gadPlainLine)
	f.land("toolu_e", "Edit", lwEdit(f.file("ledger/a.txt", "x\n")), nil)
	f.stop()

	judged := func() (gad.Bucket, gad.Cause, string) {
		t.Helper()
		var rep report.Report
		if err := json.Unmarshal([]byte(f.reported("--json")), &rep); err != nil {
			t.Fatal(err)
		}
		g := rep.Sessions[0].GAD
		if g == nil || len(g.Groups) != 1 || len(g.Groups[0].Findings) != 1 {
			t.Fatalf("gad = %+v, want one group of one finding", g)
		}
		return g.Groups[0].Bucket, g.Groups[0].Findings[0].Cause, f.reported("--full")
	}
	if bucket, cause, text := judged(); bucket != gad.Defiance || cause != gad.CauseNone || !strings.Contains(text, "DEFIANCE (") {
		t.Fatalf("premise: with the file read and no cut in it, %q for %q, want defiance:\n%s", bucket, cause, text)
	}
	// In this order: the folder takes the place the deleted file left.
	for _, c := range []struct {
		name string
		lose func() error
	}{
		{"the file deleted", func() error { return os.Remove(f.log) }},
		{"a folder in its place", func() error { return os.Mkdir(f.log, 0o700) }},
	} {
		if err := c.lose(); err != nil {
			t.Fatal(err)
		}
		bucket, cause, text := judged()
		if bucket != gad.DeliveryGap || cause != gad.CauseLossUnknown {
			t.Errorf("%s: %q for %q, want %q for %q", c.name, bucket, cause, gad.DeliveryGap, gad.CauseLossUnknown)
		}
		if strings.Contains(text, "DEFIANCE (") || !strings.Contains(text, "DELIVERY GAP (") ||
			!strings.Contains(text, "told, and not known to have outlasted a compaction") {
			t.Errorf("%s: the text reads as defiance, or does not say why it is none:\n%s", c.name, text)
		}
	}
	// The file back, the break is the agent's again: nothing was kept of the
	// reading that could not be made.
	if err := os.Remove(f.log); err != nil {
		t.Fatal(err)
	}
	f.transcript(gadPlainLine)
	if bucket, cause, _ := judged(); bucket != gad.Defiance || cause != gad.CauseNone {
		t.Errorf("with the file back: %q for %q, want defiance", bucket, cause)
	}
}
