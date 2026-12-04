package main

import (
	"strings"
	"testing"
)

// TestS1E_ARunAfterAnEditInAnotherRepositorySaysSo is S4-c of ruling 183 (c)
// (send-41 item 7) through the real hooks and the Stop composition: where a
// turn edits a file in the sibling repository and then runs its tests there,
// the end line names the sibling and says the run came after the last edit
// there, and where the turn ran them there with no edit, it says only "in
// this turn". The gate's LastWrite counts only writes after its green or last
// run, so an edit and then a red left it nil and the line said "in this turn"
// beside an edit it had just made (found by TestMFL1 at test-37, 12-03).
// Break: read S4-c from LastWrite again.
func TestS1E_ARunAfterAnEditInAnotherRepositorySaysSo(t *testing.T) {
	sibFail := func(x *vrFx) {
		x.bashFail("s", "cd "+x.sibling+" && python -m pytest tests -q", vrFail)
	}
	cases := []struct {
		name    string
		arrange func(x *vrFx)
		want    string
		not     string
	}{
		{name: "edit-then-red-there",
			arrange: func(x *vrFx) { x.edit("s", x.sibling+"/app/core.py"); sibFail(x) },
			want:    " after the last edit there", not: " in this turn"},
		{name: "red-there-no-edit",
			arrange: sibFail,
			want:    " in this turn", not: " after the last edit there"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			vrHistories(t, func(t *testing.T, h vrHistory) {
				x := vrArrangedHome(t, h)
				c.arrange(x)
				_, line := x.stop("s")
				t.Logf("LINE %s history=%q line=%q", c.name, h, line)
				if !strings.Contains(line, "sibling-repo") {
					t.Errorf("the line does not name sibling-repo: %q", line)
				}
				if !strings.Contains(line, c.want) || strings.Contains(line, c.not) {
					t.Errorf("want %q and not %q: %q", c.want, c.not, line)
				}
			})
		})
	}
}
