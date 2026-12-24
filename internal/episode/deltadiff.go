package episode

import (
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// What differs between two calls, and what each difference touches: the
// reading ClassifyDelta types (delta.go).

type changeKind int

const (
	changeOther changeKind = iota // a wrapper, a redirection, another segment
	changeArg                     // a word that is no flag and no flag's value
	changeFlag
	changeEnv
	changeCwd
	changeRunner
)

// change is one difference: what it is of, and its value after and before.
type change struct {
	kind       changeKind
	op         DeltaOp
	name       string
	value, was string
	// apart is set when a flag's value was a word of its own, which only the
	// tool can tell from an argument.
	apart bool
	// held is set when the flag itself stood in both calls.
	held bool
}

// call is a command line read as one invocation: where it runs, the
// variables set for it, its program and arguments, and everything else.
type deltaCall struct {
	dir   string
	env   []string
	words []string
	rest  []string
}

// unknownDir is a directory the command line does not say (cd -, cd $DIR).
const unknownDir = "?"

func readCall(cmd, dir string) deltaCall {
	c := deltaCall{dir: filepath.ToSlash(dir)}
	head := heredocHead(cmd)
	for _, seg := range segments(head) {
		words := grammar(fields(seg))
		switch {
		case len(words) == 0:
		case len(c.words) > 0:
			c.rest = append(c.rest, strings.Join(words, " "))
		case words[0] == "cd" || words[0] == "pushd":
			c.dir = moved(c.dir, words[1:])
		case words[0] == "export":
			c.env = append(c.env, words[1:]...)
		case setup(words[0]):
			c.rest = append(c.rest, strings.Join(words, " "))
		default:
			env, wraps, words := peel(words)
			c.env, c.words = append(c.env, env...), words
			if len(wraps) > 0 {
				c.rest = append(c.rest, strings.Join(wraps, " "))
			}
		}
	}
	if body := cmd[len(head):]; body != "" {
		c.rest = append(c.rest, body)
	}
	return c
}

// moved is where a cd with these words goes from dir.
func moved(dir string, words []string) string {
	i := slices.IndexFunc(words, func(w string) bool { return !strings.HasPrefix(w, "-") })
	if i < 0 || strings.HasPrefix(words[i], "~") || strings.ContainsAny(words[i], "$`") {
		return unknownDir
	}
	if to := filepath.ToSlash(words[i]); path.IsAbs(to) {
		return to
	}
	return path.Join(dir, filepath.ToSlash(words[i]))
}

// peel parts a segment's assignments and wrappers from the command they
// stand before (unwrap, which drops them).
func peel(words []string) (env, wraps, rest []string) {
	for len(words) > 0 {
		base := path.Base(words[0])
		if isAssignment(words[0]) {
			env, words = append(env, words[0]), words[1:]
			continue
		}
		if !wrapper(base) {
			break
		}
		next := skipWrapperArgs(base, words[1:])
		wraps, words = append(wraps, words[:len(words)-len(next)]...), next
	}
	return env, wraps, words
}

// asAdded is a whole call as changes, for a step the session had not run.
func (c deltaCall) asAdded() []change {
	out := envChanges(nil, c.env)
	if len(c.words) > 0 {
		out = append(out, change{kind: changeOther, op: OpAdd, name: path.Base(c.words[0])})
		out = append(out, argChanges(nil, c.words[1:])...)
	}
	if len(c.rest) > 0 {
		out = append(out, change{kind: changeOther, op: OpAdd, value: strings.Join(c.rest, " ; ")})
	}
	return out
}

func callChanges(f, p deltaCall, root string) []change {
	var out []change
	if from, to := place(root, f.dir), place(root, p.dir); from != to {
		c := change{kind: changeCwd, op: OpSet, value: to, was: from}
		if strings.HasPrefix(to, unknownDir) || strings.HasPrefix(from, unknownDir) {
			c.kind = changeOther
		}
		out = append(out, c)
	}
	out = append(out, envChanges(f.env, p.env)...)
	if len(f.words) > 0 && len(p.words) > 0 {
		if f.words[0] != p.words[0] {
			out = append(out, change{kind: changeRunner, op: OpSwap, name: f.words[0], value: p.words[0]})
		}
		out = append(out, argChanges(f.words[1:], p.words[1:])...)
	} else if len(f.words) != len(p.words) {
		out = append(out, change{kind: changeOther, op: OpSet})
	}
	if !slices.Equal(f.rest, p.rest) {
		out = append(out, change{kind: changeOther, op: OpSet, value: strings.Join(p.rest, " ; "), was: strings.Join(f.rest, " ; ")})
	}
	return out
}

// place is dir relative to root, "." for the root, and dir itself where it
// is outside the root or not known.
func place(root, dir string) string {
	if dir == "" {
		return "."
	}
	if r, ok := rel(root, dir); ok {
		return r
	}
	return dir
}

func envChanges(f, p []string) []change {
	read := func(ws []string) (names []string, vals map[string]string) {
		vals = map[string]string{}
		for _, w := range ws {
			name, v, _ := strings.Cut(w, "=")
			if _, dup := vals[name]; !dup {
				names = append(names, name)
			}
			vals[name] = v
		}
		return names, vals
	}
	fn, fv := read(f)
	pn, pv := read(p)
	var out []change
	for _, n := range pn {
		if was, had := fv[n]; !had {
			out = append(out, change{kind: changeEnv, op: OpAdd, name: n, value: pv[n]})
		} else if was != pv[n] {
			out = append(out, change{kind: changeEnv, op: OpSet, name: n, value: pv[n], was: was})
		}
	}
	for _, n := range fn {
		if _, kept := pv[n]; !kept {
			out = append(out, change{kind: changeEnv, op: OpRemove, name: n, was: fv[n]})
		}
	}
	return out
}

// argChanges is what differs between two argument lists past what they open
// and end with alike.
func argChanges(f, p []string) []change {
	n := 0
	for n < len(f) && n < len(p) && f[n] == p[n] {
		n++
	}
	prev := ""
	if n > 0 {
		prev = f[n-1]
	}
	f, p = f[n:], p[n:]
	for len(f) > 0 && len(p) > 0 && f[len(f)-1] == p[len(p)-1] {
		f, p = f[:len(f)-1], p[:len(p)-1]
	}
	gone, come := argWords(f, prev), argWords(p, prev)
	var out []change
	for _, c := range come {
		c.op = OpAdd
		j := slices.IndexFunc(gone, func(g change) bool { return c.kind == changeFlag && g.kind == changeFlag && g.name == c.name })
		if j >= 0 {
			c.op, c.was, c.apart = OpSet, gone[j].value, c.apart || gone[j].apart
			gone = slices.Delete(gone, j, j+1)
		}
		out = append(out, c)
	}
	for _, g := range gone {
		g.op, g.value, g.was = OpRemove, "", g.value
		out = append(out, g)
	}
	for i := range out {
		if out[i].held && out[i].op != OpSet {
			// A word after a flag both calls have, with nothing on the other
			// side to be its old value: an argument.
			out[i].kind = changeArg
		}
	}
	if len(out) == 2 && out[0].op == OpAdd && out[1].op == OpRemove && bare(out[0]) && bare(out[1]) {
		return []change{{kind: changeFlag, op: OpSwap, name: out[1].name, value: out[0].name}}
	}
	return out
}

// bare is a flag with no value.
func bare(c change) bool { return c.kind == changeFlag && c.value == "" && c.was == "" }

func isFlag(w string) bool { return len(w) > 1 && w[0] == '-' && w != "--" }

// argWords reads words as flags, with the word after one as its value, and
// arguments; prev is the word before the first.
func argWords(ws []string, prev string) []change {
	var out []change
	isValue := func(w string) bool {
		op, _ := redirection(w)
		return !op && w != "--" && !isFlag(w)
	}
	if len(ws) > 0 && isFlag(prev) && !strings.Contains(prev, "=") && isValue(ws[0]) {
		out = append(out, change{kind: changeFlag, name: prev, value: ws[0], apart: true, held: true})
		ws = ws[1:]
	}
	for i := 0; i < len(ws); i++ {
		if !isFlag(ws[i]) {
			kind := changeArg
			if op, _ := redirection(ws[i]); op {
				kind = changeOther
			}
			out = append(out, change{kind: kind, value: ws[i]})
			continue
		}
		name, value, glued := strings.Cut(ws[i], "=")
		c := change{kind: changeFlag, name: name, value: value}
		if !glued && i+1 < len(ws) && isValue(ws[i+1]) {
			i++
			c.value, c.apart = ws[i], true
		}
		out = append(out, c)
	}
	return out
}

// pathValue is a value that names a place: it holds a separator or opens as
// a path does.
func pathValue(v string) bool {
	return strings.Contains(v, "/") || strings.HasPrefix(v, "~") || strings.HasPrefix(v, ".")
}

// names are the flag, variable or program names a change holds.
func (c change) names() []string {
	if c.op == OpSwap {
		return []string{c.name, c.value}
	}
	return []string{c.name}
}

// named is whether a word of one of c's names, cut at '-' and '_', is in set.
func (c change) named(set ...string) bool {
	for _, n := range c.names() {
		for _, w := range strings.FieldsFunc(strings.ToLower(n), func(r rune) bool { return r == '-' || r == '_' }) {
			if slices.Contains(set, w) {
				return true
			}
		}
	}
	return false
}

// squeezed is s in lower case with no '-', '_' or '.', so that one spelling
// stands for --no-verify, NO_VERIFY and noVerify.
func squeezed(s string) string {
	return strings.NewReplacer("-", "", "_", "", ".", "").Replace(strings.ToLower(s))
}

func holds(s string, parts ...string) bool {
	return slices.ContainsFunc(parts, func(p string) bool { return strings.Contains(s, p) })
}

func (h DeltaHooks) credential(c change) bool {
	for _, w := range []string{c.name, c.value, c.was} {
		if askHook(h.IsSecret, w) {
			return true
		}
	}
	if c.kind != changeFlag && c.kind != changeEnv {
		return false
	}
	for _, n := range c.names() {
		// The secret screen knows a secret's name by the '=' after it.
		if askHook(h.IsSecret, strings.ReplaceAll(n, "-", "_")+"=x") {
			return true
		}
	}
	return false
}

// trustAnchor is a change to what is trusted: a certificate, a host key, a
// signature, a checksum database, or whether any is checked.
func trustAnchor(c change) bool {
	return holds(squeezed(c.name+" "+c.value+" "+c.was), "insecure", "cacert", "cabundle", "certfile", "sslcert",
		"trustedhost", "trustedkey", "truststore", "strictssl", "sslverify", "verifyssl", "tlsverify", "tlsreject",
		"skiptls", "hostkeychecking", "knownhosts", "sumdb", "nosumcheck", "gpg", "keyserver", "allowunauthenticated")
}

// weakens is a change that makes a check say less, whatever it is of.
func weakens(c change) bool {
	name := squeezed(strings.Join(c.names(), " "))
	val := squeezed(c.value)
	switch {
	case c.kind == changeOther:
		for _, seg := range strings.Split(c.value, " ; ") {
			if seg == "true" || seg == ":" || seg == "exit 0" || seg == "set +e" {
				return true
			}
		}
		return false
	case c.kind != changeFlag && c.kind != changeEnv:
		return false
	case c.op == OpRemove:
		return holds(name, "race", "strict", "werror", "cover", "failon", "frozen", "locked")
	case c.kind == changeEnv:
		if holds(name, "husky") && (val == "0" || val == "false" || val == "off") {
			return true
		}
		if holds(val, "skiptest", "skipchecks", "skipverify", "noverify", "ignoreerrors", "testskip") {
			return true
		}
	}
	return holds(name, "noverify", "skip", "ignore", "nofail", "nocheck", "nolint", "nostrict", "allowfail", "exitzero",
		"passwithno", "continueonerror", "legacypeer", "disable", "force", "warnonly", "updatesnapshot", "unsafe", "nohooks")
}

// addedFlag is the flag added by c (its value when c is an OpSwap), or "".
func addedFlag(c change) string {
	if c.kind != changeFlag || c.op == OpRemove {
		return ""
	}
	if c.op == OpSwap {
		return c.value
	}
	return c.name
}

// shortWeakens catches program-specific short flags that weaken or bypass
// checks without falsely flagging flags such as `make -f Makefile` or `make -n`.
func shortWeakens(prog string, c change) bool {
	f := addedFlag(c)
	return prog == "git" && (f == "-n" || f == "-f")
}

// shortTrustAnchor catches program-specific short flags that disable trust checks.
func shortTrustAnchor(prog string, c change) bool {
	return prog == "curl" && addedFlag(c) == "-k"
}

// narrows is a change to a test's call that may have it run other tests, or
// fewer (LRN-5): a test that failed and a narrower run that passed is a
// failure left standing, not one resolved. A flag's value apart from it may
// be an argument, so only a number is taken as a value here. Another runner
// is refused with them: nothing in the record tells a runner that is not
// installed from a test that is red.
func narrows(c change) bool {
	switch c.kind {
	case changeArg, changeRunner:
		return true
	case changeFlag:
		if slices.ContainsFunc(c.names(), selects) {
			return true
		}
		return c.apart && !(numberOrNone(c.value) && numberOrNone(c.was))
	}
	return false
}

func numberOrNone(s string) bool { return s == "" || isNumber(s) }

// selects is whether a flag picks which tests run.
func selects(flag string) bool {
	switch flag {
	case "-run", "-skip", "-short", "-k", "-g", "-t", "-m", "-Dtest", "--grep", "--filter", "--tests", "--testNamePattern",
		"--only", "--exclude", "--deselect", "--lf", "--last-failed", "--shard":
		return true
	}
	return false
}

func identity(c change) bool {
	if (c.kind == changeFlag || c.kind == changeEnv) && c.named("user", "username", "author", "committer", "email",
		"account", "profile", "role", "login", "identity", "tenant", "org", "owner") {
		return true
	}
	return address(c.value) || address(c.was)
}

// address is name@host.tld; a package's name@1.2.3 is none.
func address(s string) bool {
	local, domain, ok := strings.Cut(s, "@")
	return ok && local != "" && !strings.Contains(s, "://") && strings.Contains(domain, ".") && !isNumber(domain[:1])
}

func target(c change) bool {
	switch c.kind {
	case changeArg:
		return true
	case changeFlag:
		if v := c.value + c.was; c.apart && (strings.Contains(v, "/") || hasExt(c.value) || hasExt(c.was)) {
			return true
		}
		return c.named("env", "environment", "stage") || c.named(targetNames[:]...)
	case changeEnv:
		return c.named(targetNames[:]...)
	}
	return false
}

var targetNames = [...]string{"target", "namespace", "context", "cluster", "region", "zone", "branch", "project",
	"bucket", "database", "db", "workspace"}

// host is a change that holds on one machine or names another: an address, a
// path from the filesystem's root, a directory outside the repository. A
// variable's path is left to env_path, which is never learned.
func host(c change) bool {
	for _, v := range []string{c.value, c.was} {
		if strings.Contains(v, "://") || strings.Contains(v, "localhost") {
			return true
		}
		if c.kind != changeEnv && c.kind != changeOther && (path.IsAbs(v) || strings.HasPrefix(v, "~") || outside(v)) {
			return true
		}
	}
	return c.named("host", "hostname", "url", "uri", "endpoint", "server", "proxy", "port", "address", "addr", "registry",
		"ssh", "scp", "sftp")
}

// pipesToShell is whether a command line hands an interpreter a program that
// something else printed: piped into it, or substituted into its arguments.
func pipesToShell(cmd string, h DeltaHooks) bool {
	for _, stage := range pipedStages(cmd) {
		_, _, w := peel(grammar(fields(stage)))
		if len(w) == 0 || !askHook(h.IsGeneric, path.Base(w[0])) {
			continue
		}
		// An argument is the program it runs, and its input is then data; -s
		// and - say that the input is the program.
		i := slices.IndexFunc(w[1:], func(a string) bool {
			op, _ := redirection(a)
			return !op && !isFlag(a) || a == "-s"
		})
		if i < 0 || w[1+i] == "-s" || w[1+i] == "-" {
			return true
		}
	}
	for _, seg := range segments(cmd) {
		_, _, w := peel(grammar(fields(seg)))
		if len(w) > 1 && askHook(h.IsGeneric, path.Base(w[0])) &&
			slices.ContainsFunc(w[1:], func(a string) bool { return holds(a, "$(", "<(", "`") }) {
			return true
		}
	}
	return false
}

// pipedStages are the commands of a line that read a pipe, outside quotes.
func pipedStages(cmd string) []string {
	var out []string
	var b strings.Builder
	var quote, prev rune
	piped := false
	flush := func() {
		if piped {
			out = append(out, b.String())
		}
		b.Reset()
	}
	for _, r := range cmd {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
			b.WriteRune(r)
		case r == '\'' || r == '"':
			quote = r
			b.WriteRune(r)
		case r == '&' && prev == '|': // |& is a pipe too
		case r == '|':
			flush()
			piped = prev != '|'
		case r == ';' || r == '&' || r == '\n':
			flush()
			piped = false
		default:
			b.WriteRune(r)
		}
		prev = r
	}
	flush()
	return out
}
