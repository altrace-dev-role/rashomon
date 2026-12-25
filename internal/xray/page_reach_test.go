package xray

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/ui/graphview"
)

// The graph page's drawings hold buttons, so neither is an image: what an
// image holds is not there for a screen reader, and the 84 nodes and the
// steps of the order of work would take the focus and say nothing. The
// controls come before the drawing, so the keys reach them without going
// through every node first.
func TestTheGraphsButtonsAreReachedAndTheControlsComeFirst(t *testing.T) {
	holds(t, used(t, `say("nested", all('[role="img"] [tabindex]').length);
say("groups", all('svg[role="group"][aria-label]').map(n => n.id).join("|"));
say("buttons", all('#field [role="button"][tabindex][aria-label]').length + " " + all('#flow [role="button"][tabindex][aria-label]').length);
const before = (a, b) => !!(one(a).compareDocumentPosition(one(b)) & Node.DOCUMENT_POSITION_FOLLOWING);
say("order", ["#seek", "#nearer", "#whole", "#export", "#help"].every(c => before(c, "#field")));
// Where they are drawn is the grid's to say, not the order: over the drawing still.
say("placed", ["#find", "#zoom", "#field"].map(c => getComputedStyle(one(c)).gridRowStart + getComputedStyle(one(c)).zIndex).join("|"));
say("caption", getComputedStyle(one(".ringname")).fill);
say("title", document.title);`),
		`nested="0"`, `groups="field|flow"`, `buttons="84 2"`, `order="true"`, `placed="field1|field1|fieldauto"`,
		`caption="rgb(141, 147, 156)"`, `title="busy: Session graph view"`)
	unnamed := busy()
	unnamed.Name = ""
	holds(t, usedView(t, unnamed, `say("title", document.title);`), `title="Session graph view"`)
}

// The sheet of shortcuts has a button that opens it and says which way it
// stands, since a key nobody was told of opens nothing. What is picked and
// where the replay stands are said to a screen reader as they change.
func TestTheGraphSaysItsStateToAScreenReader(t *testing.T) {
	holds(t, used(t, keyJS+`const help = one("#help"), state = () => !one("#keys").hidden + " " + help.getAttribute("aria-expanded");
say("opener", help.getAttribute("aria-controls") + " " + !!one("#" + help.getAttribute("aria-controls")) + " " + all('[role="dialog"]').length);
say("shut", state());
click(help); say("clicked", state());
key(document.body, "?"); say("keyed", state());
key(document.body, "?"); key(document.body, "Escape"); say("escaped", state());
say("live", all("aside [aria-live=polite]").length);
const unit = one('[aria-label="internal/unit55"]');
click(unit); say("said", one("aside [aria-live=polite]").textContent.startsWith("internal/unit55"));
const range = one("#scrub"), told = () => range.getAttribute("aria-valuetext");
say("end", told());
key(document.body, "ArrowLeft"); say("step", told());
range.value = 0; range.dispatchEvent(new Event("input")); say("start", told());`),
		`opener="keys true 0"`, `shut="false false"`, `clicked="true true"`, `keyed="false false"`, `escaped="false false"`,
		`live="1"`, `said="true"`, `end="5 of 5 run edit here"`, `step="4 of 5 run git status here"`, `start="Start of the session"`)
}

// Zoomed in, the Tab key goes on to nodes outside the part in view. One that
// takes the focus there is brought into view at the same zoom, and one in
// view already moves nothing; neither does one pressed with the pointer,
// which is in view to be pressed.
//
// The page a test renders is not the window that has the keys (its
// document.hasFocus() is false), so the browser sends it no focus event: the
// test sends the one a focus brings, and steps the view's move itself.
func TestAFocusedNodeOutsideTheViewIsBroughtIntoIt(t *testing.T) {
	holds(t, used(t, `window.requestAnimationFrame = f => { f(performance.now() + 1000); return 1; };
const take = n => { n.focus(); n.dispatchEvent(new FocusEvent("focusin", { bubbles: true })); };
const view = () => one("#field").getAttribute("viewBox").split(" ").map(Number);
const place = n => n.getAttribute("transform").match(/translate\(([^,]+),([^)]+)\)/).slice(1).map(Number);
const inView = n => { const [x, y, w, h] = view(), [nx, ny] = place(n); return nx > x && nx < x + w && ny > y && ny < y + h; };
const near = one('[aria-label="internal/unit00"]'), far = one('[aria-label="internal/unit02"]'), note = one('[aria-label="D61 a decision"]');
take(far); say("whole", view().join(" "));
for (let i = 0; i < 3; i++) click(one("#nearer"));
const zoomed = view().join(" ");
say("premise", inView(near) + " " + inView(far) + " " + inView(note));
take(near); say("inside", view().join(" ") === zoomed);
one("#field").dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, button: 0, clientX: 100, clientY: 100 }));
take(far); say("pressed", view().join(" ") === zoomed);
window.dispatchEvent(new PointerEvent("pointerup", { bubbles: true }));
take(far); say("unit", inView(far) + " " + one("#scale").textContent);
take(note); say("note", inView(note) + " " + one("#scale").textContent);
say("held", document.activeElement === note);`),
		`whole="-600 -575 1200 1150"`, `premise="true false false"`, `inside="true"`, `pressed="true"`, `unit="true 338%"`, `note="true 338%"`, `held="true"`)
}

