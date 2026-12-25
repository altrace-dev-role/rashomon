//go:build unix

package main

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/seed"
	"github.com/altrace-dev-role/rashomon/internal/spend"
)

// TestAudit_ANamedPipeIsNotWaitedOn: one that stands where a transcript was
// found is refused, not opened to wait for a writer. Break: os.Open.
func TestAudit_ANamedPipeIsNotWaitedOn(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.jsonl")
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- auditFile(seed.New(), spend.TranscriptFile{Path: p}) }()
	select {
	case err := <-done:
		if !errors.Is(err, regfile.ErrNotRegular) {
			t.Errorf("auditFile of a named pipe = %v, want it refused", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("auditFile waits on a named pipe")
	}
}
