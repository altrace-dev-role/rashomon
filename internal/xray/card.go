package xray

import (
	"fmt"
	"strconv"
	"strings"
)

// Card is what the share card may say. Every field is a number or a flag: the card is
// made to be posted, so no word read from a transcript, a path or a graph can
// be in it, and the type is what holds that.
type Card struct {
	Sessions    int `json:"sessions"`
	Compactions int `json:"compactions"`
	Score       int `json:"score"` // -1: nothing measured
	Checks      int `json:"checks"`
	Dropped     int `json:"dropped"`
	Retries     int `json:"retries"`
	Failures    int `json:"failures"`
	Regressions int `json:"regressions"`
	Reverts     int `json:"reverts"`
	Stops       int `json:"stops"`
	// Sample marks a card made from made-up sessions, so it is not posted as
	// anyone's measurement.
	Sample bool `json:"sample"`
}

// origin is where the card says its counts came from.
func (c Card) origin() string {
	if c.Sample {
		return "SAMPLE DATA, not a measurement"
	}
	return "measured offline on my own machine"
}

// CardOf takes the counts from a model.
func CardOf(sessions int, a Amnesia, m Mistakes) Card {
	return Card{Sessions: sessions, Compactions: a.Compactions, Score: a.Score, Checks: a.Checks, Dropped: a.Dropped,
		Retries: m.Retries, Failures: m.Failures, Regressions: m.Regressions, Reverts: m.Reverts, Stops: m.Stops}
}

// headline is the card's one sentence.
func (c Card) headline() (string, string) {
	switch {
	case c.Score > 0:
		return strconv.Itoa(c.Score) + "%", "of the time, a compaction summary left my rule out"
	case c.Score == 0:
		return "0%", "of the time, a compaction summary left my rule out"
	}
	n := c.Retries + c.Failures + c.Regressions + c.Reverts
	return strconv.Itoa(n), "of my coding agent's failures happened more than once"
}

// The labels of the four counts the headline's own count is the sum of, when
// no score was measured.
const (
	tileFailures    = "repeated failures"
	tileRegressions = "broke again after edits"
	tileRetries     = "blind retries"
	tileReverts     = "undid its own edit"
)

// headlineTile is the label of the tile the headline already is, "" when it
// is none: with no score, the headline is the sum of four counts, and when
// only one of them happened the sum is that count said twice. Which tile
// that is goes by what the tile counts and not by its figure: a card with 5
// compactions and 5 failures of two kinds says both, though the figures are
// the same.
func (c Card) headlineTile() string {
	if c.Score >= 0 {
		return ""
	}
	only := ""
	for _, t := range []struct {
		n     int
		label string
	}{{c.Failures, tileFailures}, {c.Regressions, tileRegressions}, {c.Retries, tileRetries}, {c.Reverts, tileReverts}} {
		switch {
		case t.n <= 0:
		case only != "":
			return "" // two kinds happened: the sum is neither
		default:
			only = t.label
		}
	}
	return only
}

// tiles is up to four counts beside the headline: those that happened, in
// order of weight. A zero says nothing on a card, so it is left off, and so is
// the count the headline already is (headlineTile).
func (c Card) tiles() [][2]string {
	said := c.headlineTile()
	var out [][2]string
	for _, t := range []struct {
		n     int
		label string
	}{
		{c.Compactions, "compactions"},
		{c.Failures, tileFailures},
		{c.Stops, "stopped by a rule or me"},
		{c.Regressions, tileRegressions},
		{c.Retries, tileRetries},
		{c.Reverts, tileReverts},
	} {
		if t.n > 0 && t.label != said && len(out) < 4 {
			out = append(out, [2]string{strconv.Itoa(t.n), t.label})
		}
	}
	return out
}

// What a card of no session says. No session was read, so no count on it is
// a count of anything: a zero there would read as an agent that made no
// mistake.
const (
	notMeasured    = "Not measured"
	notMeasuredWhy = "no coding agent's session was read"
)

