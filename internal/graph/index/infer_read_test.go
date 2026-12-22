package index

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestInferredBytesReadAsTheInferredConfig: for each tree, the bytes Infer
// returns, put where the configuration lives and read by ReadConfig, give
// exactly the Config Infer returned. reflect.DeepEqual tells a nil slice or
// map from an empty one, and a read of the file's "[]" and "{}" gives the
// empty one, so this holds only while Infer sets the service map and the
// knowledge list to empty, not nil, and every unit's module list is empty or
// full. `rashomon graph index` builds under Infer's Config before it writes
// the file, then compares the file's read with that Config: were they
// unequal it would build a second time.
func TestInferredBytesReadAsTheInferredConfig(t *testing.T) {
	both := clickFiles()
	both["go.mod"] = "module example.com/click\n"
	both["tools/go.mod"] = "module example.com/tools\n"
	for _, c := range []struct {
		name  string
		files map[string]string
	}{
		{"a Go module", map[string]string{"go.mod": "module example.com/gorepo\n\ngo 1.22\n", "a/a.go": "package a\n"}},
		{"a Python project", clickFiles()},
		{"a Go module and a Python project", both},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := wireRoot(t, c.files)
			inf, err := Infer(root)
			if err != nil {
				t.Fatalf("Infer = %v; want a configuration", err)
			}
			p := filepath.Join(root, filepath.FromSlash(ConfigFile))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, inf.Bytes, 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := ReadConfig(root)
			if err != nil {
				t.Fatalf("ReadConfig of the inferred file %q = %v", inf.Bytes, err)
			}
			if !reflect.DeepEqual(got, inf.Config) {
				t.Errorf("a read of the inferred file %q gives\n%#v\nand Infer's Config is\n%#v", inf.Bytes, got, inf.Config)
			}
		})
	}
}
