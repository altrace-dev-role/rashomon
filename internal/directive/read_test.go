package directive

import (
	"errors"
	"slices"
	"testing"
)

// TestKEEP1_ReadIsReadAtsDirectives: Read returns the directives ReadAt
// reads, in line order, with ReadAt's error, and no typed line that states
// none. Break: return none, drop the error, or return a line that is no
// directive, and this fails.
func TestKEEP1_ReadIsReadAtsDirectives(t *testing.T) {
	path := writeTranscript(t,
		cutUser("u1", "", "fix the login test"),
		cutAsst("a1", "u1"),
		cutUser("u2", "a1", "always run vet before merges"),
		cutAsst("a2", "u2"),
		cutUser("u3", "a2", "never push to main"),
	)
	want := []Directive{{KindDirective, "always run vet before merges", 3, 0, 0, 0}, {KindDirective, "never push to main", 5, 0, 0, 0}}
	if got, err := Read(path, ctx1Cap); err != nil || !slices.Equal(got, want) {
		t.Errorf("Read = %+v, %v; want %+v", got, err, want)
	}
	bare := writeTranscript(t, `{"type":"user","uuid":"u1","parentUuid":null,"message":{"role":"user","content":"always run vet before merges"}}`)
	if got, err := Read(bare, ctx1Cap); !errors.Is(err, ErrNoMark) || len(got) != 0 {
		t.Errorf("Read of a transcript with no mark = %+v, %v; want none and ErrNoMark", got, err)
	}
	if got, err := Read(path, 10); !errors.Is(err, ErrTooLarge) || len(got) != 0 {
		t.Errorf("Read over the cap = %+v, %v; want none and ErrTooLarge", got, err)
	}
}
