package xray

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/ui/graphview"
)

// busy is a map as full as the page allows, with the decisions crowded onto
// the last units, just before 12 o'clock. Half apply to the first unit too.
func busy() graphview.View {
	v := graphview.View{Name: "busy", AllUnits: 56, AllNotes: 28, Observed: graphview.Observed{GAD: gad.KindD}}
	for i := range 56 {
		v.Units = append(v.Units, graphview.Unit{GAD: gad.KindG, Path: fmt.Sprintf("internal/unit%02d", i),
			Role: []string{"edited", "read", "dependent"}[i%3], Reach: -1})
	}
	for i := range 28 {
		on := []string{"internal/unit55"}
		if i%2 == 0 {
			on = []string{"internal/unit00"}
		}
		v.Notes = append(v.Notes, graphview.Note{GAD: gad.KindG, ID: fmt.Sprintf("D%d", 60+i), Kind: "decision", Title: "a decision", Units: on})
	}
	for _, s := range []string{"edit", "make check", "edit", "git status", "edit"} {
		v.Frames = append(v.Frames, graphview.Frame{GAD: gad.KindA, Act: "run", Text: s + " here", Step: s, Units: []string{"internal/unit00"}})
	}
	v.Frames[0].Text = "cd /tmp/worktrees/one && edit here"
	v.Flow = graphview.Flow{GAD: gad.KindA, Nodes: []graphview.FlowNode{{Name: "edit", Count: 9}, {Name: "make check", Count: 2}},
		Edges: []graphview.FlowEdge{{From: "edit", To: "make check", Count: 2}}}
	return v
}

// used is the graph page's DOM after js has used it. What js learns, it writes
// on the body, where the test reads it.
func used(t *testing.T, js string) string {
	t.Helper()
	return usedView(t, busy(), js)
}

// usedView is used for the page of v.
func usedView(t *testing.T, v graphview.View, js string) string {
	t.Helper()
	b, err := graphview.Render(v)
	if err != nil {
		t.Fatal(err)
	}
	const helpers = `const one = s => document.querySelector(s), all = s => [...document.querySelectorAll(s)];
const say = (k, v) => document.body.setAttribute("data-" + k, v);
const click = n => n.dispatchEvent(new MouseEvent("click", { bubbles: true }));
const leave = n => n.dispatchEvent(new MouseEvent("mouseleave"));
const listed = () => all("aside .note").filter(n => !n.hidden).length;
`
	return dom(t, bytes.Replace(b, []byte("</body>"), []byte("<script>"+helpers+js+"</script></body>"), 1))
}

func holds(t *testing.T, html string, want ...string) {
	t.Helper()
	body := html[strings.Index(html, "<body"):]
	body = body[:strings.Index(body, ">")]
	for _, w := range want {
		if !strings.Contains(body, "data-"+w) {
			t.Errorf("want %s, body is %s", w, body)
		}
	}
}

func TestTheRingCaptionsAreClearOfEveryLabel(t *testing.T) {
	holds(t, used(t, `const box = n => n.getBoundingClientRect();
const hit = (a, b) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;
const caps = all(".ringname"), labels = all("#field .node text");
say("caps", caps.length);
say("hits", caps.reduce((n, c) => n + labels.filter(l => hit(box(c), box(l))).length, 0));
const turn = all('g[data-layer="knowledge"] .node').map(n => {
  const [, x, y] = n.getAttribute("transform").match(/translate\(([^,]+),([^)]+)\)/); return Math.atan2(+y, +x); }).sort((a, b) => a - b);
say("spaced", turn.every((a, i) => (i ? a - turn[i - 1] : a + 2 * Math.PI - turn[turn.length - 1]) > .12));`),
		`caps="4"`, `hits="0"`, `spaced="true"`)
}

func TestTheGraphPageIsDrawnToBeRead(t *testing.T) {
	holds(t, used(t, `const css = n => getComputedStyle(n);
say("select", [one("#field text"), one("#flow text")].every(n => css(n).webkitUserSelect === "none"));
say("badges", ["G", "A", "D"].map(k => css(one('header .gad[data-gad="' + k + '"]') || document.body).backgroundColor).join("|"));
const core = one('[data-layer="session"] > circle'), words = all('[data-layer="session"] > text').slice(1);
say("core", +core.getAttribute("r") >= 80 && words.every(w => parseFloat(css(w).fontSize) >= 16));
say("inside", words.every(w => w.getBBox().width < 1.8 * core.getAttribute("r")));`),
		`select="true"`, `badges="rgb(25, 158, 112)|rgb(201, 133, 0)|rgb(57, 135, 229)"`, `core="true"`, `inside="true"`)
}

func TestPickingAUnitListsWhatAppliesToItUntilShowAll(t *testing.T) {
	holds(t, used(t, `say("before", listed());
const unit = one('[aria-label="internal/unit55"]');
click(unit); leave(unit);
say("picked", listed()); say("panel", one("aside").textContent.includes("14 of 28 shown"));
click(all("aside button").find(b => b.textContent === "Clear"));
say("after", listed());`),
		`before="28"`, `picked="14"`, `panel="true"`, `after="28"`)
}

func TestPickingAStepOfTheOrderOfWorkMarksWhereItHappened(t *testing.T) {
	holds(t, used(t, `const node = all("#flow .step").find(n => n.textContent.startsWith("edit"));
if (node) { click(node); leave(node); }
say("marks", all("#marks i").length);
say("panel", one("aside").textContent.includes("3 steps in the session replayed here"));
say("row", all("aside button").find(b => b.textContent.startsWith("step 1"))?.textContent === "step 1: edit here");
const jump = all("aside button").find(b => b.textContent.startsWith("step 3"));
if (jump) click(jump);
say("at", one("#scrub").value);
click(all("aside button").find(b => b.textContent === "Clear") || document.body);
say("cleared", all("#marks i").length);`),
		`marks="3"`, `panel="true"`, `row="true"`, `at="3"`, `cleared="0"`)
}