// Where the window is narrow the drawing fills its width, and a plain wheel
// over it scrolls the page: taken for the zoom, it would hold the page for
// ten notches. A pinch still zooms there, and so does the wheel in a wide
// window.
func TestTheWheelScrollsANarrowPageAndZoomsAWideOne(t *testing.T) {
	holds(t, used(t, `let narrow = true;
window.matchMedia = () => ({ matches: narrow });
const wheel = ctrl => { const e = new WheelEvent("wheel", { deltaY: -120, ctrlKey: ctrl, bubbles: true, cancelable: true, clientX: 100, clientY: 100 });
  one("#field").dispatchEvent(e); return e.defaultPrevented + " " + (one("#scale").textContent !== ""); };
say("narrow", wheel(false));
say("pinch", wheel(true));
click(one("#whole"));
narrow = false;
say("wide", wheel(false));`),
		`narrow="false false"`, `pinch="true true"`, `wide="true true"`)
}

// measured is an X-Ray page of two sessions, with a card to copy.
func measured() Model {
	m := Model{Name: "shop", Sessions: 2, Amnesia: Amnesia{Score: -1}, Mistakes: Mistakes{Failures: 3}}
	m.CardSVG, m.CardMD = CardOf(2, m.Amnesia, m.Mistakes).SVG(), "counts"
	return m
}

// A bare letter is a shortcut only while the sheet that names it is open.
// Typed with it closed, as after Escape has left the filter, a "c" does not
// take the clipboard and a "t" does not turn the theme. The button that opens
// the sheet says which way it stands, and the sheet is no status to announce.
// The theme is put back at the end: a browser may keep it for the next page.
func TestABareLetterIsAShortcutOnlyWhileTheSheetIsOpen(t *testing.T) {
	holds(t, usedXRay(t, measured(), `const pause = () => new Promise(r => setTimeout(r, 30));
let copies = 0;
Object.defineProperty(navigator, "clipboard", { value: { writeText: async () => { copies++; } }, configurable: true });
const key = k => document.body.dispatchEvent(new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true }));
const theme = () => document.documentElement.dataset.theme, first = theme();
const sheet = one(".shortcuts"), opener = one('header [aria-controls="' + sheet.id + '"]');
const state = () => !sheet.hidden + " " + opener.getAttribute("aria-expanded");
(async () => {
  say("status", all('[role="status"]').length + " " + sheet.hasAttribute("aria-live"));
  say("shut", state());
  key("c"); key("t"); await pause();
  say("stray", copies + " " + (theme() === first));
  key("?"); say("open", state());
  key("c"); key("t"); await pause();
  say("named", copies + " " + (theme() !== first));
  key("Escape"); say("escaped", state());
  key("c"); key("t"); await pause();
  say("after", copies + " " + (theme() !== first));
  opener.click(); say("clicked", state());
  key("t"); opener.click();
  say("back", state() + " " + (theme() === first));
})();`),
		`status="0 false"`, `shut="false false"`, `stray="0 true"`, `open="true true"`, `named="1 true"`, `escaped="false false"`,
		`after="1 true"`, `clicked="true true"`, `back="false false true"`)
}

