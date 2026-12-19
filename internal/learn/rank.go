package learn

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"sort"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
)

// The brief's ranker (LEARNING.md section 12.2): a linear score over five
// features of each candidate line, weights read from a data file. This is the
// offline slice: the caller supplies the features (no graph is walked here)
// and nothing in a live brief or hook calls it yet.
const (
	// FileRank is the ranker's weights, written by the offline fit.
	FileRank = "rank.json"
	// CapRank is the most the fit writes to FileRank; RankReadCap is the
	// most a read takes of it or of a file of rows.
	CapRank     = 64 << 10
	RankReadCap = 1 << 20
	// RankFeatures is the number of features, and of weights.
	RankFeatures = 5
	// BriefMaxLines and BriefMaxBytes are the brief's budget: the lines a
	// continuity briefing holds, and its size (render's cap).
	BriefMaxLines = 6
	BriefMaxBytes = render.MaxBriefingMessageBytes
	rankRowsMax   = 100000
	rankTextMax   = 400
	rankWeightMax = 1e6
)

// RankWeights is the weight of each feature, in the order Features gives
// them: closeness, freshness, evidence, authority, usefulness.
type RankWeights [RankFeatures]float64

// DefaultRankWeights is the weight vector used where no weights file exists:
// evidence and closeness lead, then authority, freshness and past usefulness.
func DefaultRankWeights() RankWeights {
	return RankWeights{0.30, 0.15, 0.25, 0.20, 0.10}
}

// RankRow is a candidate line with the raw inputs of its five features, and,
// in a file of labelled rows, whether the fact was later needed (Label 1).
type RankRow struct {
	ID        string  `json:"id"`
	Text      string  `json:"text"`
	Hops      int     `json:"hops"`
	AgeDays   float64 `json:"age_days"`
	Evidence  float64 `json:"evidence"`
	Authority string  `json:"authority"`
	Useful    float64 `json:"useful"`
	Label     int     `json:"label,omitempty"`
}

// authorityValue is the number of a source's authority: declared 1, earned
// 0.7, inferred 0.3; ok is false for any other word.
func authorityValue(a string) (float64, bool) {
	switch a {
	case "declared":
		return 1, true
	case "earned":
		return 0.7, true
	case "inferred":
		return 0.3, true
	}
	return 0, false
}

func unit(x float64) float64 { return math.Max(0, math.Min(1, x)) }

// Features is the row's five features, each in [0, 1]: 1/(1+hops), 1/(1+age
// in months), the evidence and usefulness clamped, and the authority's value.
func (r RankRow) Features() [RankFeatures]float64 {
	auth, _ := authorityValue(r.Authority)
	return [RankFeatures]float64{
		1 / (1 + float64(r.Hops)),
		1 / (1 + r.AgeDays/30),
		unit(r.Evidence),
		auth,
		unit(r.Useful),
	}
}

// Score is the dot product of the weights and the row's features.
func (w RankWeights) Score(r RankRow) float64 {
	f := r.Features()
	var s float64
	for i := range f {
		s += w[i] * f[i]
	}
	return s
}

// checkRankRow is the row's refusal, "" for a row that is whole.
func checkRankRow(r RankRow) error {
	if _, ok := authorityValue(r.Authority); !ok {
		return fmt.Errorf("authority %q is not declared, earned or inferred", r.Authority)
	}
	switch {
	case r.ID == "" || len(r.ID) > 128:
		return errors.New("id is empty or over 128 bytes")
	case len(r.Text) > rankTextMax || strings.ContainsAny(r.Text, "\r\n"):
		return errors.New("text is over 400 bytes or has a line break")
	case r.Hops < 0 || r.AgeDays < 0 || r.Label < 0 || r.Label > 1:
		return errors.New("hops and age are not negative, and label is 0 or 1")
	}
	return nil
}

// ParseRankRows reads a file of rows, one JSON row to a line, blank lines
// left out. A file over RankReadCap, with over 100000 rows, or with a row
// that is not whole is refused, naming the line.
func ParseRankRows(b []byte) ([]RankRow, error) {
	if len(b) > RankReadCap {
		return nil, fmt.Errorf("learn: rows file is over %d bytes", RankReadCap)
	}
	var rows []RankRow
	for n := 1; len(b) > 0; n++ {
		var line []byte
		line, b, _ = bytes.Cut(b, []byte{'\n'})
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var r RankRow
		err := decode(line, &r)
		if err == nil {
			err = checkRankRow(r)
		}
		if err != nil {
			return nil, fmt.Errorf("learn: rows line %d: %w", n, err)
		}
		if len(rows) == rankRowsMax {
			return nil, fmt.Errorf("learn: rows file is over %d rows", rankRowsMax)
		}
		rows = append(rows, r)
	}
	return rows, nil
}

// rankFile is the weights file's shape.
type rankFile struct {
	V int       `json:"v"`
	W []float64 `json:"w"`
}

// ParseRankWeights reads a weights file's bytes: version 1 and exactly five
// weights, each within a million of zero.
func ParseRankWeights(b []byte) (RankWeights, error) {
	var f rankFile
	var w RankWeights
	if err := decode(b, &f); err != nil {
		return w, fmt.Errorf("learn: %s: %w", FileRank, err)
	}
	if f.V != 1 || len(f.W) != RankFeatures {
		return w, fmt.Errorf("learn: %s is not version 1 with %d weights", FileRank, RankFeatures)
	}
	for i, x := range f.W {
		if math.IsNaN(x) || math.Abs(x) > rankWeightMax {
			return w, fmt.Errorf("learn: %s weight %d is out of range", FileRank, i+1)
		}
		w[i] = x
	}
	return w, nil
}

// LoadRankWeights reads the project's weights file (at most RankReadCap); a
// project without one gets DefaultRankWeights.
func LoadRankWeights(root, project string) (RankWeights, error) {
	if err := projectElement(project); err != nil {
		return RankWeights{}, err
	}
	b, err := regfile.ReadCapped(filepath.Join(root, DirLearn, project, FileRank), RankReadCap)
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultRankWeights(), nil
	}
	if err != nil {
		return RankWeights{}, err
	}
	return ParseRankWeights(b)
}

// RankRows is the rows by score, highest first, ties by id; the input is not
// changed.
func RankRows(rows []RankRow, w RankWeights) []RankRow {
	out := append([]RankRow(nil), rows...)
	sort.SliceStable(out, func(i, j int) bool {
		si, sj := w.Score(out[i]), w.Score(out[j])
		if si != sj {
			return si > sj
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// SelectBrief keeps the best lines of rows (already ranked) within the
// budget: at most BriefMaxLines lines and BriefMaxBytes bytes, a line and
// its line break counting its length plus one. A line that does not fit is
// passed over and the next is tried; a row with no text is not a line.
func SelectBrief(ranked []RankRow) []RankRow {
	var out []RankRow
	used := 0
	for _, r := range ranked {
		if len(out) == BriefMaxLines {
			break
		}
		if r.Text == "" || used+len(r.Text)+1 > BriefMaxBytes {
			continue
		}
		used += len(r.Text) + 1
		out = append(out, r)
	}
	return out
}
