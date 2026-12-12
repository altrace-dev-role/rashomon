package report

import "strings"

// Autosteer is what the record shows of a session's AutoSteer notes and of
// its last Stop (card REPORT1a, D162: evidence, never a score). Every count
// is the length of a list of records, each with its seq or id, and nothing is
// estimated. recap.ImpactOf derives it, and the Stop line's clause is read
// from the same derivation, so the two never disagree; internal/report cannot
// import recap, so the caller (cmd/rashomon) fills it from there.
//
// Null on a Session the report did not read it for: a report of every
// session reads none, since each needs a replay of its last Stop. A session
// with no Stop recorded has an Autosteer whose Stop is null.
type Autosteer struct {
	// Stop is the session's last Stop as replayed from its checkpoint, and
	// Gates the gates as that Stop saw them: the first screen's story.
	Stop  *AutosteerStop  `json:"stop"`
	Gates []AutosteerGate `json:"gates"`
	// Clause is the AutoSteer clause's counts in its own words, "" with
	// nothing to count.
	Clause    string             `json:"clause"`
	Delivered []AutosteerNote    `json:"delivered"`
	Findings  []AutosteerFinding `json:"findings"`
	Checks    []AutosteerCheck   `json:"checks"`
	Lessons   *AutosteerLessons  `json:"lessons"`
	Unknown   []AutosteerUnknown `json:"unknown"`
	// Mistakes is the findings as mistakes against intent (card
	// REPORT-REQS1), null with no Stop replayed.
	Mistakes *AutosteerMistakes `json:"mistakes"`
	// NotGreen is each strict claim of the last Stop's final message whose
	// verdict is not green, in the checkpoint's order: a gate state other
	// than green (recap.ClaimUnbacked, the done flag's claim term), or
	// no_gate_known, a claim no gate checked. A replay reads no message, so
	// they are the checkpoint's, which keeps the live Stop's verdicts; the
	// session's earlier Stops are not read. It is not what the Stop flagged:
	// the done flag also reads the row, the row's sentence and the unmet
	// expected kinds, and it reads a claim no gate checked as backed (D79), so
	// a verified row, a silent sentence or a claim no gate checked lists a
	// claim the Stop said nothing of, and an unmet kind flags a Stop that
	// lists none. A strict done claim only the expected evidence route read
	// (verify.StopView.DoneExpected) is listed too, with its verdict over the
	// turn's gates: where a required gate off the turn reads not green, the
	// line shows no_gate_known while recap.DoneBacked reads the claim
	// unbacked. No record keeps the flag's decision. Null with no Stop
	// replayed.
	// ClaimsOmitted is the verdicts the checkpoint did not keep (past
	// verify.MaxClaims), which no list here holds.
	NotGreen      []AutosteerClaim `json:"strict_claims_not_green"`
	ClaimsOmitted int              `json:"claims_omitted"`
	// Repos is what the last Stop's record does not show verified, by
	// repository (commit 2b), null where no record was read. It holds no
	// JSON key, so --json and the redact registry are as before; the box
	// prints it and redactAutosteer digests its names.
	Repos *AutosteerRepos `json:"-"`
	// HeldRows is the held markers the session's run directory keeps
	// (store.HeldNotices): the rows of the repository's .rashomon folder the
	// prompt step held back as not trusted. A count of markers, not of
	// distinct rows (a row held in both forms counts twice), and 0 where none
	// was kept or the directory could not be read, which the Lessons row
	// states by saying nothing. It holds no JSON key, as Repos holds none.
	HeldRows int `json:"-"`
}

// AutosteerClaim is one strict claim not green, named by its class and
// verdict and never by its words: the checkpoint keeps an HMAC of the
// sentence, never the sentence. Evidence is the seq each of its gates' states rests on at the
// Stop (the last green run of a green gate, the last run otherwise),
// ascending; NoGate counts its gates the checkpoint keeps no row for (its cut,
// GatesOmitted). EarlierWindow is the Stop's mark, the same on every claim:
// the done flag at this Stop read the turns since the last edit
// (verify.StopView.Done) and not the Stop's own turn. The claim's verdict does
// not depend on it: a verdict is its gates' states at the Stop.
type AutosteerClaim struct {
	Class         string  `json:"class"`
	Verdict       string  `json:"verdict"`
	Evidence      []int64 `json:"evidence"`
	NoGate        int     `json:"no_gate"`
	EarlierWindow bool    `json:"earlier_window"`
}

