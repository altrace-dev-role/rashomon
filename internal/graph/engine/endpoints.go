package engine

import (
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// orderEndpoints is ids in the order a hub's line names them. The line names
// the first few and counts the rest (slot's cut), so the order decides which
// are said: code before tests, and within each the repositories in turn, one
// endpoint each a round, so that no repository's many hide another's one.
func orderEndpoints(ids []slot.Ident) []slot.Ident {
	if len(ids) < 2 {
		return ids
	}
	var code, tests []slot.Ident
	for _, id := range ids {
		if testEndpoint(id) {
			tests = append(tests, id)
		} else {
			code = append(code, id)
		}
	}
	return append(byRepoInTurn(code), byRepoInTurn(tests)...)
}

// byRepoInTurn is ids round-robin over their repositories: the others
// (slot.Elsewhere's form) by name, then this one, each repository's own
// endpoints in the order ids has them.
func byRepoInTurn(ids []slot.Ident) []slot.Ident {
	var repos []string
	var local []slot.Ident
	foreign := map[string][]slot.Ident{}
	for _, id := range ids {
		repo, _, ok := strings.Cut(string(id), "#")
		if !ok {
			local = append(local, id)
			continue
		}
		if len(foreign[repo]) == 0 {
			repos = append(repos, repo)
		}
		foreign[repo] = append(foreign[repo], id)
	}
	slices.Sort(repos)
	groups := make([][]slot.Ident, 0, len(repos)+1)
	for _, repo := range repos {
		groups = append(groups, foreign[repo])
	}
	groups = append(groups, local)
	out := make([]slot.Ident, 0, len(ids))
	for i := 0; len(out) < len(ids); i++ {
		for _, g := range groups {
			if i < len(g) {
				out = append(out, g[i])
			}
		}
	}
	return out
}

// testEndpoint reports an endpoint whose path, in whichever repository, is a
// test's by the common marks: a test directory, a test or spec suffix before
// the file's extension, or, where the name is a dotted module's, a test
// package or a module named test_.
func testEndpoint(id slot.Ident) bool {
	s := string(id)
	if _, name, ok := strings.Cut(s, "#"); ok {
		s = name
	}
	s = strings.ToLower(s)
	for _, dir := range [...]string{"test/", "tests/", "test.", "tests."} {
		if strings.HasPrefix(s, dir) {
			return true
		}
	}
	for _, mark := range [...]string{"/test/", "/tests/", "_test.", ".test.", "_spec.", ".spec.", ".test_", ".tests."} {
		if strings.Contains(s, mark) {
			return true
		}
	}
	return false
}
