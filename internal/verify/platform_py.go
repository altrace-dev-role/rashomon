package verify

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The Python platform rows (parity row 6). A Python unit the session wrote
// owes one platform_impact row, as a Go package does, judged by the same
// judge with three differences:
//   - the gate is a required test gate whose runner is pytest: a trusted or
//     managed spec's, the inferred one where the project's own files name
//     it, or the inferred one read from the names of its files once a pass
//     made it required (no longer pending, card PYGATE1); every Python
//     inferred gate is one of the last two, so none stands for a
//     manifest's convention;
//   - a write touches the unit's row where it lies in the unit's project
//     (pyWriteTouches), since a Python project's tests import across it,
//     placed in the snapshot's root as a Go write is (folderPath, RC-2);
//   - a run covers the unit, among others, only where its whole line is a
//     pytest line with no path, placed at the project's directory
//     (pyCoverOf). It never covers a unit alone, so a red run gives
//     unknown, never unmet: which unit failed is not in the record.
// The rows go before Go's in the ledger, and their families before Go's in
// StopView.Platform, so a Go row with no family (an unreadable log, the
// cap's row) still pairs with none in recap's order.

// PlatformPython is a Python unit's PlatformFamily.Lang, pylite's word.
const PlatformPython = "py"

// pytestKey is pytest's runner key (shape.RunnerKey), which python -m
// pytest, python3 -m pytest, uv run pytest and poetry run pytest share.
func pytestKey() string {
	k, _ := shape.RunnerKey("pytest", new(string))
	return k
}

// pytestGate reports a required test gate evaluate joined whose runner is
// pytest, as goTestGate does for go test, with the inferred gate read from
// file names counted once no longer pending.
func pytestGate(c *classified) bool {
	k := pytestKey()
	for _, g := range c.gates {
		if g.kind == "test" && g.required && (g.id != InferredGateID || c.inferredDeclared || !g.pending) && g.runners[k] {
			return true
		}
	}
	return false
}

// pyPlatformPaths is platformPaths for .py files: every relevant named
// write's path at or before at that is a Python file placed in root
// (folderPath), in root's frame, once, sorted; none when read is nil.
func pyPlatformPaths(read func(string, []string) []PlatformFamily, root string, writes []write, at int64) []string {
	if read == nil {
		return nil
	}
	var out []string
	for _, w := range writes {
		if w.Seq > at || !Relevant(w.Class) {
			continue
		}
		if p, ok := folderPath(root, &w); ok && strings.HasSuffix(p, ".py") && inProject(p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// pyWriteTouches: a write at p, placed in root's frame by writeTouches,
// under the unit's project directory, its manifests and tests among them.
func pyWriteTouches(p string, f PlatformFamily) bool {
	return within(path.Dir(p), f.ModuleDir)
}

// pyCoverKey keys pyCoverOf's digests in platformJudge.lines: a Go key
// starts with a directory, never with a NUL.
const pyCoverKey = "\x00py"

// pyCoverFlags are the flags pyCoverLines puts after the runner, one at
// most; none of them runs fewer tests.
var pyCoverFlags = []string{"", "-q", "-v", "-x"}

// pyCoverOf is how run r, a pytest run, stands to f: coverMany where it ran
// at f's project directory with one of pyCoverLines as its whole line, and
// coverMaybe otherwise, as a run elsewhere or with a path may or may not
// have collected the unit's tests.
func (p *platformJudge) pyCoverOf(r *gateRun, f PlatformFamily) cover {
	dir, placed := p.place(r.Location, f)
	if !placed || dir != f.ModuleDir {
		return coverMaybe
	}
	d := p.declaration(r.Seq)
	if d == nil {
		return coverMaybe
	}
	if p.lines == nil {
		p.lines = map[string]map[string]cover{}
	}
	ds, ok := p.lines[pyCoverKey]
	if !ok {
		ds = map[string]cover{}
		for _, argv := range pyCoverLines() {
			ds[lineShape(argv, p.key).Digest] = coverMany
		}
		p.lines[pyCoverKey] = ds
	}
	if c, ok := ds[d.Shape.Digest]; ok {
		return c
	}
	return coverMaybe
}

// pyCoverLines is every pytest line with no path: each runner row that
// runs pytest's work (shape.SameWorkRows), bare or with one of
// pyCoverFlags.
func pyCoverLines() [][]string {
	rows := append([]string{"pytest"}, shape.SameWorkRows("pytest")...)
	out := make([][]string, 0, len(rows)*len(pyCoverFlags))
	for _, row := range rows {
		for _, fl := range pyCoverFlags {
			argv := strings.Fields(row)
			if fl != "" {
				argv = append(argv, fl)
			}
			out = append(out, argv)
		}
	}
	return out
}

// pyPlatform adds fs's rows to v: judged where a pytest gate is required
// (pytestGate), unknown otherwise, inserted before the first platform row,
// and fs before v.Platform's families, in fs's order.
func pyPlatform(v *StopView, snap Snapshot, c *classified, run *store.Run, key []byte, fs []PlatformFamily) {
	if len(fs) == 0 {
		return
	}
	fs = slices.Clone(fs)
	scope := cmp.Or(obligationScopes()[snap.Point.Kind], ScopeSession)
	p := platformJudge{snap: &snap, c: c, run: run, key: key}
	gate := pytestGate(c)
	rows := make([]Obligation, 0, len(fs))
	for i := range fs {
		fs[i].Lang = PlatformPython
		state, ev, noPass := ObligationUnknown, []int64{}, false
		if gate && fs[i].Tests {
			state, ev, noPass = p.judge(fs[i])
		}
		o := platformRow(scope, fs[i].Family(), state)
		o.Evidence, o.NoPassSince = ev, noPass
		rows = append(rows, o)
	}
	at := slices.IndexFunc(v.Obligations, func(o Obligation) bool { return o.Kind == PlatformImpact })
	if at < 0 {
		at = len(v.Obligations)
	}
	v.Obligations = slices.Insert(v.Obligations, at, rows...)
	v.Platform.Families = append(fs, v.Platform.Families...)
}
