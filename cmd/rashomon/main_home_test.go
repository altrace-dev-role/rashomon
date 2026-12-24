package main

import (
	"fmt"
	"os"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/selfguard"
)

// TestMain gives the package a home directory of its own. watch, detach and purge
// find the other agents' hook files from the home directory alone, so a test that
// runs one of them in the real one edits the files of whoever runs the suite. A
// test that wants a home of its own still sets one.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "rashomon-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for name, value := range map[string]string{"HOME": home, "USERPROFILE": home, "CODEX_HOME": ""} {
		if err := os.Setenv(name, value); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	// A suite run from an agent's session, or from Cursor's terminal, carries
	// that agent's variables, and every guarded command would refuse. Claude
	// Code's is each test's own to clear, as before.
	for _, name := range selfguard.Signals() {
		if name != selfguard.EnvClaudeCode {
			_ = os.Unsetenv(name)
		}
	}
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}
