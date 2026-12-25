//go:build unix

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
)

// TestGraphEvidence_WhatStandsAtItsNameIsReplaced: the evidence is written on
// the prompt's own path, so a named pipe at its name would hold the prompt for
// a reader that never comes, and a link would send it to another file. Break:
// write by opening the name.
func TestGraphEvidence_WhatStandsAtItsNameIsReplaced(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, graph.StoreDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "kept")
	if err := os.WriteFile(outside, []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	for prompt, stand := range map[string]func(string) error{
		"pipe": func(p string) error { return syscall.Mkfifo(p, 0o600) },
		"link": func(p string) error { return os.Symlink(outside, p) },
	} {
		path := filepath.Join(dir, graph.EvidenceFileName("s1", prompt, time.Now()))
		if err := stand(path); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { writeGraphEvidence(root, "s1", prompt, engine.Brief{}, true); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: the write waits", prompt)
		}
		if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v, %v; want a regular file of mode 0600", prompt, fi, err)
		}
	}
	if b, err := os.ReadFile(outside); err != nil || string(b) != "kept" {
		t.Errorf("the link was written through: %q, %v", b, err)
	}
	if es, err := os.ReadDir(dir); err != nil || len(es) != 2 {
		t.Errorf("%d files (%v), want the two and no temporary one", len(es), err)
	}
}
