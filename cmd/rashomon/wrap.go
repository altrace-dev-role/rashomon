package main

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/wrap"
)

const wrapUsage = `  rashomon wrap --print-shell    print a shell script that runs a command, such
                               as an agent with no hooks, between two readings
                               of the project, and says which of your rules and
                               gates its change broke. The script starts the
                               command and your gates; rashomon starts nothing:
                                 rashomon wrap --print-shell > watched
                                 sh watched your-agent "fix the login"
  rashomon wrap begin [--seal]
  rashomon wrap settle --dir D --seal S --exit N
  rashomon wrap end --dir D --seal S
                               the three steps that script takes: read the
                               project and print the folder D the run is kept
                               in and, with --seal, the seal S of what is
                               there; read it again and print the new seal and
                               then the script of the gates to run; print what
                               was seen and remove D. The last two do nothing
                               where what is in D is not what S is of
  rashomon wrap pre-commit       judge a staged change, git's own account of it
                               on stdin; exit 1 where it breaks a rule, and
                               under a hook added with --enforce where it
                               cannot be read
  rashomon wrap pre-commit --hook FILE [--enforce | --remove]
                               add that check to the git hook in FILE, before
                               what is there, or take it out again; it only
                               prints unless --enforce, which stops a commit
                               that breaks a rule, one whose staged change git
                               or the check could not read, and any made while
                               a spec you trusted has changed since

`

// cmdWrap is `rashomon wrap`: internal/wrap's steps, each a process of its
// own, since the command between them is the script's to start and never this
// program's (TRU-40, H-17).
func cmdWrap(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("wrap takes begin, settle, end, pre-commit or --print-shell")
	}
	rest := args[1:]
	switch args[0] {
	case "--print-shell":
		if len(rest) > 0 {
			return fmt.Errorf("unknown argument %q", rest[0])
		}
		exe, err := install.Executable()
		if err != nil {
			return err
		}
		_, err = io.WriteString(stdout, wrap.WrapperScript(exe))
		return err
	case "begin":
		seal := len(rest) > 0 && rest[0] == "--seal"
		if seal {
			rest = rest[1:]
		}
		if len(rest) > 0 {
			return fmt.Errorf("unknown argument %q", rest[0])
		}
		return wrapBegin(seal, stdout, os.Stderr)
	case "settle":
		return wrapSettle(rest, stdout, os.Stderr)
	case "end":
		return wrapEnd(rest, stdout)
	case "pre-commit":
		if len(rest) > 0 {
			return commitHook(rest, install.Executable, stdout)
		}
		return wrapCommit(os.Stdin, stdout, os.Stderr)
	}
	return fmt.Errorf("unknown wrap command %q", args[0])
}

// projectHere is the root of the project the working directory is in, its
// links followed.
func projectHere() (string, error) {
	abs, err := filepath.Abs(".")
	if err != nil {
		return "", err
	}
	root, ok := briefRoot(abs)
	if !ok {
		return "", fmt.Errorf("%q is not a directory this process can read", abs)
	}
	return resolvedOr(root), nil
}

// notJudged opens what wrapOptions says of the rules that judge nothing.
const notJudged = "not judged: "

// wrapOptions is the project at the working directory as a run is judged by
// it: the rules and gates its specs declare and the rows of its .rashomon
// folder, each with whether the person trusts it. withheld says what of them
// is judged by nobody, "" for nothing.
func wrapOptions(session string) (o wrap.Options, withheld string, err error) {
	root, err := projectHere()
	if err != nil {
		return o, "", err
	}
	storeRoot, err := store.DefaultRoot()
	if err != nil {
		storeRoot = ""
	}
	projectDir, managedDir := specDirs()
	// NoRun: the command a run observes has not started when its rules are
	// read, and a commit is no session's (H-142 holds the argument).
	sp := hook.DiscoverSpec(root, projectDir, managedDir, hook.NoRun(storeRoot))
	o = wrap.Options{Root: root, Session: session, Agent: events.Agent{Name: "wrap"}, Spec: sp, Lang: wrapLang(root)}
	var left []string
	if rules, gates := unboundRows(sp); rules+gates > 0 {
		left = append(left, counted(rules, "rule")+" and "+counted(gates, "gate")+" of a spec you have not trusted (rashomon spec trust)")
	}
	if sp != nil && len(sp.Errors) > 0 {
		left = append(left, counted(len(sp.Errors), "spec file")+" that does not read")
	}
	if n, _, ok := planIndex(root, mcpBindings); ok {
		o.Repo, o.Rows = n.Repo, n.Rows
		if n.Held > 0 {
			left = append(left, counted(n.Held, "row")+" of the .rashomon folder you have not trusted")
		}
	}
	switch {
	case len(left) > 0:
		withheld = notJudged + strings.Join(left, "; ")
	case (sp == nil || len(sp.Rules)+len(sp.Gates) == 0) && len(o.Rows) == 0:
		withheld = "this project declares no rule and no gate, so nothing can be broken here; they go in .claude/rashomon/spec.json"
	}
	return o, withheld, nil
}

