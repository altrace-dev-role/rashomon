package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// subagentPayload is a SubagentStart or SubagentStop body with the keys the
// hooks documentation gives them. The entry reads session_id and
// hook_event_name of it and no other.
func subagentPayload(t *testing.T, event, session string) []byte {
	t.Helper()
	head := newBenchHead(event)
	head.SessionID = session
	return benchJSON(t, struct {
		benchHead
		AgentID   string `json:"agent_id"`
		AgentType string `json:"agent_type"`
		Last      string `json:"last_assistant_message"`
	}{head, "agent-1", "Explore", "words the store must not hold"})
}

// firedIn is the events marked in session's run under root.
func firedIn(t *testing.T, root, session string) []string {
	t.Helper()
	st, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	a, err := st.Activity(st.DirName(session))
	if err != nil {
		t.Fatal(err)
	}
	return a.Fired
}

// TestWM43_TheInstallerSubscribesTheSubagentEvents: both events run one
// command line, with no matcher (every agent type) and the recorder's limit.
// Break: leave either out of Events, and a session with subagents reads as
// one that had none.
func TestWM43_TheInstallerSubscribesTheSubagentEvents(t *testing.T) {
	spec := install.Spec{Executable: "/bin/rashomon", InstallID: "0123456789abcdef0123456789abcdef"}
	for _, event := range []string{"SubagentStart", "SubagentStop"} {
		if !slices.Contains(install.Events(), event) {
			t.Errorf("%s is not installed", event)
		}
		if got, want := spec.Command(event), "/bin/rashomon probe subagent --install "+spec.InstallID; got != want {
			t.Errorf("%s runs %q, want %q", event, got, want)
		}
		if got := install.TimeoutFor(event); got != install.Timeout {
			t.Errorf("%s has %d s, want the recorder's %d", event, got, install.Timeout)
		}
		raw, err := spec.Entry(event)
		if err != nil || bytes.Contains(raw, []byte(`"matcher"`)) {
			t.Errorf("%s's entry carries a matcher: %s (%v)", event, raw, err)
		}
	}
}

// TestWM43_ASubagentEventLeavesItsMarkerAndNothingElse: the entry marks the
// event the payload names and prints nothing on either stream, and the
// records and coverage files stay byte for byte as they were: no word of the
// subagent's reaches the store. Break: mark a fixed event, and a stop counts
// as a start; print, and Claude Code parses it.
func TestWM43_ASubagentEventLeavesItsMarkerAndNothingElse(t *testing.T) {
	root, id := benchStarted(t)
	st, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	// The files the run holds beside the marker, by name and content.
	held := func() map[string]string {
		got := map[string]string{}
		entries, err := os.ReadDir(st.RunDir(benchSessionID))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if store.IsFiredFile(e.Name()) {
				continue
			}
			b, err := os.ReadFile(filepath.Join(st.RunDir(benchSessionID), e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			got[e.Name()] = string(b)
		}
		return got
	}
	before := held()
	want := []string{"SessionStart"}
	for _, event := range []string{"SubagentStart", "SubagentStop"} {
		var out, errOut bytes.Buffer
		code := probeEntry([]string{"subagent", install.Marker, id}, bytes.NewReader(subagentPayload(t, event, benchSessionID)), &out, &errOut)
		if code != exitOK || out.Len() != 0 || errOut.Len() != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want 0 and nothing", event, code, &out, &errOut)
		}
		want = append(want, event)
		if got := firedIn(t, root, benchSessionID); !slices.Equal(got, want) {
			t.Errorf("after %s, fired = %q, want %q", event, got, want)
		}
	}
	after := held()
	if len(after) != len(before) {
		t.Errorf("the run holds %d files besides markers, held %d", len(after), len(before))
	}
	for name, b := range before {
		if after[name] != b {
			t.Errorf("%s changed", name)
		}
	}
}

// TestWM43_ASubagentEntryStandsAside: an event the entry is not for, a
// payload that is no JSON, another install's id and a paused machine each
// exit 0 and mark nothing. Break: drop a guard, and its row marks a session.
func TestWM43_ASubagentEntryStandsAside(t *testing.T) {
	const foreign = "ffffffffffffffffffffffffffffffff"
	for _, c := range []struct {
		name    string
		payload func(t *testing.T) []byte
		foreign bool
		pause   bool
	}{
		{name: "another event", payload: func(t *testing.T) []byte { return subagentPayload(t, "SessionStart", "s-aside") }},
		{name: "no event", payload: func(t *testing.T) []byte { return subagentPayload(t, "", "s-aside") }},
		{name: "not JSON", payload: func(*testing.T) []byte { return []byte(`{"session_id":"s-aside","hook_event_name":`) }},
		{name: "another install", payload: func(t *testing.T) []byte { return subagentPayload(t, "SubagentStop", "s-aside") }, foreign: true},
		{name: "paused", payload: func(t *testing.T) []byte { return subagentPayload(t, "SubagentStop", "s-aside") }, pause: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, id := benchStarted(t)
			if c.foreign {
				id = foreign
			}
			if c.pause {
				if _, _, err := store.Pause(root, time.Now()); err != nil {
					t.Fatal(err)
				}
			}
			var out, errOut bytes.Buffer
			if code := probeEntry([]string{"subagent", install.Marker, id}, bytes.NewReader(c.payload(t)), &out, &errOut); code != exitOK || out.Len() != 0 {
				t.Errorf("exit %d, stdout %q; want 0 and nothing", code, &out)
			}
			if wantErr := map[bool]string{true: standDownLine + "\n"}[c.foreign]; errOut.String() != wantErr {
				t.Errorf("stderr %q, want %q", &errOut, wantErr)
			}
			st, err := store.Open(root)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(st.RunDir("s-aside")); !os.IsNotExist(err) {
				t.Errorf("the run directory exists (%v): the entry wrote for a session it was to leave alone", err)
			}
		})
	}
}
