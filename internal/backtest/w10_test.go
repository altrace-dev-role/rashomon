package backtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestW10_ADamagedSteerLogIsCounted (M7): a line that is torn, and one that is
// JSON and no steer line, are counted as skipped beside the fires that read;
// in the replay's own log they end it. Break: drop the count, and the fires of
// a damaged log read as all there were.
func TestW10_ADamagedSteerLogIsCounted(t *testing.T) {
	const good = `{"pattern":"integrity","after_seq":1}` + "\n"
	for name, c := range map[string]struct {
		log     string
		skipped int
	}{
		"whole":         {good + good, 0},
		"torn":          {good + good + `{"pattern":"integ`, 1},
		"not a steer's": {good + `{"pattern":7}` + "\n" + good, 1},
		"both":          {good + `{"pattern":7}` + "\n" + good + `{"patt`, 2},
	} {
		st, err := store.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(st.RunDir("s1"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(st.RunDir("s1"), store.FileSteer), []byte(c.log), 0o600); err != nil {
			t.Fatal(err)
		}
		fires, skipped, err := FiresSkipped(st, "s1")
		if err != nil || len(fires) != 2 || skipped != c.skipped {
			t.Errorf("%s: %d fires, %d skipped, %v; want 2 and %d", name, len(fires), skipped, err, c.skipped)
		}
		scratch, err := scratchFires(st, "s1")
		if (err != nil) != (c.skipped > 0) || (scratch == nil) != (c.skipped > 0) {
			t.Errorf("%s: the replay's own log gives %d fires, %v; want an error where lines were skipped", name, len(scratch), err)
		}
	}
}

// TestW10_AFireOfNoCallMatchesNone (L6): fires whose call no record names are
// not one another's match.
func TestW10_AFireOfNoCallMatchesNone(t *testing.T) {
	none, a := Fire{Pattern: "integrity"}, Fire{Pattern: "integrity", Call: "a"}
	if got := Matched([]Fire{none, none, a}, []Fire{none, none, a}); got != 1 {
		t.Errorf("Matched = %d, want the one fire whose call is known", got)
	}
}

// TestW10_ARepeatedCallIsReplayedOnce (L7): a tool_use block written twice is
// one call, the first, and its result is that one's.
func TestW10_ARepeatedCallIsReplayedOnce(t *testing.T) {
	use := `{"type":"assistant","sessionId":"s1","cwd":"/w","timestamp":"2026-10-29T10:00:01Z","message":{"content":[{"type":"tool_use","id":"g","name":"Bash","input":{"command":"one"}}]}}` + "\n"
	result := `{"type":"user","sessionId":"s1","timestamp":"2026-10-29T10:00:03Z","message":{"content":[{"type":"tool_result","tool_use_id":"g","content":"ok"}]}}` + "\n"
	_, calls, err := Calls(strings.NewReader(use + strings.Replace(use, "one", "two", 1) + result))
	if err != nil || len(calls) != 1 || !calls[0].Done || !strings.Contains(string(calls[0].Input), "one") {
		t.Errorf("calls %+v, %v; want the first alone, with the result", calls, err)
	}
}
