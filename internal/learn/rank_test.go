package learn

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

func rankRow(id string, hops int, age, ev float64, auth string, useful float64, label int) RankRow {
	return RankRow{ID: id, Text: "line " + id, Hops: hops, AgeDays: age, Evidence: ev, Authority: auth, Useful: useful, Label: label}
}

func TestRank12_ScoreIsTheDotProductOfWeightsAndFeatures(t *testing.T) {
	r := rankRow("a", 1, 30, 0.5, "earned", 2, 0)
	w := RankWeights{1, 2, 3, 4, 5}
	want := 0.5*1 + 0.5*2 + 0.5*3 + 0.7*4 + 1*5
	if got := w.Score(r); math.Abs(got-want) > 1e-12 {
		t.Errorf("score = %v, want %v", got, want)
	}
}

func TestRank12_RankRowsOrdersByScoreThenIDAndKeepsTheInput(t *testing.T) {
	rows := []RankRow{rankRow("b", 0, 0, 1, "declared", 1, 0), rankRow("a", 0, 0, 1, "declared", 1, 0), rankRow("c", 5, 900, 0, "inferred", 0, 0)}
	got := RankRows(rows, DefaultRankWeights())
	if got[0].ID != "a" || got[1].ID != "b" || got[2].ID != "c" {
		t.Errorf("order = %s %s %s", got[0].ID, got[1].ID, got[2].ID)
	}
	if rows[0].ID != "b" {
		t.Error("RankRows reordered its input")
	}
}

func TestRank12_SelectBriefKeepsSixLinesAnd1600Bytes(t *testing.T) {
	var rows []RankRow
	for _, id := range []string{"1", "2", "3", "4", "5", "6", "7", "8"} {
		rows = append(rows, RankRow{ID: id, Text: "t" + id})
	}
	if got := SelectBrief(rows); len(got) != 6 || got[5].ID != "6" {
		t.Errorf("kept %d lines", len(got))
	}
	big := []RankRow{{ID: "a", Text: strings.Repeat("x", 1000)}, {ID: "b", Text: strings.Repeat("y", 700)}, {ID: "c", Text: "short"}, {ID: "d"}}
	got := SelectBrief(big)
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "c" {
		t.Errorf("kept %+v", got)
	}
	exact := []RankRow{{ID: "a", Text: strings.Repeat("x", BriefMaxBytes-1)}}
	if len(SelectBrief(exact)) != 1 {
		t.Error("a line that exactly fills the budget was dropped")
	}
	exact[0].Text += "x"
	if len(SelectBrief(exact)) != 0 {
		t.Error("a line one byte over the budget was kept")
	}
}

