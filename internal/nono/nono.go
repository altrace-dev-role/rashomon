// Package nono reads the audit trail written by another sandbox.
//
// It is a THIRD EVIDENCE SOURCE, beside the hook's declarations and the
// transcript, and is read-only over a file another program owns: an absent or
// unreadable trail is a coverage statement rather than an error. A report
// that failed when nono was not running is a report nobody can use to learn
// that nono was not running.
//
// WHAT IT TAKES, AND NOTHING ELSE: a decision, a transport mode, a host, a
// port, a denial category and an instant. The shapes below were MEASURED
// against nono v0.78.0 on 2026-09-19 -- a real session, its real
// audit-events.ndjson -- and not read out of documentation, which described
// event types (`log_allowed`, `log_denied`) that the program does not emit.
//
// WHAT IT REFUSES TO TAKE is the more important half. nono's `session_started`
// event carries the FULL COMMAND LINE of the sandboxed process. That is
// content, and this program does not store content -- so the command is not
// read, not returned, and has no field here to be put in. A fourth evidence
// source that quietly became the first one to record a command would undo the
// property every other line of this codebase is arranged around, and it would
// do it while looking like an integration.
package nono

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"sort"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/host"
	"github.com/altrace-dev-role/rashomon/internal/linescan"
)

// Reasons the trail could not be read. Fixed codes, never free text and never
// derived from a path, so a report line cannot carry a fragment of somebody's
// filesystem.
const (
	NotObservedNoTrail    = "no_nono_audit"
	NotObservedUnreadable = "nono_audit_unreadable"
	NotObservedNoWindow   = "run_recorded_no_window"
	// NotObservedNoRecords: the file opened and held no parseable record.
	// Separate from an absent file, because "nono wrote nothing here" and
	// "nono was never run" are different facts about the session.
	NotObservedNoRecords = "nono_audit_no_records"
)

// Decisions, as nono writes them.
const (
	DecisionAllow = "allow"
	DecisionDeny  = "deny"
)

// Event is one network decision, reduced to what a join needs.
type Event struct {
	Host string `json:"host"`
	Port int    `json:"port"`
	// Decision is allow or deny. Carried verbatim rather than as a bool: the
	// vocabulary is nono's, and a bool would silently absorb a third value if
	// one is ever added.
	Decision string `json:"decision"`
	// Mode is nono's transport: "connect" for a tunnel, "reverse" for a
	// request that went through its reverse proxy. Kept because it is nono's
	// own vocabulary for how it saw the traffic, and this package reduces an
	// event to what a join needs without deciding which fields a reader will
	// want.
	Mode string `json:"mode"`
	// Category is nono's denial_category, empty on an allow. Measured values
	// include "host_denied" for both an allowlist miss and a deny-list hit;
	// the two are distinguished by nono's own reason string, which is NOT
	// carried here because it embeds the host and is free text.
	Category string `json:"category,omitempty"`
	At       time.Time
}

// Observation is what one session's window yields from the trail.
type Observation struct {
	Observed bool   `json:"observed"`
	Reason   string `json:"reason,omitempty"`
	Trail    string `json:"trail,omitempty"`
	// Events inside the window. Always an array, never null.
	Events []Event `json:"events"`
	// Inherited counts events outside it, reported rather than dropped: "the
	// sandbox saw traffic that was not this session's" is a fact, and
	// discarding it makes a shared audit directory look quiet.
	Inherited int `json:"inherited"`
	// Sessions counts session_started records seen, so a reader can tell one
	// sandbox session from several sharing a trail.
	//
	// NOT window-filtered, and it cannot be: the record carries an ISO string
	// and no timestamp_unix_ms, so there is nothing to filter on. That makes
	// it a lifetime count beside two windowed ones, which the renderer has to
	// say rather than joining all three in one sentence.
	Sessions int `json:"sessions"`
	// Skipped counts records this reader COULD NOT READ: a torn line, a line
	// over nonoMaxLine, an absent or unparseable event, an event type nono
	// emits that this reader has not learned, a network event whose fields
	// are not of the measured shapes (networkEvent.wellFormed). It does NOT count
	// session_ended, which is known and
	// deliberately unused -- a counter that rose on every healthy trail would
	// be ignored by the time it mattered. UnparseableTargets
	// counts network events whose target the canonicaliser refused.
	//
	// Both exist because silence is not an answer. Without them a trail that
	// was three-quarters unreadable rendered identically to a quiet session.
	//
	// On NotObservedUnreadable, Skipped is an UNDERCOUNT -- it only counts the
	// torn lines before the one that broke the scan, not whatever follows it
	// -- and the text report (writeNono) deliberately omits it there rather
	// than print a number that understates the damage. This JSON field still
	// carries that undercount with no such caveat, so the text and JSON
	// reports disagree on an unreadable trail: see
	// TestNono_AReadThatStopsPartwayDoesNotClaimAnUndercount.
	Skipped            int `json:"skipped"`
	UnparseableTargets int `json:"unparseable_targets"`
	// WindowOpen is true when the window had no end, so every event after its
	// start and its last gap counted as this session's, up to the end of the
	// trail. On a shared
	// trail that includes a later session's traffic, and the report has to say
	// so rather than present the count as bounded.
	WindowOpen bool `json:"window_open"`
	// NetworkEventsInTrail counts every "network" record this reader parsed,
	// in the window or out of it, whether or not its target parsed; one whose
	// own fields did not read is in Skipped and not here. It is a
	// WHOLE-FILE count, unlike Events (window-filtered) and unlike Inherited
	// and UnparseableTargets (each a reason a network record did not become
	// an Event).
	//
	// It exists to tell apart two observations that otherwise render
	// identically: a session the sandbox filtered and saw nothing on, and one
	// where the sandbox recorded no network decision at all because the
	// active profile does not filter the network. Both reach parsed > 0 (a
	// session_started and session_ended record are enough), so both are
	// Observed; without this count, a trail of the second kind prints "0
	// allowed, 0 denied" exactly as the first does, which reads as a quiet,
	// filtered session when no filtering ran.
	NetworkEventsInTrail int `json:"network_events_in_trail"`
}

