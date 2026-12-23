package episode

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// A tool an external server provides can fail with the agent having done
// nothing wrong: the server is down, or slow, or answers with an error of its
// own. A key of such an act holds its class and no more, so it names neither
// the tool nor the server. These tests hold the detectors to counting such a
// failure apart from the agent's mistakes, and to keeping what is the
// agent's own act (a refused call, a call repeated unchanged) where it was.

const serverDown = "The remote service did not answer this request\nTry again once the service is reachable"

// ext is a call to a tool an external server provides, with the input given,
// and its answer.
func (s *session_) ext(tool, input, out string, ok bool) int {
	s.n++
	id := "c" + strconv.Itoa(s.n)
	s.add(trace.Step{Kind: trace.Call, Call: &trace.CallStep{ID: id, Tool: tool, Class: trace.ActExternal, Input: json.RawMessage(input)}})
	r := trace.ResultStep{Failed: !ok, Output: out}
	if !ok {
		r.Text = out
	}
	return s.result(id, r)
}

// TestExternal_AFailedExternalCallIsNoMistake: one server's tool fails and
// the session then calls another server's tool. The key cannot tell the two
// tools apart, so before the rule this read as "the same kind of act was run
// again" and was an act failure of the agent's.
func TestExternal_AFailedExternalCallIsNoMistake(t *testing.T) {
	s := newSession("/w")
	fail := s.ext("notes.search", `{"q":"a"}`, serverDown, false)
	s.ext("tracker.get", `{"id":7}`, "ticket 7: open", true)

	own, external := Split(s.steps, Options{})
	if got := only(t, own, ActFailure); len(got) != 0 {
		t.Errorf("the agent's mistakes hold an external tool's failure: %+v", got)
	}
	if len(external) != 1 {
		t.Fatalf("external failures: %+v, want the one", external)
	}
	e := external[0]
	if e.Key.Kind != ActFailure || e.Key.Act != (ActSig{Class: trace.ActExternal}) || !e.Key.External() {
		t.Errorf("key %+v, want an act failure of an external tool that External names", e.Key)
	}
	if e.Template == "" || len(e.Evidence) != 1 || e.Evidence[0] != fail {
		t.Errorf("the episode kept apart lost its template or its evidence: %+v", e)
	}
	if all := Detect(s.steps, Options{}); len(all) != len(own) {
		t.Errorf("Detect gives %d episodes and Split's first %d: they are one list", len(all), len(own))
	}
}

// TestExternal_TheAgentsOwnToolStillCounts is the control: the same shape
// with a tool of the agent's own is an act failure, and nothing is kept
// apart.
func TestExternal_TheAgentsOwnToolStillCounts(t *testing.T) {
	s := newSession("/w")
	s.exec("tool run widgets", "Error: no such widget in the registry", false)
	s.exec("tool run widgets", "all widgets ran", true)

	own, external := Split(s.steps, Options{})
	got := only(t, own, ActFailure)
	if len(got) != 1 || got[0].Key.External() {
		t.Errorf("act failures %+v, want the command's, and not external", got)
	}
	if len(external) != 0 {
		t.Errorf("kept apart: %+v, want none", external)
	}
}

// TestExternal_ARefusalAndARetryLoopStayTheAgents: who provides the tool
// does not change what the agent did. A call the person refused is a
// correction, and one call made three times unchanged is a retry loop; only
// the bare failure under the loop is kept apart.
func TestExternal_ARefusalAndARetryLoopStayTheAgents(t *testing.T) {
	s := newSession("/w")
	s.n++
	s.add(trace.Step{Kind: trace.Call, Call: &trace.CallStep{ID: "c1", Tool: "tracker.close", Class: trace.ActExternal, Input: json.RawMessage(`{"id":7}`)}})
	s.result("c1", trace.ResultStep{Failed: true, Denied: trace.DeniedByPerson, Text: "refused"})
	for i := 0; i < 3; i++ {
		s.ext("notes.search", `{"q":"a"}`, serverDown, false)
	}

	own, external := Split(s.steps, Options{})
	if got := only(t, own, Correction); len(got) != 1 || got[0].Key.Detail != "reject" {
		t.Errorf("corrections %+v, want the refusal", got)
	}
	if got := only(t, own, RetryLoop); len(got) != 1 || len(got[0].Evidence) != 3 || got[0].Key.External() {
		t.Errorf("retry loops %+v, want the one of three calls, and not external", got)
	}
	if got := only(t, own, ActFailure); len(got) != 0 {
		t.Errorf("the agent's mistakes hold the failure under the loop: %+v", got)
	}
	if len(external) != 1 || len(external[0].Evidence) != 3 {
		t.Errorf("kept apart: %+v, want the one run of three failures", external)
	}
}

// TestExternal_AnExternalKeyNeverRecurs: recurrence is the detector emitting
// the key again, so a lesson that holds an external key from before the rule
// is never refuted by a server that failed again.
func TestExternal_AnExternalKeyNeverRecurs(t *testing.T) {
	s := newSession("/w")
	s.ext("notes.search", `{"q":"a"}`, serverDown, false)
	s.ext("notes.search", `{"q":"b"}`, serverDown, false)
	s.ext("tracker.get", `{"id":7}`, "ticket 7: open", true)

	_, external := Split(s.steps, Options{})
	if len(external) != 1 {
		t.Fatalf("kept apart: %+v, want one", external)
	}
	if at, ok := Recurred(external[0].Key, s.steps, -1, Options{}); ok {
		t.Errorf("the external key recurred at step %d", at)
	}
}

// TestExternal_OnlyAnActFailureOfAnExternalToolIsExternal pins the rule to
// the key: the kind and the class, and nothing of the tool's name or of what
// it printed.
func TestExternal_OnlyAnActFailureOfAnExternalToolIsExternal(t *testing.T) {
	ext := ActSig{Class: trace.ActExternal}
	for _, c := range []struct {
		k    Key
		want bool
	}{
		{Key{V: KeyVersion, Kind: ActFailure, Act: ext}, true},
		{Key{V: KeyVersion, Kind: ActFailure, Act: ext, Scope: Scope{Dir: "a"}, FP: "x", FPV: FingerprintVersion}, true},
		{Key{V: KeyVersion, Kind: RetryLoop, Act: ext}, false},
		{Key{V: KeyVersion, Kind: Correction, Act: ext, Detail: "reject"}, false},
		{Key{V: KeyVersion, Kind: ActFailure, Act: ActSig{Class: trace.ActExec, Program: "tool"}}, false},
		{Key{V: KeyVersion, Kind: ActFailure, Act: ActSig{Class: trace.ActOther}}, false},
		{Key{V: KeyVersion, Kind: ActFailure, Act: ActSig{Class: trace.ActFetch}}, false},
	} {
		if got := c.k.External(); got != c.want {
			t.Errorf("External of %+v = %v, want %v", c.k, got, c.want)
		}
	}
}
