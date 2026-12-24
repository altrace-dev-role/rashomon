package verify

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// codeCall is the post of a file tool's call on src/a.go with input.
func codeCall(t *testing.T, tool string, input map[string]any) RuleCall {
	t.Helper()
	b, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	return RuleCall{Seq: 3, ToolName: tool, FilePath: "src/a.go", Input: b}
}

func replaced(from, to string) map[string]any {
	return map[string]any{"old_string": from, "new_string": to}
}

// TestEM2_TheCallIsJudgedOnWhatItAdded (card EDITMARKS-WIRE1): an Edit
// counts its new text less its old, a MultiEdit the sum of that over its
// edits, a Write its whole content. More matches than before is a hit and a
// finding; none more is a clean check and raises nothing; an input that
// lacks the tool's text, or is over the cap, leaves neither.
func TestEM2_TheCallIsJudgedOnWhatItAdded(t *testing.T) {
	const hit, clean, unread = "hit", "clean", "unread"
	edits := func(es ...map[string]any) map[string]any { return map[string]any{"edits": es} }
	for _, c := range []struct {
		name, tool string
		input      map[string]any
		want       string
	}{
		{"an edit that adds one", "Edit", replaced("a", "a // TODO"), hit},
		{"an edit that adds a second", "Edit", replaced("TODO", "TODO TODO"), hit},
		{"an edit that moves one", "Edit", replaced("TODO a", "a TODO"), clean},
		{"an edit that takes one out", "Edit", replaced("TODO", "done"), clean},
		{"an edit with none", "Edit", replaced("a", "b"), clean},
		{"an escaped match is decoded", "Edit", replaced("a", "\"\n\tTODO\""), hit},
		{"an edit with no old text", "Edit", map[string]any{"new_string": "TODO"}, hit},
		{"a write that holds one", "Write", map[string]any{"content": "TODO"}, hit},
		{"a write that holds none", "Write", map[string]any{"content": "a"}, clean},
		{"a multi-edit whose last edit adds one", "MultiEdit", edits(replaced("a", "b"), replaced("c", "TODO")), hit},
		{"a multi-edit that moves one", "MultiEdit", edits(replaced("TODO", "a"), replaced("b", "TODO")), clean},
		{"an edit with no new text", "Edit", map[string]any{"old_string": "a"}, unread},
		{"an edit whose old text is a number", "Edit", map[string]any{"old_string": 1, "new_string": "TODO"}, unread},
		{"a write with no content", "Write", map[string]any{"new_string": "TODO"}, unread},
		{"a multi-edit with no edits", "MultiEdit", edits(), unread},
		{"a multi-edit with an unreadable edit", "MultiEdit", edits(replaced("a", "TODO"), map[string]any{"old_string": "a"}), unread},
		{"a notebook edit", "NotebookEdit", map[string]any{"new_source": "TODO"}, unread},
		{"an input over the cap", "Write", map[string]any{"content": "TODO" + strings.Repeat("a", maxCodeScanBytes)}, unread},
	} {
		view := RulesAtCall(ruleSpec(spec.Trusted, noTodo()), codeCall(t, c.tool, c.input), atPost(3), postEvent)
		want := []RuleHit{{RuleID: "spec:no-todo", SourceDigest: testFirstDigest}}
		var hits, checks []RuleHit
		switch c.want {
		case hit:
			hits = want
		case clean:
			checks = want
		}
		if !slices.Equal(view.Hits, hits) || !slices.Equal(view.CodeChecks, checks) || len(view.Findings) != len(hits) || view.Dropped != 0 {
			t.Errorf("%s: hits %+v, checks %+v, %d findings, %d dropped; want %s",
				c.name, view.Hits, view.CodeChecks, len(view.Findings), view.Dropped, c.want)
		}
	}
}

