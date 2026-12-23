package verify

import (
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// blindShell reports a shell call that names no written path and may have
// written one. may_write alone does not say so: it reads the words around a
// line's program and never the program itself (shape's mayWrite), so `python
// gen.py` and `rm *.go` carry it false. What says it is the list of targets:
//   - withheld, for want of consent or over a cap: the line named a file, so
//     `rm a.go` at record scope v4 is a write;
//   - not complete, on a line whose program writes by its class, or runs
//     something the record cannot see into (execute) and is not on readOnly.
//
// A gate run is no write here: a runner's own output is what its gate reads,
// and a line with a write past the runner is after_run's to place. The other
// classes are left to may_write, since the record cannot tell `git status`
// from `git checkout`, `npm ls` from `npm ci`, or a network read from a
// download, and each is run far more often to look than to write. A record
// before written_paths_complete says nothing by leaving it out.
func blindShell(d *store.Declaration) bool {
	switch {
	case d.ToolName != "Bash":
		return false
	case d.Shape.MayWrite || d.WrittenPathsWithheld != nil:
		return true
	case d.WrittenPathsComplete == nil || *d.WrittenPathsComplete:
		return false
	case shape.GateRun(d.Shape.RunnerDigest, d.Shape.StatusMasked, d.Shape.VerbClass):
		return false
	case d.Shape.VerbClass == shape.VerbWrite:
		return true
	}
	return d.Shape.VerbClass == shape.VerbExecute && d.Shape.Program != nil && !slices.Contains(readOnly, *d.Shape.Program)
}

// readOnly are the programs of class execute that write no file of their own:
// the shell's own words, and tools that print what they read. A redirect on
// such a line sets may_write, which is read first. A program not here is taken
// to write, the safe side of a word nobody listed.
var readOnly = []string{
	"echo", "printf", "date", "sleep", "true", "false", "test", "[", ":", "wait", "exit",
	"which", "type", "command", "env", "printenv", "export", "set", "unset", "cd", "pushd", "popd",
	"sort", "uniq", "cut", "tr", "awk", "sed", "jq", "yq", "seq", "expr", "cmp", "comm", "column", "nl", "od", "xxd",
	"basename", "dirname", "readlink", "du", "df", "shasum", "sha256sum", "md5", "md5sum",
	"ps", "pgrep", "kill", "pkill", "lsof", "uname", "whoami", "id", "hostname", "uptime",
}
