package episode

import (
	"slices"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// ruleCase is one row of the pin test written from LEARNING.md section 4.4:
// a session that holds one episode of the kind, a step where the kind's
// Opportunity holds and steps where it does not, and a session in which the
// detector emits the key again after the trigger.
type ruleCase struct {
	kind Kind
	// build makes the session and returns the steps that the opportunity
	// holds at and does not hold at, then the trigger step.
	build func(s *session_) (yes, no []int, trigger int)
	// again makes the same mistake twice, for the recurrence row.
	again func(s *session_)
}

const boom = "Error: connection refused to the store"

func deny(s *session_, c trace.CallStep, by trace.Denial) int {
	id := s.call(c)
	return s.result(id, trace.ResultStep{Failed: true, Denied: by})
}

func ruleCases() []ruleCase {
	return []ruleCase{
		{
			kind: ActFailure,
			build: func(s *session_) ([]int, []int, int) {
				fail := s.exec("pytest ./tests/test_api.py", boom, false)
				s.exec("pytest ./tests/test_api.py", "1 passed", true)
				return []int{fail - 1, fail - 1 + 2},
					[]int{s.exec("go test ./tests/x.py", "ok", true) - 1, s.exec("pytest ./other/test_b.py", "ok", true) - 1, fail}, fail - 1
			},
			again: func(s *session_) {
				s.exec("pytest ./tests/test_api.py", boom, false)
				s.exec("pytest ./tests/test_api.py", "1 passed", true)
			},
		},
		{
			kind: CheckRegression,
			build: func(s *session_) ([]int, []int, int) {
				s.exec("cd /w/web && npx jest src/api", jestPass, true)
				e := s.edit("/w/web/src/api/client.ts", "a", "b")
				fail := s.exec("cd /w/web && npx jest src/api", jestFail, false)
				s.edit("/w/web/src/api/client.ts", "b", "c")
				s.exec("cd /w/web && npx jest src/api", jestPass, true)
				return []int{e - 1, fail + 1}, []int{e - 3, s.read("/w/web/src/api/client.ts") - 1, s.edit("/w/web/docs/a.md", "x", "y") - 1}, fail - 1
			},
			again: func(s *session_) {
				s.edit("/w/web/src/api/client.ts", "c", "d")
				s.exec("cd /w/web && npx jest src/api", jestFail, false)
			},
		},
		{
			kind: Correction,
			build: func(s *session_) ([]int, []int, int) {
				c := trace.CallStep{Tool: "edit", Class: trace.ActEdit, Paths: []string{"/w/src/a.go"}}
				first := deny(s, c, trace.DeniedByPerson)
				other := s.edit("/w/docs/x.go", "p", "q")
				same := s.edit("/w/src/b.go", "p", "q")
				return []int{first - 1, same - 1}, []int{other - 1, s.exec("make test", "ok", true) - 1}, first - 1
			},
			again: func(s *session_) {
				deny(s, trace.CallStep{Tool: "edit", Class: trace.ActEdit, Paths: []string{"/w/src/a.go"}}, trace.DeniedByPerson)
			},
		},
		{
			kind: SelfRevert,
			build: func(s *session_) ([]int, []int, int) {
				first := s.edit("/w/src/a.go", "x", "y")
				s.edit("/w/src/a.go", "y", "x")
				in := s.edit("/w/src/b.go", "m", "n")
				return []int{first - 1, in - 1},
					[]int{s.edit("/w/docs/c.go", "m", "n") - 1, s.exec("make", "ok", true) - 1, s.read("/w/src/a.go") - 1}, first - 1
			},
			again: func(s *session_) {
				s.edit("/w/src/a.go", "x", "z")
				s.edit("/w/src/a.go", "z", "x")
			},
		},
		{
			kind: RetryLoop,
			build: func(s *session_) ([]int, []int, int) {
				var fails []int
				for range 3 {
					fails = append(fails, s.exec("curl ./store/ping", boom, false))
				}
				other := s.exec("pytest ./store/test_a.py", boom, false)
				ok := s.exec("curl ./store/ping", "pong", true)
				return []int{fails[0], fails[2]}, []int{fails[0] - 1, other, ok}, fails[0] - 1
			},
			again: func(s *session_) {
				s.exec("curl ./store/ping", "pong", true)
				for range 3 {
					s.exec("curl ./store/ping", boom, false)
				}
			},
		},
	}
}

// keyOf is the first episode of kind in steps.
func keyOf(t *testing.T, steps []trace.Step, kind Kind) Episode {
	t.Helper()
	es := Detect(steps, Options{})
	if got := only(t, es, kind); len(got) > 0 {
		return got[0]
	}
	t.Fatalf("no %s episode in %+v", kind, es)
	return Episode{}
}

func TestKindRule_Opportunity(t *testing.T) {
	for _, c := range ruleCases() {
		t.Run(string(c.kind), func(t *testing.T) {
			s := newSession("/w")
			yes, no, _ := c.build(s)
			k := keyOf(t, s.steps, c.kind).Key
			r, ok := RuleFor(c.kind)
			if !ok || r.Kind() != c.kind {
				t.Fatalf("RuleFor(%s) = %v, %v", c.kind, r, ok)
			}
			views := Views(s.steps, "")
			for _, i := range yes {
				if !r.Opportunity(k, views[i]) {
					t.Errorf("step %d: no opportunity, want one (key %+v)", i, k)
				}
			}
			for _, i := range no {
				if r.Opportunity(k, views[i]) {
					t.Errorf("step %d: opportunity, want none (key %+v)", i, k)
				}
			}
		})
	}
}

func TestKindRule_Recurrence(t *testing.T) {
	for _, c := range ruleCases() {
		t.Run(string(c.kind), func(t *testing.T) {
			once := newSession("/w")
			_, _, trigger := c.build(once)
			k := keyOf(t, once.steps, c.kind).Key
			if at, ok := Recurred(k, once.steps, trigger, Options{}); ok {
				t.Errorf("a session that made the mistake once recurred at %d", at)
			}
			twice := newSession("/w")
			_, _, trigger = c.build(twice)
			c.again(twice)
			at, ok := Recurred(k, twice.steps, trigger, Options{})
			if !ok || at <= trigger {
				t.Errorf("Recurred = %d, %v; want a step after the trigger %d", at, ok, trigger)
			}
			// The same mistake before the trigger is not a recurrence.
			if _, ok := Recurred(k, twice.steps, len(twice.steps), Options{}); ok {
				t.Error("a mistake before the trigger counted")
			}
		})
	}
}

// TestKindRule_ScopeAndAct pins the two phrases of section 4.4: "an act
// matching K.Act" is the same class, program and verb; "in K.Scope" is a path
// under K.Scope.Dir with extension K.Scope.Ext, the zero scope being the
// whole repository.
func TestKindRule_ScopeAndAct(t *testing.T) {
	s := newSession("/w")
	a := s.exec("make test", "ok", true)
	b := s.exec("make build", "ok", true)
	e := s.edit("/w/src/a.go", "x", "y")
	f := s.edit("/w/src/a.txt", "x", "y")
	views := Views(s.steps, "")
	r, _ := RuleFor(Correction)
	k := Key{V: KeyVersion, Kind: Correction, Act: ActSig{Class: trace.ActExec, Program: "make", Verb: "test"}}
	if !r.Opportunity(k, views[a-1]) || r.Opportunity(k, views[b-1]) {
		t.Error("an act matches on class, program and verb")
	}
	k = Key{V: KeyVersion, Kind: Correction, Act: ActSig{Class: trace.ActEdit}, Scope: Scope{Dir: "src", Ext: ".go"}}
	if !r.Opportunity(k, views[e-1]) || r.Opportunity(k, views[f-1]) {
		t.Error("a scope holds a path under its directory with its extension")
	}
}

func TestRegistry(t *testing.T) {
	for _, k := range []Kind{ActFailure, CheckRegression, Correction, SelfRevert, RetryLoop} {
		if r, ok := RuleFor(k); !ok || r.Kind() != k {
			t.Errorf("RuleFor(%s) = %v, %v", k, r, ok)
		}
	}
	if _, ok := RuleFor("unbacked_claim"); ok {
		t.Error("unbacked_claim registers with trace/record, not here")
	}
	custom := stubRule{Kind("stub_kind_" + strconv.Itoa(int(stubSeq.Add(1))))}
	Register(custom)
	if r, ok := RuleFor(custom.Kind()); !ok || r != KindRule(custom) {
		t.Errorf("a registered rule is not found: %v, %v", r, ok)
	}
	for _, r := range []KindRule{custom, stubRule{ActFailure}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Register(%s) twice or over a built-in did not panic", r.Kind())
				}
			}()
			Register(r)
		}()
	}
	if got := Kinds(); !slices.Contains(got, custom.Kind()) || len(got) < 6 {
		t.Errorf("Kinds() = %v", got)
	}
}

// stubSeq gives each run of TestRegistry a kind of its own: the registry is
// process-wide, and a second run (-count=3) must not meet the first one's.
var stubSeq atomic.Int32

type stubRule struct{ k Kind }

func (r stubRule) Kind() Kind                   { return r.k }
func (stubRule) Opportunity(Key, StepView) bool { return false }
