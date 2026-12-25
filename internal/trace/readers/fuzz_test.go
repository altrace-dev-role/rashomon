package readers

import (
	"fmt"
	"io"
	"math"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/claudecode"
	"github.com/altrace-dev-role/rashomon/internal/trace/codex"
	"github.com/altrace-dev-role/rashomon/internal/trace/cursor"
	"github.com/altrace-dev-role/rashomon/internal/trace/gemini"
)

// lean is the reader of agent's sessions that fills no content.
func lean(agent string) func(io.Reader, func(trace.Step)) (int, error) {
	switch agent {
	case "claude-code":
		return claudecode.Read
	case "codex":
		return codex.Read
	case "cursor":
		return cursor.Read
	case "gemini":
		return gemini.Read
	}
	return nil
}

// said is every step read sends of src, and how many lines it read short.
func said(t *testing.T, read func(io.Reader, func(trace.Step)) (int, error), src string) (steps []trace.Step, skipped int) {
	t.Helper()
	skipped, err := read(strings.NewReader(src), func(s trace.Step) { steps = append(steps, s) })
	if err != nil {
		t.Fatalf("%q: %v", src, err)
	}
	return steps, skipped
}

// blanked is s as a reader that fills no content sends it.
func blanked(s trace.Step) trace.Step {
	if s.Call != nil {
		c := *s.Call
		c.Command, c.Paths, c.Changes = "", nil, nil
		s.Call = &c
	}
	if s.Result != nil {
		r := *s.Result
		r.Output = ""
		s.Result = &r
	}
	return s
}

// words are the texts s holds.
func words(s trace.Step) []string {
	all := []string{s.Session, s.Cwd, s.Text}
	if c := s.Call; c != nil {
		all = append(append(all, c.ID, c.Tool, string(c.Input), c.Command), c.Paths...)
		for _, ch := range c.Changes {
			all = append(all, ch.Path, ch.Old, ch.New)
		}
	}
	if r := s.Result; r != nil {
		all = append(all, r.CallID, r.Text, r.Output)
	}
	return all
}

// paired is the call a Gemini answer at step is of, after a response at from
// that made n calls, by the rule pair states and in numbers that do not wrap.
func paired(from, step int64, n int) string {
	if n == 0 {
		return ""
	}
	place := new(big.Int).Sub(big.NewInt(step), big.NewInt(from))
	place.Sub(place, big.NewInt(1))
	if place.Sign() < 0 || place.Cmp(big.NewInt(int64(n))) >= 0 {
		return "1.0" // the oldest still waiting
	}
	return fmt.Sprintf("1.%d", place)
}

