package xray

import (
	"path/filepath"
	"sort"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/ui/graphview"
	"github.com/altrace-dev-role/rashomon/internal/ui/pagetext"
)

// parallel bounds the transcripts read at once: a large one costs a few
// hundred megabytes while its steps are held.
const parallel = 4

// Model is everything the page shows.
type Model struct {
	Name     string    `json:"name"`
	At       string    `json:"at"`
	Seconds  float64   `json:"seconds"`
	Sessions int       `json:"sessions"`
	Agents   []Agent   `json:"agents"` // whose sessions they are, the most first
	Unread   int       `json:"unread"` // transcripts or lines left out
	From     string    `json:"graphFrom"`
	Amnesia  Amnesia   `json:"amnesia"`
	Mistakes Mistakes  `json:"mistakes"`
	Hotspots []Hotspot `json:"hotspots"`
	Card     Card      `json:"card"`
	Known    Known     `json:"known"`
	CardSVG  string    `json:"cardSVG"`
	CardMD   string    `json:"cardMD"`
	// Explorer is the file name of the graph page written beside this one.
	Explorer string `json:"explorer"`
	// Sample is set when the sessions are made up, to show the page.
	Sample bool `json:"sample"`
}

// Agent is how many of the sessions one coding agent ran.
type Agent struct {
	Name     string `json:"name"`
	Sessions int    `json:"sessions"`
}

func agentsOf(ss []Session) []Agent {
	n := map[string]int{}
	for i := range ss {
		n[ss[i].Agent]++
	}
	out := []Agent{}
	for name, c := range n {
		out = append(out, Agent{Name: name, Sessions: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Sessions != out[j].Sessions {
			return out[i].Sessions > out[j].Sessions
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Known is what the project side holds, the G of the page's G, A and D
// columns. Holding it says nothing about what an agent was shown.
type Known struct {
	GAD   gad.Kind `json:"gad"`
	Units int      `json:"units"` // units in the index, 0 with no index
	Notes int      `json:"notes"` // recorded decisions and lessons
}

// LoadSessions reads the transcripts, a few at a time, oldest first. A file
// that cannot be read is counted, never dropped in silence.
func LoadSessions(files []File) (ss []Session, unread int) {
	res := make([]Session, len(files))
	errs := make([]error, len(files))
	each(len(files), func(i int) { res[i], errs[i] = LoadSession(files[i]) })
	for i := range res {
		if errs[i] != nil {
			unread++
			continue
		}
		if len(res[i].Steps) == 0 {
			continue
		}
		unread += res[i].Skipped
		ss = append(ss, res[i])
	}
	sort.SliceStable(ss, func(i, j int) bool { return ss[i].Start.Before(ss[j].Start) })
	return ss, unread
}

// BuildModel measures the sessions against the graph.
func BuildModel(name string, ss []Session, unread int, g Graph, now time.Time, sample bool) Model {
	m := Model{
		Name: pagetext.Clean(filepath.Base(name), 60), At: now.Format("January 2, 2006 15:04"), Sessions: len(ss), Agents: agentsOf(ss), Unread: unread,
		From: g.From, Sample: sample, Amnesia: MeasureAmnesia(ss), Mistakes: FindMistakes(ss), Hotspots: FindHotspots(g.Store, g.Rev, ss),
	}
	m.Known = Known{GAD: gad.KindG, Units: len(graphview.DepsOf(g.Store, g.Rev).Units), Notes: len(g.Rows)}
	m.Card = CardOf(m.Sessions, m.Amnesia, m.Mistakes)
	m.Card.Sample = sample
	m.CardSVG, m.CardMD = m.Card.SVG(), m.Card.Markdown()
	return m
}
