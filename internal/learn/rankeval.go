package learn

// RecallAtK is the share of the needed facts (the true entries of needed)
// that are among the first k ids of ranked, each id counted once; ok is false
// where nothing was needed, as there is no share of nothing.
func RecallAtK(ranked []string, needed map[string]bool, k int) (recall float64, ok bool) {
	total := 0
	for _, n := range needed {
		if n {
			total++
		}
	}
	if total == 0 {
		return 0, false
	}
	if k > len(ranked) {
		k = len(ranked)
	}
	seen := map[string]bool{}
	hit := 0
	for _, id := range ranked[:max(k, 0)] {
		if needed[id] && !seen[id] {
			hit++
		}
		seen[id] = true
	}
	return float64(hit) / float64(total), true
}

// PrecisionOfSample is the share of a sample of shown lines (the ids a
// reviewer judged without seeing their rank) that were needed; ok is false
// for an empty sample.
func PrecisionOfSample(sample []string, needed map[string]bool) (precision float64, ok bool) {
	if len(sample) == 0 {
		return 0, false
	}
	hit := 0
	for _, id := range sample {
		if needed[id] {
			hit++
		}
	}
	return float64(hit) / float64(len(sample)), true
}
