package acceptance

// OF1: the project's own test command failed in the turn and a run of the
// same runner with other words passed after it (go test -count=1 ./pkg/...
// after go test ./... failed). The gate reads red from the failed run, so the
// Stop line opens with the done flag and never says verified; before this card
// the narrower pass made the row green. The calls go through the shipped hook
// and post as Claude Code sends them: a failed run is a PostToolUseFailure
// with error "Exit code 1" (GB1d), a trusted spec declares the gate.

import (
	"strconv"
	"strings"
	"testing"
)

// of1Call is one call of a session: an edit of internal/a.go, or a Bash line
// that passed or exited 1.
type of1Call struct{ kind, line string }

func of1Edit() of1Call            { return of1Call{kind: "edit"} }
func of1Ok(line string) of1Call   { return of1Call{"ok", line} }
func of1Fail(line string) of1Call { return of1Call{"fail", line} }

// of1Stop is the Stop line of a session in a project whose trusted spec is
// doc, the calls made in order.
func of1Stop(t *testing.T, doc string, calls ...of1Call) string {
	t.Helper()
	e := newSteerEnv(t)
	dir, path := dghProject(t, doc)
	e.trust(path)
	for i, c := range calls {
		id := "toolu_o" + strconv.Itoa(i)
		switch c.kind {
		case "edit":
			e.dghCall(dir, id, "Edit", dghEdit(dir))
		case "fail":
			e.dghFailedCall(dir, id, "Bash", map[string]any{"command": c.line}, 1)
		default:
			e.dghCall(dir, id, "Bash", map[string]any{"command": c.line})
		}
	}
	got := e.dghStop(dir)
	t.Logf("Stop line: %q", got)
	return got
}

// of1Red fails t unless got is the red line: opened by the done flag, which
// states that 'unit' exited 1 after the last edit, with the turn's one recorded
// failure under it, and no word that the gate was verified or passed. No width
// is asked: the done flag's first line prints whole, 107 columns here, as the
// red line does in 1.2 (TestGB1d asks none), so gb1Columns would fail it.
func of1Red(t *testing.T, got string) {
	t.Helper()
	if !strings.HasPrefix(got, doneFlagLead) || !endPart(got, "1 recorded failure.") {
		t.Errorf("Stop line %q, want it opened by the done flag with the turn's one recorded failure", got)
	}
	if !strings.Contains(got, "'unit' exited 1 after the last edit") {
		t.Errorf("Stop line %q, want it to state that 'unit' exited 1 after the last edit", got)
	}
	if strings.Contains(got, "verified") || strings.Contains(got, "other arguments and passed") {
		t.Errorf("Stop line %q says the gate was verified or passed, want the failed run of its own command to stand", got)
	}
}

const of1Go = `["go", "test", "./..."]`

// TestOF2a_ANarrowerPassAfterTheOwnFailureIsNotVerified: an edit, the gate's
// own command exiting 1, then a run of its runner with other words passing.
// One row for each runner kind the declared gates bind (GB1a): the line is the
// red one. Before this card the last run's pass made it "verified - 'unit' ran
// with other arguments and passed."
// Break: drop the call to ownRed in the declared gate's state, or read the
// rebuilt row where it is not red.
func TestOF2a_ANarrowerPassAfterTheOwnFailureIsNotVerified(t *testing.T) {
	for _, c := range []struct{ name, argv, own, narrow string }{
		{"go test", of1Go, "go test ./...", "go test -count=1 ./pkg/..."},
		{"npm test", `["npm", "test"]`, "npm test", "npm test -- --watch=false"},
		{"pytest", `["pytest"]`, "pytest", "pytest -q tests/test_a.py"},
		{"cargo test", `["cargo", "test"]`, "cargo test", "cargo test --lib"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := gb1Spec([4]string{"unit", "test", c.argv, ""})
			of1Red(t, of1Stop(t, doc, of1Edit(), of1Fail(c.own), of1Ok(c.narrow)))
		})
	}
}

// TestOF2b_ReadOnlyCallsBetweenTheRunsKeepItRed: real sessions read between
// the failed run and the narrower pass. None of cat, grep, git diff and git
// status is an unnamed write (shape's mayWrite reads no writer word, redirect
// or substitution in them), so the rule stands; one that counted as a write
// would make the gate read as before, with no sign, and its row here would
// name it. Each call is a session of its own, then all four in one.
// Break: count a read-only call as an unnamed write.
func TestOF2b_ReadOnlyCallsBetweenTheRunsKeepItRed(t *testing.T) {
	doc := gb1Spec([4]string{"unit", "test", of1Go, ""})
	reads := []string{"cat internal/a.go", "grep -rn Foo internal", "git diff", "git status"}
	for _, line := range reads {
		t.Run(line, func(t *testing.T) {
			of1Red(t, of1Stop(t, doc, of1Edit(), of1Fail("go test ./..."), of1Ok(line), of1Ok("go test -count=1 ./pkg/...")))
		})
	}
	t.Run("all four in one session", func(t *testing.T) {
		calls := []of1Call{of1Edit(), of1Fail("go test ./...")}
		for _, line := range reads {
			calls = append(calls, of1Ok(line))
		}
		of1Red(t, of1Stop(t, doc, append(calls, of1Ok("go test -count=1 ./pkg/..."))...))
	})
}

// TestOF2c_AnEarlierPassDoesNotBringVerifiedBack: the own command passed, an
// edit followed, the own command failed, a narrower run passed. The earlier
// pass is the red row's last green, and the whole line is printed: it is the
// red line, with no "verified" from that pass.
// Break: build the rebuilt row so that it keeps the earlier pass as its last
// run, or print a gate with a last green as verified.
func TestOF2c_AnEarlierPassDoesNotBringVerifiedBack(t *testing.T) {
	doc := gb1Spec([4]string{"unit", "test", of1Go, ""})
	of1Red(t, of1Stop(t, doc, of1Ok("go test ./..."), of1Edit(), of1Fail("go test ./..."), of1Ok("go test -count=1 ./pkg/...")))
}

// TestOF2d_TheOwnCommandPassingFirstStaysVerified: the control. The own
// command passed and a narrower run passed after it: the line is verified and
// names no failure, as before this card.
// Break: rebuild the row for any run before the last, whatever it read.
func TestOF2d_TheOwnCommandPassingFirstStaysVerified(t *testing.T) {
	doc := gb1Spec([4]string{"unit", "test", of1Go, ""})
	got := of1Stop(t, doc, of1Edit(), of1Ok("go test ./..."), of1Ok("go test -count=1 ./pkg/..."))
	if !strings.Contains(got, "verified") || strings.Contains(got, "exited 1") || strings.Contains(got, "recorded failure") {
		t.Errorf("Stop line %q, want a verified line with no failure", got)
	}
}