// AutosteerStop is the last Stop: its point seq, the row of verify's table it
// read and the state sentence the value line printed for it. From says where
// the sentence comes from (the StopFrom words, card RC-8): rebuilt from the
// Stop's record, or not rebuilt, with Sentence "" and the line read now in
// ReadNow. ReadNow is the line the replay reads now: beside a rebuilt
// Sentence only where the two differ, "" otherwise.
type AutosteerStop struct {
	Seq      int64  `json:"seq"`
	Row      string `json:"row"`
	Sentence string `json:"sentence"`
	From     string `json:"from"`
	ReadNow  string `json:"read_now"`
	// Incomplete is whether the Stop's stored record reads its recording
	// incomplete (verify.Incomplete), whatever a replay read since: the box
	// then prints ruling 107's line in place of its Stop part (row T80). No
	// JSON key.
	Incomplete bool `json:"-"`
	// notKept is whether Sentence carried a not-kept clause before --redact
	// digested it whole (redactAutosteer). Unexported, so no JSON key.
	notKept bool
}

// The words of AutosteerStop.From. "" is the field's absence and reads as
// StopFromStop.
const (
	// StopFromStop: rebuilt from the Stop's kept readings by this build, at
	// the Stop's verify and rules versions.
	StopFromStop = "stop"
	// StopFromStopNewer: the same, by a build whose versions are newer.
	StopFromStopNewer = "stop_newer"
	// StopFromUnrebuilt: the record keeps the readings, and this build cannot
	// rebuild the line that Stop printed from them.
	StopFromUnrebuilt = "unrebuilt"
	// StopFromOlder: the record keeps no readings for the Stop, so its line
	// is read now. The checkpoint read holds no stop object; every checkpoint
	// this build writes holds one (verify.Cut of EvaluateStop's snapshot), so
	// an earlier build wrote it. A Stop with no checkpoint never reads here:
	// the report reads the last checkpoint, whose Stop it names by its own
	// call. Not every Stop writes a checkpoint, so the printed words name the
	// check and no cause (ruling 214 3(b)).
	StopFromOlder = "older"
)

// The clauses a line rebuilt from a Stop's kept readings carries in place of
// the names of files that Stop read as changed, which its checkpoint does not
// keep (card RC-8; the PM's answer 4 of 4:01 PM 12-04). recap writes them and
// the activity row reads them, so the words live here, where both can name
// them.
const (
	NameNotKept  = " (its name was read at the Stop and is not kept)"
	NamesNotKept = " (their names were read at the Stop and are not kept)"
)

// holdsNotKept is whether line carries a not-kept clause: words the Stop did
// not print in that form, so the line is not quoted as printed (ruling 214
// 3(a)).
func holdsNotKept(line string) bool {
	return strings.Contains(line, NameNotKept) || strings.Contains(line, NamesNotKept)
}

// lineNotKept is whether the Stop's line carries a not-kept clause: read in
// the sentence, or, once --redact has digested the sentence, from the fact
// Redact kept beside the digest.
func (st *AutosteerStop) lineNotKept() bool {
	return st.notKept || holdsNotKept(st.Sentence)
}

// AutosteerGate is one gate at the Stop: a program word or the runner's name (the kind when the
// program is a prefix word), its state and the seqs of its last run and last
// green run, null with none.
type AutosteerGate struct {
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	State        string `json:"state"`
	LastRunSeq   *int64 `json:"last_run_seq"`
	LastGreenSeq *int64 `json:"last_green_seq"`
	// FileCheck is, where the gate's check by file state could not read a
	// folder, how many and that a change inside one is not seen
	// (recap.FileCheck); absent otherwise.
	FileCheck string `json:"file_check,omitempty"`
	// GitIgnoredChanges is, where git-ignored files changed or were removed
	// after the gate's green last run, how many, up to three of their
	// names, the gate and the call (recap.GitIgnoredChanges); absent
	// otherwise. It decides nothing.
	GitIgnoredChanges string `json:"git_ignored_changes,omitempty"`
}

