package verify

import (
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The alias (alias.go): a family the index learned before
// shape.VerdictFlagsRulesVersion is keyed by its runner as written, `pytest
// -q`; from 28 the execution digests the same line as `pytest`. The row is
// required where the old key is, and the Stop starts the new key's entry
// from the old one's, so from the next session the new key is required by
// itself exactly where the old one would have been.

// alDay is one day in milliseconds, the index's unit.
const alDay = int64(24 * 60 * 60 * 1000)

// alKeys is the family argv's line keys at 28 in /repo (ranIn's location),
// and its alias there: the family its runner as written keys, the one a
// record before 28 learned. It fails where the two do not differ.
func alKeys(t *testing.T, argv ...string) (family, alias string) {
	t.Helper()
	s, was := gateShape(argv, dgKey)
	if s.RunnerDigest == nil || was == nil || *s.RunnerDigest == *was {
		t.Fatalf("premise: %v has no runner digest as written apart from its own", argv)
	}
	loc := shape.CWDDigest(dgKey, "/repo")
	return *s.RunnerDigest + "@" + loc, *was + "@" + loc
}

// alRun is session's run in /repo: an edit, then each line as a green gate
// run with its records at rules (vfRun), then, where stale, a second edit.
func alRun(t *testing.T, session string, rules int, stale bool, lines ...string) *store.Run {
	t.Helper()
	calls := []call{edit(1, "pkg/a.go")}
	for i := range lines {
		calls = append(calls, gateCall(int64(i+2), "pytest", store.ExecOK))
	}
	if stale {
		calls = append(calls, edit(int64(len(lines)+2), "pkg/a.go"))
	}
	r := runOfSession(t, session, calls...)
	for i, l := range lines {
		vfRun(t, r, int64(i+2), l, rules)
	}
	ranIn(r, "/repo", "")
	return r
}

// alStop is the Stop view over r for session at stopNow, its declarations in
// prompt p1, under dgKey for the project "/repo", so the index observes.
func alStop(r *store.Run, idx *ProjectIndex, session string) StopView {
	return stopOf(inPrompt(r, "p1"), idx, session, StopInput{PromptID: "p1", Key: dgKey, ProjectKey: "/repo"})
}

// alIndex is the index of /repo holding entries, in its order.
func alIndex(entries ...IndexEntry) *ProjectIndex {
	idx := &ProjectIndex{ProjectKey: "/repo", Entries: entries}
	slices.SortFunc(idx.Entries, entryOrder)
	return idx
}

// alLearned is family's entry of a test kind, seen in sessions sessions, the
// last of them "s0", from first to last.
func alLearned(family string, sessions int, first, last int64) IndexEntry {
	return IndexEntry{Family: family, Kind: shape.RunnerTest, Sessions: sessions, LastSession: "s0", FirstSeen: first, LastSeen: last}
}

// alEntry is idx's entry of family, and whether it has one.
func alEntry(idx *ProjectIndex, family string) (IndexEntry, bool) {
	i, ok := slices.BinarySearchFunc(idx.Entries, family, atFamily)
	if !ok {
		return IndexEntry{}, false
	}
	return idx.Entries[i], true
}

// alRow is v's row of family; the test stops where there is none.
func alRow(t *testing.T, v StopView, family string) GateState {
	t.Helper()
	for _, g := range v.Snap.Gates {
		if g.Family == family {
			return g
		}
	}
	t.Fatalf("no row of the family %s among %+v", family, v.Snap.Gates)
	return GateState{}
}

// TestVF3a_AFamilyLearnedAsWrittenIsRequiredUnderItsNewKey: the ruled case.
// The index learned `pytest -q` as written in two sessions. In each of three
// sessions at 28 a stale `pytest -q` keys the new family: the row is
// required and the turn not verified. In the first by the alias, after which
// the new entry holds the alias's sessions plus one and its first seen; in
// the second the index holds both; in the third, the alias's entry gone, by
// the new key alone. Control: an index that learned another family and not
// the alias leaves the row advisory. Break: drop the alias from evaluate, or
// key it at another location.
func TestVF3a_AFamilyLearnedAsWrittenIsRequiredUnderItsNewKey(t *testing.T) {
	now := stopNow.UnixMilli()
	family, alias := alKeys(t, "pytest", "-q")
	ctl := alStop(alRun(t, "s1", shape.VerdictFlagsRulesVersion, true, "pytest -q"),
		alIndex(alLearned("go-test@elsewhere", 2, now-40*alDay, now-alDay)), "s1")
	if alRow(t, ctl, family).Required {
		t.Fatalf("control: the row is required with no alias in the index: %+v", ctl.Snap.Gates)
	}
	idx := alIndex(alLearned(alias, 2, now-40*alDay, now-alDay))
	for _, s := range []string{"s1", "s2", "s3"} {
		if s == "s3" {
			idx.Entries = slices.DeleteFunc(idx.Entries, func(e IndexEntry) bool { return e.Family == alias })
		}
		v := alStop(alRun(t, s, shape.VerdictFlagsRulesVersion, true, "pytest -q"), idx, s)
		if g := alRow(t, v, family); !g.Required || v.Summary.Row == RowVerified {
			t.Errorf("session %s: row %+v, turn %s, want it required and the turn not verified", s, g, v.Summary.Row)
		}
		if s != "s1" {
			continue
		}
		if e, ok := alEntry(idx, family); !ok || e.Sessions != 3 || e.FirstSeen != now-40*alDay {
			t.Errorf("after s1 the new entry is %+v (%v), want 3 sessions, first seen the alias's %d", e, ok, now-40*alDay)
		}
	}
}

// TestVF3b_ASessionAcrossTheBumpCountsOnce: one session ran `pytest -q` in a
// turn at rules 0 and again in a turn at 28. The first Stop starts the family
// as written at one session; the second keys the run at 28 under the new
// family, whose entry starts from the alias's, whose last session is this
// one, so each entry holds one session. Break: count the alias's sessions
// plus one whatever its last session.
func TestVF3b_ASessionAcrossTheBumpCountsOnce(t *testing.T) {
	family, alias := alKeys(t, "pytest", "-q")
	one := runOfSession(t, "s1", edit(1, "pkg/a.go"), gateCall(2, "pytest", store.ExecOK))
	vfRun(t, one, 2, "pytest -q", 0)
	ranIn(one, "/repo", "")
	v1 := alStop(one, nil, "s1")
	if e, ok := alEntry(v1.Index, alias); !ok || e.Sessions != 1 {
		t.Fatalf("premise: after turn one the family as written is %+v (%v), want one session", e, ok)
	}
	two := runOfSession(t, "s1", edit(1, "pkg/a.go"), gateCall(2, "pytest", store.ExecOK), gateCall(3, "pytest", store.ExecOK))
	vfRun(t, two, 2, "pytest -q", 0)
	vfRun(t, two, 3, "pytest -q", shape.VerdictFlagsRulesVersion)
	ranIn(two, "/repo", "")
	v2 := alStop(two, v1.Index, "s1")
	for _, f := range []string{alias, family} {
		if e, ok := alEntry(v2.Index, f); !ok || e.Sessions != 1 || e.LastSession != "s1" {
			t.Errorf("after turn two the entry of %s is %+v (%v), want one session, s1", f, e, ok)
		}
	}
}

// TestVF3c_AnAliasPastItsWindowStillCounts: the index learned `pytest -q` as
// written in three sessions, the last 31 days ago, and requires another
// family. At 28 the row is advisory, as the old key would have been; the Stop
// starts the new family from the alias's entry, four sessions and its first
// seen, so the next session requires it, as the old key would have been.
// Break: read no alias in Observe.
func TestVF3c_AnAliasPastItsWindowStillCounts(t *testing.T) {
	now := stopNow.UnixMilli()
	family, alias := alKeys(t, "pytest", "-q")
	idx := alIndex(alLearned(alias, 3, now-60*alDay, now-31*alDay), alLearned("go-test@elsewhere", 2, now-60*alDay, now-alDay))
	v1 := alStop(alRun(t, "s1", shape.VerdictFlagsRulesVersion, true, "pytest -q"), idx, "s1")
	if g := alRow(t, v1, family); g.Required {
		t.Errorf("s1: row %+v required by an alias last seen 31 days ago", g)
	}
	if e, ok := alEntry(idx, family); !ok || e.Sessions != 4 || e.FirstSeen != now-60*alDay {
		t.Errorf("after s1 the new entry is %+v (%v), want 4 sessions, first seen the alias's %d", e, ok, now-60*alDay)
	}
	v2 := alStop(alRun(t, "s2", shape.VerdictFlagsRulesVersion, true, "pytest -q"), idx, "s2")
	if g := alRow(t, v2, family); !g.Required {
		t.Errorf("s2: row %+v not required, want it required by the entry s1 started", g)
	}
}

// TestVF3d_SeveralAliasesGiveOneEntryInEitherOrder: `pytest -q` and `pytest
// -v` are one family at 28 and two as written, learned apart: two sessions
// since 50 days ago, and four since 20. A session that runs both, in either
// order, starts the new family at the larger count plus one and the earlier
// first seen. Break: take the last alias's entry, not the largest count and
// the earliest first seen.
func TestVF3d_SeveralAliasesGiveOneEntryInEitherOrder(t *testing.T) {
	now := stopNow.UnixMilli()
	family, q := alKeys(t, "pytest", "-q")
	fv, v := alKeys(t, "pytest", "-v")
	if fv != family || q == v {
		t.Fatalf("premise: `pytest -q` and `pytest -v` key %s and %s at 28 and %s and %s as written, want one family and two aliases", family, fv, q, v)
	}
	var got []IndexEntry
	for _, lines := range [][]string{{"pytest -q", "pytest -v"}, {"pytest -v", "pytest -q"}} {
		idx := alIndex(alLearned(q, 2, now-50*alDay, now-alDay), alLearned(v, 4, now-20*alDay, now-alDay))
		alStop(alRun(t, "s1", shape.VerdictFlagsRulesVersion, false, lines...), idx, "s1")
		e, ok := alEntry(idx, family)
		if !ok || e.Sessions != 5 || e.FirstSeen != now-50*alDay {
			t.Errorf("%v: the new entry is %+v (%v), want 5 sessions, first seen %d", lines, e, ok, now-50*alDay)
		}
		got = append(got, e)
	}
	if len(got) == 2 && got[0] != got[1] {
		t.Errorf("the new entry is %+v in one order and %+v in the other", got[0], got[1])
	}
}

// TestVF3e_AFamilyRunEveryThirdSessionKeepsItsAlias: the index learned
// `pytest -q` as written in two sessions. Sessions at 28 run it only every
// third: the third is required by the alias, which no Stop between moved;
// the sixth, the alias's entry gone, by the new key alone, which the third
// started at three sessions. Neither turn is verified. Break: drop the alias
// from evaluate, or read none in Observe.
func TestVF3e_AFamilyRunEveryThirdSessionKeepsItsAlias(t *testing.T) {
	now := stopNow.UnixMilli()
	family, alias := alKeys(t, "pytest", "-q")
	idx := alIndex(alLearned(alias, 2, now-40*alDay, now-alDay))
	for n := 1; n <= 6; n++ {
		s := "s" + strconv.Itoa(n)
		if n%3 != 0 {
			r := runOfSession(t, s, edit(1, "pkg/a.go"))
			ranIn(r, "/repo", "")
			alStop(r, idx, s)
			continue
		}
		if n == 6 {
			idx.Entries = slices.DeleteFunc(idx.Entries, func(e IndexEntry) bool { return e.Family == alias })
		}
		v := alStop(alRun(t, s, shape.VerdictFlagsRulesVersion, true, "pytest -q"), idx, s)
		if g := alRow(t, v, family); !g.Required || v.Summary.Row == RowVerified {
			t.Errorf("session %s: row %+v, turn %s, want it required and the turn not verified", s, g, v.Summary.Row)
		}
	}
}

// TestVF3f_AStaleRunAsWrittenAndAGreenRunAreOneRow: in one session at 28 a
// stale `pytest -q`, then `pytest` green after the last edit: one family,
// one row, required by the first run's alias, green, and the turn verified.
// Break: give the alias a row of its own.
func TestVF3f_AStaleRunAsWrittenAndAGreenRunAreOneRow(t *testing.T) {
	now := stopNow.UnixMilli()
	family, alias := alKeys(t, "pytest", "-q")
	r := runOfSession(t, "s1", edit(1, "pkg/a.go"), gateCall(2, "pytest", store.ExecOK), edit(3, "pkg/a.go"), gateCall(4, "pytest", store.ExecOK))
	vfRun(t, r, 2, "pytest -q", shape.VerdictFlagsRulesVersion)
	vfRun(t, r, 4, "pytest", shape.VerdictFlagsRulesVersion)
	ranIn(r, "/repo", "")
	v := alStop(r, alIndex(alLearned(alias, 2, now-40*alDay, now-alDay)), "s1")
	if len(v.Snap.Gates) != 1 {
		t.Fatalf("rows %+v, want one", v.Snap.Gates)
	}
	if g := v.Snap.Gates[0]; g.Family != family || !g.Required || g.State != Green || v.Summary.Row != RowVerified {
		t.Errorf("row %+v, turn %s, want the new family required and green, the turn verified", g, v.Summary.Row)
	}
}

// TestVF3g_AProjectThatStartsAt28MakesNoAliasEntry: no index, and two
// sessions at 28 run `pytest -q`. Its alias has no entry, so the first Stop
// starts the family at one session and the second makes it two, and no entry
// is ever made for the alias. Break: write the alias's entry in Observe, or
// start the new entry above one with no alias entry.
func TestVF3g_AProjectThatStartsAt28MakesNoAliasEntry(t *testing.T) {
	family, alias := alKeys(t, "pytest", "-q")
	var idx *ProjectIndex
	for n, s := range []string{"s1", "s2"} {
		idx = alStop(alRun(t, s, shape.VerdictFlagsRulesVersion, false, "pytest -q"), idx, s).Index
		if e, ok := alEntry(idx, family); !ok || e.Sessions != n+1 || len(idx.Entries) != 1 {
			t.Errorf("after %s the index is %+v, want one entry, the new family at %d sessions", s, idx.Entries, n+1)
		}
		if _, ok := alEntry(idx, alias); ok {
			t.Errorf("after %s the index holds the alias %s", s, alias)
		}
	}
}

// TestVF3h_ARewrittenLineHasNoAlias: a `pytest -q` at 28 whose execution ran
// another line than its declaration names has no location, so no family and
// no alias, and its Stop adds no entry to the index the alias is in. Break:
// read an alias off a run with no family.
func TestVF3h_ARewrittenLineHasNoAlias(t *testing.T) {
	now := stopNow.UnixMilli()
	_, alias := alKeys(t, "pytest", "-q")
	r := alRun(t, "s1", shape.VerdictFlagsRulesVersion, false, "pytest -q")
	execOf(r, 2).ExecutedDigest = "sha256:another-line"
	if a := aliasesOf(r, classifiedOf(r).runs, math.MaxInt64); a != nil {
		t.Errorf("aliases of a rewritten line %v, want none", a)
	}
	idx := alIndex(alLearned(alias, 2, now-40*alDay, now-alDay))
	alStop(r, idx, "s1")
	if len(idx.Entries) != 1 || idx.Entries[0].Family != alias {
		t.Errorf("index after a rewritten line %+v, want only the alias's entry", idx.Entries)
	}
}

// TestVF4c_ARunTheReadingPicksHasNoAliasOfAnotherGroup: `pytest -q a | tail;
// pytest a && make build` at 28 keys make build, the last run whose failure
// reaches the line, which the reading picks; the words as written pick the
// hidden `pytest -q a` instead. The index learned `pytest -q a` as written in
// two sessions and requires it. make build's family has no alias, its row is
// not required by that entry, and the Stop starts its entry at one session.
// Break: digest the declaration's words as written from a group the reading
// did not pick.
func TestVF4c_ARunTheReadingPicksHasNoAliasOfAnotherGroup(t *testing.T) {
	const line = "pytest -q a | tail; pytest a && make build"
	now := stopNow.UnixMilli()
	_, other := alKeys(t, "pytest", "-q", "a")
	mb, _ := gateShape([]string{"make", "build"}, dgKey)
	r := alRun(t, "s1", shape.VerdictFlagsRulesVersion, false, line)
	if e := execOf(r, 2); mb.RunnerDigest == nil || e.RunnerDigest == nil || *e.RunnerDigest != *mb.RunnerDigest {
		t.Fatalf("premise: %q ran a runner other than make build", line)
	}
	family := *mb.RunnerDigest + "@" + shape.CWDDigest(dgKey, "/repo")
	if a := aliasesOfAll(r, classifiedOf(r).runs); len(a[family]) != 0 {
		t.Errorf("make build's family has aliases %v, want none: its words leave nothing out", a[family])
	}
	idx := alIndex(alLearned(other, 2, now-40*alDay, now-alDay))
	v := alStop(r, idx, "s1")
	if g := alRow(t, v, family); g.Required {
		t.Errorf("make build's row %+v is required by the entry `pytest -q a` has as written", g)
	}
	if e, ok := alEntry(idx, family); !ok || e.Sessions != 1 {
		t.Errorf("after the Stop make build's entry is %+v (%v), want one session", e, ok)
	}
}
