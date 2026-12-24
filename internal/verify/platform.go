package verify

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The platform rows (card PL-WIRE1; PF-PL8, PF-PG5; WED-SLICE rows 1 and 2).
// `rashomon report --ledger`, which a person runs, replays the session's last
// Stop with StopInput.Platform set: internal/platform reads the pgraph log at
// the project root for the session's written Go files (that package imports
// this one), and the ledger owes one platform_impact row per package they
// belong to. The Stop hook sets it too (PW1b-ON-230 step 2), and its line
// names the open and unmet rows (recap's platformLines); StopFailure and the
// catch-up leave it nil.
//
// A row owes the package's `go test` (S4): a required test gate a trusted
// spec declares, or the inferred one where the project's own files name it,
// whose runner is go test (GATE-INFER1; never a manifest's convention, never
// a make or npm gate). It is
//   - met, citing the write and the run, where the last go test run after the
//     package's last write (writeTouches) covers the package (coverOf), is
//     green, no unnamed write came after it, and the package's written files
//     read as they did at the run (bind);
//   - unmet, citing both, where that run is red and named the package alone:
//     a red run over many packages says only that one of them failed;
//   - open, citing the write, where no go test run after the write covers it
//     and none might;
//   - unknown, with no evidence, where there is no log, no go test gate, no
//     test file in the package, a run after the write that might have tested
//     it with words the record cannot show, a write the record cannot name
//     after the cover, a covering run whose outcome is not known, a written
//     file no tracked build configuration compiles (PF-PL12), or a call
//     boundary in the package (PF-PL11); and
//   - one unknown row with no family where the log could not be read whole,
//     one more for the packages past the read's cap, and one for the writes
//     that name no path (platform_unnamed.go).
//
// The verdict does not rest on the log's facts: a package the log holds, one
// whose files changed since the sync (stale, its hash withheld) and one the
// log does not hold (new) are judged alike; a file outside every build
// configuration the log tracks and a call boundary are the two exceptions.
// The log's facts name
// the family, so a package whose facts change owes a new row.

// SourcePlatform is the Source of every platform_impact row.
const SourcePlatform = "platform"

// LogState is what the platform read found of the pgraph log.
type LogState string

const (
	// LogNone: no log at the project root, so no package is judged.
	LogNone LogState = "none"
	// LogRead: the log was read whole.
	LogRead LogState = "read"
	// LogUnreadable: a log is there and could not be read whole (an unknown
	// header, over its byte cap, a malformed record, not a regular file).
	LogUnreadable LogState = "unreadable"
	// LogTimedOut: the read passed internal/platform's crash guard.
	LogTimedOut LogState = "timed_out"
)

// FactsState is what the pgraph log says of one package's facts.
type FactsState string

const (
	// FactsKnown: the log holds the package and every file of it the sync's
	// digests list, and every .go file of it the session wrote, reads as the
	// sync read it; Hash is its family hash.
	FactsKnown FactsState = "known"
	// FactsStale: the log holds the package and a file of it reads otherwise,
	// is not listed, cannot be read, or lies past the hash cap, or the
	// digests cannot be read; no Hash.
	FactsStale FactsState = "stale"
	// FactsNew: the log was read and holds no such package (one created
	// after the sync).
	FactsNew FactsState = "new"
	// FactsUntracked: the session wrote a file of the package that no build
	// configuration the log tracks compiles (PF-PL12), whether or not the log
	// holds the package; no Hash. Its row is always unknown: a go test run
	// under a tracked configuration never built that file.
	FactsUntracked FactsState = "untracked_config"
	// FactsBoundary: the package calls through package reflect, or holds a
	// file that imports "C" (PF-PL11), so the log cannot say what its code
	// reaches, whether or not it holds the package; no Hash. Its row is always
	// unknown.
	FactsBoundary FactsState = "call_boundary"
	// FactsUnknown: there is no log.
	FactsUnknown FactsState = "unknown"
)

