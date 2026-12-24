package main

import (
	"cmp"
	"path/filepath"
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// producedAtReplay derives verify.ProposedCheckRow rows at replay time (PF-PG5)
// when root holds both a saved repository graph index and trusted
// .rashomon/knowledge requirement rows that apply to units written in run up
// to at. Only rows returned in kh.Rows (allow-list of indexed and bound rows)
// are emitted, so untrusted, unbound, or changed targets never reach the
// ledger.
func producedAtReplay(storeRoot, root string, run *store.Run, at int64) []verify.ProducedRow {
	if root == "" || run == nil || at <= 0 {
		return nil
	}
	idxRoot := graph.FindIndex(root)
	if idxRoot == "" {
		return nil
	}
	rows, err := knowledge.ReadDir(idxRoot)
	if err != nil || len(rows) == 0 {
		return nil
	}
	if len(filterRequirements(rows)) == 0 {
		return nil
	}
	unitWrites := writtenUnitSeqs(root, run, at)
	if len(unitWrites) == 0 {
		return nil
	}
	var bindings *hook.KnowBindings
	if storeRoot != "" {
		bindings, _ = hook.KnowBindingsAt(hook.TrustRoot(run, storeRoot, at))
	}
	if bindings == nil {
		return nil
	}
	s, h, err := graph.LoadFile(idxRoot)
	if err != nil {
		return nil
	}
	rev := graph.RevCommit(h.Rev.Commit)
	kh := hook.HoldKnowledge(s, rev, func() string { return baseline.Key(idxRoot) }, func() []knowledge.Row { return rows }, func() *hook.KnowBindings { return bindings })
	reqs := filterRequirements(kh.Rows)
	if len(reqs) == 0 {
		return nil
	}
	var out []verify.ProducedRow
	for _, row := range reqs {
		if row.ID == "" {
			continue
		}
		for _, target := range row.AppliesTo {
			writeSeq, ok := unitWrites[target]
			if !ok {
				continue
			}
			redSeq, greenSeq := testSeqsAroundWrite(run, writeSeq, at)
			out = append(out, verify.ProposedCheckRow(target, "graph", row.ID, redSeq, writeSeq, greenSeq, true))
		}
	}
	slices.SortFunc(out, func(a, b verify.ProducedRow) int {
		return cmp.Compare(verify.ProducedFamily(a), verify.ProducedFamily(b))
	})
	return out
}

func filterRequirements(rows []knowledge.Row) []knowledge.Row {
	var out []knowledge.Row
	for _, r := range rows {
		if r.Kind == knowledge.KindRequirement && len(r.AppliesTo) > 0 {
			out = append(out, r)
		}
	}
	return out
}

// writtenUnitSeqs maps each graph unit global id written in run up to at to its
// latest write seq.
func writtenUnitSeqs(root string, run *store.Run, at int64) map[string]int64 {
	unitOf := stopUnitOf(root)
	if unitOf == nil {
		return nil
	}
	var out map[string]int64
	add := func(seq int64, p, cwd string) {
		if p == "" {
			return
		}
		if !filepath.IsAbs(p) && cwd != "" {
			p = filepath.Join(cwd, p)
		}
		rel := p
		if filepath.IsAbs(p) {
			r, err := filepath.Rel(root, p)
			if err != nil || !filepath.IsLocal(r) {
				return
			}
			rel = filepath.ToSlash(r)
		}
		if u := unitOf(rel); u != "" {
			if out == nil {
				out = map[string]int64{}
			}
			if seq > out[u] {
				out[u] = seq
			}
		}
	}
	for _, d := range run.Declarations {
		if d.Seq <= 0 || d.Seq > at {
			continue
		}
		cwd := ""
		if d.CWD != nil {
			cwd = *d.CWD
		}
		if d.FilePath != nil && *d.FilePath != "" && d.Shape.VerbClass == shape.VerbWrite && d.ToolName != "Bash" {
			add(d.Seq, *d.FilePath, cwd)
		}
		for _, wp := range d.WrittenPaths {
			add(d.Seq, wp, cwd)
		}
	}
	return out
}

// testSeqsAroundWrite finds the last failing test run seq before writeSeq and
// the last passing test run seq after writeSeq (up to at), excluding
// backgrounded runs, empty runs, and hidden-status runs without matching
// runner output.
func testSeqsAroundWrite(run *store.Run, writeSeq, at int64) (redSeq, greenSeq int64) {
	execByID := make(map[string]store.Execution, len(run.Executions))
	for _, e := range run.Executions {
		if e.Seq != nil && *e.Seq > 0 && *e.Seq <= at {
			execByID[e.ToolUseID] = e
		}
	}
	for _, d := range run.Declarations {
		if d.Seq <= 0 || d.Seq > at || d.Shape.VerbClass != shape.VerbTest {
			continue
		}
		e, ok := execByID[d.ToolUseID]
		if !ok || e.Backgrounded {
			continue
		}
		if e.GateOutput != nil && e.GateOutput.Kind == "empty_run" {
			continue
		}
		hidden := shape.StatusHidden(d.Shape.StatusMasked)
		isRed := e.Outcome == store.ExecFailed
		isGreen := e.Outcome == store.ExecOK
		if hidden {
			k := ""
			if e.GateOutput != nil {
				k = e.GateOutput.Kind
			}
			isGreen = k == "summary_pass" || k == "printed_pass"
			isRed = k == "summary_fail" || k == "fail_line" || k == "printed_fail"
		}
		if d.Seq < writeSeq && isRed && d.Seq > redSeq {
			redSeq = d.Seq
		}
		if d.Seq > writeSeq && isGreen && d.Seq > greenSeq {
			greenSeq = d.Seq
		}
	}
	return redSeq, greenSeq
}
