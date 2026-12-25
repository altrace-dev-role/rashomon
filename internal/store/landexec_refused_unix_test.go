//go:build unix

package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestREC_AnExecutionWhoseLockIsRefusedReturnsTheError: only a lock still held
// when the wait runs out spills an execution. A lock refused for another
// reason, as on a filesystem with no flock, is the append's own error, at
// once: no seq, nothing spilled, and never the word for a busy lock.
//
// flock is made to refuse by closing the records file under it: the append
// opens the lowest free descriptor, which the test learns first, and reads the
// clock before it asks for the lock.
func TestREC_AnExecutionWhoseLockIsRefusedReturnsTheError(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const session = "sess-refused"
	if err := st.AppendDeclaration(testDecl(session, "toolu_a")); err != nil {
		t.Fatal(err)
	}

	probe, err := os.Open(st.RunDir(session))
	if err != nil {
		t.Fatal(err)
	}
	next := int(probe.Fd())
	if err := probe.Close(); err != nil {
		t.Fatal(err)
	}
	clock, closed := pollNow, false
	t.Cleanup(func() { pollNow = clock })
	pollNow = func() time.Time {
		if !closed {
			closed = syscall.Close(next) == nil
		}
		return clock()
	}
	seq, err := st.LandExecution(Execution{Type: TypeExecution, SchemaVersion: SchemaVersion,
		RecordedAtMS: time.Now().UnixMilli(), ToolUseID: "toolu_a", SessionID: session, ToolName: "Bash", Outcome: ExecOK})
	pollNow = clock
	if !closed {
		t.Fatal("the append never opened the descriptor the test closes: no lock was refused")
	}
	if seq != 0 || !errors.Is(err, syscall.EBADF) || errors.Is(err, ErrLockTimeout) {
		t.Errorf("an execution whose lock is refused: (%d, %v), want (0, %v)", seq, err, syscall.EBADF)
	}
	if _, err := os.Stat(filepath.Join(st.RunDir(session), FileSpill)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the spill file: %v, want none written", err)
	}
	run, err := st.ReadRun(session)
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Declarations) != 1 || len(run.Executions) != 0 {
		t.Errorf("read back %d declarations and %d executions, want 1 and 0", len(run.Declarations), len(run.Executions))
	}
}
