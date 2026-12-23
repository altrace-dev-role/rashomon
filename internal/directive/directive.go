// Package directive is the seam between the person's standing words in a
// Claude Code session's transcript and the continuity briefing that says them
// again after a compaction (DIRECTIVE-KEEP-2026-11-02). Read, the detection
// and pairing, is row DIRECTIVE-KEEP1's; LastBoundary and Briefing, the
// moment and the slot, are COMPACT-SLOT1's. The transcript is the log and the
// briefing a projection of it: the words are read from the transcript when a
// briefing quotes them and are never kept (D160). No model, no network, and
// nothing written.
package directive

// The kinds of directive Read returns, and KindIntent, the kind of a
// Reading's Intent, which is no standing directive and which Read leaves out.
const (
	KindDirective  = "directive"
	KindCorrection = "correction"
	KindIntent     = "intent"
)

// Directive is one standing directive of the person's in a transcript.
type Directive struct {
	// Kind is KindDirective, or KindCorrection for words that restate an
	// earlier directive.
	Kind string
	// Said is the person's words, verbatim: the clause that states the
	// directive, a substring of one typed prompt, never a paraphrase. A
	// clause over slot.MaxSaidBytes (240) bytes, or one the line law refuses,
	// is still returned, and the briefing counts it withheld.
	Said string
	// Line is the number of the transcript line the words are on, counted
	// from 1, as LastBoundary counts.
	Line int
	// At is the clause's place among the clauses of its typed line, counted
	// from 0: the directives typed in one prompt share a Line.
	At int
	// Restates is the Line of the earlier directive a correction restates,
	// 0 when it restates none.
	Restates int
	// RestatesAt is the At of the directive a correction restates, beside
	// Restates.
	RestatesAt int
}

// Read is row DIRECTIVE-KEEP1's contract: every directive that stands in the
// transcript at path, in line order, each from a typed prompt of the
// person's (a user record that is not isMeta, not a peer's message, not a
// scheduled prompt and not a tool result), with each correction's Restates
// naming the directive it says again. A transcript over capBytes is not read.
// It reads through jsonscan and decodes nothing (RES-5), and keeps nothing.
// Its body is ReadAt, whose error it returns: the pass, the walk and the
// clause pass. The person's intent, the boundary and the cut are ReadAt's
// alone to give, and a start reads through ReadAt, so that it reads a
// transcript once.
func Read(transcriptPath string, capBytes int64) ([]Directive, error) {
	r, err := ReadAt(transcriptPath, capBytes)
	return r.Directives, err
}
