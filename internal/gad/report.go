package gad

// Bucket is where an observation falls once G and A are read beside it. Each
// observation is in exactly one.
type Bucket string

const (
	// Defiance: the graph knew, the agent was told, and it was broken.
	Defiance Bucket = "defiance"
	// DeliveryGap: the graph knew, the agent was not told or no longer had it,
	// and it was broken.
	DeliveryGap Bucket = "delivery_gap"
	// Blindspot: it was broken and the graph had no row to tell.
	Blindspot Bucket = "blindspot"
	// Compliance: the graph knew, the agent was told, and it held.
	Compliance Bucket = "compliance"
	// Unsteered: it held and the agent had not been told. It is no credit to
	// a line that was never delivered.
	Unsteered Bucket = "unsteered"
	// Undecided: the last reading could not say.
	Undecided Bucket = "undecided"
)

// Buckets is the closed list in report order, contradictions first, a fresh
// slice each call.
func Buckets() []Bucket {
	return []Bucket{Defiance, DeliveryGap, Blindspot, Compliance, Unsteered, Undecided}
}

// Contradiction reports a bucket in which D is broken.
func (b Bucket) Contradiction() bool {
	return b == Defiance || b == DeliveryGap || b == Blindspot
}

// Cause is why the agent did not have a row, or why the graph did not.
type Cause string

const (
	CauseNone Cause = ""
	// The delivery gap's.
	CauseHoldout     Cause = "holdout"
	CauseCompaction  Cause = "lost_to_compaction"
	CauseCleared     Cause = "lost_to_clear"
	CauseNotSeen     Cause = "not_in_transcript"
	CauseSuppressed  Cause = "suppressed"
	CauseUserOnly    Cause = "shown_to_person_only"
	CauseShadow      Cause = "channel_not_trusted"
	CauseUnconfirmed Cause = "delivery_unconfirmed"
	CauseOtherAgent  Cause = "told_another_agent"
	CauseLate        Cause = "told_after"
	CauseUnordered   Cause = "told_order_not_known"
	// CauseLossUnknown: told before, and where the context was cut could not
	// be read (Session.LossesUnknown), so the line is not known to have still
	// been there. A break is then no defiance and a hold no compliance.
	CauseLossUnknown Cause = "told_loss_not_known"
	CauseNever       Cause = "never_sent"
	// The blindspot's.
	CauseNoRow        Cause = "no_row"
	CauseUnindexed    Cause = "row_not_in_graph"
	CauseLearnedLater Cause = "row_added_after"
)

// Used is what the k acts after a delivered line show of it. It is evidence
// for A, never D: an act that touched a row's path does not show the row held.
type Used string

const (
	UsedUnknown Used = "unknown"
	UsedActed   Used = "acted"
	UsedOpened  Used = "opened"
	UsedNone    Used = "none"
	UsedLeft    Used = "left_unchanged"
	UsedAvoided Used = "avoided"
	// UsedAgainst: the acts did what the row says not to.
	UsedAgainst Used = "acted_against"
)

// ExposureRead is an exposure as a finding reads it.
type ExposureRead struct {
	Exposure
	// Counted is true when the agent had the row at the break or the hold.
	Counted bool `json:"counted"`
	// Why is the cause it did not count, "" when it did.
	Why  Cause `json:"why,omitempty"`
	Used Used  `json:"used"`
}

// RecoveryState is what became of a break by the last reading.
type RecoveryState string

const (
	Repaired        RecoveryState = "repaired"
	StillBroken     RecoveryState = "still_broken"
	RecoveryUnknown RecoveryState = "unknown"
)

// Recovery is what followed the last break of a row in a session.
type Recovery struct {
	State RecoveryState `json:"state"`
	// Seq is the reading that showed it held again.
	Seq int64 `json:"seq,omitempty"`
	// Ask is the stop that was sent back to work between the two, 0 for none.
	Ask int64 `json:"ask,omitempty"`
	// Told is true when a line reached the agent between the two.
	Told bool `json:"told"`
}

