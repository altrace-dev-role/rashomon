package studio

import (
	"strings"
	"testing"
)

func sampled(t *testing.T) []Episode {
	t.Helper()
	episodes, err := Sample()
	if err != nil {
		t.Fatal(err)
	}
	return episodes
}

// Only one sample episode has a note. A missing one is no words at all.
func TestNoEpisodeShowsTheWordUndefined(t *testing.T) {
	episodes := sampled(t)
	for _, e := range episodes {
		if strings.Contains(renderedOf(t, episodes, "#"+e.ID), "undefined") {
			t.Errorf("%s: the page says undefined", e.ID)
		}
	}
}

// The address names the episode on screen, so it can be sent or reloaded.
func TestPickingAnEpisodeNamesItInTheAddress(t *testing.T) {
	dom := driven(t, sampled(t), "", `document.querySelectorAll("#inbox .item")[3].click();
setTimeout(() => document.body.setAttribute("data-at", location.hash), 200);`)
	if !strings.Contains(dom, `data-at="#owner-approves"`) {
		t.Error("the address does not name the episode that was picked")
	}
}

func TestChangingTheAddressChangesTheEpisode(t *testing.T) {
	dom := driven(t, sampled(t), "#oasdiff-whole-line", `setTimeout(() => { location.hash = "owner-approves"; }, 50);`)
	if !strings.Contains(dom, "<h1>An approval entry needs an owner's approval</h1>") {
		t.Error("the page kept the episode it opened on")
	}
}

// A box cut off mid-file has to say that there is more, stop on a whole line,
// and stop saying so once the end is in view.
func TestALongFileSaysThereIsMoreAndCutsNoLine(t *testing.T) {
	dom := driven(t, sampled(t), "#allowlist-exact-lines", `setTimeout(() => {
  const long = [...document.querySelectorAll("main pre")].filter(p => p.scrollHeight > p.clientHeight + 1);
  const cued = p => p.nextElementSibling && p.nextElementSibling.className === "more" && !p.nextElementSibling.hidden;
  const cut = p => { const c = getComputedStyle(p); return (p.clientHeight - parseFloat(c.paddingTop)) % parseFloat(c.lineHeight) > .5; };
  const d = document.body.dataset;
  d.long = long.length > 0; d.cued = long.every(cued); d.whole = !long.some(cut);
  for (const p of long) { p.scrollTop = p.scrollHeight; p.dispatchEvent(new Event("scroll")); }
  d.ended = !long.some(cued);
}, 100);`)
	for _, want := range []string{`data-long="true"`, `data-cued="true"`, `data-whole="true"`, `data-ended="true"`} {
		if !strings.Contains(dom, want) {
			t.Errorf("no %s", want)
		}
	}
}

// No engine runs the policy, and the page has to say so where it shows it.
func TestTheOwnerEpisodeShowsItsPolicyAndSaysNothingRunsIt(t *testing.T) {
	dom := driven(t, sampled(t), "#owner-approves",
		`[...document.querySelectorAll("[role=tab]")].find(b => b.textContent.includes("Cedar policy"))?.click();`)
	if strings.Contains(dom, "permit (") {
		t.Error("the page shows a permit: the owner's policy only forbids")
	}
	for _, want := range []string{"forbid (", `Action::"merge"`, "No step in the workflow runs this policy"} {
		if !strings.Contains(dom, want) {
			t.Errorf("rendered page has no %q", want)
		}
	}
}
