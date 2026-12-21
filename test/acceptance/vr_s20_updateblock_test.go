package acceptance

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/disclose"
	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// S20 row (i), ruling 217 part Q: the update block, read through the plugin
// binary as a person meets it. At the plugin first session after an update,
// where the highest screen on file is below the build, plain lines say what
// this version keeps or reads beyond the screen on file, above the pointer to
// the full list; a store on screen N gets the line of each entry whose first
// screen is above N (the screen 20 words, section G; rulings 45, 51 and 52).
// A store at screen 19 therefore gets items 1, 6 and 9 of ruling 217, each
// with first screen 20, and not line 1, whose first screen is 14; a store at
// screen 13 gets line 1 as well.
//
// The sentences are first forms (ruling 217), so each reading keys on a
// distinguishing part of a line and not on the whole line, and asks whether
// it is there or not there, never how many lines the block holds: a store at
// screen 19 also gets the other entries whose first screen is 20, and the pm
// statement is a lower bound. The header of the block and the width of its
// lines are not pinned here: the inventory test of the block owns them.
//
// Red state by reading: no update block is in the code (the screen 20 words
// state it, and the lead the plugin prints holds the four lines of pluginLead
// and no more), so the readings that look for a line fail on a store at
// screen 13 today; a store at screen 19 is covered today, since the build is
// screen 19, so it prints nothing, and the premise reading names that. The
// controls hold today and must stay held: a first enable prints no block, and
// a second session prints none.

const (
	// vrS20FullList is the start of the plugin pointer to the full list, the
	// last line of pluginLead.
	vrS20FullList = "Full list of what it keeps:"
	// vrS20Line1 is a part of line 1 of the block, first screen 14.
	vrS20Line1 = "writes a .rashomon folder"
	// vrS20Item1, vrS20Item6 and vrS20Item9 are parts of the lines of items 1,
	// 6 and 9 of ruling 217, each first screen 20.
	vrS20Item1 = "digest of the test command"
	vrS20Item6 = ".rashomon/.gitignore naming"
	vrS20Item9 = "removes .rashomon/graph.jsonl"
)

// vrS20Store writes a consent.json holding one plugin enable at screen n and
// at this build steer disclosure, so that only the screen is what the build
// has moved past.
func vrS20Store(t *testing.T, e *env, screen int) {
	t.Helper()
	rec := `{"v":1,"scope_version":` + strconv.Itoa(screen) + `,"record_scope":"v5","steer_disclosure":` + strconv.Itoa(steer.DisclosureVersion) +
		`,"steer":"on","text_sha256":"` + strings.Repeat("a", 64) + `","binary_version":"1.2.0-alpha.1","binary_sha256":"` + strings.Repeat("b", 64) +
		`","via":"plugin_enable","tty":false,"plugin_option_steering":null,"invocation_id":"` + strings.Repeat("c", 32) + `","at":1761900000000}` + "\n"
	if err := os.MkdirAll(e.home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.home, "consent.json"), []byte(rec), 0o600); err != nil {
		t.Fatal(err)
	}
}

// vrS20Update is the first session of the plugin after a store at screen n:
// the machine, its plugin and the message the session printed.
func vrS20Update(t *testing.T, screen int) (*env, *pluginFixture, string) {
	t.Helper()
	e, fx := pcEnv(t)
	vrS20Store(t, e, screen)
	return e, fx, e.pcStart(fx, testSession)
}

// vrS20Has fails the test for each part that is not in msg.
func vrS20Has(t *testing.T, msg string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(msg, p) {
			t.Errorf("the message has no line with %q:\n%s", p, msg)
		}
	}
}

// vrS20Lacks fails the test for each part that is in msg.
func vrS20Lacks(t *testing.T, msg string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(msg, p) {
			t.Errorf("the message has a line with %q, which this store does not get:\n%s", p, msg)
		}
	}
}

// vrS20Above fails the test unless the line with part is in msg and above the
// pointer to the full list.
func vrS20Above(t *testing.T, msg, part string) {
	t.Helper()
	at, pointer := strings.Index(msg, part), strings.Index(msg, vrS20FullList)
	switch {
	case at < 0:
		// vrS20Has names the missing line.
	case pointer < 0:
		t.Errorf("the message has no pointer to the full list (%q), so %q cannot be above it:\n%s", vrS20FullList, part, msg)
	case at > pointer:
		t.Errorf("the line with %q is below the pointer to the full list; the block goes above it:\n%s", part, msg)
	}
}

// TestVR_S20_TheUpdateBlockByStoredScreen (FAILS today, derived).
func TestVR_S20_TheUpdateBlockByStoredScreen(t *testing.T) {
	t.Run("control-a-first-enable-prints-no-block", func(t *testing.T) {
		e, fx := pcEnv(t)
		msg := e.pcStart(fx, testSession)
		if !strings.HasPrefix(msg, disclose.PluginOnLine+"\n") {
			t.Fatalf("premise: the first session of an enabled plugin did not tell the person it is on:\n%s", msg)
		}
		vrS20Lacks(t, msg, vrS20Line1, vrS20Item1, vrS20Item6, vrS20Item9)
	})

	t.Run("control-a-second-session-prints-no-block", func(t *testing.T) {
		e, fx, first := vrS20Update(t, 13)
		if !strings.HasPrefix(first, disclose.PluginOnLine+"\n") {
			t.Fatalf("premise: the first session after an update from screen 13 did not tell the person:\n%s", first)
		}
		again := e.pcStart(fx, "sess-2")
		vrS20Lacks(t, again, vrS20Line1, vrS20Item1, vrS20Item6, vrS20Item9, disclose.PluginOnLine)
	})

	t.Run("the-build-is-screen-20-or-later", func(t *testing.T) {
		if disclose.ScopeVersion < 20 {
			t.Errorf("disclose.ScopeVersion = %d: a store at screen 19 is covered by this build, so no update happens and no block can print (screen 20 moves the scope)", disclose.ScopeVersion)
		}
	})

	t.Run("a-store-at-screen-19-prints-items-1-6-and-9-and-not-line-1", func(t *testing.T) {
		_, _, msg := vrS20Update(t, 19)
		vrS20Has(t, msg, vrS20Item1, vrS20Item6, vrS20Item9)
		vrS20Lacks(t, msg, vrS20Line1)
		for _, part := range []string{vrS20Item1, vrS20Item6, vrS20Item9} {
			vrS20Above(t, msg, part)
		}
	})

	t.Run("a-store-at-screen-13-prints-line-1-too", func(t *testing.T) {
		_, _, msg := vrS20Update(t, 13)
		vrS20Has(t, msg, vrS20Line1, vrS20Item1, vrS20Item6, vrS20Item9)
		for _, part := range []string{vrS20Line1, vrS20Item1, vrS20Item6, vrS20Item9} {
			vrS20Above(t, msg, part)
		}
	})
}
