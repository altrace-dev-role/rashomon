package xray

import (
	"regexp"
	"strings"
	"testing"

	"github.com/altrace-ai/rashomon/internal/gad"
	"github.com/altrace-ai/rashomon/internal/ui/graphview"
)

// layered is the graph page's data of a small service: web calls api, api
// calls store, and a test of store is held back.
func layered() graphview.View {
	unit := func(path, role string, in, out int, a graphview.Around, calls ...string) graphview.Unit {
		a.FanIn, a.FanOut = in, out
		return graphview.Unit{GAD: gad.KindG, Path: path, Role: role, Callers: in, Reach: in, Calls: calls, Around: a}
	}
	held := unit("test/store", "dependent", 0, 1, graphview.Around{Downstream: []string{"store"}}, "store")
	held.Test, held.Hidden = true, true
	return graphview.View{Name: "shop", AllUnits: 4, HiddenTests: 1, Observed: graphview.Observed{GAD: gad.KindD}, Flow: graphview.Flow{GAD: gad.KindA},
		Units: []graphview.Unit{
			unit("api", "dependent", 1, 1, graphview.Around{Upstream: []string{"web"}, Downstream: []string{"store"}}, "store"),
			unit("store", "edited", 2, 0, graphview.Around{Upstream: []string{"api", "test/store"}, Far: []string{"web"}, FarCount: 1,
				TopSymbols: []graphview.Symbol{{Name: "store.Load", Kind: "func", Callers: 3, Outside: 2}},
				Contracts:  []graphview.Contract{{Kind: "table", Name: "orders", How: "reads"}},
				Gates:      []graphview.Gate{{Command: "make check", From: "Makefile", Declared: true}}}),
			unit("web", "dependent", 0, 1, graphview.Around{Downstream: []string{"api"}}, "api"), held},
		Frames: []graphview.Frame{{GAD: gad.KindA, Act: "edit", Text: "store/db.go", Units: []string{"store"}}},
	}
}

const archJS = `const at = p => one('#field [aria-label="' + p + '"]'), flow = one("#arch-flow");
const seen = n => !!n && getComputedStyle(n).display !== "none";
const heads = () => all("#arch-flow h3").map(n => n.firstChild.textContent).join("|");
const title = () => flow.hidden ? "" : one(".arch-target .title").textContent;
`

// inLayers is usedView with archJS's names at hand. They are in a block of
// their own, since the page has some of the same at its top.
func inLayers(t *testing.T, v graphview.View, js string) string {
	t.Helper()
	return usedView(t, v, "{"+archJS+js+"}")
}

// A unit that is picked is shown in its layers, with the ring still on the
// page behind it, unless the ring was asked for by name.
func TestPickingAUnitShowsItsLayers(t *testing.T) {
	holds(t, inLayers(t, layered(), `say("start", flow.hidden + " " + one("#view-chord").getAttribute("aria-current"));
click(at("store"));
say("open", title() + " " + one("#view-arch").getAttribute("aria-current") + " " + seen(one("#field")));
say("heads", heads());
say("card", ["store.Load", "2 outside", "orders", "reads"].every(w => one(".arch-target").textContent.includes(w)));
say("gate", one(".arch-card.gate").textContent.replace(/\s+/g, " "));
const edges = one("#arch-edges");
say("edges", edges.getAttribute("aria-hidden") + " " + edges.hasAttribute("role") + " " + all(".arch-edge").length);
say("groups", all('svg[role="group"][aria-label]').map(n => n.id).join("|"));
say("covered", all("#field .node").every(n => n.getAttribute("tabindex") === "-1"));
const up = one('.arch-card[data-kind="up"]');
up.dispatchEvent(new MouseEvent("mouseenter"));
say("lit", all(".arch-edge.lit").length + " " + all(".arch-edge.arch-faint").length + " " + all(".arch-card.arch-faint").length);
dispatchEvent(new Event("resize")); say("redrawn", all(".arch-faint, .lit").filter(n => flow.contains(n)).length);
click(up); say("next", title());
click(one("#view-chord")); say("ring", flow.hidden + " " + all("#field .node").every(n => n.getAttribute("tabindex") === "0"));
click(at("store")); say("pinned", flow.hidden);
click(one("#view-arch")); say("named", title());`),
		`start="true true"`, `open="store true true"`, `heads="Upstream callers|Downstream dependents|Calls into|Verification gates"`, `card="true"`,
		`gate="make check declared in Makefile"`, `edges="true false 4"`, `groups="field|flow"`, `covered="true"`,
		`lit="1 1 1"`, `redrawn="0"`, `next="api"`, `ring="true true"`, `pinned="true"`, `named="store"`)
}

// The three columns fit the room a small laptop leaves them. A frame of that
// width stands in for its window, since the browser's own is wider.
func TestTheLayersFitASmallWindow(t *testing.T) {
	holds(t, inLayers(t, layered(), `const wide = [];
for (const w of [1024, 1200, 1440]) {
  const f = document.createElement("iframe");
  f.style.cssText = "position:absolute;left:0;top:0;height:800px;width:" + w + "px";
  document.body.append(f);
  const d = f.contentDocument, sheet = d.createElement("style");
  sheet.textContent = one("style").textContent; d.head.append(sheet);
  d.body.className = "arch-on";
  click(at("store"));
  for (const n of document.body.children) if (n !== f && n.tagName !== "SCRIPT" && n.tagName !== "IFRAME") d.body.append(d.importNode(n, true));
  const box = d.querySelector("#arch-flow");
  box.querySelector("#arch-edges").remove(); // it is as wide as the page it was drawn on
  wide.push(box.querySelectorAll(".arch-card").length > 0 && box.clientWidth > 0 && box.scrollWidth <= box.clientWidth);
}
say("fits", wide.join("|"));`), `fits="true|true|true"`)
}

