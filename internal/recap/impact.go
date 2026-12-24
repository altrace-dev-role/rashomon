package recap

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/altrace-dev-role/rashomon/internal/jsonscan"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The session's impact (card REPORT1a, D162: evidence, never a score). One
// derivation feeds both places a person reads it, the AutoSteer clause on the
// Stop line and the report's autosteer block, so the two cannot disagree.
// Every number is the length of a list of records with their seqs beside
// them, and nothing is estimated: a finding is resolved only by a later green
// run of the gate its line names, and a row the record cannot settle is
// unknown, never met.

// NoteRef is one note delivered to the agent: the steer line's id, its
// pattern, the event that carried it, the prompt it went with (empty with
// none) and the seq the line was decided after. Learned, LearnedUnnamed and
// Declared are the lessons it carried, apart by origin (learn.Carried): the
// approved learned lessons by id, whether a learned-fact line named none,
// and the ids of the lessons declared in the repository's graph brief.
type NoteRef struct {
	ID, Pattern, Event, PromptID string
	Seq                          int64
	Learned                      []string
	LearnedUnnamed               bool
	Declared                     []string
}

// FindingState is whether a later green run of a finding's gate resolved it.
type FindingState string

const (
	// FindingResolved: the gate the line names has a green run after Seq.
	FindingResolved FindingState = "resolved"
	// FindingOpen: the line names a gate and no green run of it after Seq
	// settles it: none of its runs after Seq is green, or one was and the
	// gate is stale now or held by a write after it (FindingCause).
	FindingOpen FindingState = "open"
	// FindingUnchecked: the line names no gate, so no run can settle it.
	FindingUnchecked FindingState = "unchecked"
)

// FindingCause is why an open finding whose gate had a green run after it is
// not resolved; "" for every other finding.
type FindingCause string

const (
	// CauseHeld: the gate is green after Seq, but a call after that green run
	// may have written files nothing cleared (UnnamedAfterGreen).
	CauseHeld FindingCause = "held"
	// CauseStale: the gate was green after Seq and is stale now: a file
	// changed after that green run.
	CauseStale FindingCause = "stale"
)

// FindingRef is one finding a steer line raised. Seq is the line's last
// evidence seq (its after_seq with none); ResolvedBy is the seq of the green
// run that resolved it, 0 unless the state is resolved. Cause is why an open
// finding's later green run did not settle it, and GreenSeq that run's seq;
// "" and 0 unless the finding is open with a cause. Event is the hook event
// that carried the line (MistakesOf reads it).
type FindingRef struct {
	ID, Pattern, Gate, Event string
	Seq, ResolvedBy          int64
	State                    FindingState
	Cause                    FindingCause
	GreenSeq                 int64
}

// CheckRef is one expected evidence row of the task at the Stop: its kind,
// its state, the gate that settles it ("" with none) and the seq of that
// gate's last green run (0 with none).
type CheckRef struct {
	Kind, Gate, Reason string
	State              verify.ObligationState
	Seq                int64
}

// UnknownRef is something the record cannot settle: a masked run (Seq its
// call) or an expected row with no readable state (Seq 0).
type UnknownRef struct {
	Kind string
	Seq  int64
}

// The Kind of an UnknownRef.
const (
	UnknownMasked = "masked run"
	UnknownCheck  = "check"
)

// LessonCounts is the project's lesson ledger by tier. Read is false when
// no ledger was opened, which is unknown and never zero; Approved is the
// proven and the probation tiers a person approved in this build, and
// Proposed every lesson that awaits approval (lessonCounts).
type LessonCounts struct {
	Read                        bool
	Approved, Proposed, Demoted int
}

// Impact is what the record shows of the session's AutoSteer notes.
type Impact struct {
	Delivered []NoteRef
	Findings  []FindingRef
	Checks    []CheckRef
	Lessons   LessonCounts
	Unknown   []UnknownRef
}

