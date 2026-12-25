package learn

import (
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/episode"
)

// SourceIndex is source records found by commit and by pull request, each
// review comment's finding read once: what a report that asks SourceRecurrence
// of every finding and every pull request reads instead of all the records
// each time. It holds the records it was given and is not for a caller that
// changes them after.
type SourceIndex struct {
	recs []SourceRecord
	// byCommit is the records by the first commitPrefix digits of their commit,
	// the least sameCommit compares; byPR the review records by pull request.
	// Both hold places in recs, in its order.
	byCommit map[string][]int
	byPR     map[string][]int
	findings map[int]SourceEpisode
	// byFP is the places of the findings by fingerprint: the few of them that can
	// raise a key again, where a pull request holds any number that cannot.
	byFP map[string][]int
}

const commitPrefix = 7

// NewSourceIndex indexes recs.
func NewSourceIndex(recs []SourceRecord) *SourceIndex {
	x := &SourceIndex{recs: recs, byCommit: map[string][]int{}, byPR: map[string][]int{}, findings: map[int]SourceEpisode{}, byFP: map[string][]int{}}
	for i, r := range recs {
		if hexSHA(r.Commit) {
			x.byCommit[r.Commit[:commitPrefix]] = append(x.byCommit[r.Commit[:commitPrefix]], i)
		}
		if r.Source != "review" {
			continue
		}
		x.byPR[prOf(r.ID)] = append(x.byPR[prOf(r.ID)], i)
		if e, ok := findingEpisode(r); ok {
			x.findings[i] = e
			x.byFP[e.Key.FP] = append(x.byFP[e.Key.FP], i)
		}
	}
	return x
}

// onCommit is the places of the records of the commit sha, in order.
func (x *SourceIndex) onCommit(sha string) []int {
	if !hexSHA(sha) {
		return nil
	}
	var out []int
	for _, i := range x.byCommit[sha[:commitPrefix]] {
		if sameCommit(x.recs[i].Commit, sha) {
			out = append(out, i)
		}
	}
	return out
}

// pullRequests is the pull requests the commit sha went into, as
// SourceRecurrence finds them, each once.
func (x *SourceIndex) pullRequests(sha string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(pr string) {
		if !seen[pr] {
			seen[pr] = true
			out = append(out, pr)
		}
	}
	for _, i := range x.onCommit(sha) {
		switch r := x.recs[i]; r.Source {
		case "review":
			add(prOf(r.ID))
		case "git":
			for _, l := range r.Links {
				if pr, ok := strings.CutPrefix(l, "pr:"); ok {
					add(pr)
				}
			}
		}
	}
	return out
}

// raisedOn is the pull requests a review comment raises k on, each once.
func (x *SourceIndex) raisedOn(k episode.Key) map[string]bool {
	out := map[string]bool{}
	if !comparableKey(k) {
		return out
	}
	for _, i := range x.byFP[k.FP] {
		if raises(x.findings[i], k) {
			out[prOf(x.recs[i].ID)] = true
		}
	}
	return out
}

// Recurrence is SourceRecurrence over the records indexed.
func (x *SourceIndex) Recurrence(k episode.Key, commits []string) Recurrence {
	if !comparableKey(k) {
		return RecurrenceUnknown
	}
	on, answer := x.raisedOn(k), RecurrenceUnknown
	for _, c := range commits {
		for _, pr := range x.pullRequests(c) {
			if on[pr] {
				return RecurrencePresent
			}
			if len(x.byPR[pr]) > 0 {
				answer = RecurrenceAbsent
			}
		}
	}
	return answer
}

// RaisedAgain counts, for a finding, the other pull requests that raise it
// again. A pull request is asked as Recurrence asks one: by the commit of its
// first review record that names one. What every finding asks is read once here,
// so a report of each finding costs the records and not their cube:
// the pull requests of each commit, and, the other way about, the commits whose
// pull requests a given one is among. A finding then looks up those that raise
// it and adds up the pull requests of their commits.
func (x *SourceIndex) RaisedAgain() func(SourceEpisode) int {
	commitOf := map[string]string{} // by pull request
	asked := map[string]int{}       // the pull requests asked by each commit
	for _, r := range x.recs {
		if pr := prOf(r.ID); r.Source == "review" && r.Commit != "" && commitOf[pr] == "" {
			commitOf[pr] = r.Commit
			asked[r.Commit]++
		}
	}
	reachedBy := map[string][]string{} // the commits of each pull request
	for c := range asked {
		for _, pr := range x.pullRequests(c) {
			reachedBy[pr] = append(reachedBy[pr], c)
		}
	}
	type answer struct {
		n       int
		commits map[string]bool
	}
	known := map[episode.Key]answer{}
	return func(e SourceEpisode) int {
		a, ok := known[e.Key]
		if !ok {
			a.commits = map[string]bool{}
			for pr := range x.raisedOn(e.Key) {
				for _, c := range reachedBy[pr] {
					if !a.commits[c] {
						a.commits[c] = true
						a.n += asked[c]
					}
				}
			}
			known[e.Key] = a
		}
		if own := commitOf[prOf(e.ID)]; own != "" && a.commits[own] {
			return a.n - 1
		}
		return a.n
	}
}
