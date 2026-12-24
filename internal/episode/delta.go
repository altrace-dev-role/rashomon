package episode

import (
	"path"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// A typed delta (PF-HD4) is what resolved a failure, as one of a closed list
// of kinds, or the reason it is no fact to learn, as one of a closed list of
// refusals. Resolution's words say what differs between two command lines; a
// delta says what the difference is.

// DeltaKind is a kind of delta.
type DeltaKind string

const (
	// The five kinds that may be learned, and packed for another person.
	DeltaEnablingStep DeltaKind = "enabling_step" // a command run first
	DeltaRunner       DeltaKind = "runner"        // the same arguments, another runner
	DeltaCwdRel       DeltaKind = "cwd_rel"       // another directory of the repository
	DeltaFlag         DeltaKind = "flag"
	DeltaEnvEnum      DeltaKind = "env_enum" // a variable with a short value
	// The three that are recorded and never learned.
	DeltaEnvPath    DeltaKind = "env_path"    // a variable that holds a path
	DeltaNeedsHuman DeltaKind = "needs_human" // the person did something between
	DeltaTransient  DeltaKind = "transient"   // nothing changed, and it passed
)

// Refusal is why a delta is no fact. The first seven are what a change
// touches; the last two are its structure.
type Refusal string

const (
	RefusalIdentity       Refusal = "identity"
	RefusalTarget         Refusal = "target"
	RefusalHost           Refusal = "host"
	RefusalCredential     Refusal = "credential"
	RefusalTrustAnchor    Refusal = "trust_anchor"
	RefusalWeakening      Refusal = "weakening"
	RefusalPipeToShell    Refusal = "pipe_to_shell"
	RefusalGenericProgram Refusal = "generic_program"
	RefusalUnclassified   Refusal = "unclassified"
)

// DeltaOp is what the change did.
type DeltaOp string

const (
	OpAdd     DeltaOp = "add"
	OpRemove  DeltaOp = "remove"
	OpSet     DeltaOp = "set"
	OpSwap    DeltaOp = "swap" // Name gave way to Value
	OpPrecede DeltaOp = "precede"
)

// Delta is one typed change. Value is empty whenever Refusal is set (LRN-4).
type Delta struct {
	Kind    DeltaKind `json:"kind,omitempty"`
	Refusal Refusal   `json:"refusal,omitempty"`
	Name    string    `json:"name,omitempty"`
	Value   string    `json:"value,omitempty"`
	Op      DeltaOp   `json:"op,omitempty"`
}

// Learnable is whether d may become a lesson.
func (d Delta) Learnable() bool {
	if d.Refusal != "" {
		return false
	}
	switch d.Kind {
	case DeltaEnablingStep, DeltaRunner, DeltaCwdRel, DeltaFlag, DeltaEnvEnum:
		return true
	}
	return false
}

// Packable is whether d may leave this machine in a pack: the same five.
func (d Delta) Packable() bool { return d.Learnable() }

// DeltaHooks are the questions this package cannot answer itself, since it
// knows no language and no secret's shape. A nil hook answers no.
type DeltaHooks struct {
	// IsRunner is whether words, joined by a space, are a runner's row.
	IsRunner func(words string) bool
	// IsGeneric is whether a program is an interpreter.
	IsGeneric func(program string) bool
	// IsSecret and HighEntropy are whether text is secret-shaped.
	IsSecret, HighEntropy func(text string) bool
}

func askHook(f func(string) bool, s string) bool { return f != nil && f(s) }

// row is the longest runner row words open with, "" for none.
func (h DeltaHooks) row(words []string) string {
	for n := min(len(words), 4); n > 0; n-- {
		r := strings.Join(append([]string{path.Base(words[0])}, words[1:n]...), " ")
		if askHook(h.IsRunner, r) {
			return r
		}
	}
	return ""
}

// generic is whether a call's program is an interpreter that no runner row
// speaks for: a module run by one is a runner, a script is anything.
func (h DeltaHooks) generic(words []string) bool {
	return len(words) > 0 && askHook(h.IsGeneric, path.Base(words[0])) && h.row(words) == ""
}

// tests is whether a call is a test's. A row of one word is a tool that is
// its own runner, and is read as a test: a linter so read is refused more,
// never less.
func (h DeltaHooks) tests(words []string) bool {
	if r := h.row(words); r != "" && !strings.Contains(r, " ") {
		return true
	}
	for i, w := range words[:min(len(words), 4)] {
		if i == 0 {
			w = path.Base(w)
		} else if !wordShaped(w) {
			continue
		}
		if strings.Contains(w, "test") || strings.Contains(w, "spec") || askHook(h.IsRunner, w) {
			return true
		}
	}
	return false
}

// CheckSlot is whether val may be kept as a delta's value (LRN-18): 1 to 128
// characters of a path's or a flag's, no "..", and no part secret-shaped. A
// commit or a content digest, 40 or 64 lower-case hex digits, has a token's
// shape; it is let through as a directory's name and nowhere else.
func CheckSlot(kind DeltaKind, val string, h DeltaHooks) bool {
	if val == "" || len(val) > 128 || strings.Contains(val, "..") {
		return false
	}
	for i := 0; i < len(val); i++ {
		c := val[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("._@+=:/-", c) >= 0) {
			return false
		}
	}
	digests := kind == DeltaCwdRel || kind == DeltaEnvPath
	var rest []string
	for _, seg := range strings.Split(val, "/") {
		if digests && isDigest(seg) {
			continue
		}
		if askHook(h.IsSecret, seg) || askHook(h.HighEntropy, seg) {
			return false
		}
		rest = append(rest, seg)
	}
	return !askHook(h.IsSecret, strings.Join(rest, "/"))
}

func isDigest(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}

// ClassifyDelta is the typed delta of e's resolution, nil where e has none or
// is no command's. root is what working directories are read against, "" for
// the root Detect used. The first refusal that holds, in the order classify
// lists them, is the one given.
func ClassifyDelta(e Episode, root string, h DeltaHooks) *Delta {
	r := e.Resolution
	if r == nil || r.FailedCmd == "" || r.PassedCmd == "" {
		return nil
	}
	if root == "" {
		root = r.Root
	}
	d := classify(e, root, h)
	if d.Refusal != "" {
		d.Value = ""
		// A name is kept to say what was refused, never one that is itself a
		// secret or a path.
		if askHook(h.IsSecret, d.Name) || strings.Contains(d.Name, "/") {
			d.Name = ""
		}
	}
	return &d
}

func classify(e Episode, root string, h DeltaHooks) Delta {
	r := e.Resolution
	failed, passed := readCall(r.FailedCmd, r.FailedCwd), readCall(r.PassedCmd, r.PassedCwd)
	cs := callChanges(failed, passed, root)
	changed := len(cs) > 0
	calls := []deltaCall{passed}
	look := cs
	piped := pipesToShell(r.PassedCmd, h)
	steps, other := r.steps()
	if !changed {
		// The command is the one that failed, so what fixed it is what ran
		// between: those calls are screened in its place.
		for _, cmd := range r.BeforeCmds {
			piped = piped || pipesToShell(cmd, h)
		}
		for _, cmd := range steps {
			c := readCall(cmd, "")
			calls = append(calls, c)
			look = append(look, c.asAdded()...)
		}
	}
	if piped {
		return Delta{Refusal: RefusalPipeToShell}
	}
	prog := ""
	if len(passed.words) > 0 {
		prog = path.Base(passed.words[0])
	}
	test := changed && (e.Key.Kind == CheckRegression || h.tests(failed.words) || h.tests(passed.words))
	for _, rule := range []struct {
		refusal Refusal
		hit     func(change) bool
	}{
		{RefusalCredential, h.credential},
		{RefusalTrustAnchor, func(c change) bool {
			return trustAnchor(c) || (prog == "curl" && c.kind == changeFlag && c.name == "-k")
		}},
		{RefusalWeakening, func(c change) bool { return weakens(c) || shortWeakens(prog, c) || test && narrows(c) }},
		{RefusalIdentity, identity},
		{RefusalTarget, func(c change) bool { return changed && target(c) }},
		{RefusalHost, host},
	} {
		for _, c := range look {
			if rule.hit(c) {
				return Delta{Refusal: rule.refusal, Name: c.name, Value: c.value}
			}
		}
	}
	for _, c := range calls {
		if h.generic(c.words) {
			return Delta{Refusal: RefusalGenericProgram, Name: path.Base(c.words[0])}
		}
	}
	switch {
	case !changed:
		return unchanged(r, steps, other, h)
	case len(cs) > 1 || cs[0].kind == changeRunner && h.row(passed.words) == "":
		return Delta{Refusal: RefusalUnclassified}
	}
	return typed(cs[0], h)
}

// typed is the delta of a call's one change.
func typed(c change, h DeltaHooks) Delta {
	d := Delta{Name: c.name, Value: c.value, Op: c.op}
	switch c.kind {
	case changeCwd:
		d.Kind = DeltaCwdRel
	case changeRunner:
		d.Kind = DeltaRunner
	case changeFlag:
		d.Kind = DeltaFlag
		if c.apart && !strings.HasPrefix(c.name, "--") {
			// -p WORD: a short flag does not say what its word is, and it
			// may be a password. The flag is kept and the word is not.
			d.Value = ""
		}
	case changeEnv:
		d.Kind = DeltaEnvEnum
		if pathValue(c.value) {
			d.Kind = DeltaEnvPath
		}
	default:
		return Delta{Refusal: RefusalUnclassified}
	}
	for _, w := range []string{d.Name, d.Value} {
		if w != "" && !CheckSlot(d.Kind, w, h) {
			return Delta{Refusal: RefusalUnclassified}
		}
	}
	return d
}

// unchanged is the delta of the same command line that failed and then
// passed: a step run between, the person, or nothing at all.
func unchanged(r *Resolution, steps []string, other bool, h DeltaHooks) Delta {
	switch {
	case r.UntypedBetween && !r.HumanBetween:
		// A line no mark says the person typed is no evidence of them (LRN-4).
		return Delta{Refusal: RefusalUnclassified}
	case other || len(r.Edited) > 0 || len(steps) > 1 || r.HumanBetween && len(steps) > 0:
		return Delta{Refusal: RefusalUnclassified}
	case r.HumanBetween:
		return Delta{Kind: DeltaNeedsHuman}
	case len(steps) == 0:
		return Delta{Kind: DeltaTransient}
	}
	c := readCall(steps[0], "")
	program, verb := commandSig(steps[0])
	d := Delta{Kind: DeltaEnablingStep, Name: program, Value: verb, Op: OpPrecede}
	verbs := strings.Fields(verb)
	// A step with a directory, a variable or a second command of its own is
	// more than its program and verb say, and a verb read past a flag may be
	// that flag's value (commandSig).
	if c.dir != "" || len(c.env)+len(c.rest) > 0 || len(verbs) > 0 && (len(c.words) < 2 || c.words[1] != verbs[0]) {
		return Delta{Refusal: RefusalUnclassified}
	}
	for _, w := range append(verbs, program) {
		if !CheckSlot(d.Kind, w, h) {
			return Delta{Refusal: RefusalUnclassified}
		}
	}
	return d
}

// steps are the commands run between the failure and the pass that the
// session had not run before and that do more than look, and whether an act
// that is no command (an edit, a delegation) came between too.
func (r *Resolution) steps() (cmds []string, other bool) {
	for i, sig := range r.Before {
		switch sig.Class {
		case trace.ActExec:
			cmd := strings.TrimSpace(sig.Program + " " + sig.Verb)
			if i < len(r.BeforeCmds) && r.BeforeCmds[i] != "" {
				cmd = r.BeforeCmds[i]
			}
			if cmd != "" && (!looks(sig) || strings.Contains(cmd, ">")) {
				cmds = append(cmds, cmd)
			}
		case trace.ActEdit, trace.ActWrite, trace.ActDelegate, trace.ActExternal, trace.ActOther:
			other = true
		}
	}
	return cmds, other
}

// looks is whether a command only reads: it can have enabled nothing.
func looks(sig ActSig) bool {
	switch sig.Program {
	case "ls", "cat", "pwd", "head", "tail", "grep", "rg", "wc", "which", "tree", "stat", "file":
		return true
	case "git":
		verb, _, _ := strings.Cut(sig.Verb, " ")
		return verb == "status" || verb == "log" || verb == "diff" || verb == "show"
	}
	return false
}