// Resolved is the findings a later green run resolved.
func (im Impact) Resolved() []FindingRef {
	return slices.DeleteFunc(slices.Clone(im.Findings), func(f FindingRef) bool { return f.State != FindingResolved })
}

// Met is how many checks are met, and Unknown how many are unknown.
func (im Impact) Met() (met, unknown int) {
	for _, c := range im.Checks {
		switch c.State {
		case verify.ObligationMet:
			met++
		case verify.ObligationUnknown:
			unknown++
		}
	}
	return met, unknown
}

// Empty is whether there is nothing to print: no note, finding, check or
// unknown.
func (im Impact) Empty() bool {
	return len(im.Delivered)+len(im.Findings)+len(im.Checks)+len(im.Unknown) == 0
}

// Fingerprint is the counts as one string: the Stop line prints its clause
// only when this differs from the one printed last (recap.json keeps it).
func (im Impact) Fingerprint() string {
	met, unknown := im.Met()
	return "d" + strconv.Itoa(len(im.Delivered)) + "f" + strconv.Itoa(len(im.Findings)) +
		"r" + strconv.Itoa(len(im.Resolved())) + "c" + strconv.Itoa(met) + "/" + strconv.Itoa(len(im.Checks)) +
		"u" + strconv.Itoa(unknown+len(im.Unknown))
}

// findingPatterns are the patterns whose lines are findings: a claim the
// record contradicts, a gate that failed or went stale, a rule the session
// broke. A briefing, a preflight or a known fix is a note and no finding. A
// function with sync.Once and never built at init (RES-2).
func findingPatterns() map[string]bool {
	findingPatternsOnce.Do(func() {
		findingPatternsOnce.v = map[string]bool{}
		for _, p := range []pattern.ID{pattern.RegressionLocation, pattern.SubtaskGate, pattern.ClaimVsRecord,
			pattern.MaskedStatus, pattern.OrderingRule, pattern.IdenticalRetry, pattern.StaleEvidence, pattern.Integrity} {
			findingPatternsOnce.v[string(p)] = true
		}
	})
	return findingPatternsOnce.v
}

var findingPatternsOnce struct {
	sync.Once
	v map[string]bool
}

// lineKeys is the KeySet one steer line is read with for the impact.
func lineKeys() *jsonscan.KeySet {
	lineKeysOnce.Do(func() {
		lineKeysOnce.v = jsonscan.NewKeySet("id", "state", "prompt_id", "event", "pattern", "model_text",
			"after_seq", "evidence_seqs", "slots", "key", "user_text")
	})
	return lineKeysOnce.v
}

var lineKeysOnce struct {
	sync.Once
	v *jsonscan.KeySet
}

const (
	lkID = iota
	lkState
	lkPrompt
	lkEvent
	lkPattern
	lkModelText
	lkAfter
	lkEvidence
	lkSlots
	lkKey
	lkUserText
	lkCount
)

