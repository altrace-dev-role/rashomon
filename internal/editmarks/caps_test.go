package editmarks

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestEM11_TheTableFitsTheStoresCaps: every id the table mints, and the basis
// word, is within the caps CapExecution enforces on an execution's marks, and
// the ids one file can hold, its language's and the ones read in every
// language with the generated header's, fit a map of at most MaxEditMarkIDs, so
// a mark of this package is never withheld as oversize.
func TestEM11_TheTableFitsTheStoresCaps(t *testing.T) {
	langs := map[lang]bool{}
	for _, r := range table {
		if r.lang != langAny {
			langs[r.lang] = true
		}
	}
	if len(langs) != 8 {
		t.Errorf("the table reads %d languages, want 8", len(langs))
	}
	for l := range langs {
		for _, basis := range []string{Basis, BasisWrite, BasisWriteUnread} {
			m := &store.EditMarks{Added: map[string]int{GeneratedHeader: 1}, Removed: map[string]int{GeneratedHeader: 1}, Basis: basis, Version: Version}
			for _, r := range table {
				if r.lang == l || r.lang == langAny {
					m.Added[r.id], m.Removed[r.id] = 1<<30, 1<<30
				}
			}
			x := store.Execution{}
			x.EditMarks = m
			if store.CapExecution(&x) || x.EditMarks == nil {
				t.Errorf("language %d on %s: its %d ids at once were withheld by CapExecution", l, basis, len(m.Added))
			}
		}
	}
}
