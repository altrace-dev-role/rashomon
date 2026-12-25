package readers

import (
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// TestW10_ARecordThatDriftedKeepsItsWords (W10 M6): a client that gives one
// field another type does not make a record nobody said: the words beside it are
// read. A line that is no JSON is counted, so a caller can tell that it does not
// hold the whole session, and so is a record whose own flag does not say whether
// it is the person's (Wave X-C M6), whose words are then nobody's. Break: drop
// the record, or drop the line and say nothing.
func TestW10_ARecordThatDriftedKeepsItsWords(t *testing.T) {
	for agent, record := range map[string]string{
		"claude-code": `{"type":"user","permissionDecision":"deny","isMeta":"no","timestamp":7,"message":{"content":"the words"}}`,
		"codex":       `{"timestamp":7,"type":"response_item","payload":{"type":"message","role":"user","name":{},"content":[{"text":"the words"}]}}`,
		"cursor":      `{"role":"user","message":{"content":[{"type":"text","text":"the words"}]},"id":7}`,
		"gemini":      `{"step_index":"one","exit_code":"none","source":"USER_EXPLICIT","type":"USER_INPUT","content":"the words"}`,
	} {
		all := All()
		r := all[slices.IndexFunc(all, func(r Reader) bool { return r.Agent == agent })]
		torn := record[:len(record)-12]
		for name, c := range map[string]struct {
			file       string
			said, lost int
		}{
			"drifted":               {record + "\n", 1, 0},
			"after a torn line":     {torn + "\n" + record + "\n", 1, 1},
			"before one unfinished": {record + "\n" + torn, 1, 0},
		} {
			if agent == "claude-code" {
				c.lost++ // isMeta is no boolean
			}
			steps, lost := said(t, r.Read, c.file)
			n := 0
			for _, s := range steps {
				if s.Kind == trace.Said && s.Text == "the words" {
					n++
					if agent == "claude-code" && s.Origin != trace.OriginMachine {
						t.Errorf("%s: words nobody can say are the person's have origin %v", name, s.Origin)
					}
				}
			}
			if n != c.said || lost != c.lost {
				t.Errorf("%s, %s: said %d times, %d records lost; want %d and %d", agent, name, n, lost, c.said, c.lost)
			}
		}
	}
}

// TestW10_ACompactionThatDriftedIsStillOne: with one field of another type the
// summary is still one, and does not read as a context that was never cut.
func TestW10_ACompactionThatDriftedIsStillOne(t *testing.T) {
	for agent, record := range map[string]string{
		"claude-code": `{"type":"user","permissionDecision":"deny","isCompactSummary":true,"message":{"content":"the summary"}}`,
		"codex":       `{"timestamp":7,"type":"compacted","payload":{"name":{},"message":"the summary"}}`,
	} {
		cuts, err := Compactions(strings.NewReader(record + "\n"))
		if err != nil || len(cuts) != 1 || cuts[0].Text != "the summary" {
			t.Errorf("%s: %+v, %v; want the one summary", agent, cuts, err)
		}
	}
}
