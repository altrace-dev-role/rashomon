package steer

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// probeBriefing is a continuity briefing finding as directive.Briefing
// builds it for one quote: the words in the model text, a digest standing
// for them in the record, keyed by key, admitted at SessionStart.
func probeBriefing(t *testing.T, key string) Finding {
	t.Helper()
	const words = "keep the lanterns lit before dusk"
	said := render.ContinuitySaid1Binding{Said1: slot.NewSaid(words, "")}
	msg, err := render.New(pattern.ContinuityBriefing, said)
	if err != nil {
		t.Fatal(err)
	}
	digest := render.ContinuitySaid1Binding{Said1: slot.NewSaidDigest(strings.Repeat("a", 64), len(words), "", 0)}
	rec, err := render.New(pattern.ContinuityBriefing, digest)
	if err != nil {
		t.Fatal(err)
	}
	return Finding{
		Pattern: pattern.ContinuityBriefing, Key: key, MaxLevel: LevelNudge, StopForm: StopFormNone,
		Message: msg, Record: rec, AfterSeq: 1,
	}
}

// compactStart is routerContext at SessionStart after a compaction: no
// prompt yet, and the source compact, whose channel the verified client's
// version opens.
func compactStart(t *testing.T) *Context {
	t.Helper()
	ctx := routerContext(t)
	ctx.Event, ctx.PromptID = EventSessionStart, nil
	ctx.Client.StartSource = "compact"
	return ctx
}

// TestCTX1_ProbeAnswersAsTheBriefingWouldPrint: Probe says yes where the
// briefing would reach the person and no where it would not, and writes no
// line either way. Live, it prints. With consent off or steering off the
// clamp makes it a flag, a systemMessage no channel row gates, so it still
// prints. Under arm off or the holdout, or at level off, the briefing
// reaches no one, though Route may print the holdout notice in its place;
// and no finding is a no. Break: let Probe append the lines it decided, say
// yes under arm off or the holdout, or say no to a clamped flag, and this
// fails.
func TestCTX1_ProbeAnswersAsTheBriefingWouldPrint(t *testing.T) {
	rows := []struct {
		name     string
		arm      Arm
		holdout  bool
		consent  bool
		steerOff bool
		level    Level
		want     bool
	}{
		{"live", ArmLive, false, true, false, LevelNudge, true},
		{"arm off", ArmOff, false, true, false, LevelNudge, false},
		{"the holdout", ArmLive, true, true, false, LevelNudge, false},
		{"no consent", ArmLive, false, false, false, LevelNudge, true},
		{"steering off", ArmLive, false, true, true, LevelNudge, true},
		{"a finding at level off", ArmLive, false, true, false, LevelOff, false},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			ctx := compactStart(t)
			ctx.Arm, ctx.Holdout, ctx.Consent, ctx.SteerOff = row.arm, row.holdout, row.consent, row.steerOff
			brief := probeBriefing(t, "b-1")
			brief.MaxLevel = row.level
			if got := Probe(ctx, []Finding{brief}); got != row.want {
				t.Errorf("Probe = %v, want %v", got, row.want)
			}
			lines, skipped, err := ctx.Store.ReadSteer(ctx.SessionID)
			if err != nil || skipped != 0 || len(lines) != 0 {
				t.Errorf("ReadSteer after Probe: %d lines, %d skipped, %v; want none", len(lines), skipped, err)
			}
		})
	}
	if Probe(compactStart(t), nil) {
		t.Error("Probe of no finding = true, want false")
	}
}

// TestCTX1_ProbeLeavesAnEmptyLogAndGivesNothing: on a session with no steer
// log yet, Probe takes the log's lock as Route does, so it leaves an empty
// log, which reads as no line, and its yes gives nothing away: asked twice,
// it says yes twice, and Route then still delivers the briefing as the
// model's context. Break: let Probe append a line or record the key, or
// answer without taking the log's lock, and this fails.
func TestCTX1_ProbeLeavesAnEmptyLogAndGivesNothing(t *testing.T) {
	ctx := compactStart(t)
	brief := probeBriefing(t, "b-1")
	logPath := filepath.Join(ctx.Store.RunDir(ctx.SessionID), store.FileSteer)
	if _, err := os.Stat(logPath); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Stat before Probe: %v, want no steer log yet", err)
	}
	first, second := Probe(ctx, []Finding{brief}), Probe(ctx, []Finding{brief})
	if !first || !second {
		t.Fatalf("Probe twice = %v, %v; want true both times", first, second)
	}
	info, err := os.Stat(logPath)
	if err != nil {
		t.Fatalf("Stat after Probe: %v, want the empty log Probe leaves", err)
	}
	if info.Size() != 0 {
		t.Fatalf("the log holds %d bytes after Probe, want 0", info.Size())
	}
	if lines := steerLines(t, ctx); len(lines) != 0 {
		t.Fatalf("the log reads as %d lines after Probe, want none", len(lines))
	}
	if out := Route(ctx, []Finding{brief}); out.AdditionalContext != brief.Message.Text() {
		t.Errorf("Route AdditionalContext = %q, want the briefing %q", out.AdditionalContext, brief.Message.Text())
	}
}

// TestCTX1_ProbeSaysNoToAKeyAlreadyGiven: after Route delivers a briefing,
// Probe reads its key from the log under the lock and says no to it, as
// Route would, and yes to a later compaction's key; a note Route gave on
// PostToolUse is a no the same way. No Probe adds to the log. Break: let
// Probe skip the budget count, or append what it decided, and this fails.
func TestCTX1_ProbeSaysNoToAKeyAlreadyGiven(t *testing.T) {
	ctx := compactStart(t)
	given := probeBriefing(t, "b-1")
	if out := Route(ctx, []Finding{given}); out.AdditionalContext != given.Message.Text() {
		t.Fatalf("Route b-1 AdditionalContext = %q, want the briefing", out.AdditionalContext)
	}
	before, _, err := ctx.Store.ReadSteer(ctx.SessionID)
	if err != nil || len(before) != 1 {
		t.Fatalf("ReadSteer after Route: %d lines, %v; want 1", len(before), err)
	}
	if Probe(ctx, []Finding{given}) {
		t.Error("Probe of b-1 after Route gave it = true, want false")
	}
	if !Probe(ctx, []Finding{probeBriefing(t, "b-2")}) {
		t.Error("Probe of b-2 = false, want true: a later compaction's briefing")
	}
	after, _, err := ctx.Store.ReadSteer(ctx.SessionID)
	if err != nil || !slices.EqualFunc(before, after, bytes.Equal) {
		t.Errorf("the log changed under Probe: %d lines before, %d after, %v", len(before), len(after), err)
	}

	tool := routerContext(t)
	note := regressionNote(t, "go test", 5, "a", LevelNudge)
	if out := Route(tool, []Finding{note}); out.AdditionalContext != note.Message.Text() {
		t.Fatalf("Route on PostToolUse AdditionalContext = %q, want the note", out.AdditionalContext)
	}
	held, _, err := tool.Store.ReadSteer(tool.SessionID)
	if err != nil || len(held) != 1 {
		t.Fatalf("ReadSteer after Route on PostToolUse: %d lines, %v; want 1", len(held), err)
	}
	if Probe(tool, []Finding{note}) {
		t.Error("Probe of the note Route gave on PostToolUse = true, want false")
	}
	later, _, err := tool.Store.ReadSteer(tool.SessionID)
	if err != nil || !slices.EqualFunc(held, later, bytes.Equal) {
		t.Errorf("the log changed under Probe on PostToolUse: %d lines before, %d after, %v", len(held), len(later), err)
	}
}
