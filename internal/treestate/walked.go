package treestate

import (
	"bytes"
	"slices"
	"time"
)

// walkEntry is a file Walk listed: its row, its path under the root,
// slashed, and whether the filter set it aside.
type walkEntry struct {
	row   Row
	rel   string
	aside bool
}

// walkFolder is a folder Walk skipped: its key and its path under the root,
// slashed.
type walkFolder struct {
	key Key
	rel string
}

// walkedFrom is Walk's answer from the files it listed and the folders it
// skipped, both in walk order. aside, where set, is asked once with every
// listed path, and its answer sets files aside only where it has one value
// per path (Filter.Aside); then the deadline is read the last time, and past
// it there is no table. The rows are put in key order, each in its section,
// and the skipped folders' keys in key order, each once.
func walkedFrom(entries []walkEntry, skipped []walkFolder, aside func(rels []string) []bool, deadline time.Time, now func() time.Time) (Walked, bool) {
	nAside := 0
	if aside != nil && len(entries) > 0 {
		rels := make([]string, len(entries))
		for i := range entries {
			rels[i] = entries[i].rel
		}
		if set := aside(rels); len(set) == len(entries) {
			for i := range entries {
				if set[i] {
					entries[i].aside = true
					nAside++
				}
			}
		}
	}
	if now().After(deadline) {
		return Walked{}, false
	}
	slices.SortFunc(entries, func(a, b walkEntry) int { return bytes.Compare(a.row.Key[:], b.row.Key[:]) })
	w := Walked{Table: make(Table, 0, len(entries)-nAside), Rels: make([]string, 0, len(entries)-nAside)}
	if nAside > 0 {
		w.Aside, w.AsideRels = make(Table, 0, nAside), make([]string, 0, nAside)
	}
	for i := range entries {
		if entries[i].aside {
			w.Aside, w.AsideRels = append(w.Aside, entries[i].row), append(w.AsideRels, entries[i].rel)
			continue
		}
		w.Table, w.Rels = append(w.Table, entries[i].row), append(w.Rels, entries[i].rel)
	}
	if len(skipped) > 0 {
		w.Skipped = make([]Key, len(skipped))
		for i := range skipped {
			w.Skipped[i] = skipped[i].key
		}
		slices.SortFunc(w.Skipped, func(a, b Key) int { return bytes.Compare(a[:], b[:]) })
		w.Skipped = slices.Compact(w.Skipped)
	}
	return w, true
}