// With no session read, nothing of the agent was counted. The page says so
// where it would count its mistakes and its edits, and prints no zero: "0
// repeated failures" and a 0 beside each unit would read as an agent that
// made no mistake and touched nothing. A list of mistakes is drawn all the
// same, and two sessions with nothing to count do say 0.
func TestAPageOfNoSessionPrintsNoZeroForWhatWasNotCounted(t *testing.T) {
	spot := Hotspot{Unit: "internal/store", G: Reach{GAD: "G", Dependents: 7}, A: Touched{GAD: "A"}}
	none := rendered(t, Model{Amnesia: Amnesia{Score: -1}, Hotspots: []Hotspot{spot}})
	for _, zero := range []string{"0 repeated failures", "0 stops", "Left out as noise", "0 one-off", `class="bar edit"`, "across 0 sessions", "No session to read yet"} {
		if strings.Contains(none, zero) {
			t.Errorf("the page of no session says %q", zero)
		}
	}
	for _, want := range []string{
		`<h2>Mistakes your agent repeated</h2><p class="meta">Not measured: no session was read.</p></section>`,
		"A dash under edits means not measured: no session was read.",
		`title="no session was read"><span class="unknown" role="img" aria-label="not measured">–</span></td>`,
	} {
		if !strings.Contains(none, want) {
			t.Errorf("the page of no session does not hold %q", want)
		}
	}
	if n := strings.Count(rendered(t, listed()), `<div class="mistake">`); n != 3 {
		t.Errorf("a page of no session draws %d of its 3 listed mistakes", n)
	}

	some := Model{Sessions: 2, Amnesia: Amnesia{Score: -1}, Hotspots: []Hotspot{spot}}
	some.CardSVG, some.CardMD = CardOf(2, some.Amnesia, some.Mistakes).SVG(), "counts"
	with := rendered(t, some)
	for _, want := range []string{"0 repeated failures and 0 stops by a rule or by you", "Left out as noise: 0 one-off failures", `class="bar edit"`, `title="across 0 sessions"`, "Nothing repeated."} {
		if !strings.Contains(with, want) {
			t.Errorf("the page of two sessions does not hold %q", want)
		}
	}
	if strings.Contains(with, "not measured") {
		t.Error("the page of two sessions says an edit count was not measured")
	}
}

// A dash for a count that is not known is read out as what it means: a name
// on a bare span is not said, so the dash is an image with one.
func TestADashIsReadOutAsWhatItMeans(t *testing.T) {
	m := measured()
	m.Hotspots = []Hotspot{{Unit: "a", G: Reach{GAD: "G", Dependents: -1}, A: Touched{GAD: "A", Edits: 3, Sessions: 1}}}
	if html := rendered(t, m); !strings.Contains(html, `<span class="unknown" role="img" aria-label="unknown">–</span>`) {
		t.Error("the dash under dependents has no role to be read out with")
	}
}

// "Show more" takes itself away once used. The focus it held goes to the
// first session it brought, and does not fall back to the top of the page.
func TestShowMoreHandsTheFocusToTheFirstSessionItBrings(t *testing.T) {
	m := measured()
	for i := range 5 {
		m.Amnesia.Tapes = append(m.Amnesia.Tapes, Tape{Date: fmt.Sprintf("2026-01-0%d", i+1), Cuts: 1, Rules: []TapeRule{{Said: "keep it small", Kept: []bool{true}}}})
	}
	holds(t, usedXRay(t, m, `const more = one("#compactions > .btn");
say("offer", all(".tape").length + " " + more.textContent);
more.focus(); more.click();
say("drawn", all(".tape").length + " " + all("#compactions > .btn").length);
say("held", document.activeElement === all(".tape")[3]);
say("stops", all(".tape[tabindex='0']").length);`),
		`offer="3 Show 2 more sessions"`, `drawn="5 0"`, `held="true"`, `stops="0"`)
}

// One session predates; two predate. The tab is named for the project.
func TestThePageAgreesInNumberAndNamesItsTab(t *testing.T) {
	for n, want := range map[int]string{1: "1 compacted session predates the marks", 2: "2 compacted sessions predate the marks"} {
		m := measured()
		m.Amnesia.Compactions, m.Amnesia.Unmeasured = 3, n
		html := rendered(t, m)
		if !strings.Contains(html, want) {
			t.Errorf("%d unmeasured: the page does not say %q", n, want)
		}
		if !strings.Contains(html, "<title>shop: Agent X-Ray</title>") {
			t.Error("the tab of the project shop is not named for it")
		}
	}
	if html := rendered(t, Model{Amnesia: Amnesia{Score: -1}}); !strings.Contains(html, "<title>Agent X-Ray</title>") {
		t.Error("the tab of a project with no name is not the page's own")
	}
}

