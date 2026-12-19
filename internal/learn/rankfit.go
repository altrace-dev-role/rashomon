package learn

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

// RankRidge is the ridge penalty of the fit: it keeps the system solvable and
// the weights small where rows are few or two features move together.
const RankRidge = 0.1

// FitRank fits the weights by ridge-regularised least squares over labelled
// rows (Label 1: the fact was later needed): it solves (X'X + lambda I) w =
// X'y by Gaussian elimination with partial pivoting. No randomness: the same
// rows give the same weights.
func FitRank(rows []RankRow, lambda float64) (RankWeights, error) {
	var w RankWeights
	if len(rows) == 0 {
		return w, errors.New("learn: no labelled rows to fit")
	}
	if !(lambda > 0) || math.IsInf(lambda, 0) {
		return w, errors.New("learn: the ridge penalty must be positive")
	}
	var a [RankFeatures][RankFeatures + 1]float64
	for _, r := range rows {
		f := r.Features()
		for i := range f {
			for j := range f {
				a[i][j] += f[i] * f[j]
			}
			a[i][RankFeatures] += f[i] * float64(r.Label)
		}
	}
	for i := range a {
		a[i][i] += lambda
	}
	return solveRank(a)
}

// solveRank is Gaussian elimination with partial pivoting on the augmented
// matrix, then back substitution.
func solveRank(a [RankFeatures][RankFeatures + 1]float64) (RankWeights, error) {
	var w RankWeights
	const n = RankFeatures
	for c := 0; c < n; c++ {
		p := c
		for r := c + 1; r < n; r++ {
			if math.Abs(a[r][c]) > math.Abs(a[p][c]) {
				p = r
			}
		}
		if math.Abs(a[p][c]) < 1e-12 {
			return w, errors.New("learn: the fit is singular")
		}
		a[c], a[p] = a[p], a[c]
		for r := c + 1; r < n; r++ {
			k := a[r][c] / a[c][c]
			for j := c; j <= n; j++ {
				a[r][j] -= k * a[c][j]
			}
		}
	}
	for i := n - 1; i >= 0; i-- {
		s := a[i][n]
		for j := i + 1; j < n; j++ {
			s -= a[i][j] * w[j]
		}
		w[i] = s / a[i][i]
		if math.IsNaN(w[i]) || math.Abs(w[i]) > rankWeightMax {
			return RankWeights{}, errors.New("learn: the fit is out of range")
		}
	}
	return w, nil
}

// WriteRankWeights writes the weights file of a project through ReplaceKept,
// so it is capped, checked for a secret shape, and written whole or not at
// all.
func WriteRankWeights(root, project string, w RankWeights) error {
	b, err := json.Marshal(rankFile{V: 1, W: w[:]})
	if err != nil {
		return fmt.Errorf("learn: %w", err)
	}
	return ReplaceKept(root, project, FileRank, append(b, '\n'))
}