// Window is the watched interval. End zero means "up to the last event".
type Window struct {
	Start time.Time
	End   time.Time
	// Gaps are stretches inside the interval that were not watched: a session
	// that ended and was resumed later under the same id. An event strictly
	// inside one is not the session's, and is counted in Inherited like an
	// event outside the interval; each gap's own instants are the ends of the
	// watched stretches beside it, and belong to them.
	Gaps []Window
}

// holds reports whether at is inside the window and outside each of its gaps.
func (w Window) holds(at time.Time) bool {
	if at.Before(w.Start) || (!w.End.IsZero() && at.After(w.End)) {
		return false
	}
	for _, g := range w.Gaps {
		if at.After(g.Start) && at.Before(g.End) {
			return false
		}
	}
	return true
}

// envelope is nono's per-record wrapper. Measured: every record carries both
// `event_json` (the canonical string the hash chain is computed over) and
// `event` (the same value, parsed).
//
// THE PARSED HALF IS READ, deliberately, and the choice is worth stating: the
// two are redundant by construction, and a record where they disagree is one
// whose chain does not verify -- which is nono's integrity property to enforce
// and not this reader's to relitigate. Reading `event` avoids a second JSON
// parse of a string this program would otherwise have to hold in memory whole.
type envelope struct {
	Sequence int             `json:"sequence"`
	Event    json.RawMessage `json:"event"`
}

type eventHead struct {
	Type string `json:"type"`
	// Nested, because a network event is `{"type":"network","event":{...}}`.
	Event networkEvent `json:"event"`
}

type networkEvent struct {
	TimestampUnixMS int64  `json:"timestamp_unix_ms"`
	Mode            string `json:"mode"`
	Decision        string `json:"decision"`
	DenialCategory  string `json:"denial_category"`
	Target          string `json:"target"`
	Port            int    `json:"port"`
}

// Bounds of a network record's fields. The file is another program's, and a
// field of it is carried into a report: each is held to the shape measured
// before it is.
const (
	// maxUnixMS is the last millisecond of the year 9999. An instant past it
	// is one encoding/json refuses to print, so a single record with such a
	// timestamp, inside a window with no end, failed the whole JSON report.
	maxUnixMS = 253402300799999
	maxPort   = 65535
	// maxWord is more than any value of nono's closed vocabularies is long:
	// the longest measured is "host_denied".
	maxWord = 64
)

// wellFormed reports whether a network record's fields have the shapes this
// reader measured: an instant after the epoch that a report can print, a port
// a socket can have (0 for one the record leaves out), and a decision, a mode
// and a denial category that are each a word of a closed vocabulary.
//
// The vocabularies are nono's and are not closed HERE: a decision that is
// neither allow nor deny, or a mode this reader has not seen, is carried and
// counted by the report as one it does not know, which is how drift in them is
// measured. What is refused is a value that is no word of any vocabulary: free
// text, which the fields a report prints from must never be.
func (n networkEvent) wellFormed() bool {
	return n.TimestampUnixMS > 0 && n.TimestampUnixMS <= maxUnixMS &&
		n.Port >= 0 && n.Port <= maxPort &&
		word(n.Decision) && word(n.Mode) && word(n.DenialCategory)
}

