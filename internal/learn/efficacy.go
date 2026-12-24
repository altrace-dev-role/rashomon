package learn

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// Whether a rule written in a file of instructions was in the agent's context
// when a call broke it (PF-HD9): the run's rule_hit records say what was
// broken and when, its instructions records which files were loaded, when and
// for which agent. The two are set side by side and no more: that a file was
// loaded and a rule was broken says nothing of why.

// The verdicts of a rule, a closed list.
const (
	// VerdictLoaded: a call broke the rule with a file that states it loaded.
	VerdictLoaded = "loaded_violated"
	// VerdictNotLoaded: a call broke it, and no such file had been loaded.
	VerdictNotLoaded = "not_loaded_violated"
	// VerdictNone: the sessions read hold no violation of it.
	VerdictNone = "no_recorded_violation"
	// VerdictUnknown: the record does not say which.
	VerdictUnknown = "unknown"
)

// lazyLoadGuard is how near a load on demand and a call may be before their
// order is not known: Claude Code runs the hook beside the session and does
// not wait for it.
const lazyLoadGuard = 2 * time.Second

// markerFileMax is how much of a file of instructions is read for markers.
const markerFileMax = 1 << 20

// The marker that says a file states a rule: <!-- rashomon:RULE_ID -->.
const (
	markerOpen  = "<!-- rashomon:"
	markerClose = "-->"

	// markerWindow is how far past markerOpen the marker must close: an id,
	// the close and some spaces.
	markerWindow = spec.MaxIDBytes + 16
)

// EfficacyReport is the verdict on each rule some file states.
type EfficacyReport struct {
	Since time.Time `json:"since,omitzero"`
	// Sessions is how many were read, and SessionsWithLoads how many of them
	// recorded any load of instructions.
	Sessions          int            `json:"sessions"`
	SessionsWithLoads int            `json:"sessions_with_loads"`
	Rules             []RuleEfficacy `json:"rules"`
}

// RuleEfficacy is one rule: the files that state it, its verdict, and its
// recorded violations by what was loaded at each.
type RuleEfficacy struct {
	RuleID    string   `json:"rule_id"`
	Files     []string `json:"files"`
	Verdict   string   `json:"verdict"`
	Loaded    int      `json:"loaded"`
	NotLoaded int      `json:"not_loaded"`
	Unknown   int      `json:"unknown"`
}

// ScanRuleMarkers is, by rule id, the files of instructions that carry the
// rule's marker: the project's CLAUDE.md, .claude/CLAUDE.md,
// .claude/rules/*.md and AGENTS.md, and the user's own CLAUDE.md in
// userConfigDir. A file that is not there or does not read states no rule.
func ScanRuleMarkers(root, userConfigDir string) map[string][]string {
	paths := []string{filepath.Join(root, "CLAUDE.md"), filepath.Join(root, ".claude", "CLAUDE.md"), filepath.Join(root, "AGENTS.md")}
	rules := filepath.Join(root, ".claude", "rules")
	entries, _ := os.ReadDir(rules)
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".md" {
			paths = append(paths, filepath.Join(rules, e.Name()))
		}
	}
	if userConfigDir != "" {
		paths = append(paths, filepath.Join(userConfigDir, "CLAUDE.md"))
	}
	out := map[string][]string{}
	for _, p := range paths {
		for _, id := range markersIn(p) {
			addFile(out, id, p)
		}
	}
	return out
}

// AddDocumented adds to files what the spec's own rules say of where they are
// stated (spec.Rule.DocumentedIn), each path below root. No file is read.
func AddDocumented(files map[string][]string, root string, rules []spec.Rule) {
	for _, r := range rules {
		for _, d := range r.DocumentedIn {
			addFile(files, r.ID, filepath.Join(root, filepath.FromSlash(d)))
		}
	}
}

// addFile adds path to id's files and, where a link leads elsewhere, the file
// it leads to: the load names one of the two.
func addFile(files map[string][]string, id, path string) {
	path = filepath.Clean(path)
	add := func(p string) {
		if !slices.Contains(files[id], p) {
			files[id] = append(files[id], p)
		}
	}
	add(path)
	if real, err := filepath.EvalSymlinks(path); err == nil {
		add(real)
	}
}

