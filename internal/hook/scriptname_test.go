package hook

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestScriptNamed pins which file a line's note names: the one script the line
// runs, where it is a file of the project, and none where the line may run
// another or changes its directory.
func TestScriptNamed(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"scripts/check.py", "scripts/other.py", "sub/run.sh"} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ line, cwd, want string }{
		{"python3 scripts/check.py --strict", "", "scripts/check.py"},
		{"./scripts/check.py", "", "scripts/check.py"},
		{"bash run.sh", "sub", "sub/run.sh"},
		{"python3 scripts/check.py && python3 scripts/other.py", "", ""},
		{"cd sub && python3 scripts/check.py", "", ""},
		{"python3 -m scripts/check.py", "", ""},
		{"python3 scripts/absent.py", "", ""},
		{"python3 $CHECK", "", ""},
		{"cat scripts/check.py", "", ""},
		{"python3 ../scripts/check.py", "sub", ""},
		{"python3 scripts", "", ""},
	} {
		in, _ := json.Marshal(map[string]string{"command": c.line})
		if got := scriptNamed("Bash", in, filepath.Join(root, c.cwd), root); got != c.want {
			t.Errorf("%q in %q names %q, want %q", c.line, c.cwd, got, c.want)
		}
	}
}
