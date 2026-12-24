package episode

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

func TestDefaultPushback(t *testing.T) {
	for _, c := range []struct {
		text string
		want bool
	}{
		{"no, keep the old total", true},
		{"  No. Not that file", true},
		{"nope", true},
		{"Stop", true},
		{"undo that", true},
		{"revert that", true},
		{"so why did you call it?", true},
		{"I asked you to keep it", true},
		{"I asked for one file", true},
		{"I already asked", true},
		{"no problem", false},
		{"No worries", false},
		{"no, thanks", false},
		{"no need", false},
		{"no rush", false},
		{"nothing else", false},
		{"stopped after the edit", false},
		{"please continue", false},
		{"", false},
		{strings.Repeat("x", 200) + " why did you", false},
	} {
		if got := DefaultPushback(c.text); got != c.want {
			t.Errorf("DefaultPushback(%q) = %v, want %v", c.text, got, c.want)
		}
	}
}

func TestStartsNo(t *testing.T) {
	for text, want := range map[string]bool{
		"no": true, " No, keep it": true, "Nope.": true, "no problem": true,
		"nothing": false, "stop": false, "yes, no problem": false, "": false,
	} {
		if got := StartsNo(text); got != want {
			t.Errorf("StartsNo(%q) = %v, want %v", text, got, want)
		}
	}
}

// The steps that can follow an edit in the test below.
const (
	ask      = "ask"
	tell     = "tell"
	call     = "call"
	sideAsk  = "side ask"
	sideCall = "side call"
)

// follow adds one of them to s.
func (s *session_) follow(what string) {
	n := len(s.steps)
	switch what {
	case ask, sideAsk:
		s.add(trace.Step{Kind: trace.Text, Text: "Edit b too?\n"})
	case tell:
		s.add(trace.Step{Kind: trace.Text, Text: "Edited a."})
	case call, sideCall:
		s.read("/w/b.go")
	}
	for i := n; i < len(s.steps); i++ {
		s.steps[i].Sidechain = what == sideAsk || what == sideCall
	}
}

// A "no" to a question the main agent asked is an answer, until the agent
// calls something or says something else.
func TestCorrection_ANoToAQuestionIsAnAnswer(t *testing.T) {
	for _, c := range []struct {
		does []string
		line string
		want int
	}{
		{[]string{ask}, "no", 0},
		{[]string{ask}, "Nope, keep it", 0},
		{[]string{tell}, "no", 1},
		{nil, "no", 1},
		{[]string{ask, tell}, "no", 1},
		{[]string{ask, call}, "no", 1},
		{[]string{ask}, "stop, undo that", 1},
		{[]string{sideAsk}, "no", 1},
		{[]string{ask, sideCall}, "no", 0},
	} {
		s := newSession("/w")
		s.edit("/w/a.go", "x", "y")
		for _, what := range c.does {
			s.follow(what)
		}
		s.said(c.line, trace.OriginPerson, trace.SignalNone)
		var got []string
		for _, e := range only(t, Detect(s.steps, Options{Pushback: DefaultPushback}), Correction) {
			got = append(got, e.Key.Detail)
		}
		if len(got) != c.want || c.want == 1 && got[0] != "pushback" {
			t.Errorf("%q then %q: corrections %q, want %d", c.does, c.line, got, c.want)
		}
	}
}