// markersIn is the rule ids marked in the first 1 MiB of the file at path.
func markersIn(path string) []string {
	f, err := regfile.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close() //nolint:errcheck // read-only
	b, err := io.ReadAll(io.LimitReader(f, markerFileMax))
	if err != nil {
		return nil
	}
	var ids []string
	rest := string(b)
	for {
		_, after, found := strings.Cut(rest, markerOpen)
		if !found {
			return ids
		}
		id, _, closed := strings.Cut(after[:min(len(after), markerWindow)], markerClose)
		if id = strings.TrimSpace(id); closed && spec.ValidID(id) {
			ids = append(ids, id)
		}
		rest = after
	}
}

// EvaluateEfficacy sets the violations recorded in runs since the time given
// (the zero time for all of them) beside the loads the same runs recorded.
// ruleFiles is ScanRuleMarkers' map. Where no run recorded a load, every rule
// is unknown: nothing says a file was not loaded.
func EvaluateEfficacy(runs []*store.Run, ruleFiles map[string][]string, since time.Time) EfficacyReport {
	rep := EfficacyReport{Since: since, Sessions: len(runs), Rules: []RuleEfficacy{}}
	hits := map[string][]violation{}
	for _, run := range runs {
		if len(run.Instructions) > 0 {
			rep.SessionsWithLoads++
		}
		for _, v := range violations(run, since) {
			hits[v.rule] = append(hits[v.rule], v)
		}
	}
	for id, files := range ruleFiles {
		r := RuleEfficacy{RuleID: id, Files: files}
		for _, v := range hits[id] {
			switch loadedAt(v, files) {
			case VerdictLoaded:
				r.Loaded++
			case VerdictNotLoaded:
				r.NotLoaded++
			default:
				r.Unknown++
			}
		}
		r.Verdict = verdictOf(r, rep.SessionsWithLoads)
		rep.Rules = append(rep.Rules, r)
	}
	slices.SortFunc(rep.Rules, func(a, b RuleEfficacy) int { return strings.Compare(a.RuleID, b.RuleID) })
	return rep
}

// MarkUnobservable converts no_recorded_violation verdicts to unknown for
// rule kinds that emit no rule_hit record (everything except forbid_command
// and forbid_code) (M7).
func MarkUnobservable(rep *EfficacyReport, rules []spec.Rule) {
	unobs := map[string]bool{}
	for _, r := range rules {
		if r.Kind != string(spec.ForbidCommand) && r.Kind != string(spec.ForbidCode) {
			unobs[r.ID] = true
		}
	}
	for i := range rep.Rules {
		if unobs[rep.Rules[i].RuleID] && rep.Rules[i].Verdict == VerdictNone {
			rep.Rules[i].Verdict = VerdictUnknown
		}
	}
}

// verdictOf is a rule's one verdict: what some violation shows for certain
// first, and none recorded only where every session's record could show it.
func verdictOf(r RuleEfficacy, withLoads int) string {
	switch {
	case withLoads == 0:
		return VerdictUnknown
	case r.Loaded > 0:
		return VerdictLoaded
	case r.NotLoaded > 0:
		return VerdictNotLoaded
	case r.Unknown > 0:
		return VerdictUnknown
	}
	return VerdictNone
}

// violation is one rule_hit: the rule, the run, and the call that broke it,
// nil where the run does not hold the call.
type violation struct {
	rule string
	run  *store.Run
	call *store.Declaration
}

// violations is the run's rule_hits since the time given, each joined to its
// call: the hit names the execution's seq, the execution the call's id.
func violations(run *store.Run, since time.Time) []violation {
	var out []violation
	for i := range run.SpecEvents {
		e := &run.SpecEvents[i]
		if e.Reason != store.SpecEventRuleHit || !since.IsZero() && e.RecordedAtMS < since.UnixMilli() {
			continue
		}
		v := violation{rule: strings.TrimPrefix(e.RuleID, "spec:"), run: run}
		x := slices.IndexFunc(run.Executions, func(x store.Execution) bool { return x.Seq != nil && *x.Seq == e.LandedSeq })
		if x >= 0 {
			id := run.Executions[x].ToolUseID
			if d := slices.IndexFunc(run.Declarations, func(d store.Declaration) bool { return d.ToolUseID == id }); d >= 0 {
				v.call = &run.Declarations[d]
			}
		}
		out = append(out, v)
	}
	return out
}

