package xray

import (
	"regexp"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/ui/graphview"
)

// What is picked is said when it is picked. The pointer passing over the
// drawing changes the panel and says nothing, and it takes no button away that
// has the focus. A node says whether it is the one picked.
func TestThePointerSaysNothingAndTakesNoButtonAway(t *testing.T) {
	holds(t, used(t, `const told = one("aside [aria-live=polite]"), hover = n => n.dispatchEvent(new MouseEvent("mouseenter"));
const unit = one('[aria-label="internal/unit55"]'), other = one('[aria-label="internal/unit00"]');
const step = all("#flow .step").find(n => n.textContent.startsWith("edit"));
const pressed = () => all('[aria-pressed="true"]').map(n => n.getAttribute("aria-label")).join("|");
hover(other); say("hover", told.textContent === "" && one("aside").textContent.includes("internal/unit00"));
leave(other); click(unit); const words = told.textContent;
say("said", words.startsWith("internal/unit55 ") + " " + pressed());
hover(other); leave(other); say("still", told.textContent === words);
click(step); const jump = one(".jump"); jump.focus();
hover(other); leave(other);
say("kept", jump.isConnected && document.activeElement === jump);
say("step", pressed());`),
		`hover="true"`, `said="true internal/unit55"`, `still="true"`, `kept="true"`, `step="edit, 9 runs"`)
}

// Clear goes away once it is used, and the focus it held goes to the panel.
func TestClearHandsTheFocusToThePanel(t *testing.T) {
	holds(t, used(t, `const clear = all("aside button").find(b => b.textContent === "Clear");
click(one('[aria-label="internal/unit55"]')); clear.focus();
say("premise", document.activeElement === clear);
clear.click();
say("held", document.activeElement !== document.body && document.activeElement.textContent.startsWith("Point at a unit"));
say("told", one("aside [aria-live=polite]").textContent + all('[aria-pressed="true"]').length);`),
		`premise="true"`, `held="true"`, `told="Selection cleared.0"`)
}

// A replay under way leaves the slider's words alone, and they are said once,
// where it stops.
func TestAReplaySaysItsStepOnceWhereItStops(t *testing.T) {
	holds(t, used(t, `let tick = null, said = 0;
window.setInterval = f => { tick = f; return 7; };
window.clearInterval = () => {};
const range = one("#scrub"), told = () => range.getAttribute("aria-valuetext"), set = range.setAttribute;
range.setAttribute = function (k, v) { if (k === "aria-valuetext") said++; set.call(this, k, v); };
click(one("#play")); tick(); tick();
say("running", said + " " + one("#now").textContent.replace(/\s+/g, " "));
click(one("#play")); say("stopped", said + " " + told());
click(one("#play")); for (let i = 0; i < 3; i++) tick();
say("ended", said + " " + told());
say("title", one("#now").title === one("#now").textContent);`),
		`running="0 2 of 5 run make check here"`, `stopped="1 2 of 5 run make check here"`, `ended="2 5 of 5 run edit here"`, `title="true"`)
}

// The ring of a unit at risk goes with the layer it is on, from the page and
// from the picture saved of it.
func TestARiskRingGoesWithItsLayer(t *testing.T) {
	v := busy()
	v.Units[2].Calls = []string{"internal/unit00"}
	v.Frames = []graphview.Frame{{GAD: gad.KindA, Act: "edit", Text: "a", Units: []string{"internal/unit00"}}}
	holds(t, usedView(t, v, `const seen = () => all(".risk").filter(n => getComputedStyle(n).visibility === "visible").length;
say("on", seen());
one("#layers input").click(); say("off", seen());
one("#layers input").click(); say("back", seen());`),
		`on="1"`, `off="0"`, `back="1"`)
}

// A session longer than the page holds is said to be cut, where the replay
// starts and beside the counts that lack the steps left out.
func TestALongSessionSaysWhatIsNotShown(t *testing.T) {
	const js = `const range = one("#scrub"); range.value = 0; range.dispatchEvent(new Event("input"));
say("start", one("#now").textContent);
say("counts", all("aside .caveat").some(n => n.textContent.includes("not shown")));
say("legend", all("aside .caveat").some(n => n.textContent.includes("orange dot") && n.textContent.includes("blue dot")));`
	for cut, start := range map[int]string{0: "Start of the session", 1: "1 earlier step is not shown", 300: "300 earlier steps are not shown"} {
		v := busy()
		v.Cut = cut
		counts := `counts="false"`
		if cut > 0 {
			counts = `counts="true"`
		}
		holds(t, usedView(t, v, js), `start="`+start+`"`, counts, `legend="true"`)
	}
}

// A bare digit sets the speed only while the sheet that names it is open, and
// a count of one reads as one.
func TestABareDigitActsWithTheSheetAndOneIsOne(t *testing.T) {
	v := busy()
	v.Units[0].Reach, v.Units[0].Callers = 1, 1
	v.Notes = v.Notes[:1]
	v.Flow.Nodes[1].Count = 1
	holds(t, usedView(t, v, keyJS+`const speed = () => one("#speed").value;
key(document.body, "4"); say("shut", speed());
key(document.body, "?"); key(document.body, "4"); say("open", speed());
click(one('[aria-label="internal/unit00"]'));
say("one", one("aside [aria-live=polite]").textContent);
say("runs", all("#flow .step")[1].getAttribute("aria-label"));`),
		`shut="1"`, `open="4"`, `one="internal/unit00 1 unit calls it directly, 1 depends on it in all. 1 decision or lesson applies."`, `runs="make check, 1 run"`)
}

// The card is read out in words, with none of the marks of its Markdown, and
// a rule too long for its line is wrapped and not cut.
func TestTheCardIsReadOutAsWordsAndALongRuleIsWhole(t *testing.T) {
	m := measured()
	m.CardMD = "**5 failures.**\n\nMade with `rashomon xray`."
	m.Amnesia.Tapes = []Tape{{Cuts: 1, Rules: []TapeRule{{Said: strings.Repeat("never touch the migrations folder ", 12), Kept: []bool{true}}}}}
	holds(t, usedXRay(t, m, `say("alt", one("#share ~ .share img").alt.replace(/\s+/g, " "));
const q = one(".rule q"); say("whole", q.scrollWidth <= q.clientWidth + 1 && q.getBoundingClientRect().height > 30);`),
		`alt="5 failures. Made with rashomon xray."`, `whole="true"`)
	if !regexp.MustCompile(`(?m)^html\{scroll-padding-top:\d+px\}`).MatchString(page) {
		t.Error("what takes the focus can stop under the page's sticky nav")
	}
}
