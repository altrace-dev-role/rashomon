package wrap

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// Call is one command the journal holds.
type Call struct {
	Argv []string `json:"argv"`
	Dir  string   `json:"dir"`
	// Exit is nil when no status was written down: the call is no gate's, was
	// killed, or runs still.
	Exit *int  `json:"exit,omitempty"`
	At   int64 `json:"at"` // Unix milliseconds
	// Masked is true of a call read back from a saved run: its words have what
	// looks like a secret masked, and Broke is the binding command rules the
	// words that were run broke, which the masked ones may no longer show.
	Masked bool     `json:"masked,omitempty"`
	Broke  []string `json:"broke,omitempty"`
	seq    int64
}

// Journal is the commands run through the shims.
type Journal struct {
	Calls []Call `json:"calls,omitempty"`
	// Cut is true when some could not be read.
	Cut bool `json:"cut,omitempty"`
	// Missing are the programs a rule or a gate names that no shim stands for,
	// sorted.
	Missing []string `json:"missing,omitempty"`
}

// The bounds of a journal: one call, all calls' bytes, and their number.
const (
	maxCall     = 1 << 20
	maxJournal  = 64 << 20
	maxJournals = 20_000
)

// The folders of a run's own state: the shims, first on the run's PATH, and
// what they write down.
const (
	binDir  = "bin"
	callDir = "calls"
	callPre = "c."
	exitExt = ".exit"
)

// line is the call as a shell line that means exactly its words.
func (c Call) line() string {
	q := make([]string, len(c.Argv))
	for i, a := range c.Argv {
		q[i] = quote(a)
	}
	return strings.Join(q, " ")
}

// quote is s as one word of a POSIX shell.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// programs are the programs the binding command rules and the gates name, each
// with the words that make a call of it a gate's.
func (w *watch) programs() map[string][][]string {
	out := map[string][][]string{}
	if w.calls != nil {
		for _, d := range w.calls.Rules {
			if m := d.Rule.Command; m != nil && len(m.Argv) > 0 {
				out[m.Argv[0]] = slices.Clip(out[m.Argv[0]])
			}
		}
	}
	for _, d := range w.gates {
		for _, argv := range append([][]string{d.Gate.Argv}, d.Gate.Aliases...) {
			if len(argv) > 0 {
				out[argv[0]] = append(out[argv[0]], leading(argv[1:]))
			}
		}
	}
	return out
}

// leading is the words that say which of a program's commands a gate runs:
// those before the first path, pattern or flag, where a flag that opens the
// line (python's -m) is one of them.
func leading(args []string) []string {
	for i, a := range args {
		odd := strings.IndexFunc(a, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_:", r))
		})
		if a == "" || odd >= 0 || i > 0 && a[0] == '-' {
			return args[:i]
		}
	}
	return args
}

// writeShims puts a shim in dir for each program the run is watched for, and
// gives those it could not. list is the PATH the run would have had.
func (w *watch) writeShims(dir, list string) (missing []string, err error) {
	bin, calls := filepath.Join(dir, binDir), filepath.Join(dir, callDir)
	if err := errors.Join(os.Mkdir(bin, 0o700), os.Mkdir(calls, 0o700)); err != nil {
		return nil, err
	}
	mktemp := lookPath(list, "mktemp")
	for name, gates := range w.programs() {
		real := lookPath(list, name)
		if real == "" || mktemp == "" {
			missing = append(missing, name)
			continue
		}
		if err := os.WriteFile(filepath.Join(bin, name), []byte(shim(name, real, mktemp, calls, gates)), 0o700); err != nil {
			return nil, err
		}
	}
	slices.Sort(missing)
	return missing, nil
}

