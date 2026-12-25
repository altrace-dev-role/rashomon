package wrap

import (
	"errors"
	"fmt"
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
//	wrap begin --seal                      prints the run's folder, a blank and
//	                                       its seal (Begin, Save, Seal)
//	wrap settle --dir D --seal S --exit N  CheckSeal, Settle, Save, and prints
//	                                       the new seal on a line of its own and
//	                                       then the gates' script (GateScript)
//	wrap end --dir D --seal S              CheckSeal, ReadGates, Finish, Close
//
// The folder is the command's to write to, and what it started may outlive it.
// So nothing that is run, and nothing a report is made from, is taken from the
// folder on its own word: the seal of the state and the text of the gates are
// kept in the script's own memory, which the command cannot write. What is left
// there for a process that outlives the command is the files a gate leaves
// (gateFile), which say how that gate ended and are never run.
//
// begin that fails must remove the folder it made, and end must remove it
// whether or not the report was made. The script removes it too, however it
// ends, since what the shims wrote down there is the commands as they were run.
//
// The gates run, and the report is made, only when settle ended well.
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
_rashomon_dir=$(` + exe + ` wrap begin --seal </dev/null) || _rashomon_dir=
if [ -z "$_rashomon_dir" ]; then
	echo "rashomon: this run is not observed" >&2
	exec "$@"
fi
# The folder and then the seal of what is in it, which holds no blank.
_rashomon_seal=${_rashomon_dir##* }
_rashomon_dir=${_rashomon_dir% *}
_rashomon_line='
'
trap 'rm -rf "$_rashomon_dir"' EXIT
trap 'exit 129' HUP
trap 'exit 143' TERM
# An interrupt ends the command and not this script, which has yet to report.
trap : INT
( PATH="$_rashomon_dir/` + binDir + `${PATH:+:$PATH}"; export PATH; exec "$@" )
_rashomon_exit=$?
# The new seal is the first line, and what follows it is the gates to run.
if _rashomon_gates=$(` + exe + ` wrap settle --dir "$_rashomon_dir" --seal "$_rashomon_seal" --exit "$_rashomon_exit" </dev/null); then
	_rashomon_seal=${_rashomon_gates%%"$_rashomon_line"*}
	_rashomon_gates=${_rashomon_gates#"$_rashomon_seal"}
	[ -z "$_rashomon_gates" ] || /bin/sh -c "$_rashomon_gates" >&2
	` + exe + ` wrap end --dir "$_rashomon_dir" --seal "$_rashomon_seal" </dev/null >&2
fi
exit "$_rashomon_exit"
`
}

// The files the gates' script leaves for each gate.
const (
	gatePre   = "gate."
	outExt    = ".out"
	maxOutput = 8 << 20
)

// GateScript is the script that runs the gates Settle gave, for a caller that
// may start none, "" with none to run. It is the caller's to keep and to run
// (sh -c): in the run's folder it would be the watched command's to replace.
//
// What a gate leaves goes by a name anyone can tell beforehand, in a folder the
// watched command could write to. Whatever is there is removed before each
// gate, a folder too: a shell would wait on a pipe put there, write through a
// link, and start no gate whose output it cannot write. A gate whose files
// cannot be cleared away is not run, and has no exit status.
func (r *Run) GateScript() (string, error) {
	if r.s.After == nil {
		return "", fmt.Errorf("%w: the run has not settled", ErrOrder)
	}
	if len(r.s.Due) == 0 {
		return "", nil
	}
	var b strings.Builder
	b.WriteString("# Written by rashomon: runs the gates this change asks for.\nPATH=" + quote(r.s.Options.Path) + "\nexport PATH\n")
	for i, p := range r.s.Due {
		file := r.gateFile(i)
		out, exit := quote(file+outExt), quote(file+exitExt)
		b.WriteString("rm -rf " + out + " " + exit + " && {\n")
		b.WriteString("( cd " + quote(p.Dir) + " || exit " + strconv.Itoa(exitNotFound) + "; exec " + Call{Argv: p.Argv}.line() + " ) </dev/null >" + out + " 2>&1\n")
		b.WriteString("echo \"$?\" >" + exit + "\n}\n")
	}
	return b.String(), nil
}

// gateFile is the path of the i-th gate's files, less their endings.
func (r *Run) gateFile(i int) string { return filepath.Join(r.s.Dir, gatePre+strconv.Itoa(i)) }

// ReadGates is how the gates of GateScript's script ended. One with no status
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
