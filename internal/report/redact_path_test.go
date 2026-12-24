package report

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gad"
)

// TestCRIT5_ADottedParentLeavesNoPartOfAPath: a path is a digest alone under
// --redact, in every field that holds one. A directory's name can hold a dot,
// and the text after a path's last dot was once kept as a host's suffix is,
// which printed the organisation and the project in clear. Break: digest any
// one of the fields as a host, and its row names it.
func TestCRIT5_ADottedParentLeavesNoPartOfAPath(t *testing.T) {
	key := []byte("install-key")
	for _, p := range []string{"/Users/a/github.com/org/secret", ".github/workflows/x", `C:\src\corp.example\secret`, "/srv/app.d/secret/f.jsonl", "[a]/b.secret"} {
		if got := redactPath(p, key); len(got) != redactedHostLen || strings.ContainsAny(got, `./\`) {
			t.Errorf("redactPath(%q) = %q, want the digest alone", p, got)
		}
	}
	for _, h := range []string{"github.com/org/secret", `corp.example\secret`} {
		if got := redactHost(h, key); len(got) != redactedHostLen {
			t.Errorf("redactHost(%q) = %q: a value with a separator is no hostname, and nothing of it is kept", h, got)
		}
	}
	if got := redactHost("files.example.org", key); !strings.HasSuffix(got, ".org") {
		t.Errorf("redactHost of a hostname = %q, want its last label kept", got)
	}

	const path = "/Users/a/github.com/org/secret"
	rep := &Report{Sessions: []Session{{SessionID: "s1",
		Transcripts: []Transcript{{Path: path}},
		Chains:      Chains{Prompts: []Chain{{TranscriptPath: path}}},
		Knowledge:   &Knowledge{Project: path, Retained: Retained{Specs: []SpecHeld{{Path: path}}}},
		GAD: &gad.Report{Rows: []gad.Row{{G: gad.Knowledge{ID: "rule:x", Paths: []string{path}}}},
			Groups: []gad.Group{{Key: "rule:x", Findings: []gad.Finding{{G: &gad.Knowledge{ID: "rule:x", Paths: []string{path}}}}}}},
	}}}
	why := &WhyView{Project: path, Slots: []WhySlot{{Name: "path", Value: path}}}
	for what, v := range map[string]any{"report": Redact(rep, key), "why": RedactWhy(why, key)} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "secret") || strings.Contains(string(b), "com/org") {
			t.Errorf("%s --redact keeps part of a path:\n%s", what, b)
		}
	}
	if b, _ := json.Marshal([]any{rep, why}); strings.Count(string(b), path) != 8 {
		t.Errorf("the originals hold the path %d times, want 8: %s", strings.Count(string(b), path), b)
	}
}
