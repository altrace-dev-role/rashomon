package xray

import (
	"bytes"
	"strings"
	"testing"
)

// listed is an X-Ray page with three repeated mistakes and two units.
func listed() Model {
	spot := func(unit string) Hotspot {
		return Hotspot{Unit: unit, G: Reach{GAD: "G", Dependents: 7}, A: Touched{GAD: "A", Edits: 7, Sessions: 1}}
	}
	return Model{Amnesia: Amnesia{Score: -1}, Hotspots: []Hotspot{spot("internal/store"), spot("web/cart")}, Mistakes: Mistakes{Failures: 3, List: []Mistake{
		{Title: "deploy push failed the same way", Times: 2, Sessions: 1, Evidence: "no such region"},
		{Title: "deploy status failed the same way", Times: 2, Sessions: 1, Evidence: "timed out"},
		{Title: "report build failed the same way", Times: 2, Sessions: 1, Evidence: "the quarter needs a year"}}}}
}

// usedXRay is the X-Ray page's DOM after js has used it; what js learns it
// writes on the body, as the graph page's tests do (used).
func usedXRay(t *testing.T, m Model, js string) string {
	t.Helper()
	b, err := Render(m)
	if err != nil {
		t.Fatal(err)
	}
	const helpers = `const one = s => document.querySelector(s), all = s => [...document.querySelectorAll(s)];
const say = (k, v) => document.body.setAttribute("data-" + k, v);
`
	return dom(t, bytes.Replace(b, []byte("</body>"), []byte("<script>"+helpers+js+"</script></body>"), 1))
}

// The filter hides the rows that lack a word typed, in both lists at once, and
// says how many are left. A unit's counts are no part of its name.
func TestTheXRayFilterHidesTheRowsThatDoNotMatch(t *testing.T) {
	holds(t, usedXRay(t, listed(), `const shown = () => all(".mistake, tbody tr").filter(n => getComputedStyle(n).display !== "none").length;
const type = v => { one(".find input").value = v; one(".find input").dispatchEvent(new Event("input")); };
const count = () => one(".find output").textContent;
say("start", shown() + count());
type("Deploy"); say("word", shown() + ": " + count());
type("deploy  region"); say("both", shown());
type("store"); say("unit", shown());
type("7"); say("digit", shown() + ": " + count());
one(".find input").dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
say("cleared", shown() + count());`),
		`start="5"`, `word="2: 2 of 5 rows"`, `both="1"`, `unit="1"`, `digit="0: 0 of 5 rows"`, `cleared="5"`)
	if html := rendered(t, Model{Amnesia: Amnesia{Score: -1}}); strings.Contains(html, `type="search"`) {
		t.Error("a page with nothing to filter has a filter")
	}
}

// Each command is copied whole and says so. Where the browser refuses both
// ways to copy, the command is selected and the button does not say copied.
func TestTheXRayCommandsAreCopied(t *testing.T) {
	holds(t, usedXRay(t, listed(), `const pause = () => new Promise(r => setTimeout(r, 30));
const clip = write => Object.defineProperty(navigator, "clipboard", { value: { writeText: write }, configurable: true });
(async () => {
  const got = [], buttons = all(".command .btn");
  clip(async s => { got.push(s); });
  for (const b of buttons) { b.click(); await pause(); }
  say("copied", got.join("|"));
  say("said", buttons.map(b => b.textContent).join("|"));
  clip(async () => { throw new Error("refused"); });
  document.execCommand = () => false;
  buttons[0].click(); await pause();
  say("refused", buttons[0].textContent + ": " + getSelection().toString());
  say("left", all("textarea").length);
})();`),
		`copied="rashomon diagnose --out-pack ./pack|rashomon graph impact NAME"`, `said="Copied|Copied"`,
		`refused="Selected: press Ctrl/⌘C: rashomon diagnose --out-pack ./pack"`, `left="0"`)
}

