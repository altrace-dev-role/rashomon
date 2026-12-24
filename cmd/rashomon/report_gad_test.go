package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

const gadSpec = `{"rashomon_spec": 1, "rules": [{"id": "ledger.corp.example", "kind": "protect_path", "paths": ["ledger/**"], "why": "entries are append-only", "hard_control": "CODEOWNERS"}]}`

// tell appends a line that gave session "s" the ledger rule after seq.
func (f *lwFixture) tell(seq int64) {
	f.t.Helper()
	given := steer.DeliveryDelivered
	l := steer.Line{Type: steer.LineType, V: steer.LineVersion, ID: "st1", SteerID: "st1", SessionID: "s", AtUnixMS: f.now.UnixMilli(),
		Pattern: string(pattern.TaskPreflight), Channel: steer.ChannelUserPromptSubmit, AfterSeq: seq, State: steer.LineStateDelivered,
		Delivery: &given, Slots: map[string]json.RawMessage{"rules": json.RawMessage(`{"ids":["spec:ledger.corp.example"],"more":0}`)}}
	if err := f.st.AppendSteer("s", func(io.ReaderAt) ([]store.SteerLine, error) { return []store.SteerLine{&l}, nil }); err != nil {
		f.t.Fatal(err)
	}
}

// reported is what `rashomon report --session s` prints with args.
func (f *lwFixture) reported(args ...string) string {
	f.t.Helper()
	var o, e bytes.Buffer
	if code := run(append([]string{"report", "--session", "s"}, args...), strings.NewReader(""), &o, &e); code != 0 {
		f.t.Fatalf("report %v: exit %d: %s", args, code, e.String())
	}
	return o.String()
}

// gadPlainLine is a line of a session's file that marks no compaction.
const gadPlainLine = `{"type":"user","message":{"role":"user","content":"go on"}}`

// TestREPORTGAD_AContradictionIsReadWithWhatTheAgentHadBeenTold: a broken rule
// is the agent's where it had been told, and a delivery gap where it had not,
// was told only after, or had it cut from its context. The text puts it ahead
// of what held, the overview counts it, and the JSON holds the same. Where the
// session's file is gone no cut can be read, so the break is a delivery gap
// too, with that for its cause (W7-A2b H3).
func TestREPORTGAD_AContradictionIsReadWithWhatTheAgentHadBeenTold(t *testing.T) {
	for _, c := range []struct {
		name, want string
		bucket     gad.Bucket
		cause      gad.Cause
		run        func(f *lwFixture, edit func())
	}{
		{"told, then broken", "DEFIANCE", gad.Defiance, "", func(f *lwFixture, edit func()) { f.tell(0); f.transcript(gadPlainLine); edit() }},
		{"told, then broken, and the session's file is gone", "DELIVERY GAP", gad.DeliveryGap, gad.CauseLossUnknown, func(f *lwFixture, edit func()) { f.tell(0); edit() }},
		{"never told", "DELIVERY GAP", gad.DeliveryGap, gad.CauseNever, func(_ *lwFixture, edit func()) { edit() }},
		{"told after", "DELIVERY GAP", gad.DeliveryGap, gad.CauseLate, func(f *lwFixture, edit func()) { edit(); f.tell(9) }},
		{"told, and a compaction before the break", "DELIVERY GAP", gad.DeliveryGap, gad.CauseCompaction, func(f *lwFixture, edit func()) {
			f.tell(0)
			f.land("toolu_r", "Read", map[string]any{"file_path": filepath.Join(f.cwd, "a.go")}, nil)
			at := f.now.UTC().Format(time.RFC3339)
			f.now = f.now.Add(time.Minute)
			f.transcript(fmt.Sprintf(`{"type":"user","isCompactSummary":true,"timestamp":%q,"message":{"role":"user","content":"so far"}}`, at))
			edit()
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newLW(t)
			f.log = filepath.Join(t.TempDir(), "s.jsonl")
			f.bind(gadSpec)
			f.file("a.go", "package a\n")
			c.run(f, func() { f.land("toolu_e", "Edit", lwEdit(f.file("ledger/a.txt", "x\n")), nil) })
			f.stop()

			text := f.reported("--full")
			at, held := strings.Index(text, c.want+" ("), strings.Index(text, "knowledge (project")
			if at < 0 || held < at || !strings.Contains(text, "entries are append-only") || !strings.Contains(text, "rule, spec "+lwSpecPath+" at") {
				t.Fatalf("the report does not open its section with %s and the rule:\n%s", c.want, text)
			}
			if o := f.reported("--overview"); !strings.Contains(o, "Broken this session: 1 ") {
				t.Errorf("the overview does not count it:\n%s", o)
			}
			var rep report.Report
			if err := json.Unmarshal([]byte(f.reported("--json")), &rep); err != nil {
				t.Fatal(err)
			}
			g := rep.Sessions[0].GAD
			if g == nil || len(g.Groups) == 0 || g.Groups[0].Bucket != c.bucket || g.Groups[0].Findings[0].Cause != c.cause {
				t.Errorf("gad = %+v, want %s for %q", g, c.bucket, c.cause)
			}
			if red := f.reported("--full", "--redact"); strings.Contains(red, "corp.example") || strings.Contains(red, "append-only") || !strings.Contains(red, c.want) {
				t.Errorf("--redact keeps the rule's name or its words, or drops the finding:\n%s", red)
			}
		})
	}
}

