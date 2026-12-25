package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzMCPServe: whatever a client writes, the server ends without an error,
// writes nothing but one JSON-RPC reply a line, at most one for each message,
// each to an id that was sent or to none, and still answers the ping that comes
// after. No call makes a store. Break: return on a message that does not read,
// and the ping goes unanswered.
func FuzzMCPServe(f *testing.F) {
	const list = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
	for _, s := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}` + "\n" + list,
		`{"jsonrpc":"2.0","id":"a","method":"server/discover","params":{` + mcpModernMeta + `}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"autosteer_impact","arguments":{"target":"open_it"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"autosteer_check_conflicts","arguments":{"plan":"edit a/a.py and x/y.py, call open_it"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"autosteer_brief","arguments":{"dir":"../","prompt":"open_it"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"autosteer_brief","arguments":{"dir":"a","prompt":"change open_it in a/a.py"}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"autosteer_audit","arguments":{"days":1}}}`,
		`{"jsonrpc":"2.0","id":-1.5e3,"method":"ping"}` + "\r\n\n[]\nnull\n\x00\n" + `{"id":{},"jsonrpc":"2.0"}`,
		`{"jsonrpc":"2.0","id":"\ud800\u2028","method":"no/such"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`, "{", "",
	} {
		f.Add([]byte(s))
	}
	dir, home := f.TempDir(), filepath.Join(f.TempDir(), "none")
	f.Setenv("RASHOMON_HOME", home)
	f.Setenv("CLAUDE_CONFIG_DIR", f.TempDir())
	f.Setenv("CLAUDE_PROJECT_DIR", "")
	f.Setenv("RASHOMON_MANAGED_SETTINGS_PATH", filepath.Join(f.TempDir(), "absent"))
	if err := os.MkdirAll(filepath.Join(dir, "a"), 0o755); err != nil {
		f.Fatal(err)
	}
	for name, text := range map[string]string{"a/a.py": "def open_it():\n    return 1\n\n\ndef use():\n    return open_it()\n", "b.py": "from a.a import open_it\n\nopen_it()\n"} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(text), 0o644); err != nil {
			f.Fatal(err)
		}
	}
	if err := graphIndex([]string{dir}, io.Discard); err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 32<<10 {
			return
		}
		// The ids a reply may carry: each as the message spells it, read by the
		// same decoder, which takes the last of two and any case of the key.
		messages, ids := 0, map[string]bool{"null": true}
		for _, line := range bytes.Split(raw, []byte("\n")) {
			if line = bytes.TrimSpace(line); len(line) == 0 {
				continue
			}
			messages++
			var in struct {
				ID any `json:"id"`
			}
			dec := json.NewDecoder(bytes.NewReader(line))
			dec.UseNumber()
			if dec.Decode(&in) == nil {
				if b, err := json.Marshal(in.ID); err == nil {
					ids[string(b)] = true
				}
			}
		}
		var out strings.Builder
		in := string(raw) + "\n" + `{"jsonrpc":"2.0","id":"last","method":"ping"}`
		if err := newMCPServer(dir).serve(strings.NewReader(in), &out); err != nil {
			t.Fatalf("serve(%q): %v", raw, err)
		}
		lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
		if len(lines) > messages+1 {
			t.Fatalf("%d replies to %d messages: %q", len(lines), messages+1, raw)
		}
		for i, l := range lines {
			var r mcpReply
			dec := json.NewDecoder(strings.NewReader(l))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&r); err != nil || dec.More() || r.JSONRPC != "2.0" || (r.Result == nil) == (r.Error == nil) {
				t.Fatalf("reply %d to %q is not one JSON-RPC reply: %q (%v)", i, raw, l, err)
			}
			var id any
			dec = json.NewDecoder(bytes.NewReader(r.ID))
			dec.UseNumber()
			if err := dec.Decode(&id); err != nil {
				t.Fatalf("reply %d to %q has no id: %q", i, raw, l)
			}
			if b, _ := json.Marshal(id); !ids[string(b)] && i != len(lines)-1 {
				t.Fatalf("reply %d to %q is to %s, which nobody sent", i, raw, b)
			}
		}
		if last := lines[len(lines)-1]; last != `{"jsonrpc":"2.0","id":"last","result":{}}` {
			t.Fatalf("after %q the ping is answered %q", raw, last)
		}
		if _, err := os.Stat(home); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%q made a store: %v", raw, err)
		}
	})
}