// word reports whether s has the shape of a value of a closed vocabulary:
// ASCII letters, digits, "_" and "-", and no more than maxWord of them. "" is
// a field the record leaves out.
func word(s string) bool {
	if len(s) > maxWord {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

// Trail scanner sizes.
//
// nonoMaxLine is the longest trail line read, 8 MiB. Its provenance, not a
// worst case: 2 MiB is the longest command line Linux's execve takes by
// default (ARG_MAX, a quarter of the 8 MiB stack limit; macOS's is 1 MiB), and
// session_started holds it in event_json, a JSON string holding JSON, where
// one quote or backslash is written as four bytes; four times ARG_MAX leaves
// room for that. It does not cover every command: a control byte is written
// as seven (\\u00XX), so a command line dense in control bytes can need more.
// A longer line is stepped over and counted in Skipped, and the lines after
// it are read.
//
// initialScanBuffer is 64 KiB, bufio's default line limit
// (bufio.MaxScanTokenSize): a trail whose lines the default scanner would
// have read never grows its buffer.
const (
	nonoMaxLine       = 8 << 20
	initialScanBuffer = bufio.MaxScanTokenSize
)

// read returns the network decisions nono recorded inside the window,
// opening path itself. It exists for this package's own tests, which have a
// fixture file to point at; nothing outside the package can reach it, since
// an exported opener was exactly what let a caller that links this package
// only for its types reach a sandbox trail's bytes. The read step
// (internal/report/gather) is the only other opener, and it is its own:
// Observe below is what it calls.
//
// path is one audit-events.ndjson. A directory of sessions is the caller's to
// choose from: this reader does not walk a tree, because deciding WHICH
// sandbox session belongs to a rashomon session is a join, and a reader that
// silently merged several would answer a question nobody asked.
func read(path string, w Window) Observation {
	if path == "" {
		return Observation{Reason: NotObservedNoTrail, Events: []Event{}}
	}
	f, err := os.Open(path)
	if err != nil {
		reason := NotObservedUnreadable
		if errors.Is(err, fs.ErrNotExist) {
			reason = NotObservedNoTrail
		}
		return Observation{Reason: reason, Trail: path, Events: []Event{}}
	}
	defer func() { _ = f.Close() }()
	return Observe(f, path, w)
}

// Observe parses an already-open sandbox trail over window w. It opens
// nothing itself -- see read's doc for why that split exists -- so a path
// naming the trail is for Observation.Trail alone, not for anything this
// function reads from disk.
func Observe(r io.Reader, path string, w Window) Observation {
	if w.Start.IsZero() {
		// No interval to read against, so nothing here can be attributed. The
		// wire reader learned this the hard way: with no window every row
		// counted as this session's.
		return Observation{Reason: NotObservedNoWindow, Trail: path, Events: []Event{}}
	}

	// WindowOpen is NOT set here. Setting it on the struct literal gave a
	// value to every return path, including the ones below that report the
	// read as failed -- so the same open session read window_open: false
	// against a missing trail (the zero value, never touched) and
	// window_open: true against an all-torn one (set here, then returned
	// unchanged). It is set only once the read has actually succeeded, next
	// to obs.Observed = true.
	obs := Observation{Trail: path, Events: []Event{}}
	// Observed is set only once a record of a type this reader KNOWS parses.
	// Counting the parse before the type switch let a file of well-formed
	// records of unlearned types -- log_allowed and log_denied, the exact
	// names this package's doc records nono's documentation as using and the
	// program as not emitting -- report as a successfully observed quiet
	// sandbox. The drift case was the one the guard missed.
	//
	// Setting it on a successful
	// open made an empty, truncated or wrong-format file report as "the
	// sandbox watched and saw nothing" -- silence read as zero, which is the
	// failure this package's own doc says it exists to prevent. Three inputs
	// produced it: a zero-byte file, blank lines, and valid JSON of the wrong
	// shape.
	var parsed int
	// A generous line cap: nono's session_started carries a whole command line,
	// and a scanner that stopped at the default 64KB would silently truncate
	// the trail at the first long one -- reading as "the sandbox saw nothing
	// after this point", which is the failure this package exists to avoid.
	sc := linescan.New(r, initialScanBuffer, nonoMaxLine)

	for sc.Scan() {
		if sc.TooLong() {
			// A record this reader could not read, counted like a malformed
			// one; the trail after it is still the trail.
			obs.Skipped++
			continue
		}
		line := bytes.TrimSpace(sc.Bytes())
		// Trimmed as the scanner's own bytes (W7-Audit L2): a line may be
		// nonoMaxLine long, and a string of it, then the bytes of that string
		// for the parse, were two copies of every line read.
		if len(line) == 0 {
			continue
		}
		var env envelope
		if err := json.Unmarshal(line, &env); err != nil {
			// One malformed line is not a reason to discard the rest. A trail
			// is append-only and a torn final write is the ordinary case.
			// COUNTED, though: four separate paths used to drop a record with
			// no trace, so a file that was three-quarters unreadable reported
			// the same as a quiet session.
			obs.Skipped++
			continue
		}
		var head eventHead
		if err := json.Unmarshal(env.Event, &head); err != nil {
			obs.Skipped++
			continue
		}
		if head.Type == "network" && !head.Event.wellFormed() {
			// A network record this reader could not read as one (W7-Audit
			// L2), counted with the other records it could not read and
			// before anything of it is carried: it is no record of the
			// trail's, so it does not make the trail an observed one, and it
			// is not one of NetworkEventsInTrail.
			obs.Skipped++
			continue
		}

		switch head.Type {
		case "session_started":
			// COUNTED, NEVER READ. This record carries the sandboxed command
			// line, and nothing below touches any field of it.
			obs.Sessions++
			parsed++
			continue
		case "session_ended":
			parsed++
			// KNOWN AND DELIBERATELY IGNORED, not skipped. It carries an exit
			// code and an ISO instant, neither of which this reader joins on.
			// Counting it as a drop would put a skipped-record line on every
			// healthy trail -- the crying-wolf failure H-28 exists to prevent,
			// and the reason Skipped must mean "a record I could not read"
			// rather than "a record I did not use".
			continue
		case "network":
			parsed++
			obs.NetworkEventsInTrail++
		default:
			// A type nono has and this reader has not learned. Counted,
			// because schema drift is a measured property of this dependency:
			// its documentation named event types the program does not emit.
			obs.Skipped++
			continue
		}

		n := head.Event
		h, ok := host.Canonical(n.Target)
		if !ok {
			// The single most interesting record a sandbox can write -- a DENY
			// on a credential-bearing target -- was erased here without a
			// trace. Refusing to carry the string is right; refusing to carry
			// the count was not.
			obs.UnparseableTargets++
			// An unparseable target is dropped rather than guessed at. The
			// canonicaliser refuses anything carrying userinfo or a path, so
			// a credential in a target cannot reach a record from here.
			continue
		}
		at := time.UnixMilli(n.TimestampUnixMS)
		if !w.holds(at) {
			obs.Inherited++
			continue
		}
		obs.Events = append(obs.Events, Event{
			Host:     h,
			Port:     n.Port,
			Decision: n.Decision,
			Mode:     n.Mode,
			Category: n.DenialCategory,
			At:       at,
		})
	}
	if err := sc.Err(); err != nil {
		// A read that failed partway is not a complete observation, and saying
		// so is the whole contract of this package.
		obs.Observed = false
		obs.Reason = NotObservedUnreadable
		obs.Events = []Event{}
		return obs
	}

	if parsed == 0 {
		// Nothing in this file was a record. Distinct from an absent file and
		// from a readable-but-quiet one, and the reader has to be able to tell.
		// The counters are CARRIED OUT, not discarded. Both bail-out returns
		// used to build a fresh Observation, which zeroed exactly the numbers
		// that answer the question a failed read raises: how much was
		// unreadable? A 10,000-line corrupt trail and a 1-line one returned
		// byte-identical observations.
		obs.Observed = false
		obs.Reason = NotObservedNoRecords
		obs.Events = []Event{}
		return obs
	}
	obs.Observed = true
	obs.WindowOpen = w.End.IsZero()

	sort.SliceStable(obs.Events, func(i, j int) bool {
		if obs.Events[i].At.Equal(obs.Events[j].At) {
			return obs.Events[i].Host < obs.Events[j].Host
		}
		return obs.Events[i].At.Before(obs.Events[j].At)
	})
	return obs
}

// Hosts returns the distinct hosts nono allowed, in order.
//
// Allowed only: a DENIED host is one the agent tried to reach and did not, so
// folding it in with the reached ones would report an attempt as a
// destination. The denials have their own accessor for the same reason.
func (o Observation) Hosts() []string {
	return o.distinct(DecisionAllow)
}

// Denied returns the distinct hosts nono refused.
func (o Observation) Denied() []string {
	return o.distinct(DecisionDeny)
}

func (o Observation) distinct(decision string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, e := range o.Events {
		if e.Decision != decision || seen[e.Host] {
			continue
		}
		seen[e.Host] = true
		out = append(out, e.Host)
	}
	sort.Strings(out)
	return out
}
