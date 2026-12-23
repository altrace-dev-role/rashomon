package store

import (
	"io"
	"os"
	"slices"
	"testing"
	"time"
)

// serverLine is a steer line with no text to cap.
type serverLine struct {
	Type string `json:"type"`
}

func (serverLine) CapText() bool { return false }

// TestServerRun_IsASessionToNobody: a server's run is left out of Runs, so
// out of the report, the status counts and the newest run, and listed by
// ServerRuns; a session id that only starts like one stays a session. Break:
// match the prefix alone, and a session named "mcp-notes" vanishes from the
// report.
func TestServerRun_IsASessionToNobody(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	id := NewServerRun()
	if !IsServerRun(id) || id == NewServerRun() || st.DirName(id) != id {
		t.Fatalf("id %q: IsServerRun %v, directory %q", id, IsServerRun(id), st.DirName(id))
	}
	of := st.AgentRun("codex", "s1")
	if !IsServerRun(of) || of != st.AgentRun("codex", "s1") || of == st.AgentRun("codex", "s2") || of == st.AgentRun("cursor", "s1") {
		t.Fatalf("an agent's session files under %q, not under one id of its own", of)
	}
	near := []string{"mcp-notes", id[:len(id)-1], id + "0", "mcp-" + "G" + id[5:], "x" + id}
	for _, run := range append([]string{id}, near...) {
		if err := st.AppendSteer(run, func(io.ReaderAt) ([]SteerLine, error) { return []SteerLine{serverLine{"steer"}}, nil }); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := st.Runs()
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(runs)
	slices.Sort(near)
	if !slices.Equal(runs, near) {
		t.Errorf("Runs %q, want %q", runs, near)
	}
	if servers, err := st.ServerRuns(); err != nil || !slices.Equal(servers, []string{id}) {
		t.Errorf("ServerRuns %q (%v), want %q", servers, err, id)
	}
}

// TestServerRun_TheSizeCapRemovesIt: hidden from readers is not hidden from
// the cap: Evict counts a server's run and removes it as it does any other.
func TestServerRun_TheSizeCapRemovesIt(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	id := NewServerRun()
	if err := st.AppendSteer(id, func(io.ReaderAt) ([]SteerLine, error) { return []SteerLine{serverLine{"steer"}}, nil }); err != nil {
		t.Fatal(err)
	}
	gaps, err := st.Evict(1, "", time.Now().Add(48*time.Hour))
	if err != nil || len(gaps) != 1 {
		t.Fatalf("Evict: %d gaps, %v", len(gaps), err)
	}
	if _, err := os.Stat(st.RunDir(id)); !os.IsNotExist(err) {
		t.Errorf("the server's run is still there: %v", err)
	}
}
