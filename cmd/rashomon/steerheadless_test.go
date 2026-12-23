package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/harness"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// headlessVar is the variable that once stood for steer_headless. Nothing reads
// it, and the rows that set it say so.
const headlessVar = "RASHOMON_STEER_HEADLESS"

// headlessRoot is a store root whose config.json holds body, or has none.
func headlessRoot(t *testing.T, body string) string {
	t.Helper()
	root := t.TempDir()
	if body != "" {
		if err := os.WriteFile(filepath.Join(root, store.FileConfig), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestHeadless_TheEnvReadsTheOptIn: the steer port carries the opt-in where
// the session is one nobody watches and config.json says so, and with it
// claude -p's mirror counts as read. RASHOMON_STEER_HEADLESS is no opt-in: a
// repository's committed settings can set a variable for every session opened
// in it. A session at a prompt carries neither, whatever is set, a surface
// that could not be read keeps its mirror closed, and a harness rashomon does
// not speak to gets nothing. Break: open the mirror on any surface, read a
// config that does not parse as a yes, or read the variable again.
func TestHeadless_TheEnvReadsTheOptIn(t *testing.T) {
	const on = `{"steer_headless":true}`
	for _, tc := range []struct {
		name             string
		id               harness.ID
		surface          harness.Surface
		ci, env, config  string
		headless, mirror bool
	}{
		{"claude -p, nothing set", harness.ClaudeCode, harness.SurfaceSDK, "", "", "", false, false},
		{"claude -p, the variable alone", harness.ClaudeCode, harness.SurfaceSDK, "", "1", "", false, false},
		{"claude -p, the config", harness.ClaudeCode, harness.SurfaceSDK, "", "", on, true, true},
		{"claude -p under CI, the variable alone", harness.ClaudeCode, harness.SurfaceSDK, "true", "1", "", false, false},
		{"claude -p under CI, the config", harness.ClaudeCode, harness.SurfaceSDK, "true", "", on, true, true},
		{"claude -p, the config says false", harness.ClaudeCode, harness.SurfaceSDK, "", "", `{"steer_headless":false}`, false, false},
		{"claude -p, a config that does not parse", harness.ClaudeCode, harness.SurfaceSDK, "", "", `{"steer_headless":true`, false, false},
		{"CI at a prompt, nothing set", harness.ClaudeCode, harness.SurfaceCLI, "true", "", "", false, true},
		{"CI at a prompt, the config", harness.ClaudeCode, harness.SurfaceCLI, "true", "", on, true, true},
		{"a session at a prompt, both", harness.ClaudeCode, harness.SurfaceCLI, "", "1", on, false, true},
		{"an unread surface under CI, both", harness.ClaudeCodePresumed, harness.SurfaceUnknown, "true", "1", on, true, false},
		{"another harness, both", harness.Codex, harness.SurfaceSDK, "", "1", on, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("CI", tc.ci)
			t.Setenv(headlessVar, tc.env)
			got := steerEnv(harness.Identity{ID: tc.id, Surface: tc.surface}, time.Unix(0, 0), headlessRoot(t, tc.config))
			if got.Headless != tc.headless || got.MirrorInBand != tc.mirror {
				t.Errorf("headless %v, mirror %v; want %v, %v", got.Headless, got.MirrorInBand, tc.headless, tc.mirror)
			}
		})
	}
}

// TestHeadless_TheStopIsRoutedUnderTheOptIn: under CI the Stop's continue is
// routed as unattended, and carries the opt-in only where the person gave it,
// so the router keeps or sends it. Break: build the Stop's context without
// the port's opt-in.
func TestHeadless_TheStopIsRoutedUnderTheOptIn(t *testing.T) {
	for _, on := range []bool{false, true} {
		e := newContinueEnv(t)
		t.Setenv("CI", "true")
		t.Setenv(headlessVar, "1")
		if on {
			if err := os.WriteFile(filepath.Join(e.root, store.FileConfig), []byte(`{"steer_headless":true}`), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		e.edit("p1", "t1")
		e.stop("p1", "Done.", false)
		if len(e.routed) != 1 || e.routed[0].Attendance != steer.AttendanceUnattended || e.routed[0].Headless != on {
			t.Errorf("steer_headless %v routed %+v, want one unattended call, headless %v", on, e.routed, on)
		}
	}
}