// luminance is the relative luminance of a colour written #rrggbb, as WCAG
// 2 defines it.
func luminance(t *testing.T, hex string) float64 {
	t.Helper()
	if len(hex) != 7 || hex[0] != '#' {
		t.Fatalf("%q is not a colour written #rrggbb", hex)
	}
	var l float64
	for i, weight := range []float64{.2126, .7152, .0722} {
		v, err := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		if err != nil {
			t.Fatalf("%q is not a colour: %v", hex, err)
		}
		c := float64(v) / 255
		if c <= .04045 {
			c /= 12.92
		} else {
			c = math.Pow((c+.055)/1.055, 2.4)
		}
		l += weight * c
	}
	return l
}

// contrast is the WCAG contrast ratio of two colours.
func contrast(t *testing.T, a, b string) float64 {
	t.Helper()
	la, lb := luminance(t, a), luminance(t, b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + .05) / (lb + .05)
}

// Text is read at 4.5 to 1 against what it is on, and a shape that says
// something by itself, a cell of a kept rule and the edge of a field among
// them, is seen at 3 to 1, in each theme. Nothing on either page is dimmed
// below that by an opacity of its own.
func TestThePagesKeepTheirContrast(t *testing.T) {
	g, err := graphview.Render(graphview.View{})
	if err != nil {
		t.Fatal(err)
	}
	graph := string(g)
	themes := map[string]string{}
	for _, m := range regexp.MustCompile(`(?s)(:root(?:\[data-theme="light"\])?)\{(.*?)\}`).FindAllStringSubmatch(page, -1) {
		themes["X-Ray "+m[1]] = m[2]
	}
	if m := regexp.MustCompile(`(?s):root\{(.*?)\}`).FindStringSubmatch(graph); m != nil {
		themes["graph :root"] = m[1]
	}
	if len(themes) != 3 {
		t.Fatalf("premise: found the colours of %d themes, want X-Ray's two and the graph's one", len(themes))
	}
	// The light theme names only what it changes: the rest is the dark one's.
	dark := themes["X-Ray :root"]
	for name, css := range themes {
		colour := func(v string) string {
			re := regexp.MustCompile(`--` + v + `:#([0-9a-f]{6}|[0-9a-f]{3})\b`)
			m := re.FindStringSubmatch(css)
			if m == nil && strings.HasPrefix(name, "X-Ray") {
				m = re.FindStringSubmatch(dark)
			}
			if m == nil {
				t.Fatalf("premise: %s sets no --%s", name, v)
			}
			if h := m[1]; len(h) == 3 { // #fff is #ffffff
				return "#" + h[:1] + h[:1] + h[1:2] + h[1:2] + h[2:] + h[2:]
			}
			return "#" + m[1]
		}
		for _, c := range []struct {
			what, on string
			least    float64
		}{{"mute", "plane", 4.5}, {"mute", "surface", 4.5}, {"ink", "plane", 4.5}} {
			if got := contrast(t, colour(c.what), colour(c.on)); got < c.least {
				t.Errorf("%s: --%s on --%s is %.2f to 1, want %.1f", name, c.what, c.on, got, c.least)
			}
		}
		if strings.HasPrefix(name, "X-Ray") {
			if got := contrast(t, colour("kept"), colour("plane")); got < 3 {
				t.Errorf("%s: a kept cell on the page is %.2f to 1, want 3", name, got)
			}
		}
	}
	for name, c := range map[string]struct{ src, rule, want string }{
		"the graph's ring captions": {graph, ".ringname", "fill:var(--mute)"},
		"the graph's find field":    {graph, ".tools input", "border-color:var(--mute)"},
		"X-Ray's filter field":      {page, ".find input", "border:1px solid var(--mute)"},
		"X-Ray's dash":              {page, ".unknown", "color:var(--mute)"},
	} {
		m := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(c.rule) + `\{([^}]*)\}`).FindStringSubmatch(c.src)
		if m == nil {
			t.Errorf("premise: no rule for %s (%s)", name, c.rule)
			continue
		}
		if !strings.Contains(m[1], c.want) || strings.Contains(m[1], "opacity") {
			t.Errorf("%s are drawn with %q, want %s and no opacity", name, m[1], c.want)
		}
	}
}
