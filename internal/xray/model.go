package xray

import (
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/altrace-ai/rashomon/internal/gad"
	"github.com/altrace-ai/rashomon/internal/trace"
	"github.com/altrace-ai/rashomon/internal/ui/graphview"
	"github.com/altrace-ai/rashomon/internal/ui/pagetext"
)

// parallel bounds the transcripts read at once: a large one costs a few
// hundred megabytes while its steps are held.
const parallel = 4

// sessionBytes bounds the transcripts one page is made from, by the size of
// their files: every session's steps are held until the page is built, and a
// project's history has no end. What is kept of a file is less than its size,
// since the tools' output goes once the mistakes and the passing test runs are
// read (dropOutput).
const sessionBytes = 2 << 30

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
	// Day0 is what the code alone shows, where no session was read, nil with
	// one or where the root is no directory.
	Day0 *Day0 `json:"day0,omitempty"`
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
// that cannot be read is counted, never dropped in silence, and so is one left
// out because the later ones fill sessionBytes.
func LoadSessions(files []File) (ss []Session, unread int) {
	return loadSessions(files, sessionBytes)
}

// loadSessions is LoadSessions with the bound as a parameter.
func loadSessions(files []File, budget int64) (ss []Session, unread int) {
	files, unread = within(files, budget)
	res := make([]Session, len(files))
	errs := each(len(files), func(i int) (err error) {
		res[i], err = LoadSession(files[i])
		res[i].PassedTests = graphview.ClassifyPassedTests(res[i].Steps)
		dropOutput(res[i].Steps)
		return err
	})
	for i := range res {
		if errs[i] != nil {
			unread++
			continue
		}
		unread += res[i].Skipped // before the steps: a file can hold no line that reads
		if len(res[i].Steps) == 0 {
			continue
		}
		ss = append(ss, res[i])
	}
	sort.SliceStable(ss, func(i, j int) bool { return ss[i].Start.Before(ss[j].Start) })
	return ss, unread
}

// within is the files whose sizes, the last written first, add up to budget at
// most, in the order given, and how many that leaves out. A file with no size
// to be read is kept, and LoadSession says what is wrong with it.
func within(files []File, budget int64) (kept []File, over int) {
	type sized struct {
		at    int
		size  int64
		mtime time.Time
	}
	all := make([]sized, len(files))
	total := int64(0)
	for i, f := range files {
		all[i].at = i
		if fi, err := os.Stat(f.Path); err == nil && fi.Mode().IsRegular() {
			all[i].size, all[i].mtime = fi.Size(), fi.ModTime()
			total += fi.Size()
		}
	}
	if total <= budget {
		return files, 0
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].mtime.After(all[j].mtime) })
	keep := make([]bool, len(files))
	for _, s := range all {
		if s.size <= budget {
			budget -= s.size
			keep[s.at] = true
		}
	}
	for i, f := range files {
		if keep[i] {
			kept = append(kept, f)
		}
	}
	return kept, len(files) - len(kept)
}

// dropOutput lets go of what the tools printed: the episodes and the test runs
// that passed are read from it, no page is, and it is most of a transcript. It
// is not done in LoadSession, whose other caller reads it.
func dropOutput(steps []trace.Step) {
	for i := range steps {
		if r := steps[i].Result; r != nil {
			r.Output = ""
		}
	}
}

// BuildModel measures the sessions against the graph.
func BuildModel(name string, ss []Session, unread int, g Graph, now time.Time, sample bool) Model {
	m := Model{
		Name: pagetext.Clean(filepath.Base(name), 60), At: now.Format("January 2, 2006 15:04"), Sessions: len(ss), Agents: agentsOf(ss), Unread: unread,
		From: g.From, Sample: sample, Amnesia: MeasureAmnesia(ss), Mistakes: FindMistakes(ss), Hotspots: FindHotspots(g.Store, g.Rev, ss),
	}
	if len(ss) == 0 {
		m.Day0 = BuildDay0(name, g)
	}
	m.Known = Known{GAD: gad.KindG, Units: len(graphview.DepsOf(g.Store, g.Rev).Units), Notes: len(g.Rows)}
	m.Card = CardOf(m.Sessions, m.Amnesia, m.Mistakes)
	m.Card.Sample = sample
	m.CardSVG, m.CardMD = m.Card.SVG(), m.Card.Markdown()
	return m
}
