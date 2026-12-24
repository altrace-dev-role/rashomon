package xray

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/ui/graphview"
)

// With no session read, nothing of the agent was measured. A card of zeros
// would be posted as an agent that made no mistake, so the card says it was
// not measured, in the image and in the text, and claims no measurement.
func TestACardOfNoSessionIsNotMeasured(t *testing.T) {
	m := BuildModel(sampleRoot, nil, 0, Graph{}, time.Now(), false)
	for name, s := range map[string]string{"image": m.CardSVG, "text": m.CardMD} {
		if !strings.Contains(s, "Not measured") {
			t.Errorf("the %s card of no session does not say it measured nothing: %s", name, s)
		}
		for _, claim := range []string{"happened more than once", "my own machine", "0 sessions", "0%"} {
			if strings.Contains(s, claim) {
				t.Errorf("the %s card of no session says %q: %s", name, claim, s)
			}
		}
	}
	if !strings.HasPrefix(m.CardSVG, "<svg ") || !strings.HasSuffix(m.CardSVG, "</svg>") || strings.Count(m.CardSVG, "<text") != 3 {
		t.Errorf("the image of no session is not the one card it should be: %s", m.CardSVG)
	}
	if with := (Card{Sessions: 1, Score: -1}).Markdown(); strings.Contains(with, "Not measured") {
		t.Errorf("a card of one session says it measured nothing: %s", with)
	}
}

// A tile is left off when the headline already is that count, and for no
// other reason: a count of something else that happens to be the same figure
// is still said.
func TestATileIsLeftOffForWhatItCountsAndNotForItsFigure(t *testing.T) {
	for name, c := range map[string]struct {
		card Card
		want []string
	}{
		"two kinds of failure make the headline": {
			Card{Sessions: 2, Score: -1, Compactions: 5, Failures: 3, Retries: 2},
			[]string{"5 compactions", "3 repeated failures", "2 blind retries"}},
		"one kind alone is the headline": {
			Card{Sessions: 2, Score: -1, Compactions: 5, Failures: 5},
			[]string{"5 compactions"}},
		"the one kind is the last tile": {
			Card{Sessions: 2, Score: -1, Stops: 4, Reverts: 4},
			[]string{"4 stopped by a rule or me"}},
		"a score is no tile": {
			Card{Sessions: 2, Score: 40, Checks: 10, Dropped: 4, Failures: 40},
			[]string{"40 repeated failures"}},
	} {
		var got []string
		for _, tile := range c.card.tiles() {
			got = append(got, tile[0]+" "+tile[1])
		}
		if !slices.Equal(got, c.want) {
			big, _ := c.card.headline()
			t.Errorf("%s: under the headline %s the tiles are %q, want %q", name, big, got, c.want)
		}
	}
}

// The page of no session says "Not measured" where it would count what the
// sessions show, and offers no card: the counts it holds are of nothing.
func TestAPageOfNoSessionCountsNothingTheSessionsShow(t *testing.T) {
	const tile = "What the sessions show happening</div><strong>"
	none := rendered(t, Model{Amnesia: Amnesia{Score: -1}})
	if !strings.Contains(none, tile+"Not measured</strong>") {
		t.Error("the page of no session counts what its sessions show")
	}
	if !strings.Contains(none, "no card to share") {
		t.Error("the page of no session does not say why it has no card")
	}
	for _, offered := range []string{"Download PNG", "Download SVG", "Copy Markdown", "Copy Scorecard", "copy scorecard", "<img"} {
		if strings.Contains(none, offered) {
			t.Errorf("the page of no session offers %q", offered)
		}
	}
	some := Model{Sessions: 2, Amnesia: Amnesia{Score: -1}, Mistakes: Mistakes{Failures: 3}}
	some.CardSVG, some.CardMD = CardOf(2, some.Amnesia, some.Mistakes).SVG(), "counts"
	with := rendered(t, some)
	if !strings.Contains(with, tile+"3 repeated failures</strong>") {
		t.Error("the page of two sessions does not count what they show")
	}
	for _, offered := range []string{"Download PNG", "Copy Scorecard", "copy scorecard"} {
		if !strings.Contains(with, offered) {
			t.Errorf("the page of two sessions does not offer %q", offered)
		}
	}
}

// idle is the graph page's data where no session was found: the units most
// others depend on, and nothing to replay.
func idle() graphview.View {
	v := busy()
	v.Frames, v.Flow = nil, graphview.Flow{GAD: gad.KindA}
	for i := range v.Units {
		v.Units[i].Role = "dependent"
	}
	return v
}

const idleJS = `const shown = n => getComputedStyle(n).display !== "none";
const key = (n, k) => n.dispatchEvent(new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true }));
say("bar", shown(one("#bar")) + " " + shown(one(".replay")) + " " + shown(one("#now")));
say("caps", all(".ringname").map(n => n.textContent).join("|"));
say("heads", all("aside h2").map(n => n.firstChild.textContent).join("|"));
say("stats", all("aside .stat").length);
say("core", all('[data-layer="session"] > text').map(n => n.textContent).join(" "));
const box = n => n.getBoundingClientRect();
const hit = (a, b) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;
say("hits", all(".ringname").reduce((n, c) => n + all("#field .node text").filter(l => hit(box(c), box(l))).length, 0));
key(document.body, " "); key(document.body, "ArrowRight"); key(document.body, "4");
say("still", one("#play").textContent + one("#scrub").value + one("#speed").value);
key(document.body, "?");
say("keys", all("#keys div").filter(n => !n.hidden).length);`