// FuzzAdapters: whatever a session file holds, each agent's reader reads the
// same steps with content and without, but for the content; a record gives no
// more steps than the most elements read of a list and a few of its own, and a
// call no more changes; and a file that is UTF-8 gives texts that are. Two
// numbers are then made a Gemini response and its answer, and the answer is of
// the call the steps say, however far apart they are.
func FuzzAdapters(f *testing.F) {
	const (
		claudeUse  = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"c","name":"MultiEdit","input":{"file_path":"/w/a","edits":[{"old_string":"a","new_string":"b"}`
		claudeSaid = `{"type":"user","isCompactSummary":true,"message":{"content":[{"type":"text","text":"é"}`
		codexCall  = `{"type":"response_item","payload":{"type":"custom_tool_call","call_id":"c","name":"apply_patch","input":"*** Update File: a\n@@\n`
	)
	for _, s := range []struct {
		agent            uint8
		head, unit, tail string
		from, step       int64
		calls            uint8
	}{
		{0, claudeUse, `,{}`, "]}}]}}\n", 3, 5, 2},
		{0, claudeSaid, `,{"type":"text"}`, "]}}\n", 1, 2, 1},
		{0, `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"c","is_error":true,"content":"`, "é", "\"}]}}\n", math.MaxInt64, math.MinInt64, 3},
		{1, codexCall, `é\n`, "+b\\n-c\\n\"}}\n", math.MinInt64, math.MaxInt64, 3},
		{1, `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"text":"a"}`, `,{"text":"b"}`, "]}}\n" + `{"type":"compacted","payload":{"message":"x"}}`, -1, 0, 1},
		{1, `{"type":"response_item","payload":{"type":"function_call_output","call_id":"c","output":[{}`, `,{"text":"\ud800"}`, "]}}\n", 0, 0, 0},
		{2, `{"role":"assistant","message":{"content":[{"type":"tool_use","name":"Write","input":{"path":"a","contents":"é"}}`, `,{"type":"text","text":"b"}`, "]}}\n", 4, 9, 4},
		{2, `{"role":"user","message":{"content":[{"type":"text","text":"<timestamp>Monday, Aug 24, 2026, 3:01 PM (UTC-5)</timestamp>\n<user_query>\nb"}`, `,{"type":"text","text":"c"}`, "]}}\n", 7, 6, 2},
		{3, `{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","tool_calls":[{"name":"run_command","args":{"CommandLine":"\"ls\""}}`, `,{}`, "]}\n" + `{"step_index":2,"source":"MODEL","type":"RUN_COMMAND","content":"Created At: é"}`, math.MaxInt64, math.MaxInt64 - 1, 2},
	} {
		f.Add(s.agent, s.head, s.unit, s.tail, s.from, s.step, s.calls)
	}
	f.Fuzz(func(t *testing.T, agent uint8, head, unit, tail string, from, step int64, calls uint8) {
		if len(head)+len(unit)+len(tail) > 8<<10 {
			return
		}
		all := All()
		r := all[int(agent)%len(all)]
		// Past the most elements of a list a reader reads, where they are short.
		for _, src := range []string{head + unit + tail, head + strings.Repeat(unit, min(trace.MaxList+8, (128<<10)/(len(unit)+1))) + tail} {
			full, skipped := said(t, r.Read, src)
			plain, plainSkipped := said(t, lean(r.Agent), src)
			if skipped != plainSkipped || len(full) != len(plain) {
				t.Fatalf("%s: %d steps, %d lines short with content; %d and %d without", r.Agent, len(full), skipped, len(plain), plainSkipped)
			}
			for i := range full {
				if !reflect.DeepEqual(blanked(full[i]), plain[i]) {
					t.Fatalf("%s: step %d is %+v with content, %+v without", r.Agent, i, full[i], plain[i])
				}
				if c := full[i].Call; c != nil && r.Agent != "codex" && len(c.Changes) > trace.MaxList {
					t.Fatalf("%s: a call of %d changes", r.Agent, len(c.Changes))
				}
			}
			if lines := 1 + strings.Count(src, "\n"); len(full) > lines*(trace.MaxList+4) {
				t.Fatalf("%s: %d steps from %d lines", r.Agent, len(full), lines)
			}
			var cuts []trace.Compaction
			if r.Compactions != nil {
				var err error
				if cuts, err = r.Compactions(strings.NewReader(src)); err != nil {
					t.Fatalf("%s: compactions: %v", r.Agent, err)
				}
			}
			if !utf8.ValidString(src) {
				continue
			}
			for _, s := range full {
				for _, w := range words(s) {
					if !utf8.ValidString(w) {
						t.Fatalf("%s: %q is no UTF-8, from a file that is", r.Agent, w)
					}
				}
			}
			for _, c := range cuts {
				if !utf8.ValidString(c.Text) {
					t.Fatalf("%s: a summary is no UTF-8, from a file that is", r.Agent)
				}
			}
		}
		n := int(calls % 8)
		made := strings.TrimSuffix(strings.Repeat("{},", n), ",")
		src := fmt.Sprintf(`{"step_index":%d,"source":"MODEL","type":"PLANNER_RESPONSE","tool_calls":[%s]}`+"\n"+`{"step_index":%d,"source":"MODEL","type":"X"}`, from, made, step)
		steps, _ := said(t, gemini.Read, src)
		if got, want := steps[len(steps)-1].Result.CallID, paired(from, step, n); got != want {
			t.Fatalf("an answer at %d to a response at %d of %d calls is of %q, want %q", step, from, n, got, want)
		}
	})
}

// TestW9_EveryAgentHasALeanReader: FuzzAdapters compares two readers of every
// agent in All. Break: add an agent and give lean no reader of it.
func TestW9_EveryAgentHasALeanReader(t *testing.T) {
	for _, r := range All() {
		if lean(r.Agent) == nil {
			t.Errorf("no reader without content for %s", r.Agent)
		}
	}
}
