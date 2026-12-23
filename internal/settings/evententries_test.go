package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// LoadHookEntries answers what Load and HookEntries answer together, and a
// hook asks it on every call, so it is checked against those two over the
// round-trip corpus and the shapes its own walk could misread.
var eventEntrySeeds = []string{
	`null`, `{"hooks": {"PreToolUse": null}}`, `{"hooks": {"PreToolUse": []}}`,
	`{"hooks": {"PreToolUse": [ {"a": "]}"} , 2,"x\"]" , [1,[2]], null, true ]}}`,
	`{"a": "\"hooks\": {", "hooks": {"Stop": [1], "PreToolUse": [{"b": {"PreToolUse": [9]}}]}}`,
	`{"PreToolUse": [7], "hooks": {"Stop": [1]}}`,
	`{"hooks": {"PreToolUse": [1]}, "hooks": {"PreToolUse": [2]}}`,
	`{"hooks": {"PreToolUse": [1], "Stop": [], "Stop": []}}`,
	`{"hooks": {"PreToolUse": [1], "PreToolUs\u0065": [2]}}`,
	`{"hook\u0073": {"PreToolUse": [3]}}`,
	"{\"\xff\": 1, \"\xfe\": 2, \"hooks\": {\"PreToolUse\": [1]}}",
	`{"hooks": {"PreToolUse": [1,]}}`, `{"hooks": {"PreToolUse": [1]}`, `{"hooks": {"PreToolUse": [1]}} {}`,
	`{"hooks": {"PreToolUse": "x"}}`, `{"hooks": 3}`, "\v", "  \n",
	`{"hooks":{"PreToolUse":[-1.5e3,"",{}]}}`,
	`{` + manyMembers(200) + `, "hooks": {"PreToolUse": [4]}}`,
	`{` + manyMembers(200) + `, "k7": 0, "hooks": {"PreToolUse": [4]}}`,
}

func manyMembers(n int) string {
	var b strings.Builder
	for i := range n {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `"k%d": %d`, i, i)
	}
	return b.String()
}

// checkEventEntries holds eventEntries to Parse and HookEntries: the same
// entries, or the same refusal in the same words.
func checkEventEntries(t *testing.T, data []byte, event string) {
	t.Helper()
	var want []json.RawMessage
	doc, wantErr := ParseNamed("p", data)
	if wantErr == nil {
		want, wantErr = doc.HookEntries(event)
	}
	got, err := eventEntries("p", bytes.Clone(data), event)
	if fmt.Sprint(err) != fmt.Sprint(wantErr) {
		t.Fatalf("eventEntries(%q, %q) error = %v, the document's is %v", data, event, err, wantErr)
	}
	if len(got) != len(want) {
		t.Fatalf("eventEntries(%q, %q) = %q, the document's are %q", data, event, got, want)
	}
	for i := range got {
		if !bytes.Equal(got[i], want[i]) {
			t.Fatalf("eventEntries(%q, %q) entry %d = %q, the document's is %q", data, event, i, got[i], want[i])
		}
	}
}

func TestEventEntries_AgreeWithTheDocument(t *testing.T) {
	for _, s := range append(append([]string{}, roundTripSeeds...), eventEntrySeeds...) {
		for _, event := range []string{"PreToolUse", "Stop", ""} {
			checkEventEntries(t, []byte(s), event)
		}
	}
}

func FuzzEventEntries(f *testing.F) {
	for _, s := range append(append([]string{}, roundTripSeeds...), eventEntrySeeds...) {
		f.Add([]byte(s), "PreToolUse")
	}
	f.Fuzz(func(t *testing.T, data []byte, event string) { checkEventEntries(t, data, event) })
}

// watchLike is a settings file as watch leaves it, with one entry for each
// of events and a permissions list Claude Code grew.
func watchLike(events ...string) []byte {
	var b strings.Builder
	b.WriteString("{\n  \"permissions\": {\"allow\": [\"Bash(ls:*)\"]},\n  \"hooks\": {")
	for i, e := range events {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "\n    %q: [\n      {\"matcher\": \"*\", \"hooks\": [{\"type\": \"command\", \"command\": \"/x hook --install 1\", \"timeout\": 5}]}\n    ]", e)
	}
	b.WriteString("\n  }\n}\n")
	return []byte(b.String())
}

// TestEventEntries_AnotherEventCostsNoAllocation: a hook pays for the entry
// it asks about. Two entries for subagent events once cost every tool call 13
// allocations and 4.6 KB; an entry for another event now costs none.
func TestEventEntries_AnotherEventCostsNoAllocation(t *testing.T) {
	allocs := func(data []byte) float64 {
		return testing.AllocsPerRun(100, func() {
			if got, err := eventEntries("p", data, "PostToolUse"); err != nil || len(got) != 1 {
				t.Fatalf("eventEntries = %d entries, %v; want one", len(got), err)
			}
		})
	}
	one := allocs(watchLike("PostToolUse"))
	ten := allocs(watchLike("PreToolUse", "PostToolUse", "PostToolUseFailure", "SessionStart", "SessionEnd",
		"Stop", "StopFailure", "UserPromptSubmit", "SubagentStart", "SubagentStop"))
	if one != ten || one > 2 {
		t.Errorf("reading one event's entry took %v allocations beside no other event and %v beside nine; want the same, 2 at most", one, ten)
	}
}

// TestLoadHookEntries_ReadsAsLoadDoes: an absent file has no entries, a link
// to nothing and a file over the cap are refused as Load refuses them.
func TestLoadHookEntries_ReadsAsLoadDoes(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	dangling := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(dir, "gone"), dangling); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path string
		entries    int
	}{
		{"absent", filepath.Join(dir, "none"), 0},
		{"empty", write("empty", nil), 0},
		{"installed", write("installed", watchLike("Stop", "PostToolUse")), 1},
		{"dangling link", dangling, 0},
		{"over the cap", write("big", bytes.Repeat([]byte(" "), maxFileBytes+1)), 0},
		{"half written", write("half", []byte(`{"hooks": {"Post`)), 0},
	} {
		_, wantErr := Load(tc.path)
		got, err := LoadHookEntries(tc.path, "PostToolUse")
		if fmt.Sprint(err) != fmt.Sprint(wantErr) || len(got) != tc.entries {
			t.Errorf("%s: LoadHookEntries = %d entries, %v; want %d and Load's error, %v", tc.name, len(got), err, tc.entries, wantErr)
		}
		var located, wantLocated *Error
		if errors.As(err, &located) != errors.As(wantErr, &wantLocated) {
			t.Errorf("%s: error is %T, Load's is %T", tc.name, err, wantErr)
		}
	}
}
