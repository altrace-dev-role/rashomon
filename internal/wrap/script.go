package wrap

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// ErrHook reports a git hook this package cannot add to or take from.
var ErrHook = errors.New("wrap: git hook")

// WrapperScript is a shell script that runs its arguments as a command between
// the two readings, where exe is this program. It is how a run is observed when
// the caller may start no process (H-17). It ends with the command's own
// status, and its own words go to stderr, so it can stand where the command
// did. A run that cannot be observed is run all the same.
//
// It calls exe three times:
//
//	wrap begin                             prints the run's folder, a blank and
//	                                       its seal (Begin, Save, Seal)
//	wrap settle --dir D --seal S --exit N  CheckSeal, Settle, WriteGates, Save
//	wrap end --dir D                       ReadGates, Finish, Close
//
// The seal is kept in the script's own memory, which the command cannot write:
// the folder it can, and a state it rewrote there would have its own words run
// as a gate. begin that fails must remove the folder it made, and end must remove it
// whether or not the report was made. The script removes it too, however it
// ends, since what the shims wrote down there is the commands as they were run.
//
// The gates run, and the report is made, only when settle ended well: after one
// that failed, a gates.sh in the folder may be the watched command's, and so
// may the state a report would be read from.
//
// A hangup or a termination sent to the script alone ends it once the command
// it is waiting for has ended, with the signal's own status and no report.
func WrapperScript(exe string) string {
	exe = quote(exe)
	return `#!/bin/sh
# Written by rashomon: runs a command between two readings of the project.
if [ "$#" -eq 0 ]; then
	echo "usage: $0 command [argument ...]" >&2
	exit 2
fi
_rashomon_dir=$(` + exe + ` wrap begin </dev/null) || _rashomon_dir=
if [ -z "$_rashomon_dir" ]; then
	echo "rashomon: this run is not observed" >&2
	exec "$@"
fi
# The folder and then the seal of what is in it, which holds no blank.
_rashomon_seal=${_rashomon_dir##* }
_rashomon_dir=${_rashomon_dir% *}
trap 'rm -rf "$_rashomon_dir"' EXIT
trap 'exit 129' HUP
trap 'exit 143' TERM
# An interrupt ends the command and not this script, which has yet to report.
trap : INT
( PATH="$_rashomon_dir/` + binDir + `${PATH:+:$PATH}"; export PATH; exec "$@" )
_rashomon_exit=$?
if ` + exe + ` wrap settle --dir "$_rashomon_dir" --seal "$_rashomon_seal" --exit "$_rashomon_exit" </dev/null >&2; then
	[ ! -f "$_rashomon_dir/` + gatesFile + `" ] || /bin/sh "$_rashomon_dir/` + gatesFile + `"
	` + exe + ` wrap end --dir "$_rashomon_dir" </dev/null >&2
fi
exit "$_rashomon_exit"
`
}

// The script that runs the gates, and the files it leaves for each.
const (
	gatesFile = "gates.sh"
	gatePre   = "gate."
	outExt    = ".out"
	maxOutput = 8 << 20
)

