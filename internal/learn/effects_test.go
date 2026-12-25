package learn

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// plant is n pairs of one lesson in one arm for one developer in one repo,
// the first rec of which recurred. It is the data of every test below, so a
// planted effect has a known answer.
func plant(lesson, mode, arm, dev, repo string, n, rec int) []Obs {
	out := make([]Obs, n)
	for i := range out {
		out[i] = Obs{Lesson: lesson, Kind: mode, Mode: mode, Arm: arm, Developer: dev, Repo: repo,
			Recurred: i < rec, Opportunity: true}
	}
	return out
}

// devs plants a lesson over d developers in one repo: developer i has ten
// pairs per arm, holdout recurring h+(i%3) times and treated t+(i%3), so the
// developers differ and the effect is (h-t)/10 exactly when d divides by 3.
func devs(lesson, repo string, d, h, t int) []Obs {
	var out []Obs
	for i := range d {
		dev := fmt.Sprintf("%s-d%d", repo, i)
		out = append(out, plant(lesson, ModePreventive, ArmHoldout, dev, repo, 10, h+i%3)...)
		out = append(out, plant(lesson, ModePreventive, ArmTreated, dev, repo, 10, t+i%3)...)
	}
	return out
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestEffectsObservationsKeepClosedLatestV3Pairs(t *testing.T) {
	row := func(les, ses string, l steer.Label, opp int, closed bool) LabelV3 {
		return LabelV3{V: 3, LessonID: les, SessionID: ses, Label: l, Rule: RuleV2, Arm: ArmHoldout,
			Mode: ModePreventive, Opportunities: opp, Closed: closed}
	}
	rows := []LabelV3{
		row("L1", "s1", steer.LabelUnresolved, 0, false),
		row("L1", "s1", steer.LabelConfirmed, 1, false),
		row("L1", "s1", steer.LabelRefuted, 2, true), // the pair's last row: refuted, closed
		row("L1", "s2", steer.LabelConfirmed, 1, true),
		row("L1", "s3", steer.LabelRefuted, 1, false), // open: not counted
		row("L1", "s4", steer.LabelUnresolved, 0, true),
		{V: 1, LessonID: "L1", SessionID: "s5", Label: steer.LabelRefuted, Rule: RuleV1},
	}
	got := Observations(rows, "dev", "repo")
	if len(got) != 3 {
		t.Fatalf("closed pairs: %d, want 3 (s1, s2, s4): %+v", len(got), got)
	}
	want := []struct{ rec, opp bool }{{true, true}, {false, true}, {false, false}}
	for i, w := range want {
		if got[i].Recurred != w.rec || got[i].Opportunity != w.opp || got[i].Developer != "dev" || got[i].Repo != "repo" {
			t.Errorf("pair %d = %+v, want recurred %v opportunity %v", i, got[i], w.rec, w.opp)
		}
	}
}

func TestEffectsDifferenceIsHoldoutMinusTreated(t *testing.T) {
	obs := append(plant("L1", ModePreventive, ArmHoldout, "a", "r", 100, 40),
		plant("L1", ModePreventive, ArmTreated, "a", "r", 50, 10)...)
	s := EffectOf(obs)
	if !near(s.Effect, 0.4-0.2) || s.Holdout.N != 100 || s.Treated.N != 50 || s.Holdout.Recurred != 40 || s.Smaller() != 50 {
		t.Fatalf("stat %+v, want effect 0.2 over 100 holdout and 50 treated pairs", s)
	}
	if empty := EffectOf(plant("L1", ModePreventive, ArmHoldout, "a", "r", 5, 1)); empty.Defined() {
		t.Errorf("an effect with no treated pair is defined: %+v", empty)
	}
}

func TestEffectsOpportunityIsReportedBesideTheEffectNotInIt(t *testing.T) {
	h := plant("L1", ModePreventive, ArmHoldout, "a", "r", 10, 4)
	for i := 5; i < 10; i++ {
		h[i].Opportunity = false
	}
	s := EffectOf(append(h, plant("L1", ModePreventive, ArmTreated, "a", "r", 10, 2)...))
	if !near(s.Effect, 0.2) || !near(s.Holdout.OppRate(), 0.5) || !near(s.Treated.OppRate(), 1) {
		t.Errorf("effect %v, opportunity %v / %v; want 0.2, 0.5 / 1", s.Effect, s.Holdout.OppRate(), s.Treated.OppRate())
	}
}

func TestEffectsAvoidanceHarmIsALowerTreatedCheckRate(t *testing.T) {
	arm := func(a string, n, checked int) []Obs {
		o := plant("L1", ModePreventive, a, "d", "r", n, 0)
		for i := range o {
			o[i].CheckKnown, o[i].Checked = true, i < checked
		}
		return o
	}
	if s := EffectOf(append(arm(ArmHoldout, 20, 16), arm(ArmTreated, 20, 8)...)); !s.CheckKnown || !s.Avoidance {
		t.Errorf("treated checked 40%% against 80%%: %+v, want the avoidance flag", s)
	}
	if s := EffectOf(append(arm(ArmHoldout, 20, 8), arm(ArmTreated, 20, 16)...)); s.Avoidance {
		t.Errorf("treated checked more than holdout: flagged %+v", s)
	}
	if s := EffectOf(append(plant("L1", ModePreventive, ArmHoldout, "d", "r", 20, 0), plant("L1", ModePreventive, ArmTreated, "d", "r", 20, 0)...)); s.CheckKnown || s.Avoidance {
		t.Errorf("no check data was recorded and the flag is %+v", s)
	}
}

// TestEffectsAvoidanceFiresOnTheLedgersOwnRows: the flag is read from the rows
// the pair writer makes, through the line the ledger keeps, and not only from
// an Obs a test fills in. Each session is open at its first Stop, with an edit
// and no check yet; in some the check runs before the session closes, and the
// closing row must say so.
func TestEffectsAvoidanceFiresOnTheLedgersOwnRows(t *testing.T) {
	k := checkKey("go", "test")
	lessons := []Lesson{{ID: "L1", Tier: TierProbation, Text: "x", Key: &k, Mode: ModePreventive}}
	// written is n closed pairs of one arm, the first checked of which ran the check.
	written := func(held bool, n, checked int) []LabelV3 {
		var rows []LabelV3
		for i, made := 0, 0; made < n; i++ {
			id := fmt.Sprintf("s%v-%d", held, i)
			if held && !HeldBack(lessons[0], id) {
				continue // a held-back line of a session with no such draw is the lab arm's
			}
			var s PairSession
			s.ID, s.Shown = id, []Shown{{Key: "L1", AfterSeq: 1, Held: held}}
			run(&s.Steps, "go test ./...", true)
			edited(&s.Steps)
			s.Seqs = []int64{1, 2, 3, 4}
			open, left := PairRows(lessons, nil, s)
			if len(open) != 1 || len(left) != 0 || open[0].Closed || !open[0].CheckKnown || open[0].Checked {
				t.Fatalf("at the first Stop: %+v, %+v; want one open row, its check known and not run", open, left)
			}
			if made < checked {
				run(&s.Steps, "go test ./...", true)
				s.Seqs = append(s.Seqs, 5, 6)
			}
			s.Closed = true
			closing, _ := PairRows(lessons, open, s)
			for _, r := range append(open, closing...) {
				b, err := r.Line()
				if err != nil {
					t.Fatal(err)
				}
				back, err := ParseLabel(b)
				if err != nil {
					t.Fatal(err)
				}
				rows = append(rows, back)
			}
			made++
		}
		return rows
	}
	skips := EffectOf(Observations(append(written(true, 20, 16), written(false, 20, 8)...), "dev", "repo"))
	if !skips.Avoidance || skips.Holdout.CheckN != 20 || skips.Holdout.Checked != 16 || skips.Treated.CheckN != 20 || skips.Treated.Checked != 8 {
		t.Errorf("treated ran the check in 8 of 20 pairs against 16: %+v, want the avoidance flag on those counts", skips)
	}
	if d, _ := Decide(TierProbation, skips, Interval{}); d != DecisionDemote {
		t.Errorf("the flag decides %q, want demote", d)
	}
	if s := EffectOf(Observations(append(written(true, 20, 8), written(false, 20, 16)...), "dev", "repo")); !s.CheckKnown || s.Avoidance {
		t.Errorf("treated ran the check more often: %+v, want it known and no flag", s)
	}
}

// TestSessionBootstrap_IsAnIntervalOverOneDevelopersPairs: one developer gets
// an interval from MinSessionPairs pairs an arm and none below it in either
// arm, the same one on each call; it covers the planted effect and narrows with
// more pairs. The interval over developers is still refused on the same data.
func TestSessionBootstrap_IsAnIntervalOverOneDevelopersPairs(t *testing.T) {
	one := func(h, hrec, tr, trec int) []Obs {
		return append(plant("L1", ModePreventive, ArmHoldout, "me", "r", h, hrec), plant("L1", ModePreventive, ArmTreated, "me", "r", tr, trec)...)
	}
	for _, c := range []struct {
		h, t int
		ok   bool
	}{{4, 4, true}, {3, 4, false}, {4, 3, false}, {0, 40, false}, {40, 0, false}} {
		if iv := SessionBootstrap(one(c.h, c.h/2, c.t, c.t/4), LookAlpha); iv.OK != c.ok {
			t.Errorf("%d holdout and %d treated pairs: %+v, want OK %v", c.h, c.t, iv, c.ok)
		}
	}
	obs := one(40, 24, 40, 8) // 60% against 20%
	iv := SessionBootstrap(obs, LookAlpha)
	if !iv.OK || iv.Lo <= 0 || iv.Lo >= 0.4 || iv.Hi <= 0.4 || iv.Hi >= 1 {
		t.Errorf("interval %+v, want one above 0 around the planted 0.4", iv)
	}
	if again := SessionBootstrap(obs, LookAlpha); again != iv {
		t.Errorf("the fixed seed gave %+v then %+v", iv, again)
	}
	if few := SessionBootstrap(one(10, 6, 10, 2), LookAlpha); few.Hi-few.Lo <= iv.Hi-iv.Lo {
		t.Errorf("ten pairs an arm give %+v, no wider than forty's %+v", few, iv)
	}
	if org := Bootstrap(obs, false, LookAlpha); org.OK {
		t.Errorf("one developer has an interval over developers: %+v", org)
	}
}

// TestDecideFor_ParksNoStrongLessonForWantOfDevelopers: the park after ParkAt
// pairs is held back only where no interval could be had for want of
// developers and the effect is ParkBand or more; Decide's every other word
// stands.
func TestDecideFor_ParksNoStrongLessonForWantOfDevelopers(t *testing.T) {
	st := func(effect float64, avoid bool) Stat {
		return Stat{Holdout: Arm{N: ParkAt}, Treated: Arm{N: ParkAt}, Effect: effect, Avoidance: avoid}
	}
	for _, c := range []struct {
		name string
		s    Stat
		iv   Interval
		devs int
		want Decision
	}{
		{"strong, one developer", st(0.3, false), Interval{}, 0, DecisionNone},
		{"at the park band", st(ParkBand, false), Interval{}, MinDevelopers - 1, DecisionNone},
		{"weak, one developer", st(0.09, false), Interval{}, 0, DecisionPark},
		{"harmful, one developer", st(-0.3, false), Interval{}, 0, DecisionPark},
		{"strong but avoided", st(0.3, true), Interval{}, 0, DecisionDemote},
		{"enough developers and no interval", st(0.3, false), Interval{}, MinDevelopers, DecisionPark},
		{"an interval that says park", st(0.3, false), Interval{Lo: -0.05, Hi: 0.4, OK: true}, 0, DecisionPark},
	} {
		if got, why := DecideFor(TierProbation, c.s, c.iv, c.devs); got != c.want || why == "" {
			t.Errorf("%s: %q (%q), want %q with a reason", c.name, got, why, c.want)
		}
	}
}

func TestEffectsBootstrapIntervalCoversThePlantedEffect(t *testing.T) {
	obs := devs("L1", "r", 12, 3, 1) // holdout 40% on average, treated 20%: effect 0.2
	iv := Bootstrap(obs, false, 0.05)
	if !iv.OK || iv.Lo > 0.2 || iv.Hi < 0.2 || iv.Lo >= iv.Hi {
		t.Fatalf("interval %+v does not cover the planted 0.2", iv)
	}
	if again := Bootstrap(obs, false, 0.05); again != iv {
		t.Errorf("the fixed seed gave %+v then %+v", iv, again)
	}
	if strong := Bootstrap(devs("L1", "r", 12, 5, 1), false, 0.05); !strong.OK || strong.Lo <= 0 {
		t.Errorf("a planted 0.4 effect over twelve developers has interval %+v; want its lower bound above 0", strong)
	}
	if null := Bootstrap(devs("L1", "r", 12, 2, 2), false, 0.05); !null.OK || null.Lo > 0 || null.Hi < 0 {
		t.Errorf("a planted null effect has interval %+v; want it to cover 0", null)
	}
}

func TestEffectsBootstrapNeedsEightDevelopers(t *testing.T) {
	if iv := Bootstrap(devs("L1", "r", 6, 3, 1), false, 0.05); iv.OK {
		t.Errorf("six developers gave an interval %+v", iv)
	}
	if iv := Bootstrap(devs("L1", "r", 9, 3, 1), false, 0.05); !iv.OK {
		t.Errorf("nine developers gave no interval")
	}
	// Eight developers spread over two repositories count as eight.
	obs := append(devs("L1", "a", 6, 3, 1), devs("L1", "b", 3, 3, 1)...)
	if iv := Bootstrap(obs, false, 0.05); !iv.OK {
		t.Errorf("nine developers over two repositories gave no interval")
	}
}

func TestEffectsClusteringWidensTheIntervalOverTheNaiveOne(t *testing.T) {
	// Every developer is all-or-nothing: some recur always in both arms, some
	// never. Pairs are many, developers are few, so a pair-level interval would
	// be narrow and the cluster one must not be.
	var obs []Obs
	for i := range 10 {
		rec := 0
		if i%2 == 0 {
			rec = 30
		}
		d := fmt.Sprintf("d%d", i)
		obs = append(obs, plant("L1", ModePreventive, ArmHoldout, d, "r", 30, rec)...)
		obs = append(obs, plant("L1", ModePreventive, ArmTreated, d, "r", 30, rec-rec/3*(i%3))...)
	}
	iv := Bootstrap(obs, false, 0.05)
	s := EffectOf(obs)
	naive := 1.96 * math.Sqrt(2*0.25/300)
	if !iv.OK || iv.Hi-iv.Lo < 3*naive {
		t.Errorf("effect %v interval %+v is not wider than three times the naive half-width %v", s.Effect, iv, naive)
	}
}

func TestEffectsPooledIsStratifiedByRepoAndNeverMixesModes(t *testing.T) {
	// Repo a recurs at 80% in both arms and is mostly treated; repo b at 10%
	// in both arms and is mostly holdout. There is no effect in either, and a
	// pooled raw difference would show one.
	var obs []Obs
	obs = append(obs, plant("L1", ModePreventive, ArmTreated, "a1", "a", 90, 72)...)
	obs = append(obs, plant("L1", ModePreventive, ArmHoldout, "a1", "a", 10, 8)...)
	obs = append(obs, plant("L1", ModePreventive, ArmTreated, "b1", "b", 10, 1)...)
	obs = append(obs, plant("L1", ModePreventive, ArmHoldout, "b1", "b", 90, 9)...)
	if raw := EffectOf(obs).Effect; math.Abs(raw) < 0.1 {
		t.Fatalf("the confounded raw difference is %v; the fixture should show an effect", raw)
	}
	obs = append(obs, plant("L2", ModeCorrective, ArmTreated, "c1", "a", 50, 0)...)
	obs = append(obs, plant("L2", ModeCorrective, ArmHoldout, "c1", "a", 50, 50)...)
	p := PooledEffect(obs, ModePreventive)
	if !near(p.Effect, 0) {
		t.Errorf("preventive stratified effect %v, want 0 (the corrective lesson must not enter it)", p.Effect)
	}
	if c := PooledEffect(obs, ModeCorrective); !near(c.Effect, 1) || c.Holdout.N != 50 {
		t.Errorf("corrective pooled %+v, want effect 1 over its own 50 pairs", c)
	}
}

func TestEffectsDecideFollowsSection83(t *testing.T) {
	ok := func(lo, hi float64) Interval { return Interval{Lo: lo, Hi: hi, OK: true} }
	st := func(smaller int, avoid bool) Stat {
		return Stat{Holdout: Arm{N: smaller + 5}, Treated: Arm{N: smaller}, Avoidance: avoid}
	}
	cases := []struct {
		name string
		tier Tier
		s    Stat
		iv   Interval
		want Decision
	}{
		{"before the first look", TierProbation, st(19, false), ok(0.1, 0.3), DecisionNone},
		{"lower bound above 0", TierProbation, st(20, false), ok(0.01, 0.3), DecisionPromote},
		{"lower bound above 0 but avoidance", TierProbation, st(20, true), ok(0.01, 0.3), DecisionDemote},
		{"upper bound below 0", TierProven, st(40, false), ok(-0.3, -0.01), DecisionDemote},
		{"proven stays on a wide interval", TierProven, st(40, false), ok(-0.2, 0.3), DecisionNone},
		{"proven is not promoted again", TierProven, st(40, false), ok(0.1, 0.3), DecisionNone},
		{"inside the park band", TierProbation, st(80, false), ok(-0.09, 0.09), DecisionPark},
		{"touching the park band is not inside", TierProbation, st(80, false), ok(-0.10, 0.09), DecisionNone},
		{"no lower bound above 0 at 160", TierProbation, st(160, false), ok(-0.05, 0.4), DecisionPark},
		{"no lower bound above 0 at 159", TierProbation, st(159, false), ok(-0.05, 0.4), DecisionNone},
		{"too few developers, nothing to read", TierProbation, st(160, false), Interval{}, DecisionPark},
		{"too few developers, avoidance still demotes", TierProbation, st(20, true), Interval{}, DecisionDemote},
		{"proposed moves only by a person", TierProposed, st(80, false), ok(0.1, 0.3), DecisionNone},
		{"demoted stays", TierDemoted, st(80, false), ok(0.1, 0.3), DecisionNone},
	}
	for _, c := range cases {
		if got, why := Decide(c.tier, c.s, c.iv); got != c.want || why == "" {
			t.Errorf("%s: %q (%q), want %q with a reason", c.name, got, why, c.want)
		}
	}
	for n, want := range map[int]int{0: 0, 19: 0, 20: 20, 39: 20, 40: 40, 79: 40, 80: 80, 500: 80} {
		if got := Look(n); got != want {
			t.Errorf("Look(%d) = %d, want %d", n, got, want)
		}
	}
}

// TestEvaluateEffects_LeavesOneDevelopersStrongLessonOnProbation: 160 pairs an
// arm from one install, holdout recurring half the time and treated a tenth,
// move no tier and keep no demoting verdict; the same pairs with no effect
// still park. Neither promotes: that needs the interval over developers.
func TestEvaluateEffects_LeavesOneDevelopersStrongLessonOnProbation(t *testing.T) {
	l := keyedLedger(t, t.TempDir())
	pairs := func(hrec, trec int) []Obs {
		return append(plant("npm-ci", ModePreventive, ArmHoldout, "me", "r", ParkAt, hrec),
			plant("npm-ci", ModePreventive, ArmTreated, "me", "r", ParkAt, trec)...)
	}
	ef, moves := EvaluateEffects(l, pairs(80, 16), t1)
	if v := ef.Verdicts["npm-ci"]; len(moves) != 0 || v.Decision != DecisionNone || v.IntervalOK || v.demotes() || v.AllowsPromote() ||
		v.Reason != "too few developers for org interval; not parked" {
		t.Errorf("a strong lesson of one developer: moves %+v, verdict %+v; want none, not parked", moves, v)
	}
	ef, moves = EvaluateEffects(l, pairs(40, 40), t1)
	if v := ef.Verdicts["npm-ci"]; len(moves) != 1 || moves[0].To != TierDemoted || v.Decision != DecisionPark {
		t.Errorf("a lesson with no effect: moves %+v, verdict %+v; want it parked", moves, v)
	}
}

func TestEffectsFitShrinksTowardTheKindAndReadsTheRules(t *testing.T) {
	var obs []Obs
	// A large lesson with a real effect (40% against 20%), a large null one,
	// and a tiny one whose raw effect is wild; all one kind.
	obs = append(obs, plant("big", ModePreventive, ArmHoldout, "a", "r", 200, 80)...)
	obs = append(obs, plant("big", ModePreventive, ArmTreated, "a", "r", 200, 40)...)
	obs = append(obs, plant("null", ModePreventive, ArmHoldout, "a", "r", 300, 90)...)
	obs = append(obs, plant("null", ModePreventive, ArmTreated, "a", "r", 300, 90)...)
	obs = append(obs, plant("tiny", ModePreventive, ArmHoldout, "a", "r", 4, 4)...)
	obs = append(obs, plant("tiny", ModePreventive, ArmTreated, "a", "r", 4, 0)...)
	fits := FitEffects(obs)
	by := map[string]Fitted{}
	for _, f := range fits {
		by[f.Lesson] = f
	}
	if len(fits) != 3 || fits[0].Lesson != "big" || fits[1].Lesson != "null" || fits[2].Lesson != "tiny" {
		t.Fatalf("fits %+v, want the three lessons in the order given", fits)
	}
	if b := by["big"]; b.Early != DecisionPromote || b.PPositive < PromoteP || b.Smaller != 200 {
		t.Errorf("big: %+v, want early promotion", b)
	}
	if n := by["null"]; n.Early != DecisionPark || n.PPark < ParkP || math.Abs(n.Effect) > 0.02 {
		t.Errorf("null: %+v, want early parking", n)
	}
	ti := by["tiny"]
	if ti.Early != DecisionNone || ti.Effect >= 1 || ti.Effect <= 0 || ti.Effect > 0.6 {
		t.Errorf("tiny: %+v, want its raw effect of 1 shrunk and no early move", ti)
	}
	again := FitEffects(obs)
	for i := range fits {
		if fits[i] != again[i] {
			t.Errorf("the fixed seed gave %+v then %+v", fits[i], again[i])
		}
	}
	if FitEffects(nil) != nil {
		t.Errorf("no pairs fitted something")
	}
}

func TestEffectsLedgerExposesItsV3RowsAndSkipsTheRest(t *testing.T) {
	root := t.TempDir()
	l := open(t, root, t0)
	importText(t, l, twoLessons)
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	v3, err := LabelV3{V: 3, LessonID: "npm-ci", SessionID: "s1", Label: steer.LabelRefuted, Rule: RuleV2,
		Arm: ArmTreated, Mode: ModePreventive, Opportunities: 1, Closed: true}.Line()
	if err != nil {
		t.Fatal(err)
	}
	old := `{"lesson_id":"npm-ci","session_id":"s0","at_unix_ms":1,"label":"confirmed"}`
	if err := appendLine(filepath.Join(l.dir, FileLabels), old+"\n"+string(v3)+"\nnot json\n"); err != nil {
		t.Fatal(err)
	}
	if err := l.write(); err != nil { // signs the rows put there by hand: rows no save signed are not the ledger's (lock.go)
		t.Fatal(err)
	}
	ro, err := OpenReadOnly(root, project)
	if err != nil {
		t.Fatal(err)
	}
	if ro.Quarantined || ro.Unsigned != 0 {
		t.Fatalf("premise: the signed state read as quarantined (%v) or with %d row(s) left out", ro.Quarantined, ro.Unsigned)
	}
	rows := ro.LabelRows()
	if len(rows) != 1 || rows[0].SessionID != "s1" || rows[0].Arm != ArmTreated {
		t.Fatalf("rows %+v, want the one version 3 row", rows)
	}
}

// TestLR1b_StratifiedSumsTheRepositoriesInNameOrder holds that the stratified
// effect is one number for one set of clusters. Repository "a" carries 2^54
// pairs and a difference of -1, the others 2 pairs; every product is exact, so
// the only thing that can change the result is the order the repositories are
// added in: the small weights are lost when they land after the large one. The
// clusters are handed over in descending name order, and a walk of a map of
// four entries only ever starts at one of the four rotations of that order, so
// none of them can give the ascending sum by luck. The want is added up here
// by hand, in name order, and the test first checks that the descending sum is
// a different number, so it cannot pass on data the order does not touch.
func TestLR1b_StratifiedSumsTheRepositoriesInNameOrder(t *testing.T) {
	const big = 1 << 53
	rows := map[string]cluster{
		"a": {repo: "a", dev: "d", h: [2]int{big, 0}, t: [2]int{big, big}}, // weight 2^54, difference -1
		"b": {repo: "b", dev: "d", h: [2]int{1, 0}, t: [2]int{1, 1}},       // weight 2, difference -1
		"c": {repo: "c", dev: "d", h: [2]int{1, 0}, t: [2]int{1, 1}},       // weight 2, difference -1
		"d": {repo: "d", dev: "d", h: [2]int{1, 1}, t: [2]int{1, 0}},       // weight 2, difference +1
	}
	sum := func(order string) float64 {
		var num, den float64
		for _, r := range order {
			c := rows[string(r)]
			w := float64(c.h[0] + c.t[0])
			num += w * (ratio(c.h[1], c.h[0]) - ratio(c.t[1], c.t[0]))
			den += w
		}
		return num / den
	}
	want, desc := sum("abcd"), sum("dcba")
	if want == desc {
		t.Fatalf("the data does not depend on the order (%v both ways), so it proves nothing", want)
	}
	var cs []cluster
	for _, r := range "dcba" {
		cs = append(cs, rows[string(r)])
	}
	for i := 0; i < 50; i++ {
		got, ok := stratified(cs)
		if !ok {
			t.Fatal("stratified found no repository with both arms")
		}
		if got != want {
			t.Fatalf("call %d: stratified = %v (%x), want %v (%x), the sum in repository name order", i, got, got, want, want)
		}
	}
}

func appendLine(path, s string) error {
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(path, append(b, s...), 0o600)
}
