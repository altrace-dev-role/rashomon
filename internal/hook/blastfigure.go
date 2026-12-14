package hook

import (
	"github.com/altrace-dev-role/rashomon/internal/figure"
	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// CallersFigure is the callers figure of fn from the repository graph's index
// file at path: the distinct functions that hold a calls edge into fn, read by
// the one pass the callers read makes (indexCallers). file is the id of the
// file node fn is declared in, which that pass reads along with the edges. It
// names no language: it reads edges and nothing else.
//
// Inclusive is that count and its flag is set once the index was read, so a
// read that finds no caller is a known 0. The count is neither a lower nor an
// upper bound: an edge of any confidence makes a caller, and a call its reader
// could not see makes none.
//
// Proven is unknown by construction. The index holds no PROVEN calls fact (the
// reader of a dynamic language writes ALGORITHMIC edges alone), so ProvenKnown
// is false and Proven is 0, which a renderer never prints as a count.
//
// An error gives the zero figure and the error: an index that cannot be read
// states nothing.
func CallersFigure(path string, fn, file graph.ID) (figure.Figure, error) {
	// The red commit's stub: the proven flag set, which this figure never has,
	// and no caller counted, so each row fails on its own assertion.
	return figure.Figure{ProvenKnown: true}, nil
}