// loadedAt is whether one of files was in the context of the agent that made
// v's call, at the call: VerdictLoaded, VerdictNotLoaded or VerdictUnknown.
// One load that was there for certain settles it. Otherwise anything the
// record leaves open is unknown: a load with its path or its agent withheld,
// one that names no agent and could be another's, one too near the call to
// order, or a run that did not record its loads from the start.
func loadedAt(v violation, files []string) string {
	if v.call == nil || v.call.AgentIDWithheld != nil {
		return VerdictUnknown
	}
	started, open := false, false
	for i := range v.run.Instructions {
		in := &v.run.Instructions[i]
		started = started || in.LoadReason == store.LoadSessionStart
		if in.FilePath == nil {
			open = true
			continue
		}
		if !slices.Contains(files, filepath.Clean(*in.FilePath)) {
			continue
		}
		switch loadBefore(in, v.call) {
		case VerdictLoaded:
			return VerdictLoaded
		case VerdictUnknown:
			open = true
		}
	}
	if open || !started {
		return VerdictUnknown
	}
	return VerdictNotLoaded
}

// loadBefore is whether the load in, of a file that states the rule, was in
// the context call was made from.
func loadBefore(in *store.Instructions, call *store.Declaration) string {
	lazy := in.LoadReason != store.LoadSessionStart && in.LoadReason != store.LoadCompact
	gap := time.Duration(call.RecordedAtMS-in.RecordedAtMS) * time.Millisecond
	switch {
	case in.AgentIDWithheld != nil:
		return VerdictUnknown
	case in.AgentID != nil && (call.AgentID == nil || *call.AgentID != *in.AgentID):
		return VerdictNotLoaded // another agent's context
	case lazy && gap.Abs() <= lazyLoadGuard:
		return VerdictUnknown
	case gap < 0:
		return VerdictNotLoaded
	case in.AgentID == nil && (lazy || call.AgentID != nil):
		return VerdictUnknown // it names no agent, so whose it is is not known
	}
	return VerdictLoaded
}

// FormatEfficacy prints the report for a person: what was recorded, and no
// word on what a file did or on what to do with it.
func FormatEfficacy(w io.Writer, rep EfficacyReport) error {
	bw := bufio.NewWriter(w)
	fmt.Fprintf(bw, "%d sessions read, %d with a load of instructions recorded\n", rep.Sessions, rep.SessionsWithLoads)
	if len(rep.Rules) == 0 {
		fmt.Fprintf(bw, "no file states a rule: put %sRULE_ID %s in the file, or documented_in on the rule in the spec\n", markerOpen, markerClose)
		return bw.Flush()
	}
	for _, r := range rep.Rules {
		fmt.Fprintf(bw, "%s: %s\n", r.RuleID, verdictText(r.Verdict))
		if n := r.Loaded + r.NotLoaded + r.Unknown; n > 0 {
			fmt.Fprintf(bw, "    %d violations: %d with the file loaded, %d without, %d not known\n", n, r.Loaded, r.NotLoaded, r.Unknown)
		}
		for _, f := range r.Files {
			fmt.Fprintf(bw, "    stated in %q\n", f)
		}
	}
	if rep.SessionsWithLoads == 0 {
		fmt.Fprintln(bw, "no load is recorded: the InstructionsLoaded hook is not one rashomon installs")
	}
	fmt.Fprintln(bw, "a violation is one the record holds: a command or code rule of a spec, matched as the call ended")
	return bw.Flush()
}

// verdictText is a verdict in words.
func verdictText(verdict string) string {
	switch verdict {
	case VerdictLoaded:
		return "violated with a file that states it loaded"
	case VerdictNotLoaded:
		return "violated with no file that states it loaded"
	case VerdictNone:
		return "no violation recorded"
	}
	return "unknown: the record does not say whether a file that states it was loaded"
}
