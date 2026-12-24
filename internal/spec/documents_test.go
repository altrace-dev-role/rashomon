package spec

import (
	"slices"
	"testing"
)

// TestLRN26_DocumentedInIsAPathBelowTheRoot: a rule's documented_in is at most
// 16 plain relative paths. Break: take "..", and a spec names a file outside
// the project.
func TestLRN26_DocumentedInIsAPathBelowTheRoot(t *testing.T) {
	docs := func(list string) string { return withRule(kv{"documented_in", list}) }
	path := func(int) string { return `"CLAUDE.md"` }
	const at = "/rules/0/documented_in"
	runRows(t, []row{
		ok("two files", docs(`["CLAUDE.md", ".claude/rules/api style.md"]`)),
		ok("at the cap", docs("["+many(MaxDocuments, path)+"]")),
		over("over the cap", docs("["+many(MaxDocuments+1, path)+"]"), ReasonTooMany, at, MaxDocuments),
		bad("no file", docs(`[]`), ReasonEmpty, at),
		bad("an absolute path", docs(`["/etc/CLAUDE.md"]`), ReasonDocument, at+"/0"),
		bad("a parent", docs(`["docs/../../CLAUDE.md"]`), ReasonDocument, at+"/0"),
		bad("the root", docs(`["."]`), ReasonDocument, at+"/0"),
		bad("a pattern", docs(`["docs/*.md"]`), ReasonDocument, at+"/0"),
		bad("another type", docs(`"CLAUDE.md"`), ReasonType, at),
	})
	f, _, err := Parse([]byte(docs(`["CLAUDE.md"]`)))
	if err != nil || !slices.Equal(f.Rules[0].DocumentedIn, []string{"CLAUDE.md"}) {
		t.Errorf("parsed %+v, %v", f, err)
	}
}
