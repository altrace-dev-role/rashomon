package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// The last Stop's rows by where the line comes from (card RC-8, ruling 214
// items 3(a) and 3(b)). Each expected string is written by hand; none comes
// from the renderer.

const (
	rc8Line = "1 file edited; go test passed after the last edit (call 4)"
	rc8Now  = "1 file edited; go test is stale since call 9"
	// rc8Clause is a rebuilt line whose names the checkpoint does not keep.
	rc8Clause = "go test passed (call 4); 2 files changed after that" + NamesNotKept
	rc8One    = "go test passed (call 4); 1 file changed after that" + NameNotKept
)

// TestRC8_ActivityRowSaysPrintedOnlyForTheStopsOwnWords: the activity row
// quotes a line as printed only where this build rebuilt it at the Stop's
// own versions and it carries no clause standing for names; every other line
// takes the box's lead with the same read-now tail.
func TestRC8_ActivityRowSaysPrintedOnlyForTheStopsOwnWords(t *testing.T) {
	cases := []struct {
		name string
		stop AutosteerStop
		want string
	}{
		{"stop", AutosteerStop{Seq: 14, From: StopFromStop, Sentence: rc8Line},
			"The last Stop (call 14) printed: " + rc8Line + "."},
		{"absent from reads as stop", AutosteerStop{Seq: 14, Sentence: rc8Line},
			"The last Stop (call 14) printed: " + rc8Line + "."},
		{"stop with read now", AutosteerStop{Seq: 14, From: StopFromStop, Sentence: rc8Line, ReadNow: rc8Now},
			"The last Stop (call 14) printed: " + rc8Line + ". Read now, not at the Stop: " + rc8Now + "."},
		{"stop with names not kept", AutosteerStop{Seq: 14, From: StopFromStop, Sentence: rc8Clause, ReadNow: rc8Now},
			"At the last Stop (call 14): go test passed (call 4); 2 files changed after that (their names were read at the Stop and are not kept). Read now, not at the Stop: " + rc8Now + "."},
		{"stop with a name not kept", AutosteerStop{Seq: 14, From: StopFromStop, Sentence: rc8One},
			"At the last Stop (call 14): go test passed (call 4); 1 file changed after that (its name was read at the Stop and is not kept)."},
		{"stop_newer", AutosteerStop{Seq: 14, From: StopFromStopNewer, Sentence: rc8Line, ReadNow: rc8Now},
			"At the last Stop (call 14): " + rc8Line + " (rebuilt by a newer rashomon). Read now, not at the Stop: " + rc8Now + "."},
		{"unrebuilt", AutosteerStop{Seq: 14, From: StopFromUnrebuilt, ReadNow: rc8Now},
			"At the last Stop (call 14): this build cannot rebuild the line that Stop printed. Read now, not at the Stop: " + rc8Now + "."},
		{"older", AutosteerStop{Seq: 14, From: StopFromOlder, ReadNow: rc8Now},
			"The last Stop (call 14), read now, not at the Stop (the record keeps no readings for that Stop): " + rc8Now + "."},
		{"older with no state line", AutosteerStop{Seq: 14, From: StopFromOlder},
			"The last Stop (call 14), read now, prints no state line (the record keeps no readings for that Stop)."},
		{"a word this build does not know", AutosteerStop{Seq: 14, From: "later_word", Sentence: rc8Line},
			"At the last Stop (call 14): " + rc8Line + "."},
		{"stop with no state line", AutosteerStop{Seq: 14, From: StopFromStop},
			"The last Stop (call 14) printed no state line. Its significance is not established."},
	}
	for _, tc := range cases {
		stop := tc.stop
		got := ovObserved(&Autosteer{Stop: &stop})
		if got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// TestRC8_StoryRowsSayWhyTheLineIsReadNow: the text story's row for a line
// not rebuilt says why with the check's words, and the line read now has its
// own row.
func TestRC8_StoryRowsSayWhyTheLineIsReadNow(t *testing.T) {
	cases := []struct {
		name string
		stop AutosteerStop
		want string
	}{
		{"unrebuilt", AutosteerStop{Seq: 14, From: StopFromUnrebuilt, ReadNow: rc8Now},
			"    last Stop: call 14; this build cannot rebuild the line it printed\n    read now, not at the Stop: " + rc8Now + "\n"},
		{"older", AutosteerStop{Seq: 14, From: StopFromOlder, ReadNow: rc8Now},
			"    last Stop: call 14; the record keeps no readings for that Stop\n    read now, not at the Stop: " + rc8Now + "\n"},
		{"older with no state line", AutosteerStop{Seq: 14, From: StopFromOlder},
			"    last Stop: call 14; the record keeps no readings for that Stop\n    read now, not at the Stop: no state line\n"},
		{"unrebuilt with no state line", AutosteerStop{Seq: 14, From: StopFromUnrebuilt},
			"    last Stop: call 14; this build cannot rebuild the line it printed\n    read now, not at the Stop: no state line\n"},
	}
	for _, tc := range cases {
		stop := tc.stop
		var out bytes.Buffer
		writeStory(&out, Session{SessionID: "s", Autosteer: &Autosteer{Stop: &stop}})
		if !strings.Contains(out.String(), tc.want) {
			t.Errorf("%s: story lacks\n%q\nstory:\n%s", tc.name, tc.want, out.String())
		}
		if strings.Contains(out.String(), "older rashomon") {
			t.Errorf("%s: story names a cause the record does not decide:\n%s", tc.name, out.String())
		}
	}
}

// TestRC8_RedactedActivityRowKeepsTheNotKeptRule: --redact digests the Stop's
// sentence whole before the overview reads it (cmd/rashomon's reportOverview
// calls Redact, then Overview), so the not-kept clause is no longer in the
// sentence the activity row reads. Redact keeps that one fact beside the
// digest: a line that carries the clause is never quoted as printed, redacted
// or not (ruling 214 3(a)), and the Stop gains no JSON key. Control: the same
// Stop with the Stop's own words is still quoted as printed after Redact, so
// a missing "printed" is the clause's doing (B2013).
// Break: drop the kept fact in redactAutosteer, or read the sentence alone at
// the activity row.
func TestRC8_RedactedActivityRowKeepsTheNotKeptRule(t *testing.T) {
	key := []byte("install-key")
	for _, tc := range []struct {
		name     string
		sentence string
		printed  bool
	}{
		{"names not kept", rc8Clause, false},
		{"a name not kept", rc8One, false},
		{"control: the Stop's own words", rc8Line, true},
	} {
		rep := &Report{Sessions: []Session{{SessionID: "s1", Autosteer: &Autosteer{
			Stop: &AutosteerStop{Seq: 14, Row: "verified", From: StopFromStop, Sentence: tc.sentence}}}}}
		red := Redact(rep, key)
		stop := red.Sessions[0].Autosteer.Stop
		if stop.Sentence == "" || stop.Sentence == tc.sentence {
			t.Fatalf("%s: the sentence was not digested: %q", tc.name, stop.Sentence)
		}
		if got := ovObserved(red.Sessions[0].Autosteer); strings.Contains(got, "printed") != tc.printed {
			t.Errorf("%s: redacted row %q; quoted as printed want %v", tc.name, got, tc.printed)
		}
		if plain := ovObserved(rep.Sessions[0].Autosteer); strings.Contains(plain, "printed") != tc.printed {
			t.Errorf("%s: plain row %q; quoted as printed want %v", tc.name, plain, tc.printed)
		}
		body, err := json.Marshal(stop)
		if err != nil {
			t.Fatal(err)
		}
		var keys map[string]any
		if err := json.Unmarshal(body, &keys); err != nil {
			t.Fatal(err)
		}
		if len(keys) != 5 {
			t.Errorf("%s: the redacted Stop has %d JSON keys, want 5: %s", tc.name, len(keys), body)
		}
	}
}