// unboundRows is how many rules and gates of the project's specs bind nothing,
// since the person has not trusted the file that declares them. wrap judges
// every kind of rule, so this counts more than withheldRules.
func unboundRows(sp *spec.Compiled) (rules, gates int) {
	if sp == nil {
		return 0, 0
	}
	free := func(src int) int {
		if src != spec.SourceImplied && (src < 0 || src >= len(sp.Sources)) || !engine.RuleTrust(sp.TrustOf(src)) {
			return 1
		}
		return 0
	}
	for _, d := range sp.Rules {
		rules += free(d.Source)
	}
	for _, d := range sp.Gates {
		gates += free(d.Source)
	}
	return rules, gates
}

// wrapLang is the language of a file by the reader that would claim it.
func wrapLang(root string) func(string) (string, bool) {
	reg := index.Wire()
	return func(rel string) (string, bool) {
		r, ok := reg.For(root, rel)
		if !ok {
			return "", false
		}
		return r.Lang(), true
	}
}

// wrapBegin prints the run's folder on stdout, which the script reads, and
// leaves no folder behind when the run cannot be carried to the next step. The
// seal of what is in the folder follows it, after a blank, only for a script
// that asks for one: a script an older rashomon printed takes the whole line
// for the folder, and would remove none.
func wrapBegin(seal bool, stdout, stderr io.Writer) error {
	o, withheld, err := wrapOptions("wrap-" + strings.ToLower(rand.Text()))
	if err != nil {
		return err
	}
	r, err := wrap.Begin(o)
	if err != nil {
		return err
	}
	if err := r.Save(); err != nil {
		return errors.Join(err, r.Close())
	}
	if withheld != "" {
		fmt.Fprintln(stderr, "rashomon:", withheld)
	}
	line := r.Dir()
	if seal {
		line += " " + r.Seal()
	}
	_, err = fmt.Fprintln(stdout, line)
	return err
}

// wrapFlags is a step's --dir and --seal, and --exit where it takes one, as
// settle does.
func wrapFlags(args []string, exits bool) (dir, seal string, exit *int, err error) {
	for i := 0; i < len(args); i += 2 {
		value := ""
		if i+1 < len(args) {
			value = args[i+1]
		}
		switch {
		case args[i] == "--dir" && value != "":
			dir = value
		case args[i] == "--seal" && value != "":
			seal = value
		case args[i] == "--exit" && exits:
			n, err := strconv.Atoi(value)
			if err != nil {
				return "", "", nil, errors.New("--exit needs the command's exit status")
			}
			exit = &n
		default:
			return "", "", nil, fmt.Errorf("unknown argument %q", args[i])
		}
	}
	switch {
	case dir == "":
		return "", "", nil, errors.New("--dir needs the folder wrap begin printed")
	case seal == "":
		return "", "", nil, errors.New("--seal needs the seal the step before printed; a script printed by an older rashomon gives none, so print it again (rashomon wrap --print-shell)")
	}
	return dir, seal, exit, nil
}

// wrapOpen is the run in dir. Its rules are the ones it began with; only the
// language of a file is read again, since no file can hold that.
func wrapOpen(dir string) (*wrap.Run, error) {
	root, err := projectHere()
	if err != nil {
		return nil, err
	}
	return wrap.Open(wrap.Options{Lang: wrapLang(root)}, dir)
}

// wrapSettle prints what the script keeps on stdout, the seal of the settled
// run on a line of its own and then the gates to run, and what a person reads
// on stderr.
func wrapSettle(args []string, stdout, stderr io.Writer) error {
	dir, seal, exit, err := wrapFlags(args, true)
	if err != nil {
		return err
	}
	r, err := wrapOpen(dir)
	if err != nil {
		return err
	}
	// Before anything of it is used: it holds the words the gates are run by.
	if err := r.CheckSeal(seal); err != nil {
		return fmt.Errorf("no gate is run and nothing is reported: %w", err)
	}
	due, err := r.Settle(exit)
	if err != nil {
		return err
	}
	gates, err := r.GateScript()
	if err = errors.Join(err, r.Save()); err != nil {
		return err
	}
	for _, p := range due {
		fmt.Fprintf(stderr, "rashomon: the change asks for the gate %s: %s\n", shown(strings.TrimPrefix(p.Gate, "spec:")), shown(strings.Join(p.Argv, " ")))
	}
	_, err = fmt.Fprintf(stdout, "%s\n%s", r.Seal(), gates)
	return err
}

