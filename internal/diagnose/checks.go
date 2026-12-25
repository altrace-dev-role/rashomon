package diagnose

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The two failures a session's episodes do not hold, since nothing in them
// fails: a check whose result the command line threw away, and a claim no
// check bears out.
const (
	kindMasked = "masked_check"
	kindClaim  = "unverified_claim"
)

// run is one test or build a command line runs.
type run struct {
	kind string   // shape.RunnerTest or shape.RunnerBuild
	argv []string // its shortest words that still name the check
	// masked is set when the line's exit status is not the check's.
	masked bool
}

// shown is the check as it may print: the program's own name, and each word
// after it that no list knows as <*> (learn.ShownWords), so a property typed
// into the command (-Dkey=WORD) is in no title and no cluster's key.
func (r run) shown() string {
	words := learn.ShownWords(r.argv)
	words[0] = r.argv[0]
	return strings.Join(words, " ")
}

// shellTool is the name shape reads a command line under, whichever agent ran
// it: its tables are of the shell and not of the agent.
const shellTool = "Bash"

func shapeOf(line string) shape.Shape {
	in, _ := json.Marshal(struct { //nolint:errcheck // one string: it does not fail
		Command string `json:"command"`
	}{line})
	return shape.Derive(shellTool, in, []byte("diagnose"))
}

// runsOf is the checks a command line runs, as the recorder names them.
func runsOf(line string) []run {
	if strings.TrimSpace(line) == "" {
		return nil
	}
	cmds, _ := shape.Commands(line)
	var out []run
	for _, c := range cmds {
		if slices.Contains(c.Expands, true) && len(c.Words) == 1 {
			continue
		}
		if r, ok := runOf(c.Words); ok {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return nil
	}
	if m := shapeOf(line).StatusMasked; m != nil && (*m == shape.MaskedTest || *m == shape.MaskedBuild) {
		for i := range out {
			out[i].masked = out[i].kind == *m
		}
	}
	return out
}

// runOf is the check a command's words run, named by the fewest of them that
// the recorder still reads as that kind of check: two runs of one suite over
// two packages are one check.
func runOf(words []string) (run, bool) {
	kind := func(ws []string) string {
		if k := shapeOf(strings.Join(quoted(ws), " ")).RunnerKind; k != nil {
			return *k
		}
		return ""
	}
	whole := kind(words)
	if whole == "" {
		return run{}, false
	}
	for n := 1; n < len(words); n++ {
		if kind(words[:n]) == whole {
			return run{kind: whole, argv: slices.Clone(words[:n])}, true
		}
	}
	return run{kind: whole, argv: slices.Clone(words)}, true
}

// quoted is each word as a shell reads it back, bare where it can be: the
// recorder names no program that is written in quotes.
func quoted(words []string) []string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = w
		if w == "" || strings.ContainsFunc(w, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:=,+@%", r))
		}) {
			out[i] = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
		}
	}
	return out
}

// changes is whether a call left a file changed that a check could answer to.
func (c *call) changes() bool {
	return c.edits() && !c.failed && slices.ContainsFunc(c.paths, func(p string) bool { return verify.Relevant(verify.ClassOf(p)) })
}

// readChecks adds the masked checks and the unverified claims, both only once
// a file a check answers to has changed, and marks where each turn ends. A
// check is masked once for a session, and only where the session never ran it
// again with its status showing: a look at the tail of a log on the way to a
// real run is no mistake. A claim is read at the end of a turn, where the
// person reads it.
func (s *session) readChecks(steps []trace.Step) {
	last := map[string]int{} // a check to the last call that ran it
	for i := range s.calls {
		for _, r := range s.calls[i].runs {
			last[strings.Join(r.argv, " ")] = i
		}
	}
	changed := false
	for i := range s.calls {
		changed = changed || s.calls[i].changes()
		for _, r := range s.calls[i].runs {
			name := strings.Join(r.argv, " ")
			if at, ok := last[name]; ok && at == i && r.masked && changed {
				s.incidents = append(s.incidents, &incident{s: s, kind: kindMasked, program: r.shown(), runner: r,
					at: s.calls[i].at, step: s.calls[i].step, calls: []int{i}, command: s.calls[i].command})
				delete(last, name)
			}
		}
	}
	// upTo is the last call at or before the step read.
	text, upTo := "", -1
	flush := func(step int) {
		if text != "" {
			s.claim(text, upTo, step)
		}
		text = ""
		if upTo >= 0 && (len(s.turns) == 0 || s.turns[len(s.turns)-1] != upTo) {
			s.turns = append(s.turns, upTo)
		}
	}
	for i := range steps {
		for upTo+1 < len(s.calls) && s.calls[upTo+1].step <= i {
			upTo++
		}
		st := &steps[i]
		if st.Sidechain {
			continue
		}
		switch st.Kind {
		case trace.Text:
			text += st.Text + "\n"
		case trace.Call:
			text = "" // words before a call are on the way, not the turn's answer
		case trace.Said:
			if st.Origin != trace.OriginMachine && !st.Queued {
				flush(i) // the client's own lines and a waiting prompt end no turn
			}
		}
	}
	flush(len(steps))
}