// WriteGates writes the script that runs the gates Settle gave, for a caller
// that may start none. With none to run there is no script, and one that is
// there is not ours.
//
// What a gate leaves goes by a name anyone can tell beforehand, in a folder the
// watched command could write to. Whatever is there is removed before each
// gate: a shell would wait on a pipe put there, and write through a link.
func (r *Run) WriteGates() error {
	if r.s.After == nil {
		return fmt.Errorf("%w: the run has not settled", ErrOrder)
	}
	if len(r.s.Due) == 0 {
		if err := os.Remove(filepath.Join(r.s.Dir, gatesFile)); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	var b strings.Builder
	b.WriteString("#!/bin/sh\n# Written by rashomon: runs the gates this change asks for.\nPATH=" + quote(r.s.Options.Path) + "\nexport PATH\n")
	for i, p := range r.s.Due {
		file := r.gateFile(i)
		b.WriteString("rm -f " + quote(file+outExt) + " " + quote(file+exitExt) + "\n")
		b.WriteString("( cd " + quote(p.Dir) + " || exit " + strconv.Itoa(exitNotFound) + "; exec " + Call{Argv: p.Argv}.line() + " ) </dev/null >" + quote(file+outExt) + " 2>&1\n")
		b.WriteString("echo \"$?\" >" + quote(file+exitExt) + "\n")
	}
	return r.write(gatesFile, b.String())
}

// gateFile is the path of the i-th gate's files, less their endings.
func (r *Run) gateFile(i int) string { return filepath.Join(r.s.Dir, gatePre+strconv.Itoa(i)) }

// ReadGates is how the gates of WriteGates's script ended. One with no status
// was not run to its end, which is not a failure.
func (r *Run) ReadGates() []GateRun {
	var out []GateRun
	for i, p := range r.s.Due {
		g, file := GateRun{Gate: p.Gate}, r.gateFile(i)
		b, err := regfile.ReadNoLink(file+exitExt, 16)
		n, bad := strconv.Atoi(strings.TrimSpace(string(b)))
		if err = errors.Join(err, bad); err != nil {
			g.Err = "no exit status: " + err.Error()
			out = append(out, g)
			continue
		}
		g.Ended.Exit = &n
		if b, err := regfile.ReadNoLink(file+outExt, maxOutput); err == nil {
			// Not nil, which would say the output was not kept.
			g.Ended.Output = append([]byte{}, b...)
		}
		out = append(out, g)
	}
	return out
}

// The lines our part of a hook is between.
const (
	hookOpen  = "# >>> rashomon wrap >>>"
	hookClose = "# <<< rashomon wrap <<<"
	hookShell = "#!/bin/sh\n"
)

// AddPreCommit is the text of a pre-commit hook with the staged change checked
// by exe first (wrap pre-commit), "" being no hook yet. Ours goes before the
// person's own lines, since a hook often ends by becoming another program, and
// takes the place of an older one of ours, so adding twice is adding once.
//
// The check only watches unless enforce is set. Then exit status 1, a broken
// rule, stops the commit; every other status, a crash among them, does not.
// The check is told that it stops commits (EnforceVar), and then ends with 1
// for a staged change it could not read as well.
//
// A pipe keeps the status of its last command alone, so a git that failed
// says so with one more byte (diffFailed), which makes what it printed a
// change that does not read. A diff that failed would else be no change, or
// half of one, with no rule broken.
//
// A hook in another language, or one whose first line does not say, is refused
// with ErrHook and given back as it was.
func AddPreCommit(hook, exe string, enforce bool) (string, error) {
	rest, _, err := cutOurs(hook)
	if err != nil {
		return hook, err
	}
	if rest == "" {
		rest = hookShell
	}
	first, body, _ := strings.Cut(rest, "\n")
	if !shellLine(first) {
		return hook, fmt.Errorf("%w: its first line names no shell: %q", ErrHook, first)
	}
	told, after := "", "|| :"
	if enforce {
		told, after = EnforceVar+"=1 ", "|| [ $? -ne 1 ] || exit 1"
	}
	diff := "{ git " + strings.Join(StagedDiff(), " ") + " || printf " + diffFailed + "; }"
	return first + "\n" + hookOpen + "\n" + diff + " | " + told + quote(exe) + " wrap pre-commit >&2 " + after + "\n" + hookClose + "\n" + body, nil
}

// RemovePreCommit is a hook without what AddPreCommit put in, "" when nothing
// else is in it and the file can go.
func RemovePreCommit(hook string) (string, error) {
	rest, had, err := cutOurs(hook)
	if err != nil {
		return hook, err
	}
	if had && rest == hookShell {
		return "", nil
	}
	return rest, nil
}

// cutOurs is hook without our lines, and whether it had them. Lines that are
// not one whole part are an error: what is between them may be the person's.
func cutOurs(hook string) (rest string, had bool, err error) {
	from, to := -1, -1
	pos := 0
	for l := range strings.Lines(hook) {
		switch strings.TrimRight(l, "\r\n") {
		case hookOpen:
			if from >= 0 {
				return hook, false, fmt.Errorf("%w: it has our first line twice", ErrHook)
			}
			from = pos
		case hookClose:
			if from < 0 || to >= 0 {
				return hook, false, fmt.Errorf("%w: it has our last line with no first", ErrHook)
			}
			to = pos + len(l)
		}
		pos += len(l)
	}
	switch {
	case from < 0:
		return hook, false, nil
	case to < 0:
		return hook, false, fmt.Errorf("%w: it has our first line and not our last", ErrHook)
	}
	return hook[:from] + hook[to:], true, nil
}

// shellLine reports whether a script's first line names a shell that reads what
// AddPreCommit writes.
func shellLine(first string) bool {
	line, ok := strings.CutPrefix(first, "#!")
	words := strings.Fields(line)
	if !ok || len(words) == 0 {
		return false
	}
	name := path.Base(words[0])
	if name == "env" {
		name = ""
		for _, w := range words[1:] {
			if !strings.HasPrefix(w, "-") && !strings.Contains(w, "=") {
				name = path.Base(w)
				break
			}
		}
	}
	switch name {
	case "sh", "bash", "dash", "ash", "ksh", "mksh", "zsh":
		return true
	}
	return false
}
