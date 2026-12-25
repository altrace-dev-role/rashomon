//go:build unix

package main

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestMCP_ANamedPipeAsTheDirectoryDoesNotStopTheServer: opening one to list it
// waits for a writer, and the server answers one message at a time. Break:
// open dir with os.Open, and the ping after it is never answered.
func TestMCP_ANamedPipeAsTheDirectoryDoesNotStopTheServer(t *testing.T) {
	root := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(root, "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	call := mcpCall(t, "autosteer_brief", map[string]any{"dir": "pipe"})
	done := make(chan []mcpReply, 1)
	go func() { done <- mcpTalk(t, root, call, `{"jsonrpc":"2.0","id":8,"method":"ping"}`) }()
	select {
	case got := <-done:
		if len(got) != 2 || got[0].Result["isError"] != true || string(got[1].ID) != "8" {
			t.Errorf("%+v, want the call refused and the ping answered", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server waits on a named pipe")
	}
}

// TestMCP_AnArgumentIsQuotedInItsRefusal: a line break in dir ends no line.
func TestMCP_AnArgumentIsQuotedInItsRefusal(t *testing.T) {
	if got, isErr := mcpText(t, t.TempDir(), "autosteer_brief", map[string]any{"dir": "a\nb\x1b"}); !isErr || strings.ContainsAny(got, "\n\x1b") {
		t.Errorf("%v %q, want the argument quoted", isErr, got)
	}
}