// TestEM2_OnlyACoveredLandedWriteIsRead: the rule's paths, exclude_paths and
// languages (a file extension, in any case) decide which write is read; a
// failed call, a path outside the project and a call that carries no input
// (record scope v4) leave nothing.
func TestEM2_OnlyACoveredLandedWriteIsRead(t *testing.T) {
	for _, c := range []struct {
		name  string
		rule  func(*spec.Rule)
		call  func(*RuleCall)
		event string
		read  bool
	}{
		{"covered", nil, nil, postEvent, true},
		{"its extension", func(r *spec.Rule) { r.Languages = []string{"py", "GO"} }, nil, postEvent, true},
		{"another extension", func(r *spec.Rule) { r.Languages = []string{"py"} }, nil, postEvent, false},
		{"no extension", func(r *spec.Rule) { r.Languages = []string{""} }, func(c *RuleCall) { c.FilePath = "src/Makefile" }, postEvent, false},
		{"another path", nil, func(c *RuleCall) { c.FilePath = "docs/a.go" }, postEvent, false},
		{"an excluded path", func(r *spec.Rule) { r.ExcludePaths = []string{"src/a.go"} }, nil, postEvent, false},
		{"outside the project", nil, func(c *RuleCall) { c.FilePath = "../src/a.go" }, postEvent, false},
		{"a pattern that does not compile", func(r *spec.Rule) { r.Pattern = "(" }, nil, postEvent, false},
		{"no input", nil, func(c *RuleCall) { c.Input = nil }, postEvent, false},
		{"a failed call", nil, nil, string(steer.EventPostToolUseFailure), false},
	} {
		rule := noTodo()
		if c.rule != nil {
			c.rule(&rule)
		}
		call := codeCall(t, "Edit", replaced("a", "TODO"))
		if c.call != nil {
			c.call(&call)
		}
		view := RulesAtCall(ruleSpec(spec.Trusted, rule), call, atPost(3), c.event)
		if read := len(view.Hits) == 1; read != c.read || len(view.CodeChecks) != 0 || len(view.Findings) != len(view.Hits) {
			t.Errorf("%s: hits %+v, checks %+v, %d findings; want read %v", c.name, view.Hits, view.CodeChecks, len(view.Findings), c.read)
		}
	}
}

// TestEM2_TheFindingNamesTheToolAndTheRule: platform-rule/edit, a nudge
// under a trusted rule with its approved form, a flag without it under an
// untrusted one, and no byte of the text, the match or the pattern in the
// view.
func TestEM2_TheFindingNamesTheToolAndTheRule(t *testing.T) {
	rule := noTodo()
	rule.Alternative = "file an issue"
	const line = "rashomon record: this 'Edit' call matched spec rule no-todo."
	for _, c := range []struct {
		trust spec.Trust
		level steer.Level
		more  bool
	}{{spec.Trusted, steer.LevelNudge, true}, {spec.Untrusted, steer.LevelFlag, false}} {
		view := RulesAtCall(ruleSpec(c.trust, rule), codeCall(t, "Edit", replaced("a", "TODO CANARY-c07d42")), atPost(3), postEvent)
		if len(view.Findings) != 1 {
			t.Fatalf("%s: %d findings, want 1", c.trust, len(view.Findings))
		}
		f := view.Findings[0]
		if f.Pattern != pattern.PlatformRule || f.Kind != "edit" || f.MaxLevel != c.level {
			t.Errorf("%s: %s/%s at %v, want platform-rule/edit at %v", c.trust, f.Pattern, f.Kind, f.MaxLevel, c.level)
		}
		text := f.Message.Text()
		if !strings.HasPrefix(text, line) || strings.Contains(text, "file an issue") != c.more {
			t.Errorf("%s: line %q, want %q, the approved form: %v", c.trust, text, line, c.more)
		}
		if all := fmt.Sprintf("%+v %s", view, text); strings.Contains(all, "CANARY") || strings.Contains(all, "TODO") {
			t.Errorf("%s: the view holds the text of the edit: %s", c.trust, all)
		}
	}
}

// checkedOf is the code_checked a post would leave of call n for noTodo.
func checkedOf(t *testing.T, r *store.Run, n int64) store.SpecEvent {
	t.Helper()
	return *store.NewCodeChecked("s1", postEvent, "spec:no-todo", testFirstDigest, landedAt(t, r, n), 0)
}

