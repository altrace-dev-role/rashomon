package platform

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"
)

// scanResolve is ResolveLink as it was before the index: each step of the way
// a scan of every link. It is the rule the index must keep.
func scanResolve(links []SymbolLink, id string) string {
	seen := map[string]bool{}
	for at := id; !seen[at]; {
		seen[at] = true
		next := ""
		for _, l := range links {
			if l.FromID != at || l.ToID == at || l.ToID == next {
				continue
			}
			if next != "" {
				return id
			}
			next = l.ToID
		}
		if next == "" {
			return at
		}
		at = next
	}
	return id
}

// scanRenamed is renamed as it was before the index, over scanResolve.
func scanRenamed(links []SymbolLink, names []string) map[string][]string {
	out := map[string][]string{}
	for _, l := range links {
		for _, name := range names {
			if !named([]byte(l.FromID), name) {
				continue
			}
			if to := scanResolve(links, l.FromID); to != l.FromID && !slices.Contains(out[name], to) {
				out[name] = append(out[name], to)
			}
		}
	}
	for _, ids := range out {
		slices.Sort(ids)
	}
	return out
}

// TestPL10_TheLinkIndexKeepsTheScansAnswers (W6-2): links are looked up by the
// id they rename, and an id's answer is kept for the ways that meet it, so
// what one index says of an id must not depend on which ids were asked
// before. Over every set of links among four ids, self links, cycles and
// steps with two answers among them, the index gives each id what the scan
// of every link gave, asked in either order, and renamed gives the same ids
// for the same names. Break: keep the answer of a way that came back on
// itself as the answer of the ids on it, or follow the first of two answers,
// and a set here differs.
func TestPL10_TheLinkIndexKeepsTheScansAnswers(t *testing.T) {
	ids := [...]string{"func:m/a.F", "func:m/b.F", "method:m/c.T.G", "func:m/d.G"}
	names := []string{"F", "G", "T.G", "Absent"}
	n := len(ids)
	for mask := 0; mask < 1<<(n*n); mask++ {
		var links []SymbolLink
		for i := 0; i < n*n; i++ {
			if mask>>i&1 == 1 {
				links = append(links, SymbolLink{"c1", "c2", ids[i/n], ids[i%n]})
			}
		}
		up, down := indexLinks(links), indexLinks(links)
		for i := range ids {
			if got, want := up.resolve(ids[i]), scanResolve(links, ids[i]); got != want {
				t.Fatalf("links %v: %s resolves to %s, asked in order; the scan gives %s", links, ids[i], got, want)
			}
			j := n - 1 - i
			if got, want := down.resolve(ids[j]), scanResolve(links, ids[j]); got != want {
				t.Fatalf("links %v: %s resolves to %s, asked in reverse; the scan gives %s", links, ids[j], got, want)
			}
		}
		if got, want := renamed(links, names), scanRenamed(links, names); !reflect.DeepEqual(got, want) {
			t.Fatalf("links %v: renamed %v; the scan gives %v", links, got, want)
		}
	}
}

// TestPL10_ManyLinksResolveInOnePass (W6-2): a links file holds as many
// lines as fit under its cap and a prompt's read resolves every one a name
// spells, so the work must grow with the links and not with their square.
// A chain of twenty thousand renames of one name, a fan of as many symbols
// each renamed once, and as many links from one id (two answers, so none)
// each resolve inside the bound; by a scan of every link per step the chain
// alone is some 10^12 comparisons. Break: resolve by the scan, or look a
// name's ids up in a list as they are gathered, and this does not end in
// time.
func TestPL10_ManyLinksResolveInOnePass(t *testing.T) {
	const n = 20000
	id := func(group string, i int) string { return fmt.Sprintf("func:m/%s%05d.F", group, i) }
	var chain, fan, split []SymbolLink
	var fanned []string
	for i := 0; i < n; i++ {
		chain = append(chain, SymbolLink{"c1", "c2", id("chain", i), id("chain", i+1)})
		fan = append(fan, SymbolLink{"c1", "c2", id("from", i), id("to", i) + "2"})
		fanned = append(fanned, id("to", i)+"2")
		split = append(split, SymbolLink{"c1", "c2", id("one", 0), id("many", i)})
	}
	type result struct {
		chain, fan, split map[string][]string
		first, last       string
	}
	done := make(chan result, 1)
	go func() {
		done <- result{
			chain: renamed(chain, []string{"F"}),
			fan:   renamed(fan, []string{"F"}),
			split: renamed(split, []string{"F"}),
			first: ResolveLink(chain, id("chain", 0)),
			last:  ResolveLink(chain, id("chain", n)),
		}
	}()
	select {
	case got := <-done:
		end := id("chain", n)
		if want := map[string][]string{"F": {end}}; !reflect.DeepEqual(got.chain, want) {
			t.Errorf("a chain of %d renames: %d ids for F, want the last name alone", n, len(got.chain["F"]))
		}
		if !reflect.DeepEqual(got.fan["F"], fanned) {
			t.Errorf("a fan of %d renames: %d ids for F, want each new name once, sorted", n, len(got.fan["F"]))
		}
		if len(got.split) != 0 {
			t.Errorf("one id with %d answers: %d ids for F, want none", n, len(got.split["F"]))
		}
		if got.first != end || got.last != end {
			t.Errorf("ResolveLink over the chain: %s from its start and %s from its end, want %s", got.first, got.last, end)
		}
	case <-time.After(30 * time.Second):
		t.Fatalf("%d links did not resolve in 30s: the work grows with their square", n)
	}
}
