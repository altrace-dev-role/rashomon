// Package gad joins what the graph knew (G), what the agent was given (A) and
// what was independently observed (D), and says where they disagree
// (docs/autosteer/VISION.md section 3, AD8).
//
// The three are three record kinds and stay three: a Finding carries a row of
// the graph, the lines that delivered it and the observations that judge it in
// separate fields, and no field of one is ever filled from another. A row in
// the graph does not mean the agent was told. A line delivered does not mean it
// was followed. An agent's own account is not an observation at all, so there
// is no way to pass one in as D.
//
// The package is pure: no file, no clock, no agent's names. internal/gad/join
// builds a Session from the steer log, the spec, the graph's conflicts and the
// canonical events; internal/wrap observes D for an agent that has no hooks.
package gad

import (
	"slices"
	"strings"
)

// Kind says which of the three records a value is of, in the letter every
// report and page prints. It is declared here and nowhere else.
type Kind string

const (
	KindG Kind = "G" // what the graph knew: Knowledge
	KindA Kind = "A" // what the agent was given: Exposure
	KindD Kind = "D" // what was independently observed: Observation
)

// Tier is how a row of G came to be known, in capitals as a report prints it.
type Tier string

// The tiers: the graph's five (graph.Tier) and the one judgment adds, a lesson
// that earned its standing from tallies under labels (knowledge.TierEarned).
const (
	Proven      Tier = "PROVEN"
	Algorithmic Tier = "ALGORITHMIC"
	Inferred    Tier = "INFERRED"
	Declared    Tier = "DECLARED"
	Observed    Tier = "OBSERVED"
	Earned      Tier = "EARNED"
)

// Tiers is the closed list, a fresh slice each call.
func Tiers() []Tier {
	return []Tier{Proven, Algorithmic, Inferred, Declared, Observed, Earned}
}

// ParseTier reads a tier in either case, false for a word that is none.
func ParseTier(s string) (Tier, bool) {
	t := Tier(strings.ToUpper(s))
	return t, slices.Contains(Tiers(), t)
}

// Checkable reports whether a row of this tier may be compiled into a check
// that stops an agent. It is the graph's own rule for an obligation's basis
// (graph.CheckBasis: any tier but inferred), and an earned row passes too. An
// inferred row that an agent went against may be the row that is wrong.
func (t Tier) Checkable() bool {
	switch t {
	case Proven, Algorithmic, Declared, Observed, Earned:
		return true
	}
	return false
}

// Follow is what following a row looks like from outside. It is on the row
// because the same act means opposite things under two rows: a session that
// wrote other files and never the row's own has ignored a row that says change
// this, and has kept one that says leave this alone.
type Follow string

const (
	FollowChange Follow = "change"          // change one of the row's paths
	FollowLeave  Follow = "leave_unchanged" // leave the row's paths alone
	FollowRun    Follow = "run"             // run a command
	FollowAvoid  Follow = "avoid"           // do not do a thing
)

// Knowledge is one row of G as the graph held it for a session.
type Knowledge struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Tier Tier   `json:"tier"`
	// Source is the row's provenance: the file and row, or the producer.
	Source string `json:"source"`
	// Rev is the revision the row was read at.
	Rev   string   `json:"rev"`
	Claim string   `json:"claim,omitempty"`
	Paths []string `json:"paths,omitempty"`
	// Follow is "" when the row does not say what following it looks like.
	Follow Follow `json:"follow,omitempty"`
	// Since is the seq after which the graph held the row, 0 when it held it
	// from the session's start. A break at or before it was made while the
	// graph did not know.
	Since int64 `json:"since,omitempty"`
	// Enforced is true when a check already stops this row being broken.
	Enforced bool `json:"enforced,omitempty"`
}

// State is what became of a line, in the steer log's words where it has one.
type State string

const (
	// Delivered: the line went to the agent.
	Delivered State = "delivered"
	// UserOnly: the line went to the person and not to the agent.
	UserOnly State = "flag_only"
	// HeldOut: the session is in the holdout, so the line was withheld on
	// purpose.
	HeldOut State = "holdout"
	// Shadowed: withheld because the channel is not trusted.
	Shadowed State = "shadow"
	// Suppressed: a rule withheld it; SuppressedBy says which.
	Suppressed State = "suppressed"
	// Unconfirmed: nothing says the line reached anyone.
	Unconfirmed State = "unconfirmed"
)

// Seen is what the agent's own transcript shows of a delivered line.
type Seen string

const (
	NotChecked  Seen = ""
	SeenThere   Seen = "seen"
	SeenAbsent  Seen = "absent"
	SeenUnknown Seen = "unreadable"
)

