// Package diagnose reads the last days of a project's agent sessions, of
// every agent there is a reader for, and says what to change so that the
// mistakes they repeat stop: each cluster of repeated failures goes to exactly
// one of six kinds of fix (triage.go), with what it cost and, for a gate or a
// rule, how it would have done over the same sessions (preview.go).
//
// It reads and never writes: no store is made and no line is added to one. The
// one write of the package is WritePack, into a directory the person names.
// The same sessions and the same clock give the same report.
package diagnose

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/spend"
)

// Schema is the report's own version, the one an external review tool reads.
const Schema = 1

// DefaultDays is the window when none is asked for.
const DefaultDays = 30

// Options is what a run was asked for.
type Options struct {
	// Days is the window, DefaultDays for 0.
	Days int
	// Project is a directory of the project, the working one for "".
	Project string
	// Redact replaces paths and addresses in the report (redact.go). Words
	// shaped like a secret are replaced whether it is set or not.
	Redact bool
	// OutPack is the directory the caller writes the pack to (WritePack), ""
	// for none. Run writes nothing.
	OutPack string
	// StoreRoot is rashomon's store, read if it is there and never made.
	StoreRoot string
	// Now is the clock's reading, time.Now for zero.
	Now time.Time
	// HomeDir is the home the agents keep their sessions under, the user's own
	// for "".
	HomeDir string
}

// Report is the whole answer.
type Report struct {
	Schema int    `json:"schema"`
	Repo   string `json:"repo" scrub:"-"`
	// Findings are the clusters a compiler can act on, in the studio's shape.
	Findings []Finding `json:"findings"`

	WindowDays  int       `json:"window_days"`
	GeneratedAt time.Time `json:"generated_at"`

	SessionsScanned int `json:"sessions_scanned"`
	// CleanSessions had no failure this package counts: what a rule may not
	// have stopped (Preview.FalseBlocks).
	CleanSessions int `json:"clean_sessions"`
	// SessionsUnread could not be read, and SessionsUnpriced have no spend:
	// their agent's files hold no usage, or their model has no price.
	SessionsUnread   int `json:"sessions_unread"`
	SessionsUnpriced int `json:"sessions_unpriced"`
	// Warnings are what was there and could not be read, so that a report made
	// without it is not taken for a whole one: an agent's folder of sessions,
	// or the spec.
	Warnings []string `json:"warnings,omitempty"`

	// The nanodollars are estimates at API list prices. Wasted is what the
	// responses that made the failed calls of a cluster cost: a floor.
	TotalSpendNanos  int64 `json:"total_spend_nanos"`
	WastedSpendNanos int64 `json:"wasted_spend_nanos"`
	WastedTurns      int   `json:"wasted_turns"`

	GraphPresent     bool `json:"graph_present"`
	GraphStale       bool `json:"graph_stale"`
	WorkspacePresent bool `json:"workspace_present"`
	SpecPresent      bool `json:"spec_present"`

	Clusters     []Cluster      `json:"clusters"`
	BucketCounts map[string]int `json:"bucket_counts"`

	// What is in no cluster: a failure of a service, of a tool another server
	// provides, a program whose nonzero exit is an answer, and one made once.
	Outages  int `json:"outages"`
	External int `json:"external"`
	Routine  int `json:"routine"`
	OneOff   int `json:"one_off"`

	Corrections Corrections `json:"corrections"`
	// CorrectionDrafts is how many clusters of corrections drafted a rule.
	CorrectionDrafts int `json:"correction_drafts,omitempty"`
}

// Corrections counts each time a person, or a rule of theirs, corrected the
// agent, those made once included. It holds counts and no words.
type Corrections struct {
	Interrupted int `json:"interrupted"`
	Rejected    int `json:"rejected"`
	Blocked     int `json:"blocked"`
	PushedBack  int `json:"pushed_back"`
}

func (c *Corrections) add(in *incident) {
	if in.kind != kindCorrection {
		return
	}
	switch in.detail {
	case detailInterrupt:
		c.Interrupted++
	case detailReject:
		c.Rejected++
	case detailBlock:
		c.Blocked++
	case detailPushback:
		c.PushedBack++
	}
}

// Cluster is one mistake the sessions repeat and what to do about it.
type Cluster struct {
	ID     string `json:"id" scrub:"-"`
	Bucket string `json:"bucket"`
	// Kind is the episodes' kind, or one of the two this package finds itself:
	// masked_check and unverified_claim.
	Kind     string   `json:"kind"`
	Title    string   `json:"title"`
	Where    string   `json:"where"`
	Evidence string   `json:"evidence"`
	Agents   []string `json:"agents"`

	Episodes int `json:"episodes"`
	Sessions int `json:"sessions"`
	// Resolved is how many episodes the session itself fixed, and Rate that
	// over Episodes.
	Resolved int     `json:"resolved"`
	Rate     float64 `json:"resolution_rate"`

	WastedNanos int64 `json:"wasted_nanos"`
	WastedTurns int   `json:"wasted_turns"`

	Basis  Basis  `json:"basis"`
	Reason string `json:"reason"`
	Action string `json:"action"`
	// Escalate is set where the agent had been told and did it all the same: a
	// lesson alone is not known to be enough, and an eval is.
	Escalate bool `json:"escalate"`

	Gate    *spec.Gate `json:"gate,omitempty"`
	Rule    *spec.Rule `json:"rule,omitempty"`
	Lesson  string     `json:"lesson,omitempty"`
	Preview *Preview   `json:"preview,omitempty"`

	members []*incident
}

