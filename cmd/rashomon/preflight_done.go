package main

import (
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// keyDoneUnverified is the finding's key: one per prompt, since the router
// counts a key once a prompt and recap.TakeUnverified lets one through per
// flagged Stop.
const keyDoneUnverified = "last-turn"

// doneFinding is the note that the previous turn's Stop raised the done flag
// (card c4, PF-PG9), a claim-vs-record finding of the frozen kind
// done-unverified, at the nudge level, with no stop form: the card's ceiling
// for the kind is a flag at the Stop and the fact at the next prompt
// (verify/tosteer_card.go). afterSeq is the last record seq the prompt saw.
func doneFinding(afterSeq int64) (steer.Finding, bool) {
	return doneFindingOf(afterSeq, render.ClaimVsRecordDoneUnverifiedBinding{})
}

// doneNaming is doneFinding where gates lists any, the project's gates before
// done as a request's note lists them (intent.DoneGates): the note names them
// after the fact, so the agent reads what would back the claim and not only
// that nothing does. With none to name, or a form the slots refuse, it is
// doneFinding's note.
func doneNaming(afterSeq int64, gates slot.GateRefs) (steer.Finding, bool) {
	if gates.Lists() {
		if f, ok := doneFindingOf(afterSeq, render.ClaimVsRecordDoneUnverifiedGatesBinding{Gates: gates}); ok {
			return f, true
		}
	}
	return doneFinding(afterSeq)
}

// doneFindingOf is the done-unverified finding whose note is binding's.
func doneFindingOf(afterSeq int64, binding any) (steer.Finding, bool) {
	m, err := render.New(pattern.ClaimVsRecord, binding)
	if err != nil {
		return steer.Finding{}, false
	}
	prio, _ := pattern.Priority(pattern.ClaimVsRecord)
	return steer.Finding{Pattern: pattern.ClaimVsRecord, Kind: "done-unverified", Key: keyDoneUnverified, Priority: prio,
		MaxLevel: steer.LevelNudge, StopForm: steer.StopFormNone, Message: m, AfterSeq: afterSeq}, true
}

// withheld reports a context the router would clamp a note to a flag on:
// steering off or no consent. A config.json that does not read is off
// (hook.steerOff), so SteerOff covers it. A flag would print the note's text
// to the person as a second line about a turn whose flag they already saw, so
// the done note is not routed there (it is consumed, not logged); the arm, the
// channel and the budget stay the router's.
func withheld(ctx *steer.Context) bool {
	return ctx.SteerOff || !ctx.Consent
}