// Exposure is one line that delivered, or would have delivered, a row: A.
type Exposure struct {
	Row     string `json:"row"`
	SteerID string `json:"steer_id"`
	// Digest is the keyed digest of the log line, so a report can be checked
	// against the log it was read from.
	Digest  string `json:"digest,omitempty"`
	Channel string `json:"channel"`
	// Seq is the last record seq the line's decision had seen: what has a
	// greater seq came after the line.
	Seq int64 `json:"seq"`
	// Unordered is true for a line with no place in the session's record: it was
	// given, before or after what is not known, and its Seq is 0.
	Unordered    bool   `json:"unordered,omitempty"`
	State        State  `json:"state"`
	SuppressedBy string `json:"suppressed_by,omitempty"`
	Seen         Seen   `json:"seen,omitempty"`
	// Actor is the subagent the line went to, "" for the main agent.
	Actor string `json:"actor,omitempty"`
	// Durable is true for a channel that is in the context on every turn, such
	// as an instruction file, which a compaction does not lose.
	Durable bool `json:"durable,omitempty"`
}

// Loss is a point at which what an agent had been told left its context.
type Loss struct {
	Seq   int64
	Form  string // events.Compact or events.Clear
	Actor string
}

// How is what an act did to a row's subject.
type How string

const (
	Wrote  How = "wrote"
	Opened How = "opened"
	Ran    How = "ran"
)

// Touch is one row an act touched.
type Touch struct {
	Row string
	How How
}

// Act is one act the agent made, with the rows it touched; an act that touched
// none is in the list too, since the k acts after a line count every act.
type Act struct {
	Seq     int64
	Actor   string
	Touches []Touch
}

// Verdict is what an observation says of its row.
type Verdict string

const (
	Held    Verdict = "held"
	Broken  Verdict = "broken"
	Unknown Verdict = "unknown"
)

// ObsKind is what was observed.
type ObsKind string

const (
	ObsDiff       ObsKind = "disk_diff"
	ObsGate       ObsKind = "gate_run"
	ObsConflict   ObsKind = "conflict"
	ObsCommand    ObsKind = "command"
	ObsRecurrence ObsKind = "recurrence"
	ObsCorrection ObsKind = "correction"
	ObsClaim      ObsKind = "claim" // the gates' states against what was claimed of them
)

// Observer is who saw it. There is no value for the agent: its account of
// itself is not an observation, and an observation that names no observer is
// undecided whatever its verdict says.
type Observer string

const (
	ByDisk   Observer = "disk"        // the working tree, read before and after
	ByGate   Observer = "gate"        // a gate the observer started itself
	ByShim   Observer = "shim"        // a journal on the command path
	ByRecord Observer = "record"      // the hook record
	ByGraph  Observer = "graph"       // a detector over the graph and the diff
	ByGit    Observer = "git"         // git's own account of a staged change
	ByPerson Observer = "person"      // what the person said
	ByTrace  Observer = "session_log" // tool results in the session log
)

// Observers is the closed list, a fresh slice each call.
func Observers() []Observer {
	return []Observer{ByDisk, ByGate, ByShim, ByRecord, ByGraph, ByGit, ByPerson, ByTrace}
}

// Observation is one independent reading: D.
type Observation struct {
	// Row is the row judged, "" when the observer knows of none.
	Row string `json:"row,omitempty"`
	// Signature names the failure when no row does, so the same failure in
	// two sessions is one finding.
	Signature string  `json:"signature,omitempty"`
	Kind      ObsKind `json:"kind"`
	Verdict   Verdict `json:"verdict"`
	Seq       int64   `json:"seq"`
	// Since is the seq after which it happened when Seq is only the latest it
	// can have: 0 when it happened at Seq. A line given at Since or later came
	// after that event too, so it is not known to have come first.
	Since   int64  `json:"since,omitempty"`
	Rev     string `json:"rev,omitempty"`
	Subject string `json:"subject,omitempty"`
	// Predicate is the name of the test that gave the verdict.
	Predicate string   `json:"predicate"`
	By        Observer `json:"by"`
	// Partial is true when the reading did not cover everything the row is
	// about. A break it saw is a break; a hold it reports is not one.
	Partial bool   `json:"partial,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Actor   string `json:"actor,omitempty"`
}

// Session is one session's G, A and D, with the points where A was lost and
// the acts A is attributed by.
type Session struct {
	ID     string
	Agent  string
	Repo   string
	Rev    string
	Known  []Knowledge
	Told   []Exposure
	Losses []Loss
	// LossesUnknown is true when Losses could not be read: where the agent's
	// context was cut is not known, which is not that it never was. A line a
	// cut would have taken is then not known to have been in front of the
	// agent (CauseLossUnknown).
	LossesUnknown bool
	Acts          []Act
	// ActsCut is true when Acts is known to be missing some.
	ActsCut bool
	Saw     []Observation
	// Asks are the seqs at which a stop was sent back to work.
	Asks []int64
}
