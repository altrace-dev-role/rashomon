// Package figure is the one type the two caller-count readers share. The
// platform graph's reader (internal/platform) and the repository graph's
// reader (internal/hook) each fill a Figure and a renderer reads either, so
// neither reader imports the other. The package holds the type and nothing
// else, and imports no other package of this module.
package figure

// Figure is one count read two ways, never blended.
//
// Proven counts the distinct neighbours joined to a symbol by PROVEN calls
// facts alone. Inclusive counts those and the neighbours a may-call fact or
// an ALGORITHMIC edge names, each once, so a neighbour named by both kinds
// counts once. Inclusive is what its source states: it is not the proven
// count plus a margin, and it claims no bound in either direction.
//
// A count is a fact only while its known flag is set. A reading that could
// not be made (no log, an unreadable one, a package edited since the sync,
// an edge kind the source never holds) has its flag clear and its count 0,
// and a renderer prints "unknown" for it, never the 0. Truncated is set when
// a bounded walk stopped with more to visit: the counts are what the walk
// found before it stopped, and print with a plus sign.
type Figure struct {
	Proven         int
	Inclusive      int
	ProvenKnown    bool
	InclusiveKnown bool
	Truncated      bool
}
