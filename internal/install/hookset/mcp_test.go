package hookset

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	progA = "/opt/rashomon"
	progB = "/usr/local/bin/rashomon"
)

// layout is one way an agent lists its servers.
type layout struct {
	name    string
	apply   func([]byte, string) ([]byte, bool, error)
	missing func([]byte, string) (bool, error)
	remove  func([]byte) ([]byte, bool, error)
	fresh   string
	// kept are files an install and a removal give back byte for byte, and
	// theirs files whose entry under our name a person wrote.
	kept, theirs, broken []string
}

func layouts() []layout {
	return []layout{
		{name: "json", apply: MCPApply, missing: MCPMissing, remove: MCPRemove,
			fresh: "{\n  \"mcpServers\": {\n    \"rashomon\": {\n      \"command\": \"/opt/rashomon\",\n      \"args\": [\n        \"mcp\"\n      ]\n    }\n  }\n}\n",
			kept: []string{
				"{\n  \"mcpServers\": {\n    \"other\": {\"command\": \"x\", \"env\": {\"K\": \"v\"}}\n  },\n  \"theme\": \"dark\"\n}\n",
				`{"mcpServers":{"a":{"url":"http://127.0.0.1"},"b":{"command":"y"}}}`,
				"{\"theme\": \"dark\"}\n",
			},
			theirs: []string{
				`{"mcpServers":{"rashomon":{"command":"rashomon","args":["mcp"]}}}`,
				`{"mcpServers":{"rashomon":{"command":"/opt/rashomon","args":["mcp","--dir","/w"]}}}`,
				`{"mcpServers":{"rashomon":{"command":"/opt/rashomon","args":["mcp"],"disabled":true}}}`,
			},
			broken: []string{"{", "// a comment\n{}", "[]", `{"mcpServers":[]}`, `{"mcpServers":{"a":1,"a":2}}`}},
		{name: "toml", apply: MCPApplyTOML, missing: MCPMissingTOML, remove: MCPRemoveTOML,
			fresh: "[mcp_servers.rashomon]\ncommand = \"/opt/rashomon\"\nargs = [\"mcp\"]\n",
			kept: []string{
				"# mine\nmodel = \"m\" # why\n\n[mcp_servers.other]\ncommand = \"x\"\nargs = [\n  \"a\", # one\n  \"]\",\n]\n\n[mcp_servers.other.env]\nK = 'v'\n",
				"note = \"\"\"\n[mcp_servers.rashomon]\ncommand = \"/not/this\"\n\"\"\"\n\n\n",
				"a.b = {c = 1, d = [2, 3]}\r\n[[list]]\r\nx = 1979-05-27T07:32:00Z\r\n",
				"[mcp_servers]\n",
				"# only a comment\n",
			},
			theirs: []string{
				"[mcp_servers.rashomon]\ncommand = \"rashomon\"\nargs = [\"mcp\"]\n",
				"[mcp_servers.rashomon]\ncommand = \"/opt/rashomon\"\nargs = [\"mcp\"]\nenabled = false\n",
				"[mcp_servers.rashomon]\ncommand = \"/opt/rashomon\"\nargs = [\"mcp\"]\n[mcp_servers.rashomon.env]\nK = \"v\"\n",
				"[mcp_servers]\nrashomon = {command = \"/opt/rashomon\", args = [\"mcp\"]}\n",
				"[mcp_servers.\"rashomon\"]\nurl = \"http://127.0.0.1\"\n",
			},
			broken: []string{"[mcp_servers", "a = \"open\n", "a = [1, 2\n", "a =\n", "just words\n", "a = \"\"\"\n", "a = 'x' y\n", "mcp_servers = {}\n", "[[mcp_servers]]\n"}},
	}
}

// An install writes one entry, a second changes nothing, one whose program
// moved is pointed at the new one, and a removal leaves no bytes.
func TestMCP_InstallsOnceAndFollowsTheProgram(t *testing.T) {
	for _, l := range layouts() {
		t.Run(l.name, func(t *testing.T) {
			if gone, err := l.missing(nil, progA); err != nil || !gone {
				t.Errorf("missing from no file = %v, %v", gone, err)
			}
			first, changed, err := l.apply(nil, progA)
			if err != nil || !changed || string(first) != l.fresh {
				t.Fatalf("apply = %v, %v\n%s\nwant\n%s", changed, err, first, l.fresh)
			}
			if again, changed, err := l.apply(first, progA); err != nil || changed || string(again) != string(first) {
				t.Errorf("a second install: %v, %v\n%s", changed, err, again)
			}
			for _, c := range []struct {
				program string
				gone    bool
			}{{progA, false}, {"", false}, {progB, true}} {
				if gone, err := l.missing(first, c.program); err != nil || gone != c.gone {
					t.Errorf("missing for %q = %v, %v; want %v", c.program, gone, err, c.gone)
				}
			}
			moved, changed, err := l.apply(first, progB)
			if err != nil || !changed || string(moved) != strings.Replace(l.fresh, progA, progB, 1) {
				t.Errorf("a moved program: %v, %v\n%s", changed, err, moved)
			}
			if left, had, err := l.remove(moved); err != nil || !had || len(left) != 0 {
				t.Errorf("remove = %v, %v, left %q; want no bytes", had, err, left)
			}
			if _, _, err := l.apply(nil, "rashomon"); !errors.Is(err, ErrMCPProgram) {
				t.Errorf("a program with no path: %v", err)
			}
		})
	}
}

