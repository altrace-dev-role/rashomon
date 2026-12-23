package main

import (
	"fmt"
	"os"
	"testing"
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
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}
