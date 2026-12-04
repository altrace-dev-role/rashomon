package store

// partition splits a file's lines into those keep holds on to, in order, and
// a count of the rest.
func partition(lines [][]byte, keep func([]byte) bool) (kept [][]byte, removed int) {
	for _, line := range lines {
		if keep(line) {
			kept = append(kept, line)
		} else {
			removed++
		}
	}
	return kept, removed
}

// countedLines is the multiset of lines in snapshot and not in kept, which
// partition took from snapshot in order. It holds at most len(snapshot)
// keys.
func countedLines(snapshot, kept [][]byte) map[string]int {
	counted := make(map[string]int, len(snapshot)-len(kept))
	for _, line := range snapshot {
		counted[string(line)]++
	}
	for _, line := range kept {
		counted[string(line)]--
	}
	return counted
}