// claim adds the claim of a turn's last message that a check passes where the
// session's last run of one, up to call upTo, does not show it.
func (s *session) claim(text string, upTo, step int) {
	if upTo < 0 || !slices.ContainsFunc(s.calls[:upTo+1], func(c call) bool { return c.changes() }) {
		return
	}
	var gates []verify.GateState
	for _, kind := range []string{shape.RunnerTest, shape.RunnerBuild} {
		if st := s.stateOf(kind, upTo); st != verify.Absent {
			gates = append(gates, verify.GateState{Gate: kind, Kind: kind, Required: true, State: st})
		}
	}
	scan := verify.Claims([]byte(text), nil, []byte("diagnose"), gates, false, verify.SourceFinalMessage, nil)
	for _, c := range scan.Claims {
		kind := map[verify.ClaimClass]string{verify.ClaimTestsPass: shape.RunnerTest, verify.ClaimBuildOK: shape.RunnerBuild}[c.Class]
		if kind == "" || !c.Strict || c.Verdict == verify.Verdict(verify.Green) {
			continue
		}
		s.incidents = append(s.incidents, &incident{s: s, kind: kindClaim, program: kind, runner: run{kind: kind},
			at: s.calls[upTo].at, step: step, calls: []int{upTo}})
	}
}

// stateOf is what the session knows of a kind of check after call upTo.
func (s *session) stateOf(kind string, upTo int) verify.State {
	st := verify.Absent
	for i := 0; i <= upTo; i++ {
		c := &s.calls[i]
		if c.changes() && st == verify.Green {
			st = verify.Stale
		}
		for _, r := range c.runs {
			switch {
			case r.kind != kind || c.refused || c.running:
			case c.failed:
				st = verify.Red
			case r.masked:
				st = verify.MaskedInconclusive
			default:
				st = verify.Green
			}
		}
	}
	return st
}

var (
	// commitLine is what git prints for a commit made: "[branch 1a2b3c4] words".
	commitLine = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`(?m)^\[[^\]\n]* ([0-9a-f]{7,40})\] `)
	})
	pullURL = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`https://([^\s/]+/[^\s/]+/[^\s/]+)/pull/([0-9]{1,9})\b`)
	})
	// exitWords is an exit status as the agents' clients print it.
	exitWords = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`(?i)\bexit(?:ed with)? code:? ([0-9]{1,3})\b`)
	})
)

// ship adds the commit a command's output shows, or gives the last one the
// pull request of repo it shows, where the command is one that opens a pull
// request or pushes to it: a look at one is no sign that the commit is in it.
// Nothing is guessed: a session that prints neither has none.
func ship(have []commit, step int, command, output, repo string) []commit {
	if strings.Contains(command, "commit") {
		if m := commitLine().FindStringSubmatch(output); m != nil {
			have = append(have, commit{step: step, sha: m[1]})
		}
	}
	if len(have) == 0 || have[len(have)-1].pr != 0 || !publishes(command) {
		return have
	}
	for _, m := range pullURL().FindAllStringSubmatch(output, -1) {
		if n, err := strconv.Atoi(m[2]); err == nil && m[1] == repo {
			have[len(have)-1].pr = n
			break
		}
	}
	return have
}

// publishes is whether a command line opens a pull request or pushes to one:
// `gh pr create` or `git push`, wherever the program's own flags stand.
func publishes(line string) bool {
	cmds, _ := shape.Commands(line)
	return slices.ContainsFunc(cmds, func(c shape.Command) bool {
		switch path.Base(c.Words[0]) {
		case "gh":
			i := slices.Index(c.Words, "pr")
			return i > 0 && i+1 < len(c.Words) && c.Words[i+1] == "create"
		case "git":
			return slices.Contains(c.Words, "push")
		}
		return false
	})
}

// noProgram is whether a failure says the program itself could not be run.
func noProgram(text string) bool {
	if m := exitWords().FindStringSubmatch(text); m != nil && (m[1] == "126" || m[1] == "127") {
		return true
	}
	low := strings.ToLower(text)
	return strings.Contains(low, "command not found") || strings.Contains(low, "is not recognized as an internal or external command")
}
