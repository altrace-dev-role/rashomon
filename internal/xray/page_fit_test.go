package xray

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// With no strip to sit under, the headline moves up rather than leaving the
// room the strip would have had.
func TestTheCardWithoutAStripLeavesNoEmptyTop(t *testing.T) {
	at := func(c Card) int {
		got := regexp.MustCompile(`y="(\d+)" font-size="190"`).FindStringSubmatch(c.SVG())
		if got == nil {
			t.Fatal("premise: no headline in the card")
		}
		y, _ := strconv.Atoi(got[1])
		return y
	}
	const capHeight = 137 // of the 190px figure
	if top := at(Card{Sessions: 2, Score: -1, Failures: 29, Retries: 2}) - capHeight; top > 100 {
		t.Errorf("headline starts %dpx down a card with no strip", top)
	}
	if y := at(Card{Sessions: 2, Score: 40, Checks: 10, Dropped: 4}); y != 300 {
		t.Errorf("headline under a strip at %d, want 300", y)
	}
}

func rendered(t *testing.T, m Model) string {
	t.Helper()
	b, err := Render(m)
	if err != nil {
		t.Fatal(err)
	}
	return dom(t, b)
}

// A page that measured no survival has no method for it to explain.
func TestTheSurvivalMethodIsShownOnlyWhereSurvivalWasMeasured(t *testing.T) {
	const method = "content words"
	if strings.Contains(rendered(t, Model{Amnesia: Amnesia{Score: -1}}), method) {
		t.Error("the method of a figure the page does not have is explained")
	}
	if !strings.Contains(rendered(t, Model{Amnesia: Amnesia{Score: 40, Checks: 10, Dropped: 4}}), method) {
		t.Error("the measured figure has no method")
	}
}

// With no calls in the index every dependent count is unknown. Say so once,
// and do not claim to rank by how far a change travels.
func TestUnknownDependentsAreSaidOnce(t *testing.T) {
	spot := func(unit string, dep int) Hotspot {
		return Hotspot{Unit: unit, G: Reach{GAD: "G", Dependents: dep}, A: Touched{GAD: "A", Edits: 3, Sessions: 1}}
	}
	html := rendered(t, Model{Hotspots: []Hotspot{spot("a", -1), spot("b", -1), spot("c", -1)}})
	if n := strings.Count(html, ">unknown<"); n != 0 {
		t.Errorf("%d cells say unknown", n)
	}
	if n := strings.Count(html, "unknown, not zero"); n != 1 {
		t.Errorf("the caption appears %d times", n)
	}
	if !strings.Contains(html, "Where your agent edited most") || strings.Contains(html, "travels furthest") {
		t.Error("the heading ranks by a figure the page does not have")
	}
	html = rendered(t, Model{Hotspots: []Hotspot{spot("a", 4), spot("b", 0)}})
	if !strings.Contains(html, "Where a change travels furthest") || strings.Contains(html, "unknown, not zero") {
		t.Error("known counts are presented as unknown")
	}
	html = rendered(t, Model{Hotspots: []Hotspot{spot("a", 4), spot("r", -1)}})
	if !strings.Contains(html, "no calls in that unit's language") || !strings.Contains(html, "travels furthest") {
		t.Error("one unit's unknown count is not said, or is said of the whole project")
	}
}

// The page says whose sessions it read, what it left out of the agent's
// mistakes, and with no session that it shows the code alone.
func TestThePageSaysWhoseSessionsItRead(t *testing.T) {
	m := Model{Sessions: 3, Agents: []Agent{{"codex", 2}, {"gemini", 1}}, Amnesia: Amnesia{Score: -1}, Mistakes: Mistakes{External: 4}}
	html := rendered(t, m)
	for _, want := range []string{"3 sessions (codex 2, gemini 1)", "4 failures of a tool an external server provides"} {
		if !strings.Contains(html, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	if none := rendered(t, Model{Amnesia: Amnesia{Score: -1}}); !strings.Contains(none, "This page shows the code alone.") ||
		strings.Contains(none, "No failure here happened more than once.") {
		t.Error("a page with no session reads as one with no mistake")
	}
}

// <*> is the mask's mark for a value it left out. On a page it reads as a fault.
func TestAMaskedValueIsDrawnAsAValue(t *testing.T) {
	html := rendered(t, Model{Mistakes: Mistakes{Failures: 2, List: []Mistake{
		{Title: "tool <*> failed the same way", Times: 2, Sessions: 1, Evidence: "field is missing from GET <*> for <*>"}}}})
	if strings.Contains(html, "&lt;*&gt;") {
		t.Error("the page shows the mask's own mark")
	}
	if n := strings.Count(html, `<span class="masked"`); n != 3 {
		t.Errorf("%d masked values drawn, want 3", n)
	}
}