// TestEM2_TheStopReadsWhatThePostsFound: a hit is a violation at its call,
// though another write went unread; every covered write read and clean is no
// violation; one unread, a Bash write, or a check that does not count (of
// another rule, under another digest of the file, after the point) leaves
// the rule undecided, never clear.
func TestEM2_TheStopReadsWhatThePostsFound(t *testing.T) {
	sp := ruleSpec(spec.Trusted, noTodo())
	two := func() *store.Run { return runOf(t, edit(1, "src/a.go"), edit(2, "src/b.go")) }
	for _, c := range []struct {
		name string
		run  *store.Run
		add  func(r *store.Run) []store.SpecEvent
		want RuleVerdictValue
		bad  []int64
	}{
		{"one hit, one unread", two(), func(r *store.Run) []store.SpecEvent {
			return []store.SpecEvent{hitOf(t, r, 2, "spec:no-todo", testFirstDigest)}
		}, Violation, []int64{2}},
		{"one hit, one clean", two(), func(r *store.Run) []store.SpecEvent {
			return []store.SpecEvent{checkedOf(t, r, 1), hitOf(t, r, 2, "spec:no-todo", testFirstDigest)}
		}, Violation, []int64{2}},
		{"both clean", two(), func(r *store.Run) []store.SpecEvent {
			return []store.SpecEvent{checkedOf(t, r, 1), checkedOf(t, r, 2)}
		}, NoRecordedViolation, nil},
		{"one clean, one unread", two(), func(r *store.Run) []store.SpecEvent {
			return []store.SpecEvent{checkedOf(t, r, 1)}
		}, RuleUnknown, nil},
		{"a clean edit and a Bash write", runOf(t, edit(1, "src/a.go"), bashWrite(2, "src/b.go")), func(r *store.Run) []store.SpecEvent {
			return []store.SpecEvent{checkedOf(t, r, 1)}
		}, RuleUnknown, nil},
		{"a check of another rule", runOf(t, edit(1, "src/a.go")), func(r *store.Run) []store.SpecEvent {
			e := checkedOf(t, r, 1)
			e.RuleID = "spec:other"
			return []store.SpecEvent{e}
		}, RuleUnknown, nil},
		{"a check under another digest", runOf(t, edit(1, "src/a.go")), func(r *store.Run) []store.SpecEvent {
			e := checkedOf(t, r, 1)
			e.SourceDigest = spec.DigestPrefix + "00"
			return []store.SpecEvent{e}
		}, RuleUnknown, nil},
	} {
		c.run.SpecEvents = c.add(c.run)
		snap, _ := specLedgerAt(c.run, sp, stopPoint(c.run))
		var bad []int64
		for _, n := range c.bad {
			bad = append(bad, declOf(c.run, n).Seq)
		}
		v := oneVerdict(t, snap)
		if v.Verdict != c.want || !slices.Equal(v.Seqs, bad) {
			t.Errorf("%s: verdict %+v, want %s citing %v", c.name, v, c.want, bad)
		}
		if unread := v.reason == ReasonContentNotRead; unread != (c.want == RuleUnknown) {
			t.Errorf("%s: reason %q", c.name, v.reason)
		}
	}
	r := runOf(t, edit(1, "src/a.go"))
	e := checkedOf(t, r, 1)
	r.SpecEvents = []store.SpecEvent{e}
	early := Point{Kind: PointStop, Seq: e.LandedSeq - 1, SessionID: "s1"}
	if seen := codeSeenAt(r, e.RuleID, e.SourceDigest, early.Seq); len(seen.clean) != 0 {
		t.Errorf("a check after the point counted: %+v", seen)
	}
}