// PlatformFamily is one Go package the session's writes touched, as
// internal/platform read it. Package is its import path (Go's rule, D132:
// the nearest go.mod's module path joined with the directory); Dir and
// ModuleDir are the package's directory and that go.mod's, project-relative
// and slash-separated, "." for the project root; Hash is the hex SHA-256 of
// its live facts, set only where Facts is FactsKnown. Tests says a _test.go
// file is in Dir now: a package with none is never met, since a run that
// names it tests nothing of it (N2). Lang is "" for a Go package and
// PlatformPython for a Python unit (platform_py.go), whose fields read
// otherwise there. UntrackedFiles is the written files no tracked build
// configuration compiles, project-relative and sorted, set only where Facts
// is FactsUntracked. Boundary is the kinds of call boundary in the package,
// "reflect", "cgo" or both joined by a comma, and BoundaryFiles the files that
// make the cgo one, project-relative and sorted; a package with an untracked
// file too has them and is FactsUntracked.
type PlatformFamily struct {
	Package, Dir, ModuleDir string
	Facts                   FactsState
	Hash                    string
	Tests                   bool
	Lang                    string
	UntrackedFiles          []string
	Boundary                string
	BoundaryFiles           []string
}

// Family is the string a row's id digests: the package and its hash, or the
// package and the word for why there is none, so a package whose facts
// change owes a new row and a stale one never shares an id with a fresh one.
func (f PlatformFamily) Family() string {
	if f.Facts == FactsKnown {
		return f.Package + "@" + f.Hash
	}
	return f.Package + "@" + string(f.Facts)
}

// PlatformMore is the family of the one unknown row that stands for the
// packages past the read's cap (PlatformRead.More).
const PlatformMore = "more"

// PlatformUnnamed is the family of the one unknown row that stands for the
// writes whose path the record does not hold (platform_unnamed.go).
const PlatformUnnamed = "unnamed"

// PlatformRead is what internal/platform read: the log's state, one family
// per package up to its cap, sorted by Package, never nil (none where the
// log was unreadable or timed out), and how many packages the cap left out.
// TrackedConfigs is the build configurations the log holds facts under, in
// pgraph's spelling (goos/goarch/cgo=0/tags=a,b), sorted; none where the log
// was not read or names one that is not in that spelling.
type PlatformRead struct {
	Log            LogState
	Families       []PlatformFamily
	More           int
	TrackedConfigs []string
}

