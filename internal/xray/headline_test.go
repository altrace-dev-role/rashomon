package xray

import (
	"strings"
	"testing"
)

// The number counts every failure of every kind that came back, so neither the
// page nor the share card may call it one mistake made that many times.
func TestTheRepeatCountIsNotCalledOneMistake(t *testing.T) {
	big, line := Card{Score: -1, Failures: 29}.headline()
	if want := "of my coding agent's failures happened more than once"; big != "29" || line != want {
		t.Errorf("card headline %q %q, want 29 %q", big, line, want)
	}
	m := Model{Sessions: 2, Amnesia: Amnesia{Score: -1}, Mistakes: Mistakes{Failures: 29}}
	b, err := Render(m)
	if err != nil {
		t.Fatal(err)
	}
	html := dom(t, b)
	if !strings.Contains(html, "29 of your agent's failures happened more than once.") {
		t.Error("the page's headline does not say what the count is")
	}
}