// TestEM2_AWriteThatDidNotLandIsNotUnread: a file tool's call that failed, was
// interrupted or never ran changed no file, so it leaves the rule as it was; a
// Bash line that failed may have written first, and a record with no outcome
// says nothing of how its call ended, so either leaves the rule undecided.
// Break: count every declared write, or take no outcome for a failure.
func TestEM2_AWriteThatDidNotLandIsNotUnread(t *testing.T) {
	ended := func(outcome string) *store.Run {
		r := runOf(t, edit(1, "src/a.go"))
		r.Executions[0].Outcome = outcome
		return r
	}
	never := runOf(t, edit(1, "src/a.go"))
	neverSeq := never.Executions[0].Seq
	never.Terminals = []store.Terminal{{Seq: neverSeq, ToolUseID: never.Declarations[0].ToolUseID, Outcome: "denied"}}
	never.Executions = nil
	beside := runOf(t, edit(1, "src/a.go"), failedEdit(2, "src/b.go"))
	beside.SpecEvents = []store.SpecEvent{checkedOf(t, beside, 1)}
	failedLine := bashWrite(1, "src/a.go")
	failedLine.outcome = store.ExecFailed
	for _, c := range []struct {
		name string
		run  *store.Run
		want RuleVerdictValue
	}{
		{"landed and unread", runOf(t, edit(1, "src/a.go")), RuleUnknown},
		{"failed", runOf(t, failedEdit(1, "src/a.go")), NoRecordedViolation},
		{"failed, beside a clean one", beside, NoRecordedViolation},
		{"failed, beside an unread one", runOf(t, failedEdit(1, "src/a.go"), edit(2, "src/b.go")), RuleUnknown},
		{"interrupted", ended(store.ExecInterrupted), NoRecordedViolation},
		{"never ran", never, NoRecordedViolation},
		{"no outcome recorded", ended(""), RuleUnknown},
		{"a Bash line that failed", runOf(t, failedLine), RuleUnknown},
	} {
		snap, _ := specLedgerAt(c.run, ruleSpec(spec.Trusted, noTodo()), stopPoint(c.run))
		if v := oneVerdict(t, snap); v.Verdict != c.want {
			t.Errorf("%s: verdict %+v, want %s", c.name, v, c.want)
		}
	}
}

// TestEM2_AFileOfAnotherLanguageIsNotUnread: a write to a file the rule's
// extensions leave out is none of the rule's, so it does not leave the rule
// undecided. A language given by its name covers no file, so the rule may
// match nothing, and that is never read as clear. Break: leave languages out
// of the Stop's reading, or filter on a word that is no extension.
func TestEM2_AFileOfAnotherLanguageIsNotUnread(t *testing.T) {
	for _, c := range []struct {
		name      string
		languages []string
		call      call
		want      RuleVerdictValue
	}{
		{"another extension", []string{"go"}, edit(1, "src/README.md"), NoRecordedViolation},
		{"another extension, with dots", []string{".go", ".proto"}, edit(1, "src/README.md"), NoRecordedViolation},
		{"no extension", []string{"go"}, edit(1, "src/Makefile"), NoRecordedViolation},
		{"its extension", []string{"go"}, edit(1, "src/a.go"), RuleUnknown},
		{"its extension, in capitals", []string{"GO"}, edit(1, "src/a.go"), RuleUnknown},
		{"a Bash write to another", []string{"go"}, bashWrite(1, "src/README.md"), NoRecordedViolation},
		{"a glob", []string{"go"}, bashWrite(1, "src/*.md"), RuleUnknown},
		{"a language's name", []string{"python"}, edit(1, "src/app.py"), RuleUnknown},
		{"a name beside an extension", []string{"go", "python"}, edit(1, "src/app.py"), RuleUnknown},
		{"no languages", nil, edit(1, "src/README.md"), RuleUnknown},
	} {
		rule := noTodo()
		rule.Languages = c.languages
		r := runOf(t, c.call)
		snap, _ := specLedgerAt(r, ruleSpec(spec.Trusted, rule), stopPoint(r))
		if v := oneVerdict(t, snap); v.Verdict != c.want {
			t.Errorf("%s: verdict %+v, want %s", c.name, v, c.want)
		}
	}
}
