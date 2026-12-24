//go:build unix

package platform

import (
	"context"
	"testing"
	"time"
)

// TestResolve_ANamedPipeNeverHoldsTheRead: a named pipe where the symbols,
// the digests or the links file was is refused at once, never waited on for a
// writer: Resolve is an error, and Figures answers without the links. Break:
// open one of them with os.Open, and a prompt hangs on it.
func TestResolve_ANamedPipeNeverHoldsTheRead(t *testing.T) {
	for name, at := range map[string]func(string) string{"symbols": symbolsPath, "digests": digestsPath} {
		root := snapSynced(t)
		fifoAt(t, at(root))
		done := make(chan error, 1)
		go func() {
			_, err := Resolve(context.Background(), root, "F")
			done <- err
		}()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("a named pipe for the %s: resolved, want an error", name)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("a named pipe for the %s holds Resolve", name)
		}
	}
	root := dispatchSynced(t, dispatchRows)
	fifoAt(t, LinksPath(root))
	done := make(chan int, 1)
	go func() { done <- len(Figures(context.Background(), root, []string{"Total"}, Bound{})) }()
	select {
	case n := <-done:
		if n != 1 {
			t.Errorf("a named pipe for the links: %d entries for Total, want 1", n)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a named pipe for the links holds Figures")
	}
}