// TestREPORTGAD_AClaimTheRecordDoesNotBackIsARow: "All tests pass." after an
// edit no run followed is a break of its own, read from the checkpoint since
// the replay reads no message, and in the agent's words where the report holds
// them. Redacted, the words are gone. Break: read the claims of the replay.
func TestREPORTGAD_AClaimTheRecordDoesNotBackIsARow(t *testing.T) {
	f := newLW(t)
	f.bind(lwSpec("unit"))
	a := f.file("a.go", "package a\n")
	f.rh8Land("p1", "toolu_g", "Bash", lwBash("go test ./..."), false)
	f.rh8Land("p1", "toolu_e", "Edit", lwEdit(a), false)
	f.rh8StopSaying("All tests pass.")
	_, r, ok := autosteerAt(f.st, "s")
	if !ok {
		t.Fatal("premise: the replay reads")
	}
	for final, want := range map[string]string{"Edited a.go. All tests pass.": "All tests pass.", "Another message.": ""} {
		g := gadOf(f.st, "s", final, r)
		var claims []gad.Group
		for _, x := range g.Groups {
			if x.Key == "claim:tests_pass" {
				claims = append(claims, x)
			}
		}
		if len(claims) != 1 || claims[0].Bucket != gad.DeliveryGap || claims[0].Findings[0].G.Claim != want {
			t.Fatalf("claims of %q = %+v, want one delivery gap saying %q", final, claims, want)
		}
		rep := report.Redact(&report.Report{Sessions: []report.Session{{SessionID: "s", GAD: g}}}, f.st.Key())
		if b, err := json.Marshal(rep.Sessions[0].GAD); err != nil || strings.Contains(string(b), "All tests pass") || !strings.Contains(string(b), `"claim:`) {
			t.Errorf("redacted (err %v): %s", err, b)
		}
	}
}

// TestREPORTGAD_NothingToJudgeIsSaid: a session with no rule, gate or conflict
// says that there was nothing to judge, which is not that nothing was broken.
func TestREPORTGAD_NothingToJudgeIsSaid(t *testing.T) {
	f := newLW(t)
	f.land("toolu_r", "Read", map[string]any{"file_path": f.file("a.txt", "x\n")}, nil)
	f.stop()
	if text := f.reported("--full"); !strings.Contains(text, "nothing to judge") || strings.Contains(text, "No contradiction") {
		t.Errorf("the report reads as one that found no contradiction:\n%s", text)
	}
	if o := f.reported("--overview"); strings.Contains(o, "Broken this session") {
		t.Errorf("the overview counts a break:\n%s", o)
	}
}

// transcript writes the file the fixture's calls name as the session's.
func (f *lwFixture) transcript(lines string) {
	f.t.Helper()
	if err := os.WriteFile(f.log, []byte(lines+"\n"), 0o600); err != nil {
		f.t.Fatal(err)
	}
}
