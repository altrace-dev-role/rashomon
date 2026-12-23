package pylite

import (
	"errors"
	"strings"
	"testing"
)

// TestVD2b_BracketsNestedTooFarAreRefused: at the line that goes past.
func TestVD2b_BracketsNestedTooFarAreRefused(t *testing.T) {
	for _, c := range []struct{ deep, line int }{{maxBrackets, 0}, {maxBrackets + 1, 2}} {
		err := balanced("a = 1\nb = " + strings.Repeat("(", c.deep) + strings.Repeat(")", c.deep) + "\n")
		var pe parseError
		if errors.As(err, &pe); pe.line != c.line {
			t.Errorf("%d brackets: %v; want the refusal at line %d, 0 for none", c.deep, err, c.line)
		}
	}
}