// What the person keeps in the file is given back byte for byte. Break: render
// the file, or take the blank line they left at its end.
func TestMCP_GivesBackWhatWasThere(t *testing.T) {
	for _, l := range layouts() {
		for _, was := range l.kept {
			with, changed, err := l.apply([]byte(was), progA)
			if err != nil || !changed {
				t.Errorf("%s: apply = %v, %v over\n%s", l.name, changed, err, was)
				continue
			}
			if gone, err := l.missing(with, progA); err != nil || gone {
				t.Errorf("%s: missing after an install = %v, %v\n%s", l.name, gone, err, with)
			}
			if left, had, err := l.remove(with); err != nil || !had || string(left) != was {
				t.Errorf("%s: remove = %v, %v\n%q\nwant\n%q", l.name, had, err, left, was)
			}
		}
	}
}

// An entry under our name in any other form is the person's, and stays.
func TestMCP_AnEntryAPersonWroteIsTheirs(t *testing.T) {
	for _, l := range layouts() {
		for _, was := range l.theirs {
			if out, changed, err := l.apply([]byte(was), progB); err != nil || changed || string(out) != was {
				t.Errorf("%s: apply = %v, %v\n%s\nover\n%s", l.name, changed, err, out, was)
			}
			if gone, err := l.missing([]byte(was), progB); err != nil || gone {
				t.Errorf("%s: missing = %v, %v for\n%s", l.name, gone, err, was)
			}
			if out, had, err := l.remove([]byte(was)); err != nil || had || string(out) != was {
				t.Errorf("%s: remove = %v, %v\n%s\nover\n%s", l.name, had, err, out, was)
			}
		}
	}
}

// A file that does not read is an error for all three, never a file to write over.
func TestMCP_AFileThatDoesNotReadIsRefused(t *testing.T) {
	for _, l := range layouts() {
		for _, was := range l.broken {
			if out, changed, err := l.apply([]byte(was), progA); err == nil || changed || out != nil {
				t.Errorf("%s: apply over %q = %q, %v, %v; want an error", l.name, was, out, changed, err)
			}
			if _, err := l.missing([]byte(was), progA); err == nil {
				t.Errorf("%s: missing from %q: want an error", l.name, was)
			}
			if _, had, err := l.remove([]byte(was)); err == nil || had {
				t.Errorf("%s: remove from %q = %v, %v; want an error", l.name, was, had, err)
			}
		}
	}
	if _, _, err := MCPApplyTOML([]byte("a = 1\nb = \"open\n"), progA); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Errorf("the error names no line: %v", err)
	}
}

// A program's path is written so TOML reads it back, and a table added after
// ours, a comment inside ours and a last line with no break all stay.
func TestMCP_TOMLEdges(t *testing.T) {
	odd := "/opt/a \"b\"\\c\td/rashomon"
	with, _, err := MCPApplyTOML(nil, odd)
	if err != nil || !strings.Contains(string(with), `command = "/opt/a \"b\"\\c\u0009d/rashomon"`) {
		t.Fatalf("%v\n%s", err, with)
	}
	if gone, err := MCPMissingTOML(with, odd); err != nil || gone {
		t.Errorf("a path with quotes does not read back: %v, %v", gone, err)
	}
	with, _, err = MCPApplyTOML([]byte("a = 1"), progA)
	if err != nil || !strings.HasPrefix(string(with), "a = 1\n\n[mcp_servers.rashomon]\n") {
		t.Fatalf("%v\n%s", err, with)
	}
	busy := strings.Replace(string(with), "args", "# mine\nargs", 1) + "\n[next]\nb = 2\n"
	if left, had, err := MCPRemoveTOML([]byte(busy)); err != nil || !had || string(left) != "a = 1\n# mine\n\n[next]\nb = 2\n" {
		t.Errorf("remove = %v, %v\n%s", had, err, left)
	}
}

// The files: an install's undo gives back the bytes, or the absence, of the file
// and its folder; a removal takes a file left with nothing.
func TestMCP_FilesComeAndGo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "new", "mcp.json")
	apply := func(b []byte) ([]byte, bool, error) { return MCPApply(b, progA) }
	undo, err := InstallMCP(path, apply)
	if err != nil {
		t.Fatal(err)
	}
	if undo() != nil {
		t.Error("undo failed")
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Errorf("undo left the folder the install made: %v", err)
	}
	if _, err := InstallMCP(path, apply); err != nil {
		t.Fatal(err)
	}
	if had, err := RemoveMCP(path, MCPRemove); err != nil || !had {
		t.Errorf("RemoveMCP = %v, %v", had, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a file with nothing left in it stays: %v", err)
	}
	const was = `{"mcpServers":{"a":{}}}`
	if err := os.WriteFile(path, []byte(was), 0o600); err != nil {
		t.Fatal(err)
	}
	if undo, err = InstallMCP(path, apply); err != nil {
		t.Fatal(err)
	}
	if err := undo(); err != nil {
		t.Error(err)
	}
	if b, _ := os.ReadFile(path); string(b) != was {
		t.Errorf("undo left %s", b)
	}
	if had, err := RemoveMCP(path, MCPRemove); err != nil || had {
		t.Errorf("RemoveMCP with none of ours = %v, %v", had, err)
	}
}
