package recap

import (
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The words of the green turn gates, moved here from gateset.go unchanged
// (Law 10): how greensBy groups them by repository and by phrase, and how
// greenLines words the groups and counts the ones past maxBeside. TestFUN15b
// scans this file as it scans gateset.go.

// greenWords is how greensBy words the green turn gates.
type greenWords struct {
	indexed bool // each wrapped run's call in its own phrase
	// named groups the greens by repository, the snapshot's first, and names
	// each other one; v, where set, gives own-word greens there elsewhere's
	// phrase, else they read "in '<repo>'".
	named bool
	v     *verify.StopView
	// tail follows the snapshot's own greens where they are all in their own
	// words, or always.
	tail   string
	always bool
}

// greenGroup is one repository's green turn gates as greensBy words them:
// its own-word greens, by phrase; its other-argument greens; its wrapped ones.
type greenGroup struct {
	in              string // " in <place>", "" at the snapshot's root
	own             []greenOwn
	others, wrapped []string
}

// greenOwn is the own-word greens of a group that one phrase places.
type greenOwn struct {
	phrase string
	names  []string
}

// named is how many checks the group's words name.
func (gr *greenGroup) named() int {
	n := len(gr.others) + len(gr.wrapped)
	for _, o := range gr.own {
		n += len(o.names)
	}
	return n
}

// greensBy is greens grouped by repository where w.named (each a place's
// own-word greens, by phrase; its other-argument greens; its wrapped ones),
// the start repository's group first and capped at k as passed caps it, each
// other repository's printed whole (the owner's item (dd)) up to maxBeside
// checks over them all (greenLines); groups "; "-joined. Without w.named
// there is one group and the line is passed's.
func (t gateSet) greensBy(k int, w greenWords) (s string, other bool) {
	groups := []*greenGroup{{}}
	at := func(in string) *greenGroup {
		for _, gr := range groups {
			if gr.in == in {
				return gr
			}
		}
		gr := &greenGroup{in: in}
		groups = append(groups, gr)
		return gr
	}
	for i := range t.gates {
		g := &t.gates[i]
		if g.State != verify.Green {
			continue
		}
		in, phrase := "", ""
		if w.named {
			if p := t.place(g.Root()); p != "" {
				in, phrase = " in "+p, " in "+p
				if w.v != nil {
					var seq int64
					if g.LastRun != nil {
						seq = g.LastRun.Seq
					}
					phrase, _ = elsewhere(*w.v, g, seq, p)
				}
			}
		}
		gr := at(in)
		switch n := t.name(g); {
		case wrap(g) == verify.WrapRead:
			call := ""
			if w.indexed {
				call = " (call " + seqOf(g) + ")"
			}
			if ran := n + " ran in " + ranIn(g) + call + " and passed" + in; !contains(gr.wrapped, ran) {
				gr.wrapped = append(gr.wrapped, ran)
			}
		case t.inGreenCall(g, n):
			// Its pass is the wrapped green's call's, named in that phrase.
		case otherArgs(g):
			if !contains(gr.others, n) {
				gr.others = append(gr.others, n)
			}
		default:
			j := slices.IndexFunc(gr.own, func(o greenOwn) bool { return o.phrase == phrase })
			if j < 0 {
				gr.own, j = append(gr.own, greenOwn{phrase: phrase}), len(gr.own)
			}
			if !contains(gr.own[j].names, n) {
				gr.own[j].names = append(gr.own[j].names, n)
			}
		}
	}
	return greenLines(groups, k, w)
}

// greenLines is greensBy's groups in words, the snapshot's first, "; "-joined.
// The repositories after it are printed whole while their checks number at
// most maxBeside together; from the first that would pass it, a count stands
// for that repository's and every later one's (morePassed), so the line is
// bounded however many repositories the turn's checks passed in.
func greenLines(groups []*greenGroup, k int, w greenWords) (s string, other bool) {
	var lines []string
	left, more, repos := maxBeside, 0, 0
	for i, gr := range groups {
		other = other || len(gr.others) > 0 || len(gr.wrapped) > 0
		if i > 0 {
			n := gr.named()
			if repos > 0 || n > left {
				more, repos = more+n, repos+1
				continue
			}
			left -= n
		}
		var parts []string
		capAt := max(k-len(gr.others)-len(gr.wrapped), 1)
		for _, o := range gr.own {
			if i == 0 && len(o.names) > capAt {
				parts = append(parts, strings.Join(o.names[:capAt], ", ")+" and "+strconv.Itoa(len(o.names)-capAt)+" more passed"+o.phrase)
			} else {
				parts = append(parts, joinNames(o.names)+" passed"+o.phrase)
			}
		}
		if len(gr.others) > 0 {
			parts = append(parts, joinNames(gr.others)+" ran with other arguments and passed"+gr.in)
		}
		parts = append(parts, gr.wrapped...)
		if len(parts) == 0 {
			continue
		}
		line := strings.Join(parts, ", ")
		if i == 0 && w.tail != "" && (w.always || len(gr.others)+len(gr.wrapped) == 0) {
			line += w.tail
		}
		lines = append(lines, line)
	}
	if repos > 0 {
		lines = append(lines, morePassed(more, repos))
	}
	return strings.Join(lines, "; "), other
}

// morePassed is the count that stands for the greens of the repositories
// greenLines does not name: how many checks, and in how many repositories.
// Each is green, so "passed" is true of every one; when each ran is said of
// none.
func morePassed(checks, repos int) string {
	where := "another repository"
	if repos > 1 {
		where = strconv.Itoa(repos) + " other repositories"
	}
	return "and " + strconv.Itoa(checks) + " more passed in " + where
}