// ImpactOf is the session's impact from the Stop view v, the session's
// steer lines and, when a ledger opened, its lessons. A finding is resolved
// when the gate its line names has a green run after the finding's seq (v's
// gates, LastGreen); checks are v.Expected's rows; unknown is the masked-
// status findings and the expected rows with no readable state. A line that
// does not read is passed over, and a line seen twice counts once.
func ImpactOf(v verify.StopView, lines [][]byte, ls *learn.Ledger) Impact {
	var im Impact
	seen := map[string]bool{}
	var out [lkCount]jsonscan.Span
	for _, b := range lines {
		if jsonscan.Top(b, lineKeys(), out[:]) != nil || text(b, out[lkState]) != string(steer.LineStateDelivered) {
			continue
		}
		id, pat := text(b, out[lkID]), text(b, out[lkPattern])
		if id != "" && seen[id] {
			continue
		}
		seen[id] = true
		after := number(b, out[lkAfter])
		if text(b, out[lkModelText]) != "" {
			n := NoteRef{ID: id, Pattern: pat, Event: text(b, out[lkEvent]), PromptID: text(b, out[lkPrompt]), Seq: after}
			n.Learned, n.LearnedUnnamed, n.Declared = learn.Carried(b, pat, text(b, out[lkKey]), out[lkSlots])
			im.Delivered = append(im.Delivered, n)
		}
		if !findingPatterns()[pat] {
			continue
		}
		f := findingOf(v, b, out[:], id, pat)
		im.Findings = append(im.Findings, f)
		if pat == string(pattern.MaskedStatus) {
			im.Unknown = append(im.Unknown, UnknownRef{Kind: UnknownMasked, Seq: f.Seq})
		}
	}
	for _, e := range v.Expected {
		c := CheckRef{Kind: e.Kind, Gate: e.Gate, Reason: e.Reason, State: e.State}
		for _, g := range v.Snap.Gates {
			if g.Gate == e.Gate && e.State == verify.ObligationMet && g.LastGreen != nil {
				c.Seq = g.LastGreen.Seq
			}
		}
		im.Checks = append(im.Checks, c)
		if e.State == verify.ObligationUnknown {
			im.Unknown = append(im.Unknown, UnknownRef{Kind: UnknownCheck})
		}
	}
	if ls != nil {
		im.Lessons = lessonCounts(ls.Lessons())
	}
	return im
}

// LinesThrough is lines less each one decided after seq, its after_seq past
// it: the steer lines a Stop at seq could have counted. A reader that replays
// a Stop some time later (the session report) holds the session's whole log,
// and a line a later prompt or call left there is none of that Stop's: its
// gates were read before the line, so no run of theirs can settle it, and it
// would count as a finding left open at a Stop that never saw it (ImpactOf,
// MistakesOf). A line at seq itself is the Stop's own, decided at its point
// (verify's AfterSeq). One that does not read, or holds no after_seq, stays:
// the two readers pass it over or place it as they did.
func LinesThrough(lines [][]byte, seq int64) [][]byte {
	kept := make([][]byte, 0, len(lines))
	var out [lkCount]jsonscan.Span
	for _, b := range lines {
		if jsonscan.Top(b, lineKeys(), out[:]) == nil && number(b, out[lkAfter]) > seq {
			continue
		}
		kept = append(kept, b)
	}
	return kept
}

// findingOf is the finding line b, read with lineKeys into out, as ImpactOf
// and MistakesOf read one: its seq the line's last evidence seq (its
// after_seq with none), its gate the gate slot, its state settled against
// v's gates (resolution).
func findingOf(v verify.StopView, b []byte, out []jsonscan.Span, id, pat string) FindingRef {
	f := FindingRef{ID: id, Pattern: pat, Seq: number(b, out[lkAfter]), Gate: slotGate(b, out[lkSlots]), Event: text(b, out[lkEvent])}
	if ev := seqs(b, out[lkEvidence]); len(ev) > 0 {
		f.Seq = slices.Max(ev)
	}
	f.State, f.ResolvedBy, f.Cause, f.GreenSeq = resolution(v, f, gateKey(pat, text(b, out[lkKey])))
	return f
}

// lessonCounts is lessons by tier, read. A proven or probation row with no
// approval time, which a build before the stamp approved and Pick never
// sends (#156 D2), awaits approval and counts as proposed (LEARN-DX1 F2).
func lessonCounts(lessons []learn.Lesson) LessonCounts {
	c := LessonCounts{Read: true}
	for _, l := range lessons {
		switch l.Tier {
		case learn.TierProven, learn.TierProbation:
			if l.AwaitsApproval() {
				c.Proposed++
			} else {
				c.Approved++
			}
		case learn.TierProposed:
			c.Proposed++
		case learn.TierDemoted:
			c.Demoted++
		}
	}
	return c
}

