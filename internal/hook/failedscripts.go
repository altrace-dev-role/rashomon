package hook

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// A run's failed scripts: for each failed command line, by its keyed digest,
// the project file it ran. The record holds a line's program and digest and
// not its words, so `python3 scripts/check.py` is recorded as python3; the
// name is taken here, while the call's input is in memory, so a later note can
// say which script failed. Every function is best effort: a hook never fails
// for a name it could not keep.

// The bounds of the file: lines kept, bytes read or written, and the longest
// command line read for a script's name.
const (
	maxFailedScripts      = 64
	maxFailedScriptsBytes = 16 << 10
	maxScriptLineBytes    = 8 << 10
)

// failedScript is one entry, as the file holds it: oldest first.
type failedScript struct {
	Digest string `json:"digest"`
	Path   string `json:"path"`
}

// ReadFailedScripts is the session's scripts by command digest. The file is
// read as untrusted bytes: one that is missing, over its bound or malformed is
// empty, and an entry whose path is no project-relative path is dropped.
func ReadFailedScripts(storeRoot, sessionID string) map[string]string {
	out := map[string]string{}
	for _, e := range readFailedScripts(storeRoot, sessionID) {
		out[e.Digest] = e.Path
	}
	return out
}

func readFailedScripts(storeRoot, sessionID string) []failedScript {
	b, err := store.ReadFailedScripts(storeRoot, sessionID, maxFailedScriptsBytes)
	if err != nil {
		return nil
	}
	var all []failedScript
	if json.Unmarshal(b, &all) != nil {
		return nil
	}
	kept := all[:0]
	for _, e := range all {
		if e.Digest != "" && slot.Path(e.Path).Validate() == nil {
			kept = append(kept, e)
		}
	}
	return kept
}

// RecordFailedScript keeps rel as the script the line digest ran. The newest
// entries stay when a bound is met. An error leaves the file as it was; two
// hooks that write at once keep one of the two names.
func RecordFailedScript(storeRoot, sessionID, digest, rel string) {
	if digest == "" || slot.Path(rel).Validate() != nil {
		return
	}
	entries := readFailedScripts(storeRoot, sessionID)
	for i, e := range entries {
		if e.Digest != digest {
			continue
		}
		if e.Path == rel {
			return
		}
		entries = append(entries[:i], entries[i+1:]...)
		break
	}
	entries = append(entries, failedScript{Digest: digest, Path: rel})
	entries = entries[max(0, len(entries)-maxFailedScripts):]
	for len(entries) > 0 {
		b, err := json.Marshal(entries)
		if err != nil {
			return
		}
		if len(b) <= maxFailedScriptsBytes {
			_ = store.WriteFailedScripts(storeRoot, sessionID, b)
			return
		}
		entries = entries[1:]
	}
}

// scriptOf is the project file a Bash call's line runs, relative to the
// project of cwd with slashes, "" where none is named. The line is one command
// after any leading cd steps: where it holds two, which of them failed is not
// known. The words asked are the ones that may name a script
// (shape.ScriptWords), and the first that is a regular file inside the project
// is it.
func scriptOf(toolName string, toolInput json.RawMessage, cwd string) string {
	line, ok := shape.CommandLine(toolName, toolInput, maxScriptLineBytes)
	if !ok {
		return ""
	}
	cmds, ok := shape.Commands(line)
	if !ok {
		return ""
	}
	dir := baseline.Resolve(cwd)
	root := baseline.KeyOf(dir)
	for len(cmds) > 1 && len(cmds[0].Words) > 0 && cmds[0].Words[0] == "cd" {
		c := cmds[0]
		if len(c.Words) != 2 || c.Expands[1] || strings.HasPrefix(c.Words[1], "-") || strings.HasPrefix(c.Words[1], "~") {
			return ""
		}
		dir, cmds = joined(dir, c.Words[1]), cmds[1:]
	}
	if root == "" || len(cmds) != 1 {
		return ""
	}
	for _, w := range shape.ScriptWords(cmds[0]) {
		if rel := projectFile(root, joined(dir, w)); rel != "" {
			return rel
		}
	}
	return ""
}

// joined is p from dir, or p itself where it is absolute.
func joined(dir, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(dir, p)
}

// projectFile is path relative to root, with slashes, when it is a regular
// file strictly inside root once every symlink is resolved, and a name a note
// may hold; else "".
func projectFile(root, path string) string {
	file, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() || !baseline.Encloses(root, file) {
		return ""
	}
	rel, err := filepath.Rel(root, file)
	if err != nil {
		return ""
	}
	if rel = filepath.ToSlash(rel); slot.Path(rel).Validate() != nil {
		return ""
	}
	return rel
}
