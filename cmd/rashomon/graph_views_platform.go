package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/platform"
)

const platformResolveTimeout = 2 * time.Second

// placeFromPlatform checks the synced Go symbols file via platform.Resolve when
// the graph index knows no node with that name (PF-PL8). It returns ok only
// when pgraph sync holds one exact declaration.
func (g readGraph) placeFromPlatform(name string) (platform.Place, bool) {
	if g.root == "" {
		return platform.Place{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), platformResolveTimeout)
	defer cancel()
	p, err := platform.Resolve(ctx, g.root, name)
	if err != nil || p.ID == "" {
		return platform.Place{}, false
	}
	return p, true
}

// moreFromPlatform asks platform.Resolve for every matching synced Go symbol
// when engine.Impact capped its candidate list at 10 (PF-PL8), returning the
// candidates not already present in shownNear. Each shown node accounts for
// one candidate at most (hasCandidate), the node with the longest directory
// first, so of two packages whose paths end alike the deeper one takes its
// own. The candidates are the sync's ids, not names the index knows.
func (g readGraph) moreFromPlatform(name string, shownNear []graph.ID) []string {
	if g.root == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), platformResolveTimeout)
	defer cancel()
	_, err := platform.Resolve(ctx, g.root, name)
	var pr *platform.NameRefused
	if !errors.As(err, &pr) {
		return nil
	}
	deepest := slices.Clone(shownNear)
	slices.SortStableFunc(deepest, func(a, b graph.ID) int { return len(symDir(b)) - len(symDir(a)) })
	taken := make([]bool, len(pr.Candidates))
	for _, id := range deepest {
		for i, cand := range pr.Candidates {
			if !taken[i] && hasCandidate(id, cand) {
				taken[i] = true
				break
			}
		}
	}
	var extra []string
	for i, cand := range pr.Candidates {
		if !taken[i] {
			extra = append(extra, cand)
		}
	}
	return extra
}

// cutNamed is how many of extra, the sync's ids moreFromPlatform added to a
// refusal, are a node the refusal cut: a symbol of the index that is not in
// shownNear and that hasCandidate says the id names. Only those are nodes of
// the refusal's count that now have a line. A candidate the index holds no
// node for (declared since the index was made), and one hasCandidate cannot
// tell from a listed node (a package at the repository's root), is a line
// more and no node fewer. Each node accounts for one candidate at most.
//
// Cost: one pass over the index's nodes, on a refusal only. Every candidate
// ends in name's last element, so a node whose id does not is passed over
// before its id is split.
func (g readGraph) cutNamed(name string, extra []string, shownNear []graph.ID) int {
	if len(extra) == 0 {
		return 0
	}
	last := name[strings.LastIndexByte(name, '.')+1:]
	taken := make([]bool, len(extra))
	n := 0
	for _, node := range g.s.Nodes(g.rev) {
		if node.Kind != "sym" || !strings.HasSuffix(string(node.ID), last) || slices.Contains(shownNear, node.ID) {
			continue
		}
		for i, cand := range extra {
			if !taken[i] && hasCandidate(node.ID, cand) {
				taken[i] = true
				n++
				break
			}
		}
	}
	return n
}

// symDir is a symbol id's unit path (graph.SymID's third part), "" for a
// node that is no symbol.
func symDir(id graph.ID) string {
	p := strings.SplitN(string(id), ":", 5)
	if len(p) < 5 || p[0] != "sym" {
		return ""
	}
	return p[2]
}

// hasCandidate reports that id, a node of the index, is the symbol the sync
// calls cand. The two name one symbol differently: the index by the
// package's directory, its kind and its name in the package
// (sym:<lang>:<dir>:<kind>:<Name>, graph.SymID), the sync by the kind and
// the package's import path (<kind>:<import path>.<Name>). They are the
// same where the kind and the name are equal and the import path is the
// directory or ends in it, which a package's path does in a module whose
// own path ends in its directory. A package at the repository's root, and
// one in a module whose path ends otherwise, match nothing here, so their
// symbols are listed under both ids and none is left out.
func hasCandidate(id graph.ID, cand string) bool {
	kind, qualified := symName(id)
	dir := symDir(id)
	if qualified == "" || dir == "" || dir == "." {
		return false
	}
	ckind, rest, ok := strings.Cut(cand, ":")
	if !ok || ckind != kind {
		return false
	}
	pkg, ok := strings.CutSuffix(rest, "."+qualified)
	return ok && (pkg == dir || strings.HasSuffix(pkg, "/"+dir))
}
