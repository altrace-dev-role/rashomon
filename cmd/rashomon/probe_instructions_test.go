package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// loadedWords stand in the loaded file and in its globs; the store must hold
// neither.
const loadedWords = "zanzibar"

// instructionsPayload is an InstructionsLoaded body for the file at path.
func instructionsPayload(t *testing.T, event, session, cwd, path string) []byte {
	t.Helper()
	head := newBenchHead(event)
	head.SessionID, head.CWD = session, cwd
	return benchJSON(t, struct {
		benchHead
		FilePath   string   `json:"file_path"`
		MemoryType string   `json:"memory_type"`
		LoadReason string   `json:"load_reason"`
		Globs      []string `json:"globs"`
	}{head, path, "Project", "session_start", []string{loadedWords + "/**", "b,]"}})
}

// loadsIn is the loads recorded in session's run, and the run's records file.
func loadsIn(t *testing.T, root, session string) ([]store.Instructions, string) {
	t.Helper()
	st, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	run, err := st.ReadRun(session)
	if err != nil {
		t.Fatal(err)
	}
	if run.Skipped+run.Ignored > 0 {
		t.Errorf("%d records skipped, %d ignored", run.Skipped, run.Ignored)
	}
	b, err := os.ReadFile(filepath.Join(st.RunDir(session), store.FileRecords))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return run.Instructions, string(b)
}

// TestLRN26_InstructionsLoadedIsRecordedSilently: a load is one record, exit
// 0 and nothing on either stream. At record scope v5 it holds the path and
// the digest of the file's first 1 MiB; below it neither, and the path says
// no_consent. No word of the file or of its globs is kept. An event the entry
// is not for, a payload of another form and a paused machine record nothing.
func TestLRN26_InstructionsLoadedIsRecordedSilently(t *testing.T) {
	path := filepath.Join(t.TempDir(), "CLAUDE.md")
	body := []byte(loadedWords + strings.Repeat("x", 1<<20))
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body[:1<<20])
	digest := hex.EncodeToString(sum[:])
	send := func(t *testing.T, id string, payload []byte) {
		t.Helper()
		var out, errOut bytes.Buffer
		code := probeEntry([]string{"instructions", install.Marker, id}, bytes.NewReader(payload), &out, &errOut)
		if code != exitOK || out.Len() != 0 || errOut.Len() != 0 {
			t.Errorf("exit %d, stdout %q, stderr %q; want 0 and nothing", code, &out, &errOut)
		}
	}

	for _, scope := range []string{store.RecordScopeV5, store.RecordScopeV4} {
		t.Run(scope, func(t *testing.T) {
			root, id := benchStarted(t)
			if err := store.WriteRecordScopeMarker(root, scope); err != nil {
				t.Fatal(err)
			}
			send(t, id, instructionsPayload(t, "InstructionsLoaded", benchSessionID, benchCWD, path))
			loads, raw := loadsIn(t, root, benchSessionID)
			if len(loads) != 1 {
				t.Fatalf("%d loads recorded, want 1:\n%s", len(loads), raw)
			}
			in := loads[0]
			if in.Seq == nil || in.Critical || in.MemoryType != "Project" || in.LoadReason != store.LoadSessionStart || in.GlobsCount == nil || *in.GlobsCount != 2 {
				t.Errorf("recorded %+v", in)
			}
			if strings.Contains(raw, loadedWords) {
				t.Errorf("a word of the file or its globs is kept:\n%s", raw)
			}
			if scope == store.RecordScopeV5 {
				if in.FilePath == nil || *in.FilePath != path || in.FileSHA256 == nil || *in.FileSHA256 != digest || in.FilePathWithheld != nil {
					t.Errorf("recorded %s, want the path and digest %s", raw, digest)
				}
			} else if in.FilePath != nil || in.FileSHA256 != nil || in.FilePathWithheld == nil || *in.FilePathWithheld != "no_consent" {
				t.Errorf("recorded %s, want the path and the digest withheld", raw)
			}
		})
	}

	root, id := benchStarted(t)
	send(t, id, instructionsPayload(t, "SessionStart", benchSessionID, benchCWD, path))
	send(t, id, instructionsPayload(t, "InstructionsLoaded", "", benchCWD, path))
	send(t, id, []byte(`{"session_id":"`+benchSessionID+`","hook_event_name":"InstructionsLoaded","file_path":7}`))
	if _, _, err := store.Pause(root, time.Now()); err != nil {
		t.Fatal(err)
	}
	send(t, id, instructionsPayload(t, "InstructionsLoaded", benchSessionID, benchCWD, path))
	if loads, raw := loadsIn(t, root, benchSessionID); len(loads) != 0 {
		t.Errorf("recorded:\n%s", raw)
	}
}

