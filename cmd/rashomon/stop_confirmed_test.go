package main

import (
	"strings"
	"testing"
)

// TestStopConfirmed_ThePassAfterTheContinueIsNamed (S17): the Stop that ends
// a turn a Stop continued says so where a check passed after that Stop, and
// says it on no other turn. A turn whose final message drops the claim has no
// cause either, so the line rests on the run and never on the missing cause.
// Break: confirm wherever no cause is left, or on a run from before the
// continue.
func TestStopConfirmed_ThePassAfterTheContinueIsNamed(t *testing.T) {
	const word = "Confirmed:"
	for _, c := range []struct {
		name  string
		first func(e *continueEnv)
		then  func(e *continueEnv)
		msg   string
		want  string // the confirmation, "" for none
		line  string // what the end line holds beside it
	}{
		{name: "not run, then a pass",
			first: func(e *continueEnv) { e.edit("p1", "t1") },
			then:  func(e *continueEnv) { e.goTest("p1", "t2", 0) }, msg: "Done.",
			want: "Confirmed: continued once, then go test (inferred) passed (call 5).", line: "verified - go test (inferred) passed"},
		{name: "failed, then an edit and a pass",
			first: func(e *continueEnv) { e.edit("p1", "t1"); e.goTest("p1", "t2", 1) },
			then:  func(e *continueEnv) { e.edit("p1", "t3"); e.goTest("p1", "t4", 0) }, msg: "Done.",
			want: "Confirmed: continued once, then go test passed (call 11).", line: "verified - go test passed"},
		{name: "a pass, and a message that claims nothing",
			first: func(e *continueEnv) { e.edit("p1", "t1") },
			then:  func(e *continueEnv) { e.goTest("p1", "t2", 0) }, msg: "I ran it.",
			want: "Confirmed: continued once, then go test (inferred) passed (call 5).", line: "verified - go test (inferred) passed"},
		{name: "nothing ran, and the message claims nothing",
			first: func(e *continueEnv) { e.edit("p1", "t1") },
			then:  func(*continueEnv) {}, msg: "I changed a.go.", line: "not run after the last edit"},
		{name: "a different cause: it ran and failed",
			first: func(e *continueEnv) { e.edit("p1", "t1") },
			then:  func(e *continueEnv) { e.goTest("p1", "t2", 1) }, msg: "Done.", line: "go test exited 1 after the last edit"},
		{name: "a pass, then another edit",
			first: func(e *continueEnv) { e.edit("p1", "t1") },
			then:  func(e *continueEnv) { e.goTest("p1", "t2", 0); e.edit("p1", "t3") }, msg: "Done.", line: "go test"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newContinueEnv(t)
			c.first(e)
			if got := e.stop("p1", "Done.", false); !strings.HasPrefix(got, "continue Stop|") || strings.Contains(got, word) {
				t.Fatalf("premise: the first Stop printed %q, want the continue alone", got)
			}
			c.then(e)
			got := systemMessage(t, e.stop("p1", c.msg, true))
			if !strings.Contains(got, c.line) || !strings.Contains(got, c.want) || strings.Contains(got, word) != (c.want != "") {
				t.Errorf("second Stop printed %q, want %q and the confirmation %q", got, c.line, c.want)
			}
			if len(e.routed) != 1 {
				t.Errorf("%d Stops routed, want the first alone", len(e.routed))
			}
			if again := e.stop("p1", c.msg, true); again != "" {
				t.Errorf("a third Stop printed %q, want nothing", again)
			}
		})
	}
}

// TestStopConfirmed_OnlyATurnThisBinaryContinued: a Stop another hook
// continued is marked active too, and a mark an earlier prompt left is that
// prompt's. Break: read the payload's flag alone, or the session's mark
// without its prompt.
func TestStopConfirmed_OnlyATurnThisBinaryContinued(t *testing.T) {
	for _, c := range []struct {
		name string
		run  func(e *continueEnv) string
	}{
		{"another hook's continue", func(e *continueEnv) string {
			e.edit("p1", "t1")
			e.goTest("p1", "t2", 0)
			return e.stop("p1", "Done.", true)
		}},
		{"an earlier prompt's mark", func(e *continueEnv) string {
			e.edit("p1", "t1")
			e.stop("p1", "Done.", false)
			e.edit("p2", "t2")
			e.goTest("p2", "t3", 0)
			return e.stop("p2", "Done.", true)
		}},
		{"a Stop the payload does not mark", func(e *continueEnv) string {
			e.edit("p1", "t1")
			e.stop("p1", "Done.", false)
			e.goTest("p1", "t2", 0)
			return e.stop("p1", "Done.", false)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := systemMessage(t, c.run(newContinueEnv(t)))
			if !strings.Contains(got, "verified - go test (inferred) passed") || strings.Contains(got, "Confirmed") {
				t.Errorf("Stop printed %q, want the verified line and no confirmation", got)
			}
		})
	}
}