// With no session to replay, the graph page does not draw the rings, the
// count and the controls of a replay around units no session touched: the
// one ring is captioned as what it is, the page says no session was found,
// and the keys of a replay do nothing.
func TestTheGraphPageOfNoSessionSaysSoAndReplaysNothing(t *testing.T) {
	holds(t, usedView(t, idle(), idleJS),
		`bar="false false false"`, `caps="most depended-on units|decisions and lessons"`,
		`heads="No session found|Selected|Applies here (28 of 28 recorded)"`, `stats="0"`, `core="no session found"`,
		`hits="0"`, `still="Replay01"`, `keys="3"`)

	// Sessions that edited nothing are still counted in the order of work,
	// which stays; only the replay goes.
	worked := idle()
	worked.Flow = busy().Flow
	holds(t, usedView(t, worked, idleJS),
		`bar="true false false"`, `caps="most depended-on units|decisions and lessons"`,
		`heads="No session to replay|Selected|Applies here (28 of 28 recorded)"`, `stats="0"`, `core="no session to replay"`,
		`still="Replay01"`)
}

const keyJS = `const key = (n, k) => { const e = new KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true }); n.dispatchEvent(e); return e.defaultPrevented; };
window.setInterval = () => 7; window.clearInterval = () => {};
`

// A layer's checkbox is ticked with the space, as any checkbox is: the page
// does not take the key from it to start the replay.
func TestTheSpaceOnALayerCheckboxIsTheCheckboxs(t *testing.T) {
	holds(t, used(t, keyJS+`say("box", key(one("#layers input"), " ") + " " + one("#play").textContent);
say("page", key(document.body, " ") + " " + one("#play").textContent);`),
		`box="false Replay"`, `page="true Pause"`)
}

// Escape closes the sheet of shortcuts when it is open, and what was picked
// stays picked. The next Escape clears it.
func TestEscapeClosesTheSheetBeforeItClearsWhatWasPicked(t *testing.T) {
	holds(t, used(t, keyJS+`const unit = one('[aria-label="internal/unit55"]');
click(unit); leave(unit); say("picked", listed());
key(document.body, "?"); say("sheet", !one("#keys").hidden);
key(document.body, "Escape"); say("closed", one("#keys").hidden + " " + listed());
key(document.body, "Escape"); say("cleared", listed());`),
		`picked="14"`, `sheet="true"`, `closed="true 14"`, `cleared="28"`)
}

const exportJS = `let got = null;
URL.createObjectURL = b => { got = b; return "blob:x"; };
URL.revokeObjectURL = () => {};
HTMLAnchorElement.prototype.click = function () {};
const saved = async () => { got = null; click(one("#export")); return got ? await got.text() : ""; };
const count = (t, re) => (t.match(re) || []).length, nodes = t => count(t, /class="node[ "]/g);
(async () => {
  const whole = await saved();
  say("whole", nodes(whole));
  say("carried", count(whole, /<title|aria-label="(internal|D\d)|tabindex=|role="button"/g));
  say("unseen", whole.includes('visibility="hidden"'));
  say("sample", whole.includes(">Sample data<"));
  all("#layers input")[2].click();
  const less = await saved();
  say("off", nodes(less) + " " + />D\d\d</.test(less));
  all("#layers input")[2].click();
  for (let i = 0; i < 3; i++) click(one("#nearer"));
  const near = await saved();
  say("near", nodes(near) > 0 && nodes(near) < 56 && !/>D\d\d</.test(near));
})();`

// The picture saved holds what the page shows and no more: no node of a layer
// switched off or outside the part in view, and none of the whole paths and
// titles a node carries for a pointer. One of made-up sessions says so.
func TestTheSavedPictureHoldsOnlyWhatIsShown(t *testing.T) {
	made := busy()
	made.Sample = true
	holds(t, usedView(t, made, exportJS),
		`whole="84"`, `carried="0"`, `unseen="false"`, `sample="true"`, `off="56 false"`, `near="true"`)
	holds(t, used(t, exportJS), `whole="84"`, `sample="false"`)
}

// Neither page can be given a base to resolve its links against, or a form
// to send anything with.
func TestThePagesAllowNoBaseAndNoForm(t *testing.T) {
	g, err := graphview.Render(graphview.View{})
	if err != nil {
		t.Fatal(err)
	}
	policy := regexp.MustCompile(`<meta http-equiv="Content-Security-Policy" content="([^"]*)">`)
	for name, p := range map[string]string{"X-Ray": page, "graph": string(g)} {
		got := policy.FindStringSubmatch(p)
		if got == nil {
			t.Errorf("the %s page states no policy", name)
			continue
		}
		for _, want := range []string{"default-src 'none'", "base-uri 'none'", "form-action 'none'"} {
			if !strings.Contains(got[1], want) {
				t.Errorf("the %s page's policy is %q, want %s in it", name, got[1], want)
			}
		}
	}
}