// Basis is why a cluster went where it did: whether what would have prevented
// it was held (G), whether the agent was given anything about its work in
// those sessions (A), and how often it happened (D).
type Basis struct {
	G bool `json:"g"`
	A bool `json:"a"`
	D int  `json:"d"`
	// Holds names what G is about.
	Holds string `json:"holds"`
	// Exposed is how many of the cluster's sessions a steer note reached.
	Exposed int `json:"exposed"`
}

// Preview is a proposed gate or rule run over the window's sessions.
type Preview struct {
	// MatchedFailures is how many of the cluster's episodes it catches.
	MatchedFailures int `json:"matched_failures"`
	// FalseBlocks is how many clean sessions it would have stopped, of
	// CleanSessions.
	FalseBlocks   int `json:"false_blocks"`
	CleanSessions int `json:"clean_sessions"`
}

// Run reads the sessions and reports on them.
func Run(o Options) (Report, error) {
	o, err := o.filled()
	if err != nil {
		return Report{}, err
	}
	p := readProject(o.Project)
	w := window{from: spend.WindowStart(o.Now, o.Days), to: o.Now}
	ss, unread, err := readSessions(o.HomeDir, p, w)
	if err != nil && len(ss) == 0 {
		return Report{}, err
	}
	warnings := p.warnings
	if err != nil {
		warnings = append(warnings, "The report is incomplete, since some sessions could not be listed: "+err.Error())
	}
	exposed(o.StoreRoot, ss, w)
	money := joinSpend(o.HomeDir, ss, o.Now, o.Days)

	rep := Report{
		Schema: Schema, Repo: p.repo, WindowDays: o.Days, GeneratedAt: o.Now.UTC(),
		SessionsScanned: len(ss), SessionsUnread: unread, SessionsUnpriced: money.unpriced,
		TotalSpendNanos: money.total,
		GraphPresent:    p.graph, GraphStale: p.stale, WorkspacePresent: p.workspace, SpecPresent: p.spec != nil,
		Findings: []Finding{}, BucketCounts: map[string]int{}, Warnings: warnings,
	}
	for _, b := range Buckets {
		rep.BucketCounts[b] = 0
	}
	for _, s := range ss {
		rep.Outages += s.outages
		rep.External += s.external
		rep.Routine += s.routine
		for _, in := range s.incidents {
			rep.Corrections.add(in)
		}
		if s.clean() {
			rep.CleanSessions++
		}
	}
	rep.Clusters, rep.OneOff = clusters(ss)
	var waste []callRef
	for i := range rep.Clusters {
		c := &rep.Clusters[i]
		route(c, p, ss)
		refs := c.calls()
		c.WastedNanos, c.WastedTurns = money.of(refs), turns(refs)
		waste = append(waste, refs...)
		rep.BucketCounts[c.Bucket]++
		if c.Kind == kindCorrection && c.Rule != nil {
			rep.CorrectionDrafts++
		}
		if f, ok := findingOf(c); ok {
			rep.Findings = append(rep.Findings, f)
		}
	}
	rep.WastedSpendNanos, rep.WastedTurns = money.of(waste), turns(waste)
	slices.SortStableFunc(rep.Clusters, func(a, b Cluster) int {
		return cmp.Or(cmp.Compare(slices.Index(Buckets, a.Bucket), slices.Index(Buckets, b.Bucket)),
			cmp.Compare(b.WastedNanos, a.WastedNanos), cmp.Compare(b.Episodes, a.Episodes), cmp.Compare(a.ID, b.ID))
	})
	scrub(&rep, scrubber{all: o.Redact, project: p.root, home: o.HomeDir})
	attachDrafts(&rep)
	return rep, nil
}

// filled is o with its defaults, or why it cannot be run.
func (o Options) filled() (Options, error) {
	if o.Days == 0 {
		o.Days = DefaultDays
	}
	if o.Days < 1 || o.Days > spend.MaxDays {
		return o, fmt.Errorf("diagnose: the window is 1 to %d days, not %d", spend.MaxDays, o.Days)
	}
	if o.Now.IsZero() {
		o.Now = time.Now()
	}
	if o.HomeDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return o, err
		}
		o.HomeDir = home
	}
	dir, err := filepath.Abs(o.Project)
	if err != nil {
		return o, err
	}
	if info, err := os.Stat(dir); err != nil {
		return o, err
	} else if !info.IsDir() {
		return o, errors.New("diagnose: " + dir + " is not a directory")
	}
	o.Project = baseline.Key(dir)
	return o, nil
}

// window is the days read. A step with no stamp is in it: its file was
// written in the window.
type window struct{ from, to time.Time }

func (w window) holds(at time.Time) bool {
	return at.IsZero() || !at.Before(w.from) && !at.After(w.to)
}
