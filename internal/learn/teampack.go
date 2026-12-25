package learn

import (
	"cmp"
	"fmt"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// teamPackLessons is the rows of a team pack (PF-HD7) as the lessons Import
// screens and adds at proposed: each row's clause, or its title where it has
// none. knowledge.ParsePackFor decides whether the pack is good at now and is
// one for the repository rid, as it does for `rashomon graph knowledge import`. A
// text that names a host refuses the whole pack here, since a person could
// never approve it; the error names the row and not the host.
//
// The approval a pack's rows carry is another person's on another machine, so
// it is not read: a lesson is approved here or not at all (PF-HD5).
func teamPackLessons(b []byte, now time.Time, rid string) ([]Lesson, error) {
	rows, err := knowledge.ParsePackFor(b, now, rid)
	if err != nil {
		return nil, fmt.Errorf("learn: nothing was imported: %w", err)
	}
	out := make([]Lesson, 0, len(rows))
	for i, r := range rows {
		text := cmp.Or(r.Clause, r.Title)
		if slot.RefuseHosts(text) != nil {
			return nil, fmt.Errorf("learn: team pack row %d: the text names a host or an address, so nothing was imported", i+1)
		}
		out = append(out, Lesson{ID: packLessonID(r.ID), Text: text, Source: SourcePack, Tainted: true})
	}
	return out, nil
}

// packLessonID is a row's id as a lesson's. An id a tool made ends in digest
// digits, and with its prefix it is long enough for the entropy test to take
// for a key, so slot.LessonID would refuse the whole import. It becomes pack-
// and those digits, which is short enough to pass and the same each time.
func packLessonID(id string) string {
	if digits, ok := knowledge.GeneratedID(id); ok {
		return "pack-" + digits
	}
	return id
}
