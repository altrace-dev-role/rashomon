package wrap

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// fakeTool is a program that says what it was given: its words one to a line
// between bars, its input, its folder and its process, then the status its
// STATUS variable names.
const fakeTool = `#!/bin/sh
printf '<%s>' "$@"
printf '|%s|%s|%s' "$(cat)" "$PWD" "$$"
exit "${STATUS:-0}"
`

// shimmed is a state folder whose shims stand for tool, a gate's program and a
// forbidden one, with the PATH a run gets.
func shimmed(t *testing.T) (dir, list, tool string) {
	t.Helper()
	dir, bin := t.TempDir(), filepath.Join(t.TempDir(), "it's here")
	tool = filepath.Join(bin, "tool")
	put(t, bin, "tool", fakeTool)
	must(t, os.Chmod(tool, 0o755))
	sp := compiled(declared("no", spec.ForbidCommand, func(r *spec.Rule) { r.Command = &spec.CommandMatch{Argv: []string{"tool", "drop"}} }))
	sp.Gates = []spec.Declared{gateOf("unit", func(g *spec.Gate) { g.Argv = []string{"tool", "test", "./..."} })}
	list = bin + ":" + os.Getenv("PATH")
	missing, err := newWatch(Options{Spec: sp}, "").writeShims(dir, list)
	if err != nil || missing != nil {
		t.Fatalf("missing %q, %v", missing, err)
	}
	return dir, filepath.Join(dir, "bin") + ":" + list, tool
}

// run runs argv under PATH list and gives its output, process and status.
func run(t *testing.T, list, in, status string, argv ...string) (out string, pid, exit int) {
	t.Helper()
	c := exec.Command(argv[0], argv[1:]...)
	c.Dir, c.Env, c.Stdin = t.TempDir(), []string{"PATH=" + list, "STATUS=" + status}, strings.NewReader(in)
	b, err := c.CombinedOutput()
	if x := (*exec.ExitError)(nil); err != nil && !errors.As(err, &x) {
		t.Fatal(err)
	}
	return string(b), c.Process.Pid, c.ProcessState.ExitCode()
}

// A shim writes a call down and changes nothing of it. The shells differ in
// what they build in, so each one here runs it.
func TestShim_WritesDownACallAndChangesNothing(t *testing.T) {
	for _, sh := range []string{"/bin/sh", "/bin/dash", "/bin/bash"} {
		if _, err := os.Stat(sh); err != nil {
			continue
		}
		for _, c := range []struct {
			name, status string
			argv         []string
			exit         *int
		}{
			{"a gate's words", "3", []string{"test", "./one", "a b", "it's", "", "two\nlines", "$HOME", `\0`}, num(3)},
			{"a gate that passed", "0", []string{"test"}, num(0)},
			{"other words", "4", []string{"serve", "test", "a b"}, nil},
			{"no words", "0", nil, nil},
		} {
			dir, list, tool := shimmed(t)
			direct, _, _ := run(t, list, "in\nput", c.status, append([]string{tool}, c.argv...)...)
			out, pid, exit := run(t, list, "in\nput", c.status, append([]string{sh, filepath.Join(dir, "bin", "tool")}, c.argv...)...)
			said := func(s string) string { return s[:strings.Index(s, "|")+len("|in\nput|")] }
			if said(out) != said(direct) || strconv.Itoa(exit) != c.status {
				t.Errorf("%s, %s: %q status %d, and without the shim %q status %s", sh, c.name, out, exit, direct, c.status)
			}
			// A program told to stop by its process's number must be the one
			// that has it, so a call that is no gate's keeps the number.
			if own := strings.HasSuffix(out, "|"+strconv.Itoa(pid)); own != (c.exit == nil) {
				t.Errorf("%s, %s: ran as the process that was started: %v", sh, c.name, own)
			}
			j := readJournal(dir, nil)
			if j.Cut || len(j.Calls) != 1 {
				t.Fatalf("%s, %s: journal %+v", sh, c.name, j)
			}
			got := j.Calls[0]
			if !reflect.DeepEqual(got.Argv, append([]string{"tool"}, c.argv...)) || !reflect.DeepEqual(got.Exit, c.exit) {
				t.Errorf("%s, %s: wrote down %q, status %v", sh, c.name, got.Argv, got.Exit)
			}
			if !filepath.IsAbs(got.Dir) || time.Since(time.UnixMilli(got.At)).Abs() > time.Minute {
				t.Errorf("%s, %s: in %q at %d", sh, c.name, got.Dir, got.At)
			}
		}
	}
}

// The journal is this package's own business: when it cannot be written, the
// person's command runs all the same.
func TestShim_RunsWithNoJournal(t *testing.T) {
	dir, list, _ := shimmed(t)
	must(t, os.RemoveAll(filepath.Join(dir, "calls")))
	for _, word := range []string{"test", "serve"} {
		out, _, exit := run(t, list, "", "5", filepath.Join(dir, "bin", "tool"), word)
		if !strings.HasPrefix(out, "<"+word+">|") || exit != 5 {
			t.Errorf("%s: %q, status %d", word, out, exit)
		}
	}
	if j := readJournal(dir, nil); !j.Cut {
		t.Error("a journal that is gone reads as whole")
	}
}

