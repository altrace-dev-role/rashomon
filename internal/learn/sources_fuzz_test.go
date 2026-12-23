package learn

import (
	"path"
	"strings"
	"testing"
)

// FuzzParseSourceRecord: a source file is bytes anyone may place. The parser
// never panics; a file it accepts has a known source, an id, a time, and
// only relative clean paths that stay in the repository, and it is within
// the file limit.
func FuzzParseSourceRecord(f *testing.F) {
	f.Add([]byte(`{"v":1,"source":"review","id":"pr-412#c9","at":"2026-10-02T11:04:00Z","paths":["a/b.py"],"commit":"9f2c1d4","text":"x","links":["ticket:A-1"],"author_role":"reviewer"}`))
	f.Add([]byte(`{"v":1,"source":"wiki","id":"p","at":"2026-10-02T11:04:00Z","paths":["../x","/y"]}`))
	f.Add([]byte(`{`))
	f.Fuzz(func(t *testing.T, b []byte) {
		r, err := ParseSourceRecord(b)
		if err != nil {
			return
		}
		if len(b) > SourceFileMax || !sourceKind(r.Source) || r.ID == "" || r.Time.IsZero() || r.V != 1 {
			t.Fatalf("accepted %+v from %d bytes", r, len(b))
		}
		for _, p := range r.Paths {
			if path.IsAbs(p) || path.Clean(p) != p || p == ".." || strings.HasPrefix(p, "../") {
				t.Fatalf("accepted path %q", p)
			}
		}
	})
}