func TestRank12_ParseRankRowsRefusesAnUnknownAuthorityAndNamesTheLine(t *testing.T) {
	ok := `{"id":"a","text":"x","authority":"declared"}`
	rows, err := ParseRankRows([]byte(ok + "\n\n" + ok + "\n"))
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows %d err %v", len(rows), err)
	}
	for _, bad := range []string{`{"id":"a","authority":"guess"}`, `{"id":"","authority":"earned"}`, `{"id":"a","authority":"earned","label":2}`, `{"id":"a","authority":"earned","hops":-1}`, `{"id":"a","authority":"earned","text":"a\nb"}`, `nope`} {
		_, err := ParseRankRows([]byte(ok + "\n" + bad))
		if err == nil || !strings.Contains(err.Error(), "line 2") {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
	if _, err := ParseRankRows(make([]byte, RankReadCap+1)); err == nil {
		t.Error("a file over the cap was read")
	}
}

func TestRank12_FitRecoversAPlantedWeightVectorDeterministically(t *testing.T) {
	var rows []RankRow
	for i := 0; i < 40; i++ {
		label := 0
		if i%3 == 0 {
			label = 1
		}
		rows = append(rows, rankRow(string(rune('a'+i%26)), i%4, float64(i*7%90), float64(i%5)/4, []string{"declared", "earned", "inferred"}[i%3], float64(i%7)/6, label))
	}
	w1, err := FitRank(rows, RankRidge)
	if err != nil {
		t.Fatal(err)
	}
	w2, _ := FitRank(rows, RankRidge)
	if w1 != w2 {
		t.Error("two fits of the same rows differ")
	}
	// A feature that alone decides the label gets the largest weight.
	var sep []RankRow
	for i := 0; i < 30; i++ {
		l := i % 2
		sep = append(sep, rankRow("s", 3, 100, float64(l), "inferred", 0.5, l))
	}
	w, err := FitRank(sep, 0.01)
	if err != nil {
		t.Fatal(err)
	}
	for i, x := range w {
		if i != 2 && math.Abs(x) >= w[2] {
			t.Errorf("weight %d = %v not below evidence %v", i, x, w[2])
		}
	}
	if _, err := FitRank(nil, RankRidge); err == nil {
		t.Error("an empty fit succeeded")
	}
	if _, err := FitRank(rows, 0); err == nil {
		t.Error("a fit with no ridge succeeded")
	}
}

func TestRank12_WeightsRoundTripThroughTheKeptFileAndMissingMeansDefault(t *testing.T) {
	root := t.TempDir()
	got, err := LoadRankWeights(root, "p1")
	if err != nil || got != DefaultRankWeights() {
		t.Fatalf("missing file: %v %v", got, err)
	}
	w := RankWeights{0.5, -0.25, 1, 0, 2}
	if err := WriteRankWeights(root, "p1", w); err != nil {
		t.Fatal(err)
	}
	if got, err = LoadRankWeights(root, "p1"); err != nil || got != w {
		t.Fatalf("round trip: %v %v", got, err)
	}
	path := filepath.Join(root, DirLearn, "p1", FileRank)
	for _, bad := range []string{`{"v":2,"w":[1,2,3,4,5]}`, `{"v":1,"w":[1,2]}`, `{"v":1,"w":[1,2,3,4,1e9]}`, `x`} {
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadRankWeights(root, "p1"); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if err := os.WriteFile(path, make([]byte, RankReadCap+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRankWeights(root, "p1"); err == nil {
		t.Error("a weights file over the read cap was read")
	}
	if _, err := LoadRankWeights(root, "../x"); err == nil {
		t.Error("a path-shaped project was accepted")
	}
}

func TestRank12_RankFileIsAKeptFileWithItsCap(t *testing.T) {
	root := t.TempDir()
	if err := ReplaceKept(root, "p1", FileRank, []byte(`{"v":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceKept(root, "p1", FileRank, make([]byte, CapRank+1)); !errors.Is(err, ErrOverCap) {
		t.Errorf("over cap: %v", err)
	}
	if err := ReplaceKept(root, "p1", FileRank, []byte(`{"k":"`+secretValue+`"}`)); !errors.Is(err, slot.ErrSecretShaped) {
		t.Errorf("secret: %v", err)
	}
	if !Owns(FileRank, true) || !Owns("."+FileRank+".tmp-1", true) || Owns(FileRank, false) {
		t.Error("Owns does not claim rank.json in a project's directory only")
	}
}

func TestRank12_RecallAtKAndPrecisionOfSample(t *testing.T) {
	needed := map[string]bool{"a": true, "c": true, "z": true, "n": false}
	ranked := []string{"a", "b", "c", "a", "d"}
	cases := []struct {
		k    int
		want float64
	}{{0, 0}, {1, 1.0 / 3}, {3, 2.0 / 3}, {5, 2.0 / 3}, {99, 2.0 / 3}, {-1, 0}}
	for _, c := range cases {
		if got, ok := RecallAtK(ranked, needed, c.k); !ok || math.Abs(got-c.want) > 1e-12 {
			t.Errorf("recall@%d = %v %v, want %v", c.k, got, ok, c.want)
		}
	}
	if _, ok := RecallAtK(ranked, map[string]bool{"a": false}, 3); ok {
		t.Error("recall of nothing needed is defined")
	}
	if got, ok := PrecisionOfSample([]string{"a", "b", "c", "d"}, needed); !ok || got != 0.5 {
		t.Errorf("precision = %v %v", got, ok)
	}
	if _, ok := PrecisionOfSample(nil, needed); ok {
		t.Error("precision of an empty sample is defined")
	}
}
