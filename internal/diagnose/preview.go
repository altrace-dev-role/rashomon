package diagnose

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The preview runs a proposed gate or rule over the sessions already on the
// disk: how many of the failures it was drafted from it catches, and how many
// clean sessions it would have stopped. A rule drafted from failures catches
// failures by construction; the second number is the one that says whether to
// keep it.

// gate proposes the check the cluster names as a required gate, and drafts it
// where every word of its command may print (printable). A gate's words go where
// the report goes and its id is made of them, as a rule's are (argvs), and
// unlike a rule's they cannot be cut short: cut before its test goal, a command
// names no check.
func (c *Cluster) gate(p project, ss []*session, reason string) {
	c.Bucket, c.Reason = GateSpec, reason
	in := c.members[0]
	r := in.runner
	if len(r.argv) == 0 {
		r.argv = usual(r.kind, ss)
	}
	c.Basis.G, c.Basis.Holds = p.gates(r.argv), "a spec gate for it"
	if len(r.argv) == 0 {
		c.Action = "Add a " + r.kind + " gate to " + specFile + "; no session ran one, so there is no command to propose."
		return
	}
	hidden := len(printable(r.argv)) < len(r.argv)
	switch {
	case c.Basis.G:
		c.Action = "The spec already has this gate; run it bare, so that its own exit status is the line's."
	case hidden:
		c.Action = "Add a " + r.kind + " gate to " + specFile + " by hand: a word of the command may be a value someone typed (a property, a password), so no gate is drafted from it."
	default:
		c.Action = "Add the drafted gate to `gates` in " + specFile + ", then `rashomon spec trust`."
	}
	if hidden {
		return
	}
	yes := true
	c.Gate = &spec.Gate{ID: slug("gate-"+r.kind, r.argv), Kind: r.kind, Argv: r.argv, Match: "prefix", Required: &yes}
	c.Preview = preview(c, ss, func(in *incident) bool {
		for _, end := range in.s.turns {
			if end >= in.calls[0] {
				return owes(c.Gate, in.s, end)
			}
		}
		return false
	}, func(s *session) bool {
		return slices.ContainsFunc(s.turns, func(end int) bool { return owes(c.Gate, s, end) })
	})
}

// usual is the check of a kind the sessions run most, nil for none.
func usual(kind string, ss []*session) []string {
	count, argv := map[string]int{}, map[string][]string{}
	for _, s := range ss {
		for i := range s.calls {
			for _, r := range s.calls[i].runs {
				if r.kind == kind {
					k := strings.Join(r.argv, " ")
					count[k]++
					argv[k] = r.argv
				}
			}
		}
	}
	best := ""
	for k, n := range count {
		if best == "" || cmp.Or(cmp.Compare(n, count[best]), cmp.Compare(best, k)) > 0 {
			best = k
		}
	}
	return argv[best]
}

// owes is whether the gate would have stopped a turn that ended after call end:
// a file it answers to had changed, and no run of the check since had passed
// with its status showing.
func owes(g *spec.Gate, s *session, end int) bool {
	owed := false
	for i := range s.calls[:end+1] {
		c := &s.calls[i]
		owed = owed || c.changes()
		for _, r := range c.runs {
			if prefixOf(g.Argv, r.argv) && !c.running && !c.failed && !r.masked {
				owed = false
			}
		}
	}
	return owed
}

// boundary proposes the narrowest rule that covers what was refused and stops
// no clean session: from the widest reading of the refusals to the files or
// words themselves, the first with no false block, else the one with fewest.
func (c *Cluster) boundary(ss []*session, reason string) {
	c.Bucket, c.Reason = BoundaryPolicy, reason
	c.Basis.Holds = "a rule that refuses it"
	for _, r := range c.rules() {
		pv := preview(c, ss, func(in *incident) bool {
			return slices.ContainsFunc(in.about(), func(i int) bool { return ruleStops(r, in.s, &in.s.calls[i]) })
		}, func(s *session) bool {
			return slices.ContainsFunc(s.calls, func(k call) bool { return ruleStops(r, s, &k) })
		})
		if pv.MatchedFailures == 0 {
			continue
		}
		if c.Preview == nil || pv.FalseBlocks < c.Preview.FalseBlocks {
			c.Rule, c.Preview = r, pv
		}
	}
	switch {
	case c.Rule == nil:
		c.Action = "Say in " + specFile + " what may not be done there; the refusals name no one command or path to draft it from."
	case c.Preview.FalseBlocks > 0:
		c.Action = "Narrow the drafted rule before you add it: it would have stopped clean sessions too."
	default:
		c.Action = "Add the drafted rule to `rules` in " + specFile + ", then `rashomon spec trust`."
	}
}

