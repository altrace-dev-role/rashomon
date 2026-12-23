package xray

import (
	"regexp"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/ui/graphview"
)

// The count of edits not yet followed by a test is kept by the graph page's own
// script, so it is read from the page a browser builds.
func TestTheGraphPageClearsItsEditCountOnlyOnAPassingTest(t *testing.T) {
	edit := graphview.Frame{GAD: gad.KindA, Act: "edit", Text: "a.py"}
	listing := graphview.Frame{GAD: gad.KindA, Act: "run", Text: "ls"}
	test := graphview.Frame{GAD: gad.KindA, Act: "run", Text: "pytest", Tested: true}
	count := regexp.MustCompile(`Edits since the last passing test run</span><b>(\d+)</b>`)
	for want, frames := range map[string][]graphview.Frame{
		"2": {edit, listing, edit},
		"0": {edit, edit, test},
	} {
		v := sampleView(t)
		v.Frames = frames
		b, err := graphview.Render(v)
		if err != nil {
			t.Fatal(err)
		}
		html := dom(t, b)
		if got := count.FindStringSubmatch(html); len(got) != 2 || got[1] != want {
			t.Errorf("count %v, want %s", got, want)
		}
		// A test behind a wrapper is not seen, so the count has a direction.
		if !strings.Contains(html, "so the count can be high") {
			t.Error("the page does not say which way the count is wrong")
		}
		if strings.Contains(html, "unverified") {
			t.Error("the page says edits are unverified or not, which it does not read")
		}
	}
}
