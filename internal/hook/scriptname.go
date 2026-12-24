package hook

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// scriptNamed is the project's own script a Bash call runs, relative to root
// where cwd is under it: `python3 scripts/check.py`, `./scripts/check.sh -v`.
// It is read from the call's input in memory, for the one note about the call,
// and nothing keeps it. "" where the line runs two scripts or changes its
// directory first, since the note could then name the wrong one, and where the
// word is no regular file under cwd.
func scriptNamed(tool string, input json.RawMessage, cwd, root string) string {
	line, ok := shape.CommandLine(tool, input, store.MaxCommandBytes)
	if !ok || cwd == "" {
		return ""
	}
	cmds, ok := shape.Commands(line)
	if !ok {
		return ""
	}
	found := ""
	for _, c := range cmds {
		switch c.Words[0] {
		case "cd", "pushd", "popd":
			return ""
		}
		word := scriptWord(c)
		if word == "" || !filepath.IsLocal(word) {
			continue
		}
		file := filepath.Join(cwd, word)
		if fi, err := os.Lstat(file); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		if found != "" && found != file {
			return ""
		}
		found = file
	}
	if found == "" {
		return ""
	}
	if root == "" {
		root = cwd
	}
	rel, err := filepath.Rel(root, found)
	if err != nil || !filepath.IsLocal(rel) {
		return ""
	}
	return filepath.ToSlash(rel)
}

// scriptWord is the word of c that names a script by a path: the program
// itself, or the word right after an interpreter. An interpreter's option
// ends the search, since `python3 -m x` and `sh -c x` run no file.
func scriptWord(c shape.Command) string {
	at := 0
	if !strings.Contains(c.Words[0], "/") {
		if !interpreter(c.Words[0]) || len(c.Words) < 2 {
			return ""
		}
		at = 1
	}
	if at < len(c.Expands) && c.Expands[at] || strings.HasPrefix(c.Words[at], "-") {
		return ""
	}
	return c.Words[at]
}

// interpreter reports a program that runs the file its first word names.
func interpreter(program string) bool {
	switch program {
	case "bash", "sh", "zsh":
		return true
	}
	return shape.PythonProgram(program)
}