// The layers can be linked to: the page opens on them at #flow.
func TestTheHashOpensTheLayers(t *testing.T) {
	holds(t, inLayers(t, layered(), `location.hash = "#flow";
setTimeout(() => say("open", title()), 100);`), `open="store"`)
}

// The tests are off the drawing until they are asked for, and finding one by
// name asks for them.
func TestTheTestsAreDrawnWhenAskedFor(t *testing.T) {
	holds(t, inLayers(t, layered(), `const pill = one("#toggle-tests"), state = () => pill.textContent + " " + pill.getAttribute("aria-pressed") + " " + seen(at("test/store"));
say("off", state()); click(pill); say("on", state()); click(pill); say("back", state());
const box = one("#seek");
const find = v => { box.value = v; box.dispatchEvent(new Event("input")); box.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true })); };
find("test/store"); say("found", pill.getAttribute("aria-pressed") + " " + title());
find("store.Load"); say("symbol", title() + " " + one('.sym[aria-current="true"]').textContent.includes("store.Load") + " " + one("aside").textContent.includes("2 callers in other units"));`),
		`off="Show tests &amp; fixtures (1) false false"`, `on="Hide tests &amp; fixtures (1) true true"`, `back="Show tests &amp; fixtures (1) false false"`,
		`found="true test/store"`, `symbol="store true true"`)
	none := layered()
	none.Units, none.HiddenTests = none.Units[:3], 0
	holds(t, inLayers(t, none, `say("pill", seen(one("#toggle-tests")));`), `pill="false"`)
}

// With no session and an index, the page says what a change can reach and
// opens a unit's layers from there. With no index either it says that no
// session was found, as TestTheGraphPageOfNoSessionSaysSoAndReplaysNothing
// holds it to.
func TestTheGraphPageOfNoSessionSumsUpTheCode(t *testing.T) {
	v := layered()
	v.Frames = nil
	v.Summary = &graphview.Summary{GAD: gad.KindG, Units: 3, Tests: 1, Calls: 2, Routes: 5, Tables: 1,
		Hotspots: []graphview.Hotspot{{Path: "store", Label: "store", FanIn: 2, Reach: 3}, {Path: "api", Label: "api", FanIn: 1, Reach: 1}}}
	holds(t, inLayers(t, v, `say("heads", all("aside h2").map(n => n.firstChild.textContent).slice(0, 2).join("|"));
say("stats", all("aside .stat b").map(n => n.textContent).join("|"));
say("none", document.body.innerText.includes("no session found"));
say("words", one(".hotspot-btn").textContent);
all(".hotspot-btn")[1].click(); say("second", title());
all(".hotspot-btn")[0].click(); say("first", title());
click(one("#view-chord")); all(".hotspot-btn")[1].click(); say("again", title());`),
		`heads="Codebase blast radius|Change these with care"`, `stats="3|2|5|1|1"`, `none="false"`,
		`words="storeOpen flow2 units call it, 3 depend on it in all"`, `second="api"`, `first="store"`, `again="api"`)
}

// The theme is the X-Ray page's own, and turns through all three.
func TestTheGraphPageTurnsItsTheme(t *testing.T) {
	holds(t, inLayers(t, layered(), `const root = document.documentElement, b = one("#theme"), got = [], plane = [];
for (let i = 0; i < 4; i++) { got.push(root.dataset.theme + ":" + b.textContent); plane.push(getComputedStyle(document.body).backgroundColor); click(b); }
say("turns", got.join("|")); say("planes", plane[0] !== plane[1] && plane[0] === plane[3]);
root.dataset.theme = "dark"; try { localStorage.removeItem("rashomon-xray-theme"); } catch (e) { /* not kept */ }`),
		`turns="dark:Theme: Dark|light:Theme: Light|auto:Theme: Match system|dark:Theme: Dark"`, `planes="true"`)
}

// The graph's light colours are read at the contrast its dark ones are, and
// the theme that follows the system is the light one where the system is.
func TestTheGraphsLightThemeKeepsItsContrast(t *testing.T) {
	b, err := graphview.Render(graphview.View{})
	if err != nil {
		t.Fatal(err)
	}
	light := regexp.MustCompile(`(?s):root\[data-theme="light"\]\{(.*?)\}`).FindStringSubmatch(string(b))
	auto := regexp.MustCompile(`(?s)@media \(prefers-color-scheme:light\)\{:root\[data-theme="auto"\]\{(.*?)\}`).FindStringSubmatch(string(b))
	if light == nil || auto == nil {
		t.Fatal("premise: the page has no light theme, or none that follows the system")
	}
	if strings.Join(strings.Fields(light[1]), "") != strings.Join(strings.Fields(auto[1]), "") {
		t.Errorf("the two light themes differ:\n%s\n%s", light[1], auto[1])
	}
	colour := func(v string) string {
		m := regexp.MustCompile(`--` + v + `:(#[0-9a-f]{6})\b`).FindStringSubmatch(light[1])
		if m == nil {
			t.Fatalf("premise: the light theme sets no --%s", v)
		}
		return m[1]
	}
	for _, on := range []string{"plane", "surface"} {
		for _, c := range []struct {
			what  string
			least float64
		}{{"ink", 4.5}, {"mute", 4.5}, {"platform", 4.5}, {"good", 3}, {"session", 3}, {"process", 3}} {
			if got := contrast(t, colour(c.what), colour(on)); got < c.least {
				t.Errorf("--%s on --%s is %.2f to 1, want %.1f", c.what, on, got, c.least)
			}
		}
	}
}
