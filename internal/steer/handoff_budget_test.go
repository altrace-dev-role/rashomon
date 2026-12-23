package steer

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

func subtaskNote(t *testing.T, kind, key string, afterSeq int64) Finding {
	t.Helper()
	var (
		m   render.Message
		err error
	)
	if kind == "push" {
		m, err = render.New(pattern.SubtaskGate, render.SubtaskGatePushScriptBinding{
			Script: slot.Path("scripts/check_api_compat.py"),
			Count:  2,
		})
	} else {
		m, err = render.New(pattern.SubtaskGate, render.SubtaskGatePRScriptBinding{
			Script: slot.Path("scripts/check_api_compat.py"),
			Count:  2,
		})
	}
	if err != nil {
		t.Fatal(err)
	}
	p, _ := pattern.Priority(pattern.SubtaskGate)
	return Finding{
		Pattern: pattern.SubtaskGate, Kind: Kind(kind), Key: key,
		Priority: p, MaxLevel: LevelNudge, StopForm: StopFormNone,
		Message: m, AfterSeq: afterSeq,
	}
}

func fillPromptWindow(t *testing.T, ctx *Context) {
	t.Helper()
	ctx.Event = EventPostToolUse
	mustPrint(t, ctx, regressionNote(t, "go test", 10, "r1", LevelNudge))
	mustPrint(t, ctx, staleNote(t, "go test", 11))
	mustPrint(t, ctx, maskedNote(t, "m1", 12))
}

func TestSG1i_HandoffBoundaryDeliversPastWindowCap(t *testing.T) {
	preClient := Client{Version: "2.1.354", Source: VersionSourceEnv, MirrorInBand: true}

	t.Run("pr and push deliver past full window", func(t *testing.T) {
		ctx := routerContext(t)
		ctx.Client = preClient
		fillPromptWindow(t, ctx)

		ctx.Event = EventPreToolUse
		pr := subtaskNote(t, "pr", "pr-1", 13)
		mustPrint(t, ctx, pr)
		push := subtaskNote(t, "push", "push-1", 14)
		mustPrint(t, ctx, push)
	})

	t.Run("duplicate key still suppresses with budget_pattern", func(t *testing.T) {
		ctx := routerContext(t)
		ctx.Client = preClient
		fillPromptWindow(t, ctx)

		ctx.Event = EventPreToolUse
		mustPrint(t, ctx, subtaskNote(t, "pr", "dup-key", 13))
		mustHold(t, ctx, subtaskNote(t, "pr", "dup-key", 14), SuppressedByBudgetPattern)
	})

	t.Run("two pr findings in one batch supersede the second", func(t *testing.T) {
		ctx := routerContext(t)
		ctx.Client = preClient
		fillPromptWindow(t, ctx)

		ctx.Event = EventPreToolUse
		first := subtaskNote(t, "pr", "batch-1", 13)
		second := subtaskNote(t, "pr", "batch-2", 14)
		out := Route(ctx, []Finding{first, second})
		if out.AdditionalContext != first.Message.Text() {
			t.Fatalf("AdditionalContext = %q, want first handoff note", out.AdditionalContext)
		}
		lines := lastLines(t, ctx, 2)
		wantLine(t, lines[0], LineStateDelivered, "", DeliveryDelivered)
		wantLine(t, lines[1], LineStateSuperseded, SuppressedByBudgetBatch, DeliverySuppressedBudget)
	})

	t.Run("commit kind and non-handoff patterns still obey maxNotes", func(t *testing.T) {
		ctx := routerContext(t)
		ctx.Client = preClient
		fillPromptWindow(t, ctx)

		ctx.Event = EventPreToolUse
		mustHold(t, ctx, subtaskNote(t, "commit", "commit-1", 13), SuppressedByBudgetWindow)
		ctx.Event = EventPostToolUse
		mustHold(t, ctx, regressionNote(t, "go vet", 13, "r2", LevelNudge), SuppressedByBudgetWindow)
	})
}
