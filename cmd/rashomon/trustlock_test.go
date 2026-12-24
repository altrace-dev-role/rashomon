package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// meanwhile is a terminal at which something else happens before the answer
// is typed.
type meanwhile struct {
	io.ReadWriter
	do func()
}

func (m *meanwhile) Read(b []byte) (int, error) {
	if m.do != nil {
		do := m.do
		m.do = nil
		do()
	}
	return m.ReadWriter.Read(b)
}

// TestCRIT6_ATrustKeepsWhatWasUntrustedMeanwhile: a `spec trust` that waits
// at its question adds the one binding it asked about to the bindings as they
// are once it is answered. A spec another terminal untrusted meanwhile stays
// untrusted, and one it trusted meanwhile stays trusted.
func TestCRIT6_ATrustKeepsWhatWasUntrustedMeanwhile(t *testing.T) {
	p := newSpecProject(t, specUnit)
	other := func() string {
		dir, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, ".claude", "rashomon", "spec.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(specVet), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	ran := func(args ...string) {
		t.Helper()
		if code, out, errOut := specRun(t, "", args...); code != 0 {
			t.Fatalf("spec %q: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
	gone, came := other(), other()
	atSpecTerminal(t, &person{answer: typedPrefix(t, specVet)}, nil)
	ran("trust", gone)

	specTerminal = func() (io.Reader, io.Writer, func(), error) {
		tty := &meanwhile{ReadWriter: &person{answer: typedPrefix(t, specUnit)}, do: func() {
			ran("untrust", gone)
			atSpecTerminal(t, &person{answer: typedPrefix(t, specVet)}, nil)
			ran("trust", came)
		}}
		return tty, tty, func() {}, nil
	}
	ran("trust")
	var got []string
	for _, b := range p.bindings() {
		got = append(got, b.SpecPath)
	}
	want := map[string]bool{p.path: true, came: true}
	if len(got) != 2 || !want[got[0]] || !want[got[1]] {
		t.Errorf("trusted after: %q; want %s and %s, and not %s", got, p.path, came, gone)
	}
}

// TestCRIT6_AKnowledgeTrustKeepsWhatWasUntrustedMeanwhile is the same promise
// for `graph knowledge trust`.
func TestCRIT6_AKnowledgeTrustKeepsWhatWasUntrustedMeanwhile(t *testing.T) {
	storeRoot, _ := newKnowRepo(t)
	atKnowTerminal(t, &knowTTY{}, nil)
	if out, err := knowRun("trust", "les:B1"); err != nil {
		t.Fatalf("trust les:B1: %v\n%s", err, out)
	}
	knowTerminal = func() (io.Reader, io.Writer, func(), error) {
		tty := &meanwhile{ReadWriter: &knowTTY{}, do: func() {
			if out, err := knowRun("untrust", "les:B1"); err != nil {
				t.Fatalf("untrust les:B1: %v\n%s", err, out)
			}
		}}
		return tty, tty, func() {}, nil
	}
	if out, err := knowRun("trust", "les:INC-212"); err != nil {
		t.Fatalf("trust les:INC-212: %v\n%s", err, out)
	}
	if b := knowBound(t, storeRoot); len(b) != 1 || b[0].ID != "les:INC-212" {
		t.Errorf("bindings = %+v, want les:INC-212 alone", b)
	}
}

// TestCRIT6_ATrustWaitsForTheVerbsLock: while another verb holds the lock no
// trust or untrust writes the bindings, so the two cannot each write what the
// other did not read.
func TestCRIT6_ATrustWaitsForTheVerbsLock(t *testing.T) {
	p := newSpecProject(t, specUnit)
	release, err := store.LockSettings(p.root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	atSpecTerminal(t, &person{answer: typedPrefix(t, specUnit)}, nil)
	if code, out, _ := specRun(t, "", "trust"); code != 1 || out != "" {
		t.Errorf("trust under a held lock: exit %d, stdout %q; want a refusal", code, out)
	}
	if got := p.bindings(); len(got) != 0 || p.trust() != spec.Untrusted {
		t.Errorf("trust under a held lock bound %+v", got)
	}
}
