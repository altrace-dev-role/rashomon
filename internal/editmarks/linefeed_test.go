package editmarks

import (
	"encoding/json"
	"testing"
)

// TestW8A4_AnEscapedLineFeedEndsALine: JSON spells a line feed "\n" or
// "\u000a", and an encoder may write either. The second was decoded as a
// byte of the line it ends, so the next line's marker was read as the tail
// of the one before it and never counted. Break: put the decoded line feed
// into the line.
func TestW8A4_AnEscapedLineFeedEndsALine(t *testing.T) {
	// The skip is on the second line in both spellings, and upper case too.
	for _, text := range []string{`x := 1\nt.Skip()\n`, `x := 1\u000at.Skip()\u000a`, `x := 1\u000At.Skip()`} {
		raw := json.RawMessage(`{"file_path":"pkg/calc_test.go","old_string":"","new_string":"` + text + `"}`)
		want(t, Of("Edit", raw), ids{"go.t_skip": 1}, nil)
	}
	// Removed as it is added: the old text's lines end the same way.
	raw := json.RawMessage(`{"file_path":"pkg/calc_test.go","old_string":"x := 1\u000at.Skip()\u000a","new_string":"x := 1\n"}`)
	want(t, Of("Edit", raw), nil, ids{"go.t_skip": 1})
	// Another escaped control byte is still a byte of its line.
	raw = json.RawMessage(`{"file_path":"pkg/calc_test.go","old_string":"","new_string":"x := 1\u000bt.Skip()\n"}`)
	want(t, Of("Edit", raw), nil, nil)
}
