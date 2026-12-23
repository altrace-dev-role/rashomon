package gemini

import (
	"encoding/json"
	"path/filepath"
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/install/hookset"
)

// owner is the key our hooks sit under. The agent's file has a key per tool, each
// an object of events, and runs them all.
const owner = "rashomon"

// hooksKey is where hookset looks for an agent's events. Ours are put there to be
// edited and taken back out.
const hooksKey = "hooks"

type command struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

type group struct {
	Matcher string    `json:"matcher"`
	Hooks   []command `json:"hooks"`
}

func entries() hookset.Set {
	return hookset.Set{Agent: Name, Events: Events(), Entry: entry, Commands: commands}
}

func entry(event, line string) (json.RawMessage, error) {
	c := command{Type: "command", Command: line, Timeout: install.TimeoutFor(event)}
	if event == "PreToolUse" || event == "PostToolUse" {
		return json.MarshalIndent(group{Matcher: install.Matcher, Hooks: []command{c}}, "      ", "  ")
	}
	return json.MarshalIndent(c, "      ", "  ")
}

func commands(raw json.RawMessage) []string {
	var e struct {
		command
		Hooks []command `json:"hooks"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return nil
	}
	out := []string{e.Command}
	for _, h := range e.Hooks {
		out = append(out, h.Command)
	}
	return out
}

// ours is our key's object as the hooks of a document of its own.
func ours(data []byte) (doc []byte, ok bool, err error) {
	v, ok, err := hookset.Member(data, owner)
	if err != nil || !ok {
		return nil, false, err
	}
	doc, err = hookset.SetMember(nil, hooksKey, v)
	return doc, true, err
}

// put is data with our key set to doc's hooks, or without the key when doc has
// none left.
func put(data, doc []byte) ([]byte, error) {
	v, ok, err := hookset.Member(doc, hooksKey)
	if err != nil {
		return nil, err
	}
	if !ok {
		return hookset.RemoveMember(data, owner)
	}
	return hookset.SetMember(data, owner, v)
}

// HooksConfig is the hook file an install writes where there was none.
func HooksConfig(spec install.Spec) ([]byte, error) {
	out, _, err := Apply(nil, spec)
	return out, err
}

// Apply is data, a hooks.json, with one entry of this install per event under our
// key, and whether that changed it. Every other byte is kept, a switch that
// turns our hooks off among them.
func Apply(data []byte, spec install.Spec) ([]byte, bool, error) {
	doc, _, err := ours(data)
	if err != nil {
		return nil, false, err
	}
	doc, changed, err := entries().ApplyTo(doc, spec)
	if err != nil || !changed {
		return data, false, err
	}
	out, err := put(data, doc)
	return out, err == nil, err
}

// Missing are the events data has no intact entry of this install for: every one
// when the person turned our hooks off, since none of them runs.
func Missing(data []byte, spec install.Spec) ([]string, error) {
	doc, ok, err := ours(data)
	if err != nil {
		return nil, err
	}
	if ok {
		v, _, err := hookset.Member(data, owner)
		if err != nil {
			return nil, err
		}
		on, found, err := hookset.Member(v, "enabled")
		if err != nil {
			return nil, err
		}
		if found && string(on) == "false" {
			return slices.Clone(Events()), nil
		}
	}
	return entries().MissingFrom(doc, spec)
}

// Remove is data without this install's entries, and how many there were. Our key
// goes with the last of them.
func Remove(data []byte, spec install.Spec) ([]byte, int, error) {
	doc, ok, err := ours(data)
	if err != nil || !ok {
		return data, 0, err
	}
	doc, n, err := entries().RemoveFrom(doc, spec)
	if err != nil || n == 0 {
		return data, 0, err
	}
	out, err := put(data, doc)
	return out, n, err
}

// UserPath is the hook file of every session of the person whose home directory
// is home.
func UserPath(home string) string { return filepath.Join(home, ".gemini", "config", "hooks.json") }

// ProjectPath is the hook file of the sessions in the repository at repo.
func ProjectPath(repo string) string { return filepath.Join(repo, ".agents", "hooks.json") }