// AutosteerNote is one note delivered to the agent: its steer line's id, the
// pattern and its title in the clause, the event, the prompt (empty with
// none) and the seq the line was decided after. Learned, LearnedUnnamed and
// Declared are the lessons it carried (recap.NoteRef), Declared as printed
// (the id after its kind prefix). They stay out of the JSON form, which
// states the ledger's counts and the notes and nothing the text contradicts
// (ruling 31); the text counts them (lessonsSent).
type AutosteerNote struct {
	ID             string   `json:"id"`
	Pattern        string   `json:"pattern"`
	Title          string   `json:"title"`
	Event          string   `json:"event"`
	PromptID       string   `json:"prompt_id"`
	Seq            int64    `json:"seq"`
	Learned        []string `json:"-"`
	LearnedUnnamed bool     `json:"-"`
	Declared       []string `json:"-"`
}

// AutosteerFinding is one finding. State is resolved, open (the line names a
// gate and no green run of it settled it: none came after, or one did and
// the gate is stale now or held by a write after it) or unchecked (it names
// no gate, so no run settles it); ResolvedBy is the green run's seq, 0 unless
// resolved. Cause ("held" or "stale") and GreenSeq are why an open finding's
// later green run did not settle it and that run's seq, "" and 0 otherwise;
// they print on the text line only, never in the JSON form.
type AutosteerFinding struct {
	ID         string `json:"id"`
	Pattern    string `json:"pattern"`
	Title      string `json:"title"`
	Gate       string `json:"gate"`
	Seq        int64  `json:"seq"`
	State      string `json:"state"`
	ResolvedBy int64  `json:"resolved_by"`
	Cause      string `json:"-"`
	GreenSeq   int64  `json:"-"`
}

// AutosteerCheck is one expected evidence row at the Stop: its kind and state
// (met, unmet, open or unknown), the gate that settles it, the seq of that
// gate's green run when met (0 otherwise) and, when unmet, the reason in the
// record's words.
type AutosteerCheck struct {
	Kind   string `json:"kind"`
	State  string `json:"state"`
	Gate   string `json:"gate"`
	Seq    int64  `json:"seq"`
	Reason string `json:"reason"`
}

// AutosteerLessons is the project's lesson ledger by tier. Autosteer holds
// none (null) when the report opened no ledger, which is unknown and never
// zero.
//
// Unchecked says the ledger's state did not check (it was written by
// something other than rashomon), so every lesson reads as proposed and the
// counts are not the person's approvals. The report reads the ledger without
// writing it, so the quarantine is left to the next learn verb.
type AutosteerLessons struct {
	Approved  int  `json:"approved"`
	Proposed  int  `json:"proposed"`
	Demoted   int  `json:"demoted"`
	Unchecked bool `json:"unchecked"`
}

// AutosteerUnknown is something the record cannot settle: a masked run (Seq
// its call) or an expected check with no readable state (Seq 0).
type AutosteerUnknown struct {
	Kind string `json:"kind"`
	Seq  int64  `json:"seq"`
}

// AutosteerMistakes is the count line's records (card REPORT-REQS1,
// INTENT-MISTAKES): every finding line the session recorded, delivered or
// withheld, in exactly one list. recap.MistakesOf classifies them:
//   - Caught: told to the agent at a call or a prompt, then resolved by a
//     green run of its gate;
//   - Reached: got to the person (delivered at a Stop; told, open at the
//     last Stop and counted by the last printed clause; or flagged to the
//     person alone and open);
//   - Missed: open at the last Stop, never told or never shown;
//   - Unsettled: names no gate, so no run settles it;
//   - FixedUnprompted: never told, then resolved; never counted as caught.
//
// Later is the mistakes found after the session. Nothing records a later
// find yet (LOOP-TRACE1), so it is null, which is unknown and never zero.
type AutosteerMistakes struct {
	Caught          []AutosteerMistake `json:"caught"`
	Reached         []AutosteerMistake `json:"reached"`
	Missed          []AutosteerMistake `json:"missed"`
	Unsettled       []AutosteerMistake `json:"unsettled"`
	FixedUnprompted []AutosteerMistake `json:"fixed_unprompted"`
	Later           []AutosteerMistake `json:"later"`
}

// AutosteerMistake is one finding in a list: its steer line's id and seq, the
// green run that resolved it (0 unless resolved), and, in Reached, why it
// reached the person ("stop", "open" or "flag"; "" elsewhere).
type AutosteerMistake struct {
	ID         string `json:"id"`
	Seq        int64  `json:"seq"`
	ResolvedBy int64  `json:"resolved_by"`
	Why        string `json:"why"`
}
