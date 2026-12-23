package codex

import (
	"encoding/json"
	"path/filepath"

	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/install/hookset"
)

type command struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

type group struct {
	Matcher *string   `json:"matcher,omitempty"`
	Hooks   []command `json:"hooks"`
}

// sessionEndTimeout is the most seconds Codex gives a SessionEnd hook.
const sessionEndTimeout = 3

func entries() hookset.Set {
	return hookset.Set{Agent: Name, Events: Events(), Entry: entry, Commands: commands}
}

func entry(event, line string) (json.RawMessage, error) {
	g := group{Hooks: []command{{Type: "command", Command: line, Timeout: install.TimeoutFor(event)}}}
	switch event {
	case "SessionEnd":
		g.Hooks[0].Timeout = sessionEndTimeout
	case "PreToolUse", "PostToolUse":
		all := install.Matcher
		g.Matcher = &all
	}
	return json.MarshalIndent(g, "      ", "  ")
}

func commands(raw json.RawMessage) []string {
	var g group
	if json.Unmarshal(raw, &g) != nil {
		return nil
	}
	out := make([]string, 0, len(g.Hooks))
	for _, h := range g.Hooks {
		out = append(out, h.Command)
	}
	return out
}

// HooksConfig is the hook file an install writes where there was none. Codex
// runs a hook only once the person has approved it in /hooks, and asks again
// when its command changes.
func HooksConfig(spec install.Spec) ([]byte, error) {
	out, _, err := Apply(nil, spec)
	return out, err
}

// Apply is data, a hooks.json, with one entry of this install per event, and
// whether that changed it. Every other byte is kept.
func Apply(data []byte, spec install.Spec) ([]byte, bool, error) {
	return entries().ApplyTo(data, spec)
}

// Missing are the events data has no intact entry of this install for.
func Missing(data []byte, spec install.Spec) ([]string, error) {
	return entries().MissingFrom(data, spec)
}

// Remove is data without this install's entries, and how many there were.
func Remove(data []byte, spec install.Spec) ([]byte, int, error) {
	return entries().RemoveFrom(data, spec)
}

// UserPath is the hook file of every session of the person whose home directory
// is home; codexHome is the value of CODEX_HOME, "" when it is not set.
func UserPath(home, codexHome string) string {
	if codexHome != "" {
		return filepath.Join(codexHome, "hooks.json")
	}
	return filepath.Join(home, ".codex", "hooks.json")
}

// ProjectPath is the hook file of the sessions in the repository at repo.
func ProjectPath(repo string) string { return filepath.Join(repo, ".codex", "hooks.json") }
