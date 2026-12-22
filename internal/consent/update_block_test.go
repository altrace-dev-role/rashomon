package consent

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/disclose"
	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// askedUnder is the rows the question takes under the screen: the blank row
// the command prints before it (askConsent asks "\n" + the question) and the
// question's own row.
const askedUnder = 2

// splitShort splits a short screen into the screen, from its first row to its
// command table's last, and the update block that follows it after one blank
// row. The block's length comes from the scope on file (disclose.UpdateLines),
// not from reading the text, so it is cut from the end. With no older consent
// there is no block, and the rows are the whole screen.
func splitShort(t *testing.T, screen string, prior *Record) (rows, block []string) {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(screen, "\n"), "\n")
	var owed []string
	if prior != nil {
		owed = disclose.UpdateLines(prior.ScopeVersion)
	}
	if len(owed) == 0 {
		return lines, nil
	}
	cut := len(lines) - len(owed) - 1
	if cut < 1 {
		t.Fatalf("the screen is %d rows, fewer than the update block's %d and a blank row:\n%s", len(lines), len(owed), screen)
	}
	if lines[cut] != "" {
		t.Errorf("the row between the screen and the update block is %q, not a blank row:\n%s", lines[cut], screen)
	}
	return lines[:cut], lines[cut+1:]
}

// TestCSH1_AnOlderConsentIsShownWhatChangedUnderTheShortScreen: a person whose
// consent on file is for an older scope reads, under the screen they are
// asked under and so on screen at the question, the lines the plugin's
// upgrade notice prints for that scope (disclose.UpdateLines), word for word
// and in the same bytes text_sha256 hashes, not only "now scope N". The
// screen above them opens where it always does and stays within the ceiling;
// the block ends the screen, and with a blank row and the question it fits
// one terminal. A first consent and one at this scope are shown none. Break:
// leave the block off the short screen, cut it on another scope, put it among
// the screen's own rows or before them, or grow it past what one terminal
// shows with the question, and this fails.
func TestCSH1_AnOlderConsentIsShownWhatChangedUnderTheShortScreen(t *testing.T) {
	// 4 is alpha.1's scope, which owes the whole table; 9 is the 1.0 tag's;
	// 19 and the scope before this build's owe the lines of the screens after.
	for _, onFile := range []int{4, 9, 19, disclose.ScopeVersion - 1} {
		t.Run(strconv.Itoa(onFile), func(t *testing.T) {
			prior := record(ViaWatchTTY, onFile, steer.DisclosureVersion, RecordScopeV5)
			prior.BinaryVersion = "1.2.0-alpha.1"
			in := shortInput()
			in.Prior = &prior
			screen := renderShort(t, in)
			want := disclose.UpdateLines(onFile)
			if len(want) == 0 {
				t.Fatalf("premise: scope %d on file owes no update lines", onFile)
			}
			rows, block := splitShort(t, screen, &prior)
			if got := strings.Join(block, "\n"); got != strings.Join(want, "\n") {
				t.Errorf("the rows under the screen are not the update lines owed at scope %d:\n%s", onFile, got)
			}
			if !strings.HasSuffix(screen, want[len(want)-1]+"\n") || strings.HasSuffix(screen, "\n\n") {
				t.Errorf("the screen does not end on the update block's last row:\n%s", screen)
			}
			if opening := "rashomon " + in.Version + " changes nothing until you type y."; rows[0] != opening {
				t.Errorf("the screen opens %q, want %q", rows[0], opening)
			}
			if strings.Contains(strings.Join(rows, "\n"), disclose.UpdateHeader) {
				t.Errorf("the update block is among the screen's own rows:\n%s", screen)
			}
			if len(rows) > MaxShortLines {
				t.Errorf("the screen is %d rows from its first, past the ceiling of %d:\n%s", len(rows), MaxShortLines, screen)
			}
			if n := len(block) + askedUnder; n > MaxShortLines {
				t.Errorf("the update block, a blank row and the question are %d rows, past one terminal's %d: its first rows scroll away before the question is asked", n, MaxShortLines)
			}
			for i, l := range block {
				if n := utf8.RuneCountInString(l); n > Width {
					t.Errorf("update block row %d is %d columns: %q", i+1, n, l)
				}
			}
			if again := renderShort(t, in); again != screen {
				t.Error("the same input rendered two different short screens; --show could not reproduce text_sha256")
			}
		})
	}

	current := record(ViaWatchTTY, disclose.ScopeVersion, steer.DisclosureVersion, RecordScopeV5)
	for name, prior := range map[string]*Record{"a first consent": nil, "a consent for this scope": &current} {
		in := shortInput()
		in.Prior = prior
		screen := renderShort(t, in)
		if strings.Contains(screen, disclose.UpdateHeader) || !strings.HasPrefix(screen, "rashomon "+in.Version+" changes nothing") {
			t.Errorf("%s is shown an update block:\n%s", name, screen)
		}
	}
}

// TestCSH1_TheFullScreenListsWhatChangedUnderTheChangedSinceBlock: --full
// carries the same update lines as the short screen, directly under its
// CHANGED SINCE block and above section 1, where it has no row ceiling; a
// first consent and one at this scope are shown none. Break: leave the block
// off the full screen, or put it after section 1, and this fails.
func TestCSH1_TheFullScreenListsWhatChangedUnderTheChangedSinceBlock(t *testing.T) {
	prior := record(ViaWatchTTY, disclose.ScopeVersion-1, steer.DisclosureVersion, RecordScopeV5)
	prior.BinaryVersion = "1.1.0"
	in := testInput()
	in.Prior = &prior
	screen := render(t, in)
	block := disclose.UpdateLines(prior.ScopeVersion)
	if len(block) == 0 {
		t.Fatalf("premise: scope %d on file owes no update lines", prior.ScopeVersion)
	}
	if !strings.Contains(screen, strings.Join(block, "\n")+"\n\n"+sectionHeadings[0]) {
		t.Errorf("the update lines are not the rows just above section 1:\n%s", screen)
	}
	if strings.Index(screen, "CHANGED SINCE") > strings.Index(screen, block[0]) {
		t.Error("the update block comes before the CHANGED SINCE block")
	}

	current := record(ViaWatchTTY, disclose.ScopeVersion, steer.DisclosureVersion, RecordScopeV5)
	for name, p := range map[string]*Record{"a first consent": nil, "a consent for this scope": &current} {
		in.Prior = p
		if s := render(t, in); strings.Contains(s, disclose.UpdateHeader) {
			t.Errorf("%s is shown an update block on the full screen", name)
		}
	}
}
