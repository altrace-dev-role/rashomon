package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/harness"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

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
// the session is one nobody watches, by the variable or by config.json, and
// with it claude -p's mirror counts as read. A session at a prompt carries
// neither, whatever is set, a surface that could not be read keeps its mirror
// closed, and a harness rashomon does not speak to gets nothing. Break: open
// the mirror on any surface, or read a config that does not parse as a yes.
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
		{"claude -p, the variable", harness.ClaudeCode, harness.SurfaceSDK, "", "1", "", true, true},
		{"claude -p, the config", harness.ClaudeCode, harness.SurfaceSDK, "", "", on, true, true},
		{"claude -p under CI, the variable", harness.ClaudeCode, harness.SurfaceSDK, "true", "1", "", true, true},
		{"claude -p, another value", harness.ClaudeCode, harness.SurfaceSDK, "", "true", "", false, false},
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
			t.Setenv(hook.EnvSteerHeadless, tc.env)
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
	for _, v := range []string{"", "1"} {
		e := newContinueEnv(t)
		t.Setenv("CI", "true")
		t.Setenv(hook.EnvSteerHeadless, v)
		e.edit("p1", "t1")
		e.stop("p1", "Done.", false)
		if len(e.routed) != 1 || e.routed[0].Attendance != steer.AttendanceUnattended || e.routed[0].Headless != (v == "1") {
			t.Errorf("%s=%q routed %+v, want one unattended call, headless %v", hook.EnvSteerHeadless, v, e.routed, v == "1")
		}
	}
}
