package acceptance

import "strings"

// The leads a part of the Stop's end line opens with (card ENDLINE1): the
// prefix for the line's first part, and for each part after it the
// continuation, the prefix's width in spaces. doneFlagLead opens part 1, the
// done flag, which is always the line's first part where it prints.
const (
	endLead      = "※ rashomon: "
	endPad       = "            "
	doneFlagLead = endLead + "done was claimed; the record shows "
)

// endPart reports whether sentence is one whole line of the end line line,
// after the prefix where it is the line's first part or after the
// continuation where a part printed before it (card ENDLINE1 part 2): a
// problem sentence keeps its words and its line wherever the done flag or the
// state puts it. Whole, so "1 recorded failure." is not read in "1 recorded
// failure, besides 1 missing program.". Break: compare by Contains, and a
// sentence the clause was cut from still passes.
func endPart(line, sentence string) bool {
	for _, l := range strings.Split(line, "\n") {
		if l == endLead+sentence || l == endPad+sentence {
			return true
		}
	}
	return false
}