// platformPaths is every relevant named write's path at or before at that is
// a Go file placed in root (folderPath, isGoWrite), in root's frame, once,
// sorted: what read, StopInput.Platform, is given under root; none when read
// is nil, so a Stop with no reader allocates nothing here.
func platformPaths(read func(string, []string) PlatformRead, root string, writes []write, at int64) []string {
	if read == nil {
		return nil
	}
	var out []string
	for _, w := range writes {
		if p, ok := folderPath(root, &w); ok && w.Seq <= at && isGoWrite(p, w) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// isGoWrite: a relevant write whose path, p in root's frame (folderPath), is
// a .go file the project holds.
func isGoWrite(p string, w write) bool {
	return Relevant(w.Class) && strings.HasSuffix(p, ".go") && inProject(p)
}

// folderPath is w's path in root's frame, root being the snapshot's project
// root, under which the folder families are read (RC-2). It is placed's: a
// write the record places in another repository, a sibling the session also
// edits, touches no family here and names none to the graph read, as covers
// keeps it off root's gates; a path relativise left relative is read in its
// call's project, so "tests/x.py" written in a sibling is not root's
// "tests/x.py". A write whose call's project the record does not say keeps
// its path as recorded, as before, since covers counts it under every root.
// false for a write that names no path, or one no place in root holds.
func folderPath(root string, w *write) (string, bool) {
	switch {
	case w.Path == nil:
		return "", false
	case w.project() == nil:
		return *w.Path, true
	}
	return placed(root, w)
}

// inProject: a path relativise left project-relative.
func inProject(p string) bool {
	return !path.IsAbs(p) && p != ".." && !strings.HasPrefix(p, "../")
}

// writeTouches: a relevant named write, placed in root (folderPath), that can
// change f's tests' outcome: one under f's directory (its files, its
// testdata, the packages below it), or its module's go.mod or go.sum (M2).
func writeTouches(root string, w write, f PlatformFamily) bool {
	p, ok := folderPath(root, &w)
	if !ok || !Relevant(w.Class) || !inProject(p) {
		return false
	}
	if f.Lang == PlatformPython {
		return pyWriteTouches(p, f)
	}
	return within(path.Dir(p), f.Dir) || p == path.Join(f.ModuleDir, "go.mod") || p == path.Join(f.ModuleDir, "go.sum")
}

// platformObligations is the ledger's platform rows at snap's point over
// read, in its order; key is the install key the hook digested every run's
// line and location under, run the record their whole-line digests are read
// from. An incomplete record reaches here with no family: evaluate
// classifies no write of one, so platformPaths gives none. A package with a
// written file outside every tracked build configuration (FactsUntracked),
// or with a call boundary (FactsBoundary), owes its row too, unknown whatever
// ran: no run is evidence for what the log cannot see. It keeps
// noPass, so the next prompt still hears that no go test passed since.
func platformObligations(snap Snapshot, c *classified, run *store.Run, key []byte, read PlatformRead) []Obligation {
	scope := cmp.Or(obligationScopes()[snap.Point.Kind], ScopeSession)
	if read.Log == LogUnreadable || read.Log == LogTimedOut {
		return []Obligation{platformRow(scope, "", ObligationUnknown)}
	}
	p := platformJudge{snap: &snap, c: c, run: run, key: key}
	gate := goTestGate(c)
	out := make([]Obligation, 0, len(read.Families)+1)
	for _, f := range read.Families {
		state, ev, noPass := ObligationUnknown, []int64{}, false
		if f.Facts != FactsUnknown && gate && f.Tests {
			state, ev, noPass = p.judge(f)
		}
		if f.Facts == FactsUntracked {
			state, ev = ObligationUnknown, []int64{}
		}
		if f.Facts == FactsBoundary {
			// A call boundary blocks a proven pass (met) and open, never a real
			// failing test run on the package itself (unmet) (M4).
			if state != ObligationUnmet {
				state, ev = ObligationUnknown, []int64{}
			}
		}
		o := platformRow(scope, f.Family(), state)
		o.Evidence, o.NoPassSince = ev, noPass
		out = append(out, o)
	}
	if read.More > 0 {
		out = append(out, platformRow(scope, PlatformMore, ObligationUnknown))
	}
	return out
}

func platformRow(scope, family string, state ObligationState) Obligation {
	return Obligation{ID: ObligationID(scope, PlatformImpact, family), Scope: scope, Kind: PlatformImpact,
		Source: SourcePlatform, State: state, Evidence: []int64{}}
}

// goTestKey is go test's runner key (shape.RunnerKey): its row name, which no
// argument enters.
func goTestKey() string {
	k, _ := shape.RunnerKey("go test", new(string))
	return k
}

// goTestGate reports a required test gate evaluate joined whose runner is go
// test: a trusted or managed spec's, or the inferred one where the project's
// own files name it (InferredGate.Declared), never one standing for a
// manifest's convention (S4).
func goTestGate(c *classified) bool {
	k := goTestKey()
	for _, g := range c.gates {
		if g.kind == "test" && g.required && (g.id != InferredGateID || c.inferredDeclared) && g.runners[k] {
			return true
		}
	}
	return false
}

// platformJudge judges families' rows against the record. locs caches each
// directory's location digest and lines each directory's covering lines'
// digests, so neither is derived twice. digests caches each covering line's
// whole-line digest by its words (lineDigest): the line names its pattern,
// not the directory it ran in, so `go test ./...` and the patterns of a
// shared ancestor are derived once a judge, not once a package.
type platformJudge struct {
	snap    *Snapshot
	c       *classified
	run     *store.Run
	key     []byte
	decls   map[int64]*store.Declaration
	locs    map[string]string
	lines   map[string]map[string]cover
	digests map[string]string
}

// judge is f's state and evidence. Of the gate runs declared after f's last
// write (writeTouches) and landed by the point, each go test run either
// covers f, alone or with other packages, or might have; a run with no
// runner key (a runner a cd ran past the fold, two hidden runners), or one
// whose key is its words' digest (a launcher, make or npm run, or a record
// before runner names), or a test run of another runner (make test, which
// may run go test), might have run f's tests (M1); a build or other run of
// a named runner (go build, go vet) is passed over. The last cover decides
// unless a run that might have covered f came after it.
//
// A run at the last write's own seq is after it (RC-1): a write and a run
// share a seq only within one call, and there the write came before the
// runner or moved no listed file, since appendWrites places a stage past the
// runner at the call's execution seq except where the call read the same
// (afterRunOf). The gate judge reads that tie the same way (stateOf counts a
// write against a run only at a greater seq), so one call that writes a
// test and then runs it does not read "not run since the edit" under
// "verified".
//
// noPass is whether no run since the last write passed (Obligation's
// NoPassSince), what the next prompt's note owes (RC-1, 12-02). passed is
// set by a run that is neither an empty run, which verified nothing and so
// clears nothing (ruling 71), nor a certain failure (certainFailure); each
// proven cover sets it afresh from itself. A run of the outer branch (make
// test, a launcher, a second runner) sets it whatever its outcome, so it
// clears the debt an earlier failed go test set, and nothing else carries
// that debt to the model, since the note's gate half takes a gate that is
// absent or stale, never one that failed (owedGate); that is the behaviour
// before this field, kept through the tag as a stated choice (rulings 67 and
// 72). A run that might have covered f and certainly failed does not make
// the row unknown while the cover standing then is alone and known failed
// (order five, ruling 65): the line keeps "failed after the edit". The guard
// reads cov and alone as they stand when that run is seen, never a
// remembered first cover.
func (p *platformJudge) judge(f PlatformFamily) (state ObligationState, ev []int64, noPass bool) {
	at := p.snap.Point.Seq
	var last int64
	var touched []write
	for _, w := range p.c.writes {
		if w.Seq <= at && writeTouches(p.snap.ProjectRoot, w, f) {
			last = max(last, w.Seq)
			touched = append(touched, w)
		}
	}
	if last == 0 {
		return ObligationUnknown, []int64{}, false
	}
	var cov *gateRun
	alone, maybe, passed := false, false, false
	goTest := goTestKey()
	if f.Lang == PlatformPython {
		goTest = pytestKey()
	}
	for i := range p.c.runs {
		r := &p.c.runs[i]
		if s, _ := landed(*r); r.Seq < last || s > at {
			continue
		}
		k, ok := shape.RunnerKey(shape.RunnerNameOf(r.RunnerID), r.Runner)
		switch {
		case ok && k == goTest:
			switch c := p.coverOf(r, f); c {
			case coverAlone, coverMany:
				cov, alone, maybe = r, c == coverAlone, false
				if !emptyRun(r) {
					passed = !certainFailure(r, true)
				}
			case coverMaybe:
				fails := certainFailure(r, false)
				if !fails && !emptyRun(r) {
					passed = true
				}
				if !fails || cov == nil || !alone || !knownFailed(cov) {
					maybe = true
				}
			}
		case !ok || !strings.HasPrefix(k, "\x00") || r.Kind == kindTest || runnerOutputSeen(r, goTest):
			maybe = true
			if !emptyRun(r) {
				passed = true
			}
		}
	}
	switch {
	case maybe:
		return ObligationUnknown, []int64{}, !passed
	case cov == nil:
		return ObligationOpen, []int64{last}, true
	case slices.ContainsFunc(p.c.unnamed, func(s int64) bool { return s > cov.Seq && s <= at }):
		return ObligationUnknown, []int64{}, !passed
	}
	// touched is f's writes alone (writeTouches), so no gate root narrows
	// them: "" covers every one (covers, STALE-COVER1). The bind takes cov's
	// vouch, as a gate's takes its green run's; held reads as a move here,
	// unknown, since this row has no caution to carry it.
	var vc vouch
	if v, ok := p.snap.Point.stateAt(cov.ToolUseID); ok {
		vc = vouchOf(&p.snap.Point, &v, cov, p.c.unnamed, at)
	}
	if b := bind(touched, p.c.unnamed, "", cov.Seq, at, p.snap.Point.Tree, vc); b == boundOwn || b == boundForeign || b == boundHeld {
		return ObligationUnknown, []int64{}, !passed
	}
	switch {
	case green(cov):
		return ObligationMet, []int64{last, cov.Seq}, false
	case alone && knownFailed(cov):
		return ObligationUnmet, []int64{last, cov.Seq}, true
	}
	return ObligationUnknown, []int64{}, !passed
}

// knownFailed: the run failed and its exit was its runner's to give, in the
// foreground, with a test run: the run a cover alone reads unmet on, and
// the cover order five's guard reads (judge). A run something other than its
// program ended (ResultStopped) is not one: not known, never failed (T83).
func knownFailed(r *gateRun) bool {
	if r.Backgrounded || masked(r) || emptyRun(r) {
		return false
	}
	v := resultOf(r)
	return v != ResultNone && v != ResultStopped
}

// certainFailure reports a run judge reads as no pass. A proven cover's line
// is a bare go test, so its exit is the runner's: it is knownFailed. A run
// that might have covered the family is some other line: it is a certain
// failure where it is knownFailed and resultOf does not read it as
// ResultPassWord, a failed exit under the runner's own pass word,
// summary_pass or printed_pass, on a line whose exit may be another
// command's (go test ./... && git diff --exit-code), where the runner may
// have passed (ruling 71). A bare runner's line that failed under its own
// pass word is not that: its exit is the runner's (exitIsRunners), resultOf
// reads it failed, and it is a certain failure (rulings 104, 123 and 134).
// unread, no_summary and unattributable say nothing of a pass, and the exit
// stands. ResultPassWord is the shared value the gate row reads too (ruling
// 98).
func certainFailure(r *gateRun, proven bool) bool {
	if !knownFailed(r) {
		return false
	}
	return proven || resultOf(r) != ResultPassWord
}

// runnerOutputSeen reports a call whose recorded output positively carried a
// pass summary from the family's test runner (e.g. `go test ./... && go vet ./...`
// or `go test ./... && go build ./...`, T60 case 4 / T65).
func runnerOutputSeen(r *gateRun, runnerKey string) bool {
	if !gateout.RunnerRead(r.Output) || (r.Output.Kind != outSummaryPass && r.Output.Kind != outPrintedPass) {
		return false
	}
	name := strings.TrimPrefix(runnerKey, "\x00")
	return r.Output.Parser != "" && (strings.HasPrefix(name, r.Output.Parser) || r.Output.Parser == "unittest" && strings.HasPrefix(name, PlatformPython[:2]))
}

// declaration is the declaration at seq, indexed once per judge.
func (p *platformJudge) declaration(seq int64) *store.Declaration {
	if p.decls == nil {
		p.decls = make(map[int64]*store.Declaration, len(p.run.Declarations))
		for i := range p.run.Declarations {
			p.decls[p.run.Declarations[i].Seq] = &p.run.Declarations[i]
		}
	}
	return p.decls[seq]
}