// TestLRN27_TheVerbReadsWhatTheHookRecorded: a load the entry recorded is the
// one learn efficacy counts for the project it ran in, and for no other.
func TestLRN27_TheVerbReadsWhatTheHookRecorded(t *testing.T) {
	root, id := benchStarted(t)
	if err := store.WriteRecordScopeMarker(root, store.RecordScopeV5); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "CLAUDE.md")
	if err := os.WriteFile(path, []byte("<!-- rashomon:no-force -->\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	head := newBenchHead("SessionStart")
	head.SessionID, head.CWD = "s-efficacy", dir
	start := benchJSON(t, struct {
		benchHead
		Source string `json:"source"`
	}{head, "startup"})
	if code := probeEntry([]string{"start", install.Marker, id}, bytes.NewReader(start), io.Discard, io.Discard); code != exitOK {
		t.Fatalf("probe start: exit %d", code)
	}
	if code := probeEntry([]string{"instructions", install.Marker, id},
		bytes.NewReader(instructionsPayload(t, "InstructionsLoaded", "s-efficacy", dir, path)), io.Discard, io.Discard); code != exitOK {
		t.Fatalf("probe instructions: exit %d", code)
	}
	t.Chdir(dir)
	code, out, errOut := learnRun(t, "efficacy")
	if code != 0 || !strings.Contains(out, "1 sessions read, 1 with a load") || !strings.Contains(out, "no-force: no violation recorded\n") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, out, _ := learnRun(t, "efficacy", "--since", "24h", "--json"); code != 0 || !strings.Contains(out, `"verdict": "no_recorded_violation"`) {
		t.Errorf("--json: exit %d, %s", code, out)
	}
	if code, _, _ := learnRun(t, "efficacy", "--since"); code == 0 {
		t.Error("--since with no value is taken")
	}
	t.Chdir(t.TempDir())
	if _, out, _ := learnRun(t, "efficacy"); !strings.Contains(out, "0 sessions read") {
		t.Errorf("another project reads this one's session: %q", out)
	}
}

// TestLRN23_TheVerbPrintsAndRefuses: learn corrections answers with nothing
// mined, drafts an empty spec file, and refuses what it does not know.
func TestLRN23_TheVerbPrintsAndRefuses(t *testing.T) {
	bodiesHere(t)
	if code, out, errOut := learnRun(t, "corrections"); code != 0 || !strings.HasPrefix(out, "no correction is kept") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, out, _ := learnRun(t, "corrections", "--draft"); code != 0 || !strings.Contains(out, `"rashomon_spec": 1`) {
		t.Errorf("--draft: exit %d, stdout %q", code, out)
	}
	if code, out, _ := learnRun(t, "corrections", "--json"); code != 0 || out != "[]\n" {
		t.Errorf("--json: exit %d, stdout %q", code, out)
	}
	for _, args := range [][]string{{"corrections", "--apply"}, {"corrections", "--draft", "--json"}} {
		if code, out, _ := learnRun(t, args...); code == 0 || out != "" {
			t.Errorf("learn %q: exit %d, stdout %q; want it refused", args, code, out)
		}
	}
}
