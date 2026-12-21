package consent

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/disclose"
	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// TestLearn21_AYesAtScope20IsAskedAgainAndSeesTheNewWords: the release before
// the learning one was scope 20, and a person who said yes there is not covered
// by this build (ScopeCoveredBy reads best >= disclose.ScopeVersion), so the
// full screen and the short one open with the CHANGED SINCE line and carry the
// words on what a learn command keeps. A yes at this build's scope, or a
// later one, covers it, and a lower record after a higher never takes it back.
func TestLearn21_AYesAtScope20IsAskedAgainAndSeesTheNewWords(t *testing.T) {
	const previous = 20
	if disclose.ScopeVersion <= previous {
		t.Fatalf("ScopeVersion %d does not follow %d", disclose.ScopeVersion, previous)
	}
	root := t.TempDir()
	mustAppend(t, root, record(ViaWatchTTY, previous, steer.DisclosureVersion, RecordScopeV5))
	if covered, err := ScopeCovered(root); covered || err != nil {
		t.Errorf("a yes at scope %d covers scope %d: %v, %v", previous, disclose.ScopeVersion, covered, err)
	}
	recs, err := Read(root)
	if err != nil {
		t.Fatal(err)
	}
	prior, _ := LastAccepted(recs)

	in := testInput()
	in.Prior = &prior
	screen := render(t, in)
	want := "CHANGED SINCE YOU LAST AGREED"
	if !strings.Contains(screen, want) || !strings.Contains(flat(screen), "WHAT `rashomon learn` KEEPS. Only a `rashomon learn` command that you type does this") {
		t.Errorf("the full screen over a yes at %d lacks %q or the learning paragraph:\n%s", previous, want, screen)
	}
	shortIn := shortInput()
	shortIn.Prior = &prior
	short := renderShort(t, shortIn)
	if !strings.Contains(flat(short), want) || !strings.Contains(flat(short), "Only `rashomon learn`, typed by you, keeps masked failures and fixes.") {
		t.Errorf("the short screen over a yes at %d lacks %q or the learn exception:\n%s", previous, want, short)
	}

	mustAppend(t, root, record(ViaConsentYes, disclose.ScopeVersion, steer.DisclosureVersion, RecordScopeV5))
	mustAppend(t, root, record(ViaUpgradeNotice, previous, steer.DisclosureVersion, RecordScopeV5))
	if covered, err := ScopeCovered(root); !covered || err != nil {
		t.Errorf("a yes at scope %d, then a lower record, does not cover it: %v, %v", disclose.ScopeVersion, covered, err)
	}
	later := t.TempDir()
	mustAppend(t, later, record(ViaConsentYes, disclose.ScopeVersion+1, steer.DisclosureVersion, RecordScopeV5))
	if covered, _ := ScopeCovered(later); !covered {
		t.Error("a yes at a later scope does not cover this build")
	}
}