// gateKey is the gate id a line's dedupe key names: the gate patterns key
// their line by the gate's id (verify.keyFor), so that key tells two gates
// of one program apart where the gate slot cannot. "" for any other
// pattern, and for a subtask-gate line keyed by a task. A masked-status
// note names its gate by the runner's words ("go vet"), which no program
// word matches, so without its key it would never read resolved.
func gateKey(pat, key string) string {
	switch pat {
	case string(pattern.RegressionLocation), string(pattern.StaleEvidence), string(pattern.MaskedStatus),
		string(pattern.SubtaskGate):
		return key
	}
	return ""
}

// resolution reads f against the view's gates and settles it by one gate's
// identity, never by a program or a kind another gate shares. With the
// line's own gate id (key) that gate is the one; with none (or none in the view), the gate slot
// (a program word, or the gate's kind when the program is a prefix word, as
// the clause names a gate, gateSet.name) must pick exactly one gate. The
// view's program may be the runner's whole name ("go test"), so the slot is
// compared with each word of it ("go" in "go test", "pytest" in "python3 -m
// pytest"). A slot two gates share cannot tell them
// apart (go test and go build both start with go), so the finding reads open:
// the report may understate and never overstates. A green run with an
// unnamed write after it that nothing cleared settles nothing either
// (UnnamedAfterGreen): the record-green point does not stand on it.
//
// It also returns why an open finding's gate, green after it, did not settle
// it, with that green run's seq: CauseHeld for the guard, CauseStale for a
// gate stale now; "" and 0 where no single gate matched, none of its runs
// after the finding is green, or the gate is in any other state. The tests
// run in the order they always ran, so a finding's state is the one it had.
func resolution(v verify.StopView, f FindingRef, key string) (FindingState, int64, FindingCause, int64) {
	if f.Gate == "" {
		return FindingUnchecked, 0, "", 0
	}
	var match *verify.GateState
	n := 0
	for i := range v.Snap.Gates {
		if key != "" && v.Snap.Gates[i].Gate == key {
			match, n = &v.Snap.Gates[i], 1
		}
	}
	if n == 0 {
		for i := range v.Snap.Gates {
			g := &v.Snap.Gates[i]
			if g.Gate != "" && (slices.Contains(strings.Fields(v.Programs[g.Gate]), f.Gate) || g.Kind == f.Gate) {
				match = g
				n++
			}
		}
	}
	if n != 1 || match.LastGreen == nil || match.LastGreen.Seq <= f.Seq {
		return FindingOpen, 0, "", 0
	}
	if match.State != verify.Green {
		if match.State == verify.Stale {
			return FindingOpen, 0, CauseStale, match.LastGreen.Seq
		}
		return FindingOpen, 0, "", 0
	}
	if match.UnnamedAfterGreen() {
		return FindingOpen, 0, CauseHeld, match.LastGreen.Seq
	}
	return FindingResolved, match.LastGreen.Seq, "", 0
}

// number is a number value's integer, 0 for any other kind.
func number(b []byte, sp jsonscan.Span) int64 {
	if sp.Kind != jsonscan.Number {
		return 0
	}
	n, err := strconv.ParseInt(string(sp.Raw(b)), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// seqs is an array of integers, nil for any other kind.
func seqs(b []byte, sp jsonscan.Span) []int64 {
	if sp.Kind != jsonscan.Array {
		return nil
	}
	var out []int64
	if json.Unmarshal(sp.Raw(b), &out) != nil {
		return nil
	}
	return out
}

// slotGate is the gate slot of a line's slots object, "" with none.
func slotGate(b []byte, sp jsonscan.Span) string {
	if sp.Kind != jsonscan.Object {
		return ""
	}
	g, err := jsonscan.Lookup(b, sp, "gate")
	if err != nil {
		return ""
	}
	return text(b, g)
}

// GateName is g's name as the Stop line gives it: its program word, else its
// kind when the program is a prefix word or unknown.
func GateName(v verify.StopView, g verify.GateState) string {
	return gateSet{programs: v.Programs}.name(&g)
}
