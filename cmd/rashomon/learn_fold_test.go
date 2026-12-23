package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFold13_Verb(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.jsonl")
	line := `{"type":"user","sessionId":"s","origin":{"kind":"human"},"message":{"role":"user","content":"hello"}}` + "\n"
	if err := os.WriteFile(p, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := cmdLearn([]string{"fold", p}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "root: prompt:") || !strings.Contains(out.String(), "person lines: 1") {
		t.Errorf("out %q", out.String())
	}
	if err := cmdLearn([]string{"fold", filepath.Join(t.TempDir(), "none")}, &out); err == nil {
		t.Error("missing file: no error")
	}
}