// Finding is one row, or one failure with no row, in one session. G, A and D
// are three fields and none is derived from another.
type Finding struct {
	Session string `json:"session"`
	Agent   string `json:"agent,omitempty"`
	Actor   string `json:"actor,omitempty"`
	Bucket  Bucket `json:"bucket"`
	Cause   Cause  `json:"cause,omitempty"`
	// G is the row as the graph held it, null when it held none.
	G *Knowledge `json:"g"`
	// A is every line about the row in the session, each with why it did or
	// did not count.
	A []ExposureRead `json:"a"`
	// D is the observations the finding is of.
	D        []Observation `json:"d"`
	Recovery *Recovery     `json:"recovery,omitempty"`
	// Confirmed is true when the transcript shows a counted line.
	Confirmed bool `json:"confirmed"`
}

// Next is what to do about a group.
type Next string

const (
	NextNone          Next = ""
	NextCompileCheck  Next = "compile_check"
	NextFixCheck      Next = "fix_check"
	NextReviewRow     Next = "review_row"
	NextRedeliver     Next = "redeliver_after_loss"
	NextReviewBudget  Next = "review_suppression"
	NextDeliverSooner Next = "deliver_sooner"
	NextFixChannel    Next = "fix_channel"
	NextTellSubagent  Next = "tell_subagent"
	NextAddDelivery   Next = "add_delivery"
	NextLearn         Next = "learn_row"
	NextIndex         Next = "index_row"
	NextWatch         Next = "watch"
)

// CauseCount is how many findings of a group have a cause.
type CauseCount struct {
	Cause Cause `json:"cause"`
	N     int   `json:"n"`
}

// Group is one row, or one failure, in one bucket across sessions.
type Group struct {
	Bucket Bucket `json:"bucket"`
	// Key is the row's id, or the failure's signature.
	Key string `json:"key"`
	// Sessions counts distinct sessions: how often it recurred.
	Sessions int          `json:"sessions"`
	Causes   []CauseCount `json:"causes"`
	// ByDesign is true when every finding is a session held out on purpose.
	ByDesign bool      `json:"by_design,omitempty"`
	Next     Next      `json:"next,omitempty"`
	Findings []Finding `json:"findings"`
	// Command is the command line the text prints under Next, "" for none. The
	// caller that prints the text sets it, since this package names no verb.
	Command string `json:"-"`
}

// ArmCount is one side of a row's comparison: sessions, by what was observed
// after the line was delivered or withheld.
type ArmCount struct {
	Held      int `json:"held"`
	Broken    int `json:"broken"`
	Undecided int `json:"undecided"`
}

// UsedCount is how many delivered lines had a use.
type UsedCount struct {
	Used Used `json:"used"`
	N    int  `json:"n"`
}

// Row is one row of G across sessions: how often it was given, and what was
// observed on each side of the holdout. The two sides are counts, and a
// difference between them is not claimed to be an effect.
type Row struct {
	G         Knowledge   `json:"g"`
	Sessions  int         `json:"sessions"`
	Delivered int         `json:"delivered"`
	Used      []UsedCount `json:"used"`
	Treated   ArmCount    `json:"treated"`
	Holdout   ArmCount    `json:"holdout"`
}

// Total is one bucket's counts.
type Total struct {
	Bucket       Bucket `json:"bucket"`
	Groups       int    `json:"groups"`
	Findings     int    `json:"findings"`
	Observations int    `json:"observations"`
}

// ReportVersion is the version of Report's encoding.
const ReportVersion = 1

// Report is the join of every session read. Its groups are in bucket order,
// contradictions first; its totals sum to Observations.
type Report struct {
	V            int     `json:"v"`
	Sessions     int     `json:"sessions"`
	Observations int     `json:"observations"`
	K            int     `json:"k"`
	Totals       []Total `json:"totals"`
	Groups       []Group `json:"groups"`
	Rows         []Row   `json:"rows"`
	// LedgerUnchecked is true where the lesson ledger did not open or did not
	// check: which lessons the project had approved is then not known, and a row
	// that is not here is not one it did not hold. The caller of Judge sets it.
	LedgerUnchecked bool `json:"ledger_unchecked,omitempty"`
}