// wrapEnd prints the report, and removes the run's folder whether or not
// there is one to print.
func wrapEnd(args []string, stdout io.Writer) (err error) {
	dir, seal, _, err := wrapFlags(args, false)
	if err != nil {
		return err
	}
	r, err := wrapOpen(dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, r.Close()) }()
	if err := r.CheckSeal(seal); err != nil {
		return fmt.Errorf("nothing is reported: %w", err)
	}
	rep, err := r.Finish(r.ReadGates())
	if err != nil {
		return err
	}
	exit := "no exit status"
	if rep.Exit != nil {
		exit = "exit " + strconv.Itoa(*rep.Exit)
	}
	fmt.Fprintf(stdout, "rashomon: the command ended with %s; %s\n", exit, changedWords(rep.Changes))
	root, err := projectHere()
	if err != nil {
		return err
	}
	told, how := toldDuring(rep, root)
	return wrapPrint(stdout, root, rep, told, how)
}

// wrapPrint is a report in the words rashomon report has for a session, and
// then what the reading cannot tell.
func wrapPrint(stdout io.Writer, root string, rep wrap.Report, told []gad.Exposure, how string) error {
	s := rep.Join(told)
	for i, k := range s.Known {
		s.Known[i].Source = strings.Replace(k.Source, root+string(filepath.Separator), "", 1)
		s.Known[i].Rev = cmp.Or(k.Rev, "no commit")
	}
	if err := gad.Judge([]gad.Session{s}, gad.Options{}).Text(stdout); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "What this cannot tell:")
	limits := slices.Clone(rep.Limits)
	if how != "" && len(rep.Saw) > 0 {
		limits = append(limits, how)
	}
	for _, l := range limits {
		fmt.Fprintf(stdout, "  %s\n", shown(l))
	}
	return nil
}

// changedMost is how many changed files are named.
const changedMost = 10

func changedWords(cs []wrap.Change) string {
	if len(cs) == 0 {
		return "no file changed"
	}
	named := make([]string, 0, changedMost+1)
	for _, c := range cs[:min(len(cs), changedMost)] {
		named = append(named, shown(c.Path)+" "+string(c.Op))
	}
	if more := len(cs) - changedMost; more > 0 {
		named = append(named, strconv.Itoa(more)+" more")
	}
	return counted(len(cs), "file") + " changed: " + strings.Join(named, ", ")
}

// toldDuring is what an agent of this project was given while the run was on,
// and what to say of it. The command's own session began after the run did, so
// a log with an earlier line is another's. With more than one that fits, which
// is the command's is not known: what any of them was given is kept, and none
// of it is said to have come before what was seen.
func toldDuring(rep wrap.Report, root string) ([]gad.Exposure, string) {
	const none = "No line rashomon gave an agent in this project during the run was found, so every rule reads as one the agent was not told of."
	st, err := openStoreForRead()
	if err != nil {
		return nil, none
	}
	runs, err := allRuns(st)
	if err != nil {
		return nil, "What the agent was told is not known: the log does not read."
	}
	var told []gad.Exposure
	fits, project := 0, baseline.Key(root)
	for _, id := range runs {
		lines, _, err := st.ReadSteer(id)
		if err == nil && toldIn(lines, project, rep.Before.At, rep.After.At) {
			fits++
			told = append(told, rep.Told(lines, st.Key()).Told...)
		}
	}
	if fits == 0 {
		return nil, none
	}
	if fits == 1 {
		return told, ""
	}
	for i := range told {
		told[i].Seq, told[i].Unordered = 0, true
	}
	return told, strconv.Itoa(fits) + " agents were told things in this project during the run, and which of them the command was is not known."
}

// toldIn reports whether a log is of the project and began while the run was
// on: a line of it before that is another session's.
func toldIn(log [][]byte, project string, from, to int64) bool {
	fits := false
	for _, b := range log {
		var l struct {
			At      int64  `json:"at_unix_ms"`
			Project string `json:"project"`
		}
		if json.Unmarshal(b, &l) != nil || l.At == 0 {
			continue
		}
		if l.At < from {
			return false
		}
		fits = fits || l.At <= to && l.Project == project
	}
	return fits
}
