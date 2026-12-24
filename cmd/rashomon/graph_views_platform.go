package main

import (
	"context"
	"errors"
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
// candidates not already present in shownNear.
func (g readGraph) moreFromPlatform(name string, shownNear []graph.ID) []string {
	if g.root == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), platformResolveTimeout)
	defer cancel()
	_, err := platform.Resolve(ctx, g.root, name)
	var pr *platform.NameRefused
	if !errors.As(err, &pr) || len(pr.Candidates) <= len(shownNear) {
		return nil
	}
	var extra []string
	for _, cand := range pr.Candidates {
		if !hasCandidate(shownNear, cand) {
			extra = append(extra, cand)
		}
	}
	return extra
}

func hasCandidate(shownNear []graph.ID, cand string) bool {
	for _, id := range shownNear {
		s := string(id)
		if s == cand || strings.HasSuffix(s, ":"+cand) {
			return true
		}
	}
	return false
}
