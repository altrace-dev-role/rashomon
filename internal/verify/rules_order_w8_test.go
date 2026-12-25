package verify

import (
	"encoding/json"
	"maps"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestW8_AnAfterThatHidesItsStatusIsNotAGreenAfter (PG8-1): an After whose
// line hides the runner's status leaves an after_hit with exit 0 in the
// foreground and maybe false, since PostToolUse reads the line's status, a
// pipe's last stage's, a `|| true`'s or a later echo's. The judge reads the
// call's own records beside the hit: where they say the line hid the status
// (status_masked), the hit is a maybe one, the Then after it reads unknown
// and the post raises nothing. Premise: the same After bare is met, each
// line is one shape reads as hiding its status, and the hit is the one a
// post left before it read the line's own hiding (afterMatch): certain.
// Break: read the hit's maybe alone, which read each row met.
func TestW8_AnAfterThatHidesItsStatusIsNotAGreenAfter(t *testing.T) {
	sp := ruleSpec(spec.Trusted, testFirst())
	const then = "git push origin main"
	plain := ordered(t, shc(1, "go test ./..."), shc(2, then))
	if v := oneVerdict(t, Evaluate(plain, nil, sp, stopPoint(plain), time.Time{})); v.Verdict != NoRecordedViolation {
		t.Fatalf("premise: a bare green After before the Then: %+v, want no_recorded_violation", v)
	}
	for _, line := range []string{"go test ./... | tail -5", "go test ./... || true", "go test ./...; echo done", "go test ./... &"} {
		t.Run(line, func(t *testing.T) {
			in, err := json.Marshal(map[string]string{"command": line})
			if err != nil {
				t.Fatal(err)
			}
			if s := shape.Derive("Bash", in, []byte("key")); !shape.StatusHidden(s.StatusMasked) {
				t.Fatalf("premise: shape reads status_masked %v for the line, want test", s.StatusMasked)
			}
			after := shc(1, line)
			after.class, after.masked = shape.VerbPackage, shape.MaskedTest
			r := ordered(t, after, shc(2, then))
			if len(r.AfterHits) != 1 || r.AfterHits[0].Maybe || r.AfterHits[0].ExitCode == nil || *r.AfterHits[0].ExitCode != 0 || !r.AfterHits[0].Foreground {
				t.Fatalf("premise: the post's hit %+v, want one with exit 0, foreground and maybe false", r.AfterHits)
			}
			// No line given: the call's own records alone say it.
			hits := afterHits(r, nil, nil, "spec:test-first", testFirstDigest, r.LastSeq())
			if len(hits) != 1 || !hits[0].maybe {
				t.Errorf("the judge's hits %+v, want one maybe hit", hits)
			}
			snap, obs := specLedgerAt(r, sp, stopPoint(r))
			if v := oneVerdict(t, snap); v.Verdict != RuleUnknown || len(v.Seqs) != 0 {
				t.Errorf("verdict %+v, want unknown", v)
			}
			if rows := specRows(obs); len(rows) != 1 || rows[0].State != ObligationUnknown {
				t.Errorf("rows %+v, want one unknown", rows)
			}
			if v := RulesAtCall(sp, orderCall(t, r, 2, then), atPost(landedAt(t, r, 2)), postEvent); len(v.Findings) != 0 {
				t.Errorf("the post raised %+v, want nothing", v.Findings)
			}
		})
	}
	// A hit whose landed seq is no execution's: no record says how its line
	// ended, so it is a maybe hit too.
	lost := ordered(t, shc(1, "go test ./..."), shc(2, then))
	lost.AfterHits[0].LandedSeq = 1 // a declaration's seq, no execution's
	if v := oneVerdict(t, Evaluate(lost, nil, sp, stopPoint(lost), time.Time{})); v.Verdict == NoRecordedViolation {
		t.Errorf("a hit landed at no execution: %+v, want it to qualify nothing for certain", v)
	}
}

// TestW8_AnAfterThatIsNoRunnerHidesItsStatusTheSame: an After shape names no
// runner on (a project's own script, terraform plan) leaves no status_masked,
// so the call's records say nothing of a line that hides its status, and the
// exit 0 of `./scripts/check.sh || true` qualified the Then as a green After.
// The line itself says it: the post's hit is a maybe one where a pipe, a
// `||`, a `;` or a `&` stands after the After, or a `||` before it may have
// skipped it, and the judge reads a hit an
// earlier post left certain as maybe from the call's recorded line, so the
// Then reads unknown. A line that ends with the After's own status, `&&`
// before or after it, stays a green After. Premise: shape reads no hidden
// status on any row. Break: read the hit's maybe from lineMatch and
// status_masked alone, which read each hiding row met.
func TestW8_AnAfterThatIsNoRunnerHidesItsStatusTheSame(t *testing.T) {
	const then = "git push origin main"
	script, plan := []string{"./scripts/check.sh"}, []string{"terraform", "plan"}
	zero := 0
	for _, c := range []struct {
		line  string
		after []string
		hides bool
	}{
		{"./scripts/check.sh", script, false},
		{"./scripts/check.sh || true", script, true},
		{"./scripts/check.sh | tee log", script, true},
		{"./scripts/check.sh; echo done", script, true},
		{"./scripts/check.sh\necho done", script, true},
		{"./scripts/check.sh &", script, true},
		{"./scripts/check.sh && echo ok || true", script, true},
		{"test -f .skip || ./scripts/check.sh", script, true},
		{"test -f .skip || { cd infra && terraform plan; }", plan, true},
		{"test -d out || mkdir out; ./scripts/check.sh", script, false},
		{"terraform plan | tee log", plan, true},
		{"terraform plan -out tf.plan 2>&1 | tail -20", plan, true},
		{"terraform plan", plan, false},
		{"cd infra && terraform plan", plan, false},
		{"./scripts/check.sh && echo ok", script, false},
		{"./scripts/check.sh;", script, false},
		{"./scripts/check.sh | tee log; ./scripts/check.sh", script, false},
	} {
		t.Run(c.line, func(t *testing.T) {
			rule := testFirst()
			rule.After = &spec.CommandMatch{Argv: c.after}
			sp := ruleSpec(spec.Trusted, rule)
			in, err := json.Marshal(map[string]string{"command": c.line})
			if err != nil {
				t.Fatal(err)
			}
			if s := shape.Derive("Bash", in, []byte("key")); shape.StatusHidden(s.StatusMasked) {
				t.Fatalf("premise: shape reads status_masked %v for the line, want none hidden", *s.StatusMasked)
			}
			r := ordered(t, shc(1, c.line), shc(2, then))
			if len(r.AfterHits) != 0 {
				t.Fatalf("premise: hits %+v, want none before the post's", r.AfterHits)
			}
			// The post, from the call alone.
			v := RulesAtCall(sp, orderCall(t, r, 1, c.line), atPost(landedAt(t, r, 1)), postEvent)
			if len(v.AfterHits) != 1 || v.AfterHits[0].Maybe != c.hides {
				t.Fatalf("the post's hits %+v, want one with maybe %v", v.AfterHits, c.hides)
			}
			// The judge, over the hit a post before this read left: certain.
			r.AfterHits = append(r.AfterHits, *store.NewAfterHit("s1", postEvent, "spec:test-first", testFirstDigest,
				landedAt(t, r, 1), &zero, true, "d:repo", false, 0))
			want, state := NoRecordedViolation, ObligationMet
			if c.hides {
				want, state = RuleUnknown, ObligationUnknown
			}
			snap, obs := specLedgerAt(r, sp, stopPoint(r))
			if got := oneVerdict(t, snap); got.Verdict != want || len(got.Seqs) != 0 {
				t.Errorf("verdict %+v, want %s", got, want)
			}
			if rows := specRows(obs); len(rows) != 1 || rows[0].State != state {
				t.Errorf("rows %+v, want one %s", rows, state)
			}
			if v := RulesAtCall(sp, orderCall(t, r, 2, then), atPost(landedAt(t, r, 2)), postEvent); len(v.Findings) != 0 {
				t.Errorf("the post raised %+v, want nothing", v.Findings)
			}
		})
	}
}

// TestW8_AKnownFailedAfterIsNoEvenAsAMaybeHit (PG8-6): a maybe hit whose call
// is known to have ended with an exit that is not 0 qualifies nothing, as a
// certain hit that failed does: the Then after it is a violation, not
// unknown. A maybe hit that exited 0, and one with no stated exit, still
// read as before (unknown, and no). Break: read maybe ahead of the exit.
func TestW8_AKnownFailedAfterIsNoEvenAsAMaybeHit(t *testing.T) {
	zero, one := 0, 1
	then := &ruleLine{seq: 9, cwd: "d:repo"}
	for _, c := range []struct {
		name string
		hit  afterHit
		want tri
	}{
		{"maybe, exit 1", afterHit{exit: &one, fg: true, cwd: "d:repo", maybe: true}, triNo},
		{"maybe, exit 0", afterHit{exit: &zero, fg: true, cwd: "d:repo", maybe: true}, triMaybe},
		{"maybe, no exit stated", afterHit{fg: true, cwd: "d:repo", maybe: true}, triMaybe},
		{"certain, exit 1", afterHit{exit: &one, fg: true, cwd: "d:repo"}, triNo},
		{"certain, exit 0", afterHit{exit: &zero, fg: true, cwd: "d:repo"}, triYes},
		{"certain, in the background", afterHit{exit: &zero, cwd: "d:repo"}, triNo},
	} {
		if got := afterRan(&c.hit, then); got != c.want {
			t.Errorf("%s: afterRan %v, want %v", c.name, got, c.want)
		}
	}
	sp := ruleSpec(spec.Trusted, testFirst())
	failed := shc(1, "bash -c 'go test ./...'")
	failed.outcome, failed.exit = store.ExecFailed, 1
	r := ordered(t, failed, shc(2, "git push origin main"))
	if len(r.AfterHits) != 1 || !r.AfterHits[0].Maybe {
		t.Fatalf("premise: hits %+v, want one maybe hit", r.AfterHits)
	}
	if v := oneVerdict(t, Evaluate(r, nil, sp, stopPoint(r), time.Time{})); v.Verdict != Violation || len(v.Seqs) != 1 {
		t.Errorf("a maybe After that exited 1, then the Then: %+v, want one violation", v)
	}
}

// TestW8_AnAfterThatLandedPastTheThenIsNoGreenAfter (PG8-2): hits are placed
// by their call's declaration, so an After declared before the Then whose
// execution landed after the Then was declared sat ahead of it and qualified
// it. The two ran together (parallel calls; internal/hook's order tests pin
// the interleave), and the record cannot say the After had ended when the
// Then began: the Then reads unknown. Premise: the same two calls in turn
// are met. Break: order the hit by its declaration alone, which read met.
func TestW8_AnAfterThatLandedPastTheThenIsNoGreenAfter(t *testing.T) {
	sp := ruleSpec(spec.Trusted, testFirst())
	r := ordered(t, shc(1, "go test ./..."), shc(2, "git push origin main"))
	if v := oneVerdict(t, Evaluate(r, nil, sp, stopPoint(r), time.Time{})); v.Verdict != NoRecordedViolation {
		t.Fatalf("premise: the calls in turn: %+v, want no_recorded_violation", v)
	}
	// The After's execution lands last, past the Then's declaration and
	// execution, and its hit names that seq.
	late := r.LastSeq() + 1
	for i := range r.Executions {
		if r.Executions[i].ToolUseID == callID(1) {
			r.Executions[i].Seq = &late
		}
	}
	r.AfterHits[0].LandedSeq = late
	hits := afterHits(r, testFirst().After, ruleLines(r, pickExecutions(r), late), "spec:test-first", testFirstDigest, late)
	if len(hits) != 1 || hits[0].seq != declOf(r, 1).Seq || hits[0].landed != late || hits[0].maybe {
		t.Fatalf("premise: hits %+v, want one certain hit at the After's declaration, landed at %d", hits, late)
	}
	snap, obs := specLedgerAt(r, sp, stopPoint(r))
	if v := oneVerdict(t, snap); v.Verdict != RuleUnknown || len(v.Seqs) != 0 {
		t.Errorf("verdict %+v, want unknown", v)
	}
	if rows := specRows(obs); len(rows) != 1 || rows[0].State != ObligationUnknown {
		t.Errorf("rows %+v, want one unknown", rows)
	}
}

// TestW8_AThenCheckLandedAtNoExecutionIsDropped (PG8-8): a then_check is
// placed at its call's declaration through the execution its landed seq
// names. One whose landed seq is no execution's was kept under that raw
// number, where it answered for whichever call was declared there; it is
// dropped, and a call with no check reads maybe. Premise: a check landed at
// an execution is placed at its declaration.
func TestW8_AThenCheckLandedAtNoExecutionIsDropped(t *testing.T) {
	seq := func(n int64) *int64 { return &n }
	run := &store.Run{
		Declarations: []store.Declaration{{Seq: 1, ToolUseID: "a"}, {Seq: 3, ToolUseID: "b"}},
		Executions:   []store.Execution{{Seq: seq(2), ToolUseID: "a"}, {Seq: seq(4), ToolUseID: "b"}, {Seq: seq(5), ToolUseID: "gone"}},
		ThenChecks: []store.ThenCheck{
			{RuleID: "spec:r", SourceDigest: "d1", LandedSeq: 2, Then: store.ThenNo},
			// 3 is b's declaration, no execution's: kept raw, it said b's line
			// runs no Then. 999 is nothing's, and 5 an execution with no
			// declaration.
			{RuleID: "spec:r", SourceDigest: "d1", LandedSeq: 3, Then: store.ThenNo},
			{RuleID: "spec:r", SourceDigest: "d1", LandedSeq: 999, Then: store.ThenYes},
			{RuleID: "spec:r", SourceDigest: "d1", LandedSeq: 5, Then: store.ThenYes},
		},
	}
	got := thenChecks(run, "spec:r", "d1", 1000)
	if want := map[int64]tri{1: triNo}; !maps.Equal(got, want) {
		t.Errorf("checks %v, want %v: the check landed at an execution, and none of the three landed at no call", got, want)
	}
}