// An assignment to a name the caller exported reaches the program, so a shim
// that used one would change what it watches.
func TestShim_LeavesTheEnvironmentAlone(t *testing.T) {
	dir, list, tool := shimmed(t)
	put(t, filepath.Dir(tool), "tool", "#!/bin/sh\nenv | grep -v -e '^_=' -e '^SHLVL=' -e '^PWD=' | sort\n")
	names := "PATH=" + list
	for _, n := range strings.Fields("a b c d e f g h i j k l m n o p q r s t u v w x y z real name exit call wait status calls dir IFS HOME TMPDIR") {
		names += "\n" + n + "=kept"
	}
	env := strings.Split(names, "\n")
	for _, word := range []string{"test", "serve"} {
		said := func(p string) string {
			c := exec.Command(p, word)
			c.Env = env
			b, err := c.CombinedOutput()
			must(t, err)
			return string(b)
		}
		if got, want := said(filepath.Join(dir, "bin", "tool")), said(tool); got != want || !strings.Contains(got, "s=kept") {
			t.Errorf("%s: with the shim\n%s\nwithout\n%s", word, got, want)
		}
	}
}

func TestShim_Programs(t *testing.T) {
	bin, dir := t.TempDir(), t.TempDir()
	for _, n := range []string{"git", "make", "pest"} {
		put(t, bin, n, "#!/bin/sh\n")
		must(t, os.Chmod(filepath.Join(bin, n), 0o755))
	}
	put(t, bin, "notes", "not a program")
	must(t, os.Mkdir(filepath.Join(bin, "folder"), 0o755))
	forbid := func(id string, src int, argv ...string) spec.DeclaredRule {
		d := declared(id, spec.ForbidCommand, func(r *spec.Rule) { r.Command = &spec.CommandMatch{Argv: argv} })
		d.Source = src
		return d
	}
	sp := compiled(forbid("a", 0, "git", "push"), forbid("b", 0, "./deploy.sh"), forbid("c", 0, "notes"), forbid("d", 0, "folder"),
		forbid("e", 0, "absent"), forbid("f", 1, "make"), forbid("g", 0), forbid("h", 0, "git", "reset"))
	sp.Gates = []spec.Declared{gateOf("t", func(g *spec.Gate) { g.Argv, g.Aliases = []string{"pest"}, [][]string{{"npx", "pest"}} })}
	missing, err := newWatch(Options{Spec: sp}, "").writeShims(dir, "relative:"+bin+":"+os.Getenv("PATH"))
	must(t, err)
	if want := []string{"./deploy.sh", "absent", "folder", "notes"}; !reflect.DeepEqual(without(missing, "npx"), want) {
		t.Errorf("missing = %q, want %q", missing, want)
	}
	es, err := os.ReadDir(filepath.Join(dir, "bin"))
	must(t, err)
	var got []string
	for _, e := range es {
		got = append(got, e.Name())
	}
	if want := []string{"git", "pest"}; !reflect.DeepEqual(without(got, "npx"), want) {
		t.Errorf("shims = %q, want %q", got, want)
	}
}

// without is s less a name this machine may or may not have.
func without(s []string, name string) []string {
	var out []string
	for _, x := range s {
		if x != name {
			out = append(out, x)
		}
	}
	return out
}

func TestShim_NoneAskedForWritesNone(t *testing.T) {
	dir := t.TempDir()
	missing, err := newWatch(Options{Spec: compiled()}, "").writeShims(dir, os.Getenv("PATH"))
	if es, _ := os.ReadDir(filepath.Join(dir, "bin")); err != nil || missing != nil || len(es) != 0 {
		t.Errorf("%q, %v, %d shims", missing, err, len(es))
	}
	if j := readJournal(dir, []string{"x"}); j.Cut || j.Calls != nil || !reflect.DeepEqual(j.Missing, []string{"x"}) {
		t.Errorf("journal = %+v", j)
	}
}

// What is in the calls folder was written beside an agent, so it is read as
// data that may be anything.
func TestJournal_ReadsWhatItCan(t *testing.T) {
	at := time.Now().Add(-time.Minute).Truncate(time.Millisecond)
	for _, c := range []struct {
		name  string
		files map[string]string
		calls []Call
		cut   bool
	}{
		{"in the order they were made", map[string]string{"c.zz": "/w\x00git\x00a\x00", "c.aa": "/w\x00git\x00b\x00", "c.zz.exit": "0\n"},
			[]Call{{Argv: []string{"git", "a"}, Dir: "/w", Exit: num(0), At: at.UnixMilli()}, {Argv: []string{"git", "b"}, Dir: "/w", At: at.Add(time.Second).UnixMilli()}}, false},
		{"half a record", map[string]string{"c.a": "/w\x00git\x00pu"}, nil, true},
		{"an empty record", map[string]string{"c.a": ""}, nil, true},
		{"a folder and no program", map[string]string{"c.a": "/w\x00"}, nil, true},
		{"too long a record", map[string]string{"c.a": "/w\x00git\x00" + strings.Repeat("x", maxCall) + "\x00"}, nil, true},
		{"a status that is no number", map[string]string{"c.a": "/w\x00git\x00", "c.a.exit": "x"}, []Call{{Argv: []string{"git"}, Dir: "/w", At: at.UnixMilli()}}, false},
		{"a file that is not one", map[string]string{"notes": "x"}, nil, false},
	} {
		dir := t.TempDir()
		must(t, os.MkdirAll(filepath.Join(dir, "calls"), 0o700))
		for n, s := range c.files {
			put(t, dir, "calls/"+n, s)
			when := at
			if n == "c.aa" {
				when = at.Add(time.Second)
			}
			must(t, os.Chtimes(filepath.Join(dir, "calls", n), when, when))
		}
		j := readJournal(dir, nil)
		if !reflect.DeepEqual(j.Calls, c.calls) || j.Cut != c.cut {
			t.Errorf("%s: %+v cut %v\nwant %+v cut %v", c.name, j.Calls, j.Cut, c.calls, c.cut)
		}
	}
}
