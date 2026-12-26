package graphview

import (
	"slices"
	"sort"
	"strings"
)

// testSegments are the directory names that mark code no user of the project
// runs: its tests, their data, and what shows or measures it.
var testSegments = [...]string{"fixtures", "testdata", "benchmarks", "benchmark", "examples", "runtime-tests", "__tests__", "e2e",
	"test", "tests", "spec"}

// IsTest reports a unit one of whose directories is a test, a fixture, a
// benchmark or an example. A directory is matched whole: contest is none.
func IsTest(unit string) bool {
	for seg := range strings.SplitSeq(unit, "/") {
		if slices.Contains(testSegments[:], seg) {
			return true
		}
	}
	return false
}

// production is whether the index knows a unit that is not a test's. Where it
// knows none, the tests are the project, and none is held back.
func (d Deps) production() bool {
	for u := range d.Units {
		if !IsTest(u) {
			return true
		}
	}
	return false
}

// selectUnits gives each unit worth showing its role: what the session edited
// and read, then what depends on the edits, then what the edits call. A test's
// unit is held back (hiddenUnits) unless the session edited it.
func selectUnits(frames []Frame, d Deps) map[string]string {
	apart := d.production()
	p := picked{roles: map[string]string{}, keep: func(u, role string) bool { return role == "edited" || !apart || !IsTest(u) }}
	p.session(frames, d)
	if len(p.roles) == 0 { // no session to centre on
		p.mostCalled(d)
	}
	return p.roles
}

// hiddenUnits is the units selectUnits held back, each with the role it would
// have had. The page draws them when it is asked to.
func hiddenUnits(frames []Frame, d Deps) map[string]string {
	if !d.production() {
		return nil
	}
	p := picked{roles: map[string]string{}, keep: func(u, role string) bool { return role != "edited" && IsTest(u) }}
	if !p.session(frames, d) {
		p.mostCalled(d)
	}
	return p.roles
}

// picked is the units keep admits, maxUnits of them at most, by role.
type picked struct {
	roles map[string]string
	keep  func(unit, role string) bool
}

func (p picked) set(u, role string) {
	if _, ok := p.roles[u]; !ok && len(p.roles) < maxUnits && p.keep(u, role) {
		p.roles[u] = role
	}
}

// session picks what the session touched and what its edits reach, and reports
// whether it touched anything.
func (p picked) session(frames []Frame, d Deps) bool {
	edited, read := touched(frames, "edit"), touched(frames, "read")
	of := map[string]bool{}
	for _, u := range edited {
		of[u] = true
		p.set(u, "edited")
	}
	// An edited unit has that role alone, whether or not keep admits it here.
	others := func(units []string, role string) {
		for _, u := range units {
			if !of[u] {
				p.set(u, role)
			}
		}
	}
	others(read, "read")
	for _, u := range sorted(of) {
		others(sorted(d.Callers[u]), "dependent")
	}
	for _, u := range sorted(of) {
		others(sorted(d.Callees[u]), "dependency")
	}
	return len(edited)+len(read) > 0
}

// mostCalled picks the units most others depend on.
func (p picked) mostCalled(d Deps) {
	for _, u := range d.byFanIn() {
		p.set(u, "dependent")
	}
}

// touched is the units of the frames of one act, in the order they were met.
func touched(frames []Frame, act string) []string {
	var out []string
	for _, f := range frames {
		if f.Act == act {
			out = append(out, f.Units...)
		}
	}
	return out
}

// byFanIn is every unit, the most called first.
func (d Deps) byFanIn() []string {
	all := sorted(d.Units)
	sort.SliceStable(all, func(i, j int) bool { return len(d.Callers[all[i]]) > len(d.Callers[all[j]]) })
	return all
}

func sorted(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
