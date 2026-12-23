package learn

import (
	"bufio"
	"fmt"
	"sort"

	"github.com/altrace-dev-role/rashomon/internal/episode"
)

// ExternalCount is the failures of external tools a replay counted apart
// from the agent's mistakes (episode.Key.External).
type ExternalCount struct {
	Episodes, Sessions int
	// Top are what the most frequent of them printed, most episodes first.
	Top []ExternalLine
	// More counts the lines Top leaves out.
	More int
}

// ExternalLine is the failures that printed one line.
type ExternalLine struct {
	Text               string
	Episodes, Sessions int
}

// externalTop is the most lines a report holds: enough to name the server
// that was down, few enough that the count stays the report's point.
const externalTop = 3

// externalFold counts the failures a replay keeps apart, by the line each
// printed. A line is held as it may print: what its command typed and the
// word after a secret's name are masked (hideCommand, hideNamed), as in a
// candidate's text.
type externalFold struct {
	n        int
	sessions map[int]struct{}
	lines    map[string]*externalTally
}

type externalTally struct {
	n        int
	sessions map[int]struct{}
}

func (f *externalFold) add(session int, e episode.Episode) {
	if f.sessions == nil {
		f.sessions, f.lines = map[int]struct{}{}, map[string]*externalTally{}
	}
	f.n++
	f.sessions[session] = struct{}{}
	text := hideNamed(hideCommand(e.Template, e.Words))
	t := f.lines[text]
	if t == nil {
		t = &externalTally{sessions: map[int]struct{}{}}
		f.lines[text] = t
	}
	t.n++
	t.sessions[session] = struct{}{}
}

// count is the fold as a report holds it: the lines with the most episodes,
// ties in the order of their text, so one input gives one report.
func (f *externalFold) count() ExternalCount {
	if f.n == 0 {
		return ExternalCount{}
	}
	c := ExternalCount{Episodes: f.n, Sessions: len(f.sessions)}
	for text, t := range f.lines {
		c.Top = append(c.Top, ExternalLine{Text: text, Episodes: t.n, Sessions: len(t.sessions)})
	}
	sort.Slice(c.Top, func(i, j int) bool {
		a, b := c.Top[i], c.Top[j]
		if a.Episodes != b.Episodes {
			return a.Episodes > b.Episodes
		}
		return a.Text < b.Text
	})
	if len(c.Top) > externalTop {
		c.More = len(c.Top) - externalTop
		c.Top = c.Top[:externalTop]
	}
	return c
}

// write prints what was counted apart, and nothing when there is none. Each
// line is screened by secretshape as a candidate's text is: it is an error
// line of a server's, and the report goes to a terminal.
func (c ExternalCount) write(bw *bufio.Writer) {
	if c.Episodes == 0 {
		return
	}
	fmt.Fprintf(bw, "%d failures of external tools in %d sessions are counted apart: a tool\nanother program provides failed, and no session shows the agent's call\ncaused it; they make no candidate\n",
		c.Episodes, c.Sessions)
	for _, l := range c.Top {
		fmt.Fprintf(bw, "  %d in %d sessions: \"%s\"\n", l.Episodes, l.Sessions, screened(l.Text))
	}
	if c.More > 0 {
		fmt.Fprintf(bw, "  and %d more lines\n", c.More)
	}
}
