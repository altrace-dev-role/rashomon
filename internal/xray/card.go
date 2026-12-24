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

// tiles is up to four counts beside the headline: those that happened, in
// order of weight. A zero says nothing on a card, so it is left off, and so is
// the count the headline already is.
func (c Card) tiles() [][2]string {
	big, _ := c.headline()
	var out [][2]string
	for _, t := range []struct {
		n     int
		label string
	}{
		{c.Compactions, "compactions"},
		{c.Failures, "repeated failures"},
		{c.Stops, "stopped by a rule or me"},
		{c.Regressions, "broke again after edits"},
		{c.Retries, "blind retries"},
		{c.Reverts, "undid its own edit"},
	} {
		if v := strconv.Itoa(t.n); t.n > 0 && v != big && len(out) < 4 {
			out = append(out, [2]string{v, t.label})
		}
	}
	return out
}

// SVG is the card as a 1200 by 630 image, the size link previews use.
func (c Card) SVG() string {
	big, rest := c.headline()
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="630" viewBox="0 0 1200 630" ` +
		`font-family="-apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif">` +
		`<rect width="1200" height="630" fill="#121417"/>`)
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