// lookPath is the program name runs by PATH list, "" with none. A relative
// folder in the list means another program in each folder a call is made from,
// so none is read.
func lookPath(list, name string) string {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		return ""
	}
	for _, d := range filepath.SplitList(list) {
		if !filepath.IsAbs(d) {
			continue
		}
		p := filepath.Join(d, name)
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

// shim is a program that writes a call down and becomes the real one. It
// replaces itself, so the process number, the signals sent to it and the
// terminal are the real program's. A gate's call is the exception: a status can
// only be read by a parent, so there the shim waits.
//
// When the call cannot be written down the program runs all the same. The
// variables have names no one exports, since an assignment to an exported name
// would reach the program.
func shim(name, real, mktemp, calls string, gates [][]string) string {
	var b strings.Builder
	b.WriteString("#!/bin/sh\n# Written by rashomon: notes this call, then runs the real program.\n")
	b.WriteString("_rashomon_call=$(" + quote(mktemp) + " " + quote(filepath.Join(calls, callPre+"XXXXXXXXXX")) + " 2>/dev/null) &&\n")
	b.WriteString("\t{ printf '%s\\0' \"$PWD\" " + quote(name) + " \"$@\" >\"$_rashomon_call\"; } 2>/dev/null\n")
	b.WriteString("_rashomon_wait=\n")
	for _, words := range gates {
		for i, a := range words {
			b.WriteString("[ \"${" + strconv.Itoa(i+1) + "-}\" = " + quote(a) + " ] && ")
		}
		b.WriteString("_rashomon_wait=1\n")
	}
	b.WriteString("[ -n \"$_rashomon_wait\" ] || exec " + quote(real) + " \"$@\"\n")
	b.WriteString(quote(real) + " \"$@\"\n")
	b.WriteString("_rashomon_wait=$?\n")
	b.WriteString("[ -z \"$_rashomon_call\" ] || { echo \"$_rashomon_wait\" >\"$_rashomon_call" + exitExt + "\"; } 2>/dev/null\n")
	b.WriteString("exit \"$_rashomon_wait\"\n")
	return b.String()
}

// readJournal is what the shims in dir wrote down, in the order the calls were
// made. The files were written beside an agent, so what is not a whole record is
// left out and said to be.
func readJournal(dir string, missing []string) *Journal {
	j := &Journal{Missing: missing}
	calls := filepath.Join(dir, callDir)
	es, err := os.ReadDir(calls)
	j.Cut = err != nil || len(es) > 2*maxJournals
	type named struct {
		Call
		name string
	}
	var got []named
	left := int64(maxJournal)
	for _, e := range es[:min(len(es), 2*maxJournals)] {
		n := e.Name()
		if !strings.HasPrefix(n, callPre) || strings.HasSuffix(n, exitExt) {
			continue
		}
		c, size, ok := readCall(filepath.Join(calls, n), min(left, maxCall))
		if !ok {
			j.Cut = true
			continue
		}
		left -= size
		got = append(got, named{c, n})
	}
	slices.SortFunc(got, func(a, b named) int { return cmp.Or(cmp.Compare(a.At, b.At), strings.Compare(a.name, b.name)) })
	for _, c := range got {
		j.Calls = append(j.Calls, c.Call)
	}
	return j
}

// readCall is one record: the folder and the words, each ended by a NUL.
func readCall(p string, most int64) (c Call, size int64, ok bool) {
	fi, err := os.Lstat(p)
	if err != nil {
		return Call{}, 0, false
	}
	b, err := regfile.ReadNoLink(p, most)
	if err != nil {
		return Call{}, 0, false
	}
	text, whole := strings.CutSuffix(string(b), "\x00")
	words := strings.Split(text, "\x00")
	if !whole || len(words) < 2 {
		return Call{}, 0, false
	}
	c = Call{Dir: words[0], Argv: words[1:], At: fi.ModTime().UnixMilli()}
	if b, err := regfile.ReadNoLink(p+exitExt, 16); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
			c.Exit = &n
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Call{}, 0, false
	}
	return c, int64(len(b)), true
}
