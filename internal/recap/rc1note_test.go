package recap

import (
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestRC1note_TheNoteOwesAnUnknownRowNoRunPassed (RC-1, 12-02, rulings 64 to
// 67): an unknown Go row whose mark says no run since the edit passed is in
// the next prompt's note, and the person's lines print nothing for it, never
// "not run since the edit" (ruling 54's condition on the mark); an unknown
// row with no mark is in neither; a marked Python unit stays out of the
// note, whose words name go test (parity row 6). Break: let OwedPackages
// read owedFamilies again, and pkg drops out of the note; let platformLines
// read the mark, and pkg gets a person's line.
func TestRC1note_TheNoteOwesAnUnknownRowNoRunPassed(t *testing.T) {
	unknown := verify.ObligationUnknown
	view := row6View([]verify.ObligationState{unknown, unknown, unknown},
		pgFam("", "pkg", "."), pgFam("", "lib", "."), pgFam(verify.PlatformPython, "app", "."))
	view.Obligations[0].NoPassSince = true
	view.Obligations[2].NoPassSince = true
	if got := OwedPackages(view); !slices.Equal(got, []string{"pkg"}) {
		t.Errorf("OwedPackages = %q, want [pkg]", got)
	}
	if got := PlatformLines(view, false); got != "" {
		t.Errorf("PlatformLines = %q, want none for unknown rows", got)
	}
}

// TestRC1note_TheNoteHoldsEveryOwedFamily: over every state and mark of two
// Go rows, the note's packages hold every package the person's lines name
// (owedFamilies), and a met row with no mark is never in the note. Break:
// drop the open-or-unmet half of debtFamilies, and a row built with no mark,
// as row6View builds them, drops out of the note.
func TestRC1note_TheNoteHoldsEveryOwedFamily(t *testing.T) {
	states := []verify.ObligationState{verify.ObligationMet, verify.ObligationUnmet, verify.ObligationOpen, verify.ObligationUnknown}
	for _, first := range states {
		for _, second := range states {
			for mark := 0; mark < 4; mark++ {
				view := row6View([]verify.ObligationState{first, second}, pgFam("", "pkg", "."), pgFam("", "lib", "."))
				view.Obligations[0].NoPassSince = mark&1 != 0
				view.Obligations[1].NoPassSince = mark&2 != 0
				note := OwedPackages(view)
				for _, owed := range owedFamilies(view) {
					if !slices.Contains(note, owed.f.Dir) {
						t.Errorf("%s/%s mark %d: the person's lines name %s, the note %q does not", first, second, mark, owed.f.Dir, note)
					}
				}
				for index, row := range view.Obligations {
					if row.State == verify.ObligationMet && !row.NoPassSince && slices.Contains(note, view.Platform.Families[index].Dir) {
						t.Errorf("%s/%s mark %d: met row %s with no mark is in the note %q", first, second, mark, view.Platform.Families[index].Dir, note)
					}
				}
			}
		}
	}
}