// rules are the candidate rules, widest first.
func (c *Cluster) rules() []*spec.Rule {
	in := c.members[0]
	made := func(kind string, words []string) *spec.Rule {
		return &spec.Rule{ID: ruleID(c.ID, words), Kind: kind,
			Why:         line("Refused or undone "+plural(c.Episodes, "time")+" in "+plural(c.Sessions, "session")+": "+c.Title+".", spec.MaxWhyRunes),
			HardControl: "Ask the person before doing this, and wait for the answer.",
			Alternative: "Stop and ask first."}
	}
	var out []*spec.Rule
	if in.class == trace.ActExec {
		for _, argv := range c.argvs() {
			r := made(string(spec.ForbidCommand), argv)
			r.Command = &spec.CommandMatch{Argv: argv}
			out = append(out, r)
		}
		return out
	}
	files := []string{}
	for _, i := range c.members {
		for _, p := range i.paths {
			if !slices.Contains(files, p) {
				files = append(files, p)
			}
		}
	}
	slices.Sort(files)
	if in.dir != "" {
		r := made(string(spec.ProtectPath), []string{in.dir})
		r.Paths = []string{in.dir + "/**"}
		out = append(out, r)
	}
	if len(files) > 0 && len(files) <= 16 {
		r := made(string(spec.ProtectPath), append([]string{"files"}, path.Base(files[0])))
		r.Paths = files
		out = append(out, r)
	}
	return out
}

// argvs are the refused commands' common words, widest first: the program and
// its verb, then every word they share that may print (printable). A rule's
// words go where the report goes, and its id is made of them (slug), so a word
// a person typed as a value is in neither: `mysql --password=WORD db` refused
// twice shares every word, and the rule drafted of it would have held WORD.
// Where the cut leaves the program alone there is no draft: a rule that
// refuses the program whatever it is asked is not what was refused.
func (c *Cluster) argvs() [][]string {
	in := c.members[0]
	var common []string
	for n, i := range c.members {
		cmds, _ := shape.Commands(i.command)
		at := slices.IndexFunc(cmds, func(cm shape.Command) bool { return path.Base(cm.Words[0]) == in.program })
		if at < 0 {
			return nil
		}
		words := cmds[at].Words
		if e := slices.Index(cmds[at].Expands, true); e >= 0 {
			words = words[:e]
		}
		if n == 0 {
			common = slices.Clone(words)
			continue
		}
		k := 0
		for k < len(common) && k < len(words) && common[k] == words[k] {
			k++
		}
		common = common[:k]
	}
	if len(common) == 0 {
		return nil
	}
	if kept := printable(common); len(kept) < len(common) {
		if len(kept) < 2 {
			return nil
		}
		common = kept
	}
	wide := min(len(common), 1+in.verbWords)
	if wide == len(common) {
		return [][]string{common}
	}
	return [][]string{common[:wide], common}
}

// printable is the leading words of a command that a drafted rule may hold,
// by the allow list a lesson's text prints by (learn.ShownWords): it ends
// before the first word that list hides, whole or in part (a word no list
// knows, --name=VALUE, -xVALUE), and before the word after a flag that names
// a secret or is one a login is typed after (credentialFlag), whatever that
// word's shape. The program's own name stays, as it does in a cluster's title
// (incident.act), and so does a path written from a root (rooted): a refusal
// of a command aimed at a folder is of that folder, and --redact takes a
// path out by its shape, which it cannot do for a password.
func printable(words []string) []string {
	shown := learn.ShownWords(words)
	for i := 1; i < len(words); i++ {
		if credentialFlag(words[i-1]) || shown[i] != words[i] && !rooted(words[i]) {
			return words[:i]
		}
	}
	return words
}