// SVG is the card as a 1200 by 630 image, the size link previews use.
func (c Card) SVG() string {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="630" viewBox="0 0 1200 630" ` +
		`font-family="-apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif">` +
		`<rect width="1200" height="630" fill="#121417"/>`)
	if c.Sessions <= 0 {
		b.WriteString(`<text x="68" y="290" font-size="120" font-weight="700" letter-spacing="-3" fill="#f2f1ec">` + notMeasured + `</text>` +
			`<text x="72" y="358" font-size="40" fill="#f2f1ec">` + notMeasuredWhy + `</text>` +
			`<text x="1128" y="600" text-anchor="end" font-size="20" fill="#8d939c">rashomon xray</text></svg>`)
		return b.String()
	}
	big, rest := c.headline()
	c.strip(&b)
	// With no strip to sit under, the text moves up into its room, and the
	// counts part of the way, so no one gap holds all the space.
	up, upTiles := 0, 0
	if c.Checks == 0 {
		up, upTiles = 66, 25
	}
	fmt.Fprintf(&b, `<text x="64" y="%d" font-size="190" font-weight="700" letter-spacing="-6" fill="#f2f1ec">%s</text>`, 300-up, big)
	fmt.Fprintf(&b, `<text x="72" y="%d" font-size="40" fill="#f2f1ec">%s</text>`, 368-up, rest)
	sessionWord := "sessions"
	if c.Sessions == 1 {
		sessionWord = "session"
	}
	fmt.Fprintf(&b, `<text x="72" y="%d" font-size="24" fill="#8d939c">%d %s, %s</text>`, 416-up, c.Sessions, sessionWord, c.origin())
	for i, t := range c.tiles() {
		x := 72 + i*272
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="52" font-weight="700" fill="#f2f1ec">%s</text>`, x, 525-upTiles, t[0])
		fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="20" fill="#8d939c">%s</text>`, x, 558-upTiles, t[1])
	}
	b.WriteString(`<text x="1128" y="600" text-anchor="end" font-size="20" fill="#8d939c">rashomon xray</text></svg>`)
	return b.String()
}

// strip is the finding drawn: one cell per check, the dropped ones red. With
// nothing checked there is no finding to draw.
func (c Card) strip(b *strings.Builder) {
	if c.Checks == 0 {
		return
	}
	const cells = 60
	red := (c.Dropped*cells + c.Checks/2) / c.Checks
	if c.Dropped > 0 && c.Dropped < c.Checks {
		// The score is 1 at least and 99 at most (MeasureAmnesia), and so
		// neither colour is left out beside it.
		red = min(max(red, 1), cells-1)
	}
	for i := range cells {
		fill := "#3a4048"
		if i >= cells-red {
			fill = "#eb6263"
		}
		fmt.Fprintf(b, `<rect x="%d" y="60" width="13" height="44" rx="2" fill="%s"/>`, 72+i*1056/cells, fill)
	}
}

// Markdown is the card as text to paste into a post.
func (c Card) Markdown() string {
	if c.Sessions <= 0 {
		return "**" + notMeasured + ".** No coding agent's session was read.\n\nMade with `rashomon xray`. Counts only: no code, paths or prompts.\n"
	}
	big, rest := c.headline()
	var b strings.Builder
	sessionWord := "sessions"
	if c.Sessions == 1 {
		sessionWord = "session"
	}
	fmt.Fprintf(&b, "**%s %s.**\n\nAcross %d %s:\n\n", big, rest, c.Sessions, sessionWord)
	for _, t := range c.tiles() {
		fmt.Fprintf(&b, "- %s %s\n", t[0], t[1])
	}
	fmt.Fprintf(&b, "\nMade with `rashomon xray`, %s. Counts only: no code, paths or prompts.\n", c.origin())
	return b.String()
}
