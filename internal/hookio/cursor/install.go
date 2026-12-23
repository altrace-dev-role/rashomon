package cursor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/install/hookset"
)

// ErrVersion reports a hook file of a version whose entries this adapter does
// not know how to write.
var ErrVersion = errors.New("cursor: hooks.json is not version 1")

const versionKey, version = "version", "1"

type hook struct {
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
	Matcher string `json:"matcher,omitempty"`
}

func entries() hookset.Set {
	return hookset.Set{Agent: Name, Events: Events(), Entry: entry, Commands: commands}
}

// matcher leaves one hook to report each call. A command, a read and an external
// tool are declared by the hook of their own kind and an edit lands in
// afterFileEdit, so the generic hooks take only the tools that have none. A
// read's landing is not taken: its output is the file.
func matcher(event string) string {
	switch event {
	case "preToolUse":
		return "^(Write|StrReplace|EditNotebook|Delete|Task)$"
	case "postToolUse":
		return "^(Shell|Delete|Task|MCP:.*)$"
	}
	return ""
}

func entry(event, line string) (json.RawMessage, error) {
	h := hook{Command: line, Timeout: install.Timeout, Matcher: matcher(event)}
	if event == "stop" || event == "beforeSubmitPrompt" {
		h.Timeout = install.RecapTimeout
	}
	return json.MarshalIndent(h, "      ", "  ")
}

func commands(raw json.RawMessage) []string {
	var h hook
	if json.Unmarshal(raw, &h) != nil {
		return nil
	}
	return []string{h.Command}
}

// HooksConfig is the hook file an install writes where there was none.
func HooksConfig(spec install.Spec) ([]byte, error) {
	out, _, err := Apply(nil, spec)
	return out, err
}

// Apply is data, a hooks.json, with one entry of this install per event and the
// version Cursor requires, and whether that changed it. Every other byte is
// kept. A file of another version is ErrVersion.
func Apply(data []byte, spec install.Spec) ([]byte, bool, error) {
	v, ok, err := hookset.Member(data, versionKey)
	if err != nil {
		return nil, false, err
	}
	if ok && !bytes.Equal(v, []byte(version)) {
		return nil, false, fmt.Errorf("%w: it says %s", ErrVersion, v)
	}
	if !ok {
		if data, err = hookset.SetMember(data, versionKey, json.RawMessage(version)); err != nil {
			return nil, false, err
		}
	}
	out, changed, err := entries().ApplyTo(data, spec)
	return out, changed || !ok, err
}

// Missing are the events data has no intact entry of this install for.
func Missing(data []byte, spec install.Spec) ([]string, error) {
	return entries().MissingFrom(data, spec)
}

// Remove is data without this install's entries, and how many there were. The
// version stays: whoever wrote it, the file needs it.
func Remove(data []byte, spec install.Spec) ([]byte, int, error) {
	return entries().RemoveFrom(data, spec)
}

// UserPath is the hook file of every session of the person whose home directory
// is home.
func UserPath(home string) string { return filepath.Join(home, ".cursor", "hooks.json") }

// ProjectPath is the hook file of the sessions in the repository at repo.
func ProjectPath(repo string) string { return filepath.Join(repo, ".cursor", "hooks.json") }