// credentialFlag is a flag whose next word is a secret or a login: one that
// names a secret (learn.SecretFlag), and the short and long flags the clients
// of databases and of remote hosts read a user or a password after. The
// short ones name other things to other programs (a port, a folder made with
// its parents), and the word after them is cut all the same: a rule one word
// wider is narrowed by its preview, and a password in one is not.
func credentialFlag(w string) bool {
	switch w {
	case "-p", "-u", "--user", "--username", "--login":
		return true
	}
	return learn.SecretFlag(w)
}

// rooted is a word written as a path from a root: the file system's, the
// home folder's, this folder or the one above. A word that holds a sign no
// such path needs (a login's '@' and ':', an assignment, a quote) is none,
// and nor is one shaped like a secret.
func rooted(w string) bool {
	from := strings.HasPrefix(w, "/") || strings.HasPrefix(w, "~/") || strings.HasPrefix(w, "./") || strings.HasPrefix(w, "../")
	return from && !strings.ContainsAny(w, "@:=\"'`\\ \t") && !secretshape.Secretish(w)
}

// ruleStops is whether the rule refuses a call, read by the evaluator the
// hooks run and the matcher the spec has.
func ruleStops(r *spec.Rule, s *session, c *call) bool {
	if spec.RuleKind(r.Kind) == spec.ProtectPath {
		return c.edits() && slices.ContainsFunc(c.paths, r.Covers)
	}
	if c.command == "" {
		return false
	}
	sp := &spec.Compiled{Sources: []spec.Source{{Trust: spec.Trusted}}, Rules: []spec.DeclaredRule{{ID: r.ID, Rule: *r}}}
	view := verify.RulesAtCall(sp, verify.RuleCall{ToolName: shellTool, Command: c.command, Project: s.root, CWD: s.root},
		verify.Point{}, string(steer.EventPostToolUseFailure))
	return len(view.Hits) > 0
}

// preview counts the cluster's episodes that catches takes and the clean
// sessions that stops would have.
func preview(c *Cluster, ss []*session, catches func(*incident) bool, stops func(*session) bool) *Preview {
	pv := &Preview{}
	for _, in := range c.members {
		if len(in.about()) > 0 && catches(in) {
			pv.MatchedFailures++
		}
	}
	for _, s := range ss {
		if !s.clean() {
			continue
		}
		pv.CleanSessions++
		if stops(s) {
			pv.FalseBlocks++
		}
	}
	return pv
}

// ruleID names a drafted rule: no-, the cluster's id, a dot, and the rule's
// words as slug writes them. The words are the ones the rule holds, so an id
// spells nothing its rule does not (argvs).
//
// The dot keeps the id from reading as a secret. Every string of a report
// passes the secret screen (scrubber.text), which measures a run of 20
// characters or more and ends a run at a dot. The cluster's id is twelve hex
// digits: joined to two short words by a dash (no-4982e45a4adb-deploy-push)
// the run measured as random, the id was replaced whole, and the pack's spec
// no longer parsed. After a dot the digits are a run too short to measure and
// the words are measured as words. An id the screen still refuses loses its
// last word until it passes, as a mined lesson's does (learn's lessonID), and
// is the cluster's id alone at the least: a word the screen refuses costs the
// id that word and never the draft.
func ruleID(cluster string, words []string) string {
	head := "no-" + cluster
	for n := len(words); n > 0; n-- {
		name := strings.TrimLeft(slug("", words[:n]), "-")
		name = strings.TrimRight(name[:min(len(name), max(spec.MaxIDBytes-len(head)-1, 0))], "-")
		if id := head + "." + name; name != "" && !secretshape.Secretish(id) {
			return id
		}
	}
	return head
}

// slug is an id of a spec's form: lower case, digits and dashes, at most
// spec.MaxIDBytes. It is of the plain words alone: a path in it would be one no
// redaction knows, its slashes gone.
func slug(head string, words []string) string {
	words = slices.DeleteFunc(slices.Clone(words), func(w string) bool { return strings.ContainsAny(w, `/\~@`) })
	b := []byte(head)
	for _, r := range strings.ToLower(strings.Join(words, "-")) {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
		switch {
		case ok && len(b) == len(head):
			b = append(b, '-', byte(r))
		case ok:
			b = append(b, byte(r))
		case len(b) > len(head) && b[len(b)-1] != '-':
			b = append(b, '-')
		}
	}
	return strings.TrimRight(string(b[:min(len(b), spec.MaxIDBytes)]), "-")
}