// Every pill goes to a section that is there, and the page asks nothing of the
// network.
func TestTheXRayPillsLeadSomewhere(t *testing.T) {
	const js = `const pills = all("nav.jump a");
say("pills", pills.map(a => a.textContent).join("|"));
say("dead", pills.filter(a => !one(a.getAttribute("href"))).length);
say("stuck", getComputedStyle(one("nav.jump")).position);`
	holds(t, usedXRay(t, listed(), js), `pills="Mistakes|Units|Share"`, `dead="0"`, `stuck="sticky"`)
	m := listed()
	m.Amnesia.Tapes = []Tape{{Cuts: 1, Rules: []TapeRule{{Said: "keep it small", Kept: []bool{true}}}}}
	holds(t, usedXRay(t, m, js), `pills="Compactions|Mistakes|Units|Share"`, `dead="0"`)
	for _, out := range []string{"http://", "https://", "@import", "url(", "fetch("} {
		if strings.Contains(page, out) {
			t.Errorf("the page's source holds %q", out)
		}
	}
}

// The graph opens whole, as it was laid out. Zoomed in, a drag moves the view
// and picks nothing, and a click still picks.
func TestTheGraphZoomsAndPans(t *testing.T) {
	holds(t, used(t, `const box = () => one("#field").getAttribute("viewBox"), said = () => one("#scale").textContent;
const unit = one('[aria-label="internal/unit55"]');
const point = (n, type, x) => n.dispatchEvent(new PointerEvent(type, { bubbles: true, button: 0, clientX: x, clientY: 100 }));
const drag = () => { point(one("#field"), "pointerdown", 200); point(window, "pointermove", 140); point(window, "pointerup", 140); };
say("start", box()); say("idle", one("#whole").disabled && one("#farther").disabled && !one("#nearer").disabled);
drag(); say("whole", box());
click(one("#nearer")); say("near", said());
drag();
const [x, , wide] = box().split(" ").map(Number);
say("moved", x > -400 && Math.round(wide) === 800);
unit.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 })); say("dragged", listed());
unit.dispatchEvent(new MouseEvent("click", { bubbles: true, detail: 1 })); say("clicked", listed());
for (let i = 0; i < 20; i++) click(one("#nearer"));
say("nearest", said() + one("#nearer").disabled);
click(one("#whole")); say("reset", said() + one("#whole").disabled);`),
		`start="-600 -575 1200 1150"`, `idle="true"`, `whole="-600 -575 1200 1150"`, `near="150%"`, `moved="true"`,
		`dragged="28"`, `clicked="14"`, `nearest="800%true"`, `reset="true"`)
}

func TestTheGraphFindsAUnitOrADecision(t *testing.T) {
	holds(t, used(t, `const seek = one("#seek");
const enter = v => { seek.value = v; seek.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true })); };
const held = () => document.activeElement.getAttribute("aria-label");
say("names", all("#names option").length);
enter("UNIT55"); say("unit", held() + " " + listed() + " " + one("#scale").textContent);
enter("d61"); say("note", held() + " " + listed() + " " + all("aside .note.on").length);
enter("zzz"); say("none", one("#missed").textContent + ", " + held());
seek.value = "internal/unit00"; seek.dispatchEvent(new Event("input", { bubbles: true }));
say("picked", one("#missed").textContent + listed());`),
		`names="84"`, `unit="internal/unit55 14 250%"`, `note="D61 a decision 28 1"`, `none="No match, D61 a decision"`, `picked="14"`)
}

// The arrows step and the space plays, but not while a field has the keys, and
// the speed divides the wait between steps, during a replay too.
func TestTheGraphReplaysByKeyAndAtASpeed(t *testing.T) {
	holds(t, used(t, `const waits = [];
window.setInterval = (f, ms) => { waits.push(ms); return 7; };
window.clearInterval = () => {};
const key = (n, k) => { n.dispatchEvent(new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true })); return one("#scrub").value; };
const label = () => one("#play").textContent;
say("steps", [key(document.body, "ArrowRight"), key(document.body, "ArrowLeft"), key(document.body, "ArrowLeft"), key(document.body, "ArrowRight")].join("|"));
say("typing", key(one("#seek"), "ArrowLeft") + key(one("#speed"), "ArrowLeft"));
key(one("#seek"), " "); say("typed", label());
key(document.body, " "); say("space", label());
one("#speed").value = "4"; one("#speed").dispatchEvent(new Event("change"));
say("waits", waits.join("|"));
key(document.body, "ArrowRight"); say("stepped", label());
key(document.body, " "); key(document.body, " "); say("again", label());
key(one("#nearer"), " "); say("button", label());`),
		`steps="5|4|3|4"`, `typing="44"`, `typed="Replay"`, `space="Pause"`, `waits="450|112.5"`, `stepped="Replay"`, `again="Replay"`, `button="Replay"`)
}
