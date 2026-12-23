package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/intent"
)

func TestFold13_Verb(t *testing.T) {
	t.Setenv("RASHOMON_HOME", t.TempDir()) // no store: the verb reads no key of this machine's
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

// foldTranscript writes a transcript whose one typed line is text.
func foldTranscript(t *testing.T, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "s.jsonl")
	line := `{"type":"user","sessionId":"s","origin":{"kind":"human"},"message":{"role":"user","content":"` + text + `"}}` + "\n"
	if err := os.WriteFile(p, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestFold13_TheVerbPrintsAKeyedDigestOrNone: `learn fold` prints the root's
// digest keyed under the install key (intent.SaidDigest), the digest a
// briefing's steer line holds for a quote, and never a plain hash of the
// typed line, which a guess at a short line reverses (D160). On a machine
// with no store it prints the root's id and no digest. Break: print the
// plain hash, key it under nothing, or print a digest where there is no key,
// and this fails.
func TestFold13_TheVerbPrintsAKeyedDigestOrNone(t *testing.T) {
	p := foldTranscript(t, "tigerlily")
	plain := graph.ContentDigest([]byte("tigerlily"))
	key := []byte("an install key of thirty-two byt")

	var out bytes.Buffer
	if err := learnFold(p, func() ([]byte, bool) { return key, true }, &out); err != nil {
		t.Fatal(err)
	}
	if want := intent.SaidDigest(key, "tigerlily"); !strings.Contains(out.String(), "root: prompt:") ||
		!strings.Contains(out.String(), " "+want+"\n") || strings.Contains(out.String(), plain) {
		t.Errorf("with a key the verb printed %q; want the root with the keyed digest %s and no plain hash", out.String(), want)
	}

	out.Reset()
	if err := learnFold(p, func() ([]byte, bool) { return nil, false }, &out); err != nil {
		t.Fatal(err)
	}
	first := strings.SplitN(out.String(), "\n", 2)[0]
	if !strings.HasPrefix(first, "root: prompt:") || !strings.HasSuffix(first, "(no digest: no store on this machine to key it)") ||
		strings.Contains(out.String(), plain) {
		t.Errorf("with no key the verb printed %q; want the root's id, the reason it has no digest, and no plain hash", out.String())
	}
}

// TestFold13_TheVerbsKeyIsTheStoresOrNone: the key `learn fold` digests
// under is the store's own, and a machine with no store gives none: the verb
// makes no store to get one. Break: mint a key, or read one from anywhere
// but the store, or hand the verb another key, and this fails.
func TestFold13_TheVerbsKeyIsTheStoresOrNone(t *testing.T) {
	empty := t.TempDir()
	t.Setenv("RASHOMON_HOME", empty)
	if key, ok := foldKey(); ok || key != nil {
		t.Errorf("with no store foldKey = %d bytes, %v; want none", len(key), ok)
	}
	if ents, err := os.ReadDir(empty); err != nil || len(ents) != 0 {
		t.Errorf("asking for the key left %d entries in an empty root (%v); want none", len(ents), err)
	}
	e := newLessonEnv(t)
	t.Setenv("RASHOMON_HOME", e.root)
	st, err := openStoreForRead()
	if err != nil {
		t.Fatal(err)
	}
	if key, ok := foldKey(); !ok || !bytes.Equal(key, st.Key()) || len(key) == 0 {
		t.Errorf("with a store foldKey = %d bytes, %v; want the store's key", len(key), ok)
	}
	var out bytes.Buffer
	if err := cmdLearn([]string{"fold", foldTranscript(t, "tigerlily")}, &out); err != nil {
		t.Fatal(err)
	}
	if want := intent.SaidDigest(st.Key(), "tigerlily"); !strings.Contains(out.String(), " "+want+"\n") {
		t.Errorf("with a store the verb printed %q; want the digest under its key, %s", out.String(), want)
	}
}
