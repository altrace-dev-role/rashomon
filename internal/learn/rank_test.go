package learn

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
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

// TestRank12_WeightsRoundTripThroughTheRepositoryAndMissingMeansDefault: the
// fit's five numbers are the repository's, in .rashomon/rank.json under its
// root. A repository without the file ranks by the default and says no file
// gave it; a file that does not read is an error, never the default.
func TestRank12_WeightsRoundTripThroughTheRepositoryAndMissingMeansDefault(t *testing.T) {
	root := t.TempDir()
	got, kept, err := LoadRankWeights(root)
	if err != nil || kept || got != DefaultRankWeights() {
		t.Fatalf("missing file: %v, kept %v, %v", got, kept, err)
	}
	if _, err := os.Lstat(filepath.Join(root, ".rashomon")); err == nil {
		t.Fatal("a read made the .rashomon folder")
	}
	w := RankWeights{0.5, -0.25, 1, 0, 2}
	path, err := WriteRankWeights(root, w)
	want := filepath.Join(root, ".rashomon", "rank.json")
	if err != nil || path != want {
		t.Fatalf("write: path %q, want %q: %v", path, want, err)
	}
	if b, err := os.ReadFile(want); err != nil || string(b) != `{"v":1,"w":[0.5,-0.25,1,0,2]}`+"\n" {
		t.Fatalf("the file holds %q: %v", b, err)
	}
	if got, kept, err = LoadRankWeights(root); err != nil || !kept || got != w {
		t.Fatalf("round trip: %v, kept %v, %v", got, kept, err)
	}
	for _, bad := range []string{`{"v":2,"w":[1,2,3,4,5]}`, `{"v":1,"w":[1,2]}`, `{"v":1,"w":[1,2,3,4,1e9]}`, `x`} {
		if err := os.WriteFile(want, []byte(bad), 0o644); err != nil {
			t.Fatal(err)
		}
		got, kept, err := LoadRankWeights(root)
		if err == nil || kept || got != (RankWeights{}) {
			t.Errorf("%q was accepted: %v, kept %v", bad, got, kept)
		} else if !strings.Contains(err.Error(), want) {
			t.Errorf("%q: the error does not name the file: %v", bad, err)
		}
	}
	if err := os.WriteFile(want, make([]byte, RankReadCap+1), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadRankWeights(root); !errors.Is(err, regfile.ErrOverCap) {
		t.Errorf("a weights file over the read cap: %v", err)
	}
	if _, err := WriteRankWeights(root, RankWeights{0, 0, 0, 0, 1e9}); err == nil {
		t.Error("weights the reader refuses were written")
	}
	if _, _, err := LoadRankWeights(filepath.Join(root, "none")); err == nil {
		t.Error("a root that is not there gave weights")
	}
}

// TestRank12_TheWriteMakesTheIgnoreFileAndStaysInTheRepository: the write
// makes .rashomon/.gitignore where there is none, which names the temporary
// a write cut short leaves and not the weights, and a link at .rashomon
// that leaves the repository carries neither the write nor the read out.
func TestRank12_TheWriteMakesTheIgnoreFileAndStaysInTheRepository(t *testing.T) {
	root := t.TempDir()
	if _, err := WriteRankWeights(root, DefaultRankWeights()); err != nil {
		t.Fatal(err)
	}
	ignore, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(graph.IgnoreFile)))
	if err != nil || string(ignore) != graph.IgnoreLines || strings.Contains(string(ignore), "rank") {
		t.Errorf("the ignore file holds %q: %v", ignore, err)
	}
	names, err := os.ReadDir(filepath.Join(root, ".rashomon"))
	if err != nil || len(names) != 2 {
		t.Errorf(".rashomon holds %v, want the weights and the ignore file: %v", names, err)
	}
	if fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(FileRank))); err != nil || fi.Mode().Perm() != 0o644 {
		t.Errorf("the weights file: %v, %v; want one a clone can read", fi, err)
	}

	outside, linked := t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(linked, ".rashomon")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	if _, err := WriteRankWeights(linked, DefaultRankWeights()); err == nil {
		t.Error("a write went through a link out of the repository")
	}
	if left, err := os.ReadDir(outside); err != nil || len(left) != 0 {
		t.Errorf("the folder the link names holds %v: %v", left, err)
	}
	if err := os.WriteFile(filepath.Join(outside, "rank.json"), []byte(`{"v":1,"w":[9,9,9,9,9]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, kept, err := LoadRankWeights(linked); err == nil || kept {
		t.Errorf("weights were read through a link out of the repository: %v, kept %v", got, kept)
	}
}

// TestRank12_WeightsAtAPathThePersonNames: --weights FILE. The write
// replaces the file whole, a link at the name is replaced and not written
// through, and a read of a file that is not there is an error, since the
// person named it.
func TestRank12_WeightsAtAPathThePersonNames(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "w.json")
	if _, err := ReadRankWeights(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file that is not there: %v", err)
	}
	w := RankWeights{1, 2, 3, 4, 5}
	if err := WriteRankWeightsTo(path, w); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadRankWeights(path); err != nil || got != w {
		t.Fatalf("round trip: %v %v", got, err)
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 1 {
		t.Errorf("the folder holds %v, want the one file: %v", left, err)
	}
	if err := os.WriteFile(path, []byte(`{"v":1,"w":[1]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRankWeights(path); err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("a file of one weight: %v; want an error that names it", err)
	}
	if err := WriteRankWeightsTo(filepath.Join(dir, "none", "w.json"), w); err == nil {
		t.Error("a write into a folder that is not there succeeded")
	}
	target := filepath.Join(t.TempDir(), "theirs")
	if err := os.WriteFile(target, []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("no links here: %v", err)
	}
	if err := WriteRankWeightsTo(link, w); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(target); err != nil || string(b) != "theirs" {
		t.Errorf("the file the link named holds %q: %v", b, err)
	}
	if got, err := ReadRankWeights(link); err != nil || got != w {
		t.Errorf("the name holds %v: %v", got, err)
	}
}

// TestRank12_TheStoreKeepsNoWeights: the weights are no kept file of the
// store. ReplaceKept refuses the name, Owns claims none of it for purge,
// and a fit's write puts nothing under a store root.
func TestRank12_TheStoreKeepsNoWeights(t *testing.T) {
	store := t.TempDir()
	for _, name := range []string{"rank.json", FileRank} {
		if err := ReplaceKept(store, "p1", name, []byte(`{"v":1,"w":[1,2,3,4,5]}`)); err == nil {
			t.Errorf("the store kept %q", name)
		}
		if Owns(name, true) || Owns("."+name+".tmp-1", true) || Owns(name, false) {
			t.Errorf("Owns claims %q, so purge would remove a file the store never holds", name)
		}
	}
	if left, err := os.ReadDir(store); err != nil || len(left) != 0 {
		t.Errorf("the store holds %v: %v", left, err)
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
