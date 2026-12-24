package xray

import (
	"slices"
	"sort"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/ui/pagetext"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/xray/outage"
)

// shown bounds the mistakes the page lists; the counts cover every one.
const shown = 12

// routine are programs whose nonzero exit is an answer ("no match", "the
// files differ"), not a mistake.
var routine = []string{"grep", "egrep", "rg", "find", "ls", "diff", "cmp", "test", "[", "which", "pgrep", "command", "stat"}

// Mistake is one mistake the agent made more than once.
type Mistake struct {
	Kind     string   `json:"kind"`
	Title    string   `json:"title"`
	Where    string   `json:"where"`
	Times    int      `json:"times"`
	Sessions int      `json:"sessions"`
	Evidence string   `json:"evidence"` // the failing output's masked line
	Fixed    int      `json:"fixed"`    // times the session found the fix
	Edited   []string `json:"edited"`   // files changed in one fix
}

// Mistakes is the repeated mistakes and what the noise filter left out.
type Mistakes struct {
	// GAD is D, what happened. It is read from session output, so Verified
	// stays false until an independent check result is read.
	GAD      gad.Kind  `json:"gad"`
	Verified bool      `json:"verified"`
	List     []Mistake `json:"list"`
	// Totals by kind, over the repeated mistakes, every one of them.
	Retries     int `json:"retries"`
	Failures    int `json:"failures"`
	Regressions int `json:"regressions"`
	Reverts     int `json:"reverts"`
	Stops       int `json:"stops"`
	// What the filter left out.
	OneOff  int `json:"oneOff"`
	Outages int `json:"outages"`
	// External are the failures of tools an external server provides
	// (episode.Split), read for no outage's words: the split has already said
	// that they are not known to be the agent's.
	External int `json:"external"`
	Routine  int `json:"routine"`
}

type group struct {
	eps      []episode.Episode
	sessions map[string]bool
}

// noise is why e is not a mistake to report, "" when it is one.
func noise(e *episode.Episode, steps []trace.Step, m *Mistakes) bool {
	k := e.Key
	if k.Kind == episode.Correction {
		return false
	}
	if outage.Match(e.Template) != "" || slices.ContainsFunc(e.Evidence, func(i int) bool {
		return i < len(steps) && steps[i].Result != nil && outage.Match(tail(steps[i].Result.Text)) != ""
	}) {
		m.Outages++
		return true
	}
	if k.Act.Class == trace.ActExec && slices.Contains(routine, k.Act.Program) && k.Kind != episode.RetryLoop {
		m.Routine++
		return true
	}
	return false
}

// tail is the end of a failure's output, where the cause is printed.
func tail(s string) string {
	if len(s) > 600 {
		return s[len(s)-600:]
	}
	return s
}

// FindMistakes groups every session's episodes by key and keeps the mistakes
// made more than once.
func FindMistakes(ss []Session) Mistakes {
	m := Mistakes{GAD: gad.KindD}
	groups := map[episode.Key]*group{}
	var order []episode.Key
	for i := range ss {
		s := &ss[i]
		m.External += len(s.External)
		for j := range s.Episodes {
			e := &s.Episodes[j]
			if noise(e, s.Steps, &m) {
				continue
			}
			g := groups[e.Key]
			if g == nil {
				g = &group{sessions: map[string]bool{}}
				groups[e.Key] = g
				order = append(order, e.Key)
			}
			g.eps = append(g.eps, *e)
			g.sessions[s.Path] = true
		}
	}
	for _, k := range order {
		g := groups[k]
		if len(g.eps) < 2 && k.Kind != episode.RetryLoop {
			m.OneOff += len(g.eps)
			continue
		}
		count(&m, k.Kind, len(g.eps))
		m.List = append(m.List, mistakeOf(k, g))
	}
	sort.SliceStable(m.List, func(i, j int) bool {
		if m.List[i].Sessions != m.List[j].Sessions {
			return m.List[i].Sessions > m.List[j].Sessions
		}
		return m.List[i].Times > m.List[j].Times
	})
	if len(m.List) > shown {
		m.List = m.List[:shown]
	}
	return m
}

func count(m *Mistakes, k episode.Kind, n int) {
	switch k {
	case episode.RetryLoop:
		m.Retries += n
	case episode.ActFailure:
		m.Failures += n
	case episode.CheckRegression:
		m.Regressions += n
	case episode.SelfRevert:
		m.Reverts += n
	case episode.Correction:
		m.Stops += n
	}
}

func actName(a episode.ActSig) string {
	if a.Program != "" {
		return strings.TrimSpace(a.Program + " " + a.Verb)
	}
	switch a.Class {
	case trace.ActEdit, trace.ActWrite:
		return "file edit"
	case trace.ActRead:
		return "file read"
	case trace.ActSearch:
		return "search"
	case trace.ActFetch:
		return "web fetch"
	case trace.ActDelegate:
		return "subagent call"
	case trace.ActExternal:
		return "tool server call"
	}
	return "tool call"
}

func titleOf(k episode.Key) string {
	act := pagetext.Clean(actName(k.Act), 48)
	switch k.Kind {
	case episode.RetryLoop:
		return "Retried " + act + " without changing anything"
	case episode.CheckRegression:
		return act + " passed, then broke after an edit"
	case episode.SelfRevert:
		return "Undid its own edit"
	case episode.Correction:
		switch k.Detail {
		case "interrupt":
			return "You had to interrupt a " + act
		case "block":
			return "A rule blocked " + act
		case "pushback":
			return "You turned the agent back after a " + act
		}
		return "You refused " + act
	}
	return act + " failed the same way"
}

func mistakeOf(k episode.Key, g *group) Mistake {
	out := Mistake{Kind: string(k.Kind), Title: titleOf(k), Where: pagetext.Clean(k.Scope.Dir, 80), Times: len(g.eps), Sessions: len(g.sessions)}
	for _, e := range g.eps {
		if out.Evidence == "" {
			out.Evidence = pagetext.Clean(e.Template, 200)
		}
		if e.Resolution == nil {
			continue
		}
		out.Fixed++
		if out.Edited == nil {
			for _, p := range e.Resolution.Edited {
				if len(out.Edited) < 3 {
					out.Edited = append(out.Edited, pagetext.Clean(p, 80))
				}
			}
		}
	}
	return out
}
