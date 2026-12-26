package engine

import "github.com/altrace-ai/rashomon/internal/graph"

// An index of one unit, as a repository with one manifest has. Every file is
// in the unit, so the consumers are read against the target file (consumers).

// byFile is whether the consumers are read against the target file and not
// the unit: the index holds one unit, and the request resolved to a file.
func (r Roles) byFile() bool { return r.OneUnit && r.File != "" }

// outsideTarget is whether file, in unit, can be a consumer: another unit's
// file, or, read by file, another production file.
func (r Roles) outsideTarget(file graph.ID, unit string) bool {
	if r.byFile() {
		return file != r.File && fileRole(file) == roleProd
	}
	return unit != r.Path
}

// fileUses is what calls, references or imports a file: the file itself or
// anything it declares, its module among them, which is what an import of it
// ends at.
func fileUses(g Reader, rev graph.Rev, file graph.ID) []graph.ID {
	ids := []graph.ID{file}
	for _, e := range g.Out(file, rev, graph.Declares) {
		ids = append(ids, e.Dst)
	}
	var uses []graph.ID
	for _, id := range ids {
		for _, e := range g.In(id, rev, graph.Calls, graph.MayCall, graph.References, graph.Imports) {
			uses = append(uses, e.Src)
		}
	}
	return uses
}

// wordScore is how well the prompt's words reach a consumer: the best scope
// score of the file and its consuming symbols.
func wordScore(rows []ScopeRow) func(*RoleFile) float64 {
	lex := map[graph.ID]float64{}
	for _, row := range rows {
		lex[row.ID] = row.Score
	}
	return func(rf *RoleFile) float64 {
		best := lex[rf.File]
		for _, m := range rf.Members {
			best = max(best, lex[m])
		}
		return best
	}
}
