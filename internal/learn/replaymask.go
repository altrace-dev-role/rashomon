package learn

import (
	"path"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/shape"
)

// A statement of fact (EpisodeText) is made of the key's program and verb,
// the fingerprint's template and the words a passing run added, and each of
// them can hold what a person typed into a command: a password after -p, a
// token in an argument, and the error line that repeats them. What prints is
// an allow list, not a deny list: a command word prints when it is a word of
// the runners, the shell or an error message that this file knows, or has
// the shape of a flag's name or of a file's path, and every other command
// word prints as <*>. The word after a flag that names a secret (--password,
// --api-key) prints as <*> whatever its shape. In the template, a word that
// holds a part of a masked command word is <*>, and so is the word after a
// secret's name.
//
// Scope.Dir and Scope.Ext print as they did: a command word gets there only
// when it is written as a path (./WORD, or below a folder the session
// names), and the added words print a path too, so masking it in one place
// would hide nothing.
//
// What can still print: a secret in an error line with no secret's name
// beside it, which the command did not type either; and a typed word that is
// itself a word of the lists below, or has a file's shape (name.ext) or a
// long flag's (--name), with no flag that names a secret before it. So
// -p my.pass prints my.pass, because -p names nothing; so does a value a
// passing run changed after such a flag that the failing command already
// had (--password old, then --password new adds new alone); and a verb word
// of the lists after such a flag (mysql --password server gives the verb
// server) prints, because the key holds the verb with no flag before it.
// When an error line repeats what was typed, a typed string of under four
// letters or digits in all still prints there, and so do several words that
// are each under four letters (-p 'my cat is fat'), unless a flag that names
// a secret stands before them.
//
// No `"` occurs inside a statement's quoted parts: episode's mask turns a
// template word that holds one into <*> (varies), and maskWord prints no
// word that holds one. screened cuts a statement at its quotes on that
// ground.
//
// No word here names a language (LANG-0): the words of the runners, of
// every language, are shape's (RunnerNames), read on first use.

// hiddenWord is what a masked word prints as: the mark episode's mask
// prints for a word that varies.
const hiddenWord = "<*>"

// shown is what of an episode's key, template and resolution may print:
// the program and the verb word by word (maskProgram, maskVerb), the
// template with the word after a secret's name masked (hideNamed), and the
// added words by maskWord. The scope is kept. res is never changed.
func shown(k episode.Key, template string, res *episode.Resolution) (episode.Key, string, *episode.Resolution) {
	k.Act.Program = maskProgram(k.Act.Program)
	k.Act.Verb = maskVerb(k.Act.Verb)
	if res != nil {
		res = &episode.Resolution{Added: maskAdded(res.Added)}
	}
	return k, hideNamed(template), res
}

// maskProgram is a program as it may print: a known word, or a file's name
// (a script: deploy.sh), else <*>.
func maskProgram(p string) string {
	if p == "" || knownWord(p) || pathWord(p) {
		return p
	}
	return hiddenWord
}

// maskVerb is a verb as it may print: each known word, <*> for the rest.
// commandSig reads a leading flag's value as a verb word (mysql -p WORD
// gives the verb WORD), so the verb is masked like any command word.
func maskVerb(v string) string {
	ws := strings.Fields(v)
	for i, w := range ws {
		if !knownWord(w) {
			ws[i] = hiddenWord
		}
	}
	return strings.Join(fold(ws), " ")
}

// maskAdded is the words a passing run added, as they may print.
func maskAdded(words []string) []string {
	out, _, _ := typed(words)
	return fold(out)
}

// typed is how each of a command's words prints and what of it is hidden
// (maskWord), except the word after a flag that names a secret
// (secretFlag): that word prints as <*> whatever its shape, a file's or a
// listed word's, and is returned in named, whose parts no listed word
// spares (hideCommand). Only a flag counts: in gh secret set NAME, set
// prints.
func typed(words []string) (out, hidden, named []string) {
	out = make([]string, 0, len(words))
	for i, w := range words {
		if i > 0 && secretFlag(words[i-1]) {
			out, named = append(out, hiddenWord), append(named, w)
			continue
		}
		s, hs := maskWord(w)
		out, hidden = append(out, s), append(hidden, hs...)
	}
	return out, hidden, named
}

// secretFlag is a flag that carries no value of its own and names a secret
// (--password, --api-key, -token, --auth=): the word after it is the value.
func secretFlag(w string) bool {
	name, value, _ := strings.Cut(w, "=")
	return strings.HasPrefix(name, "-") && value == "" && namesSecret(name)
}

// namesSecret is whether w is a secret's name to the secret screen
// (secretshape.SecretNamed), each '-' read as '_': the screen writes its
// names with '_' (api_key, _auth, _pass), and a flag or an error line
// writes them with '-' (--api-key, --auth, invalid api-key WORD).
func namesSecret(w string) bool {
	return secretshape.SecretNamed(strings.ReplaceAll(w, "-", "_"))
}

// maskWord is how one command word prints, and what of it is hidden: the
// strings whose parts the template must not show (hideCommand).
//
//	a known word, -x, --name, a path   prints whole
//	--name=value, -known=value         the name prints, the value is <*> and hidden
//	-xvalue, any other -word           -x<*>; the value and the whole word are hidden
//	anything else                      <*>; the word is hidden
//
// The whole word is hidden with a glued short flag's value because episode's
// mask trims a word's leading dash: -pWORD repeated in an error shows as
// pWORD, whose part is the word less its dash (wordParts).
func maskWord(w string) (string, []string) {
	switch {
	case knownWord(w), shortFlag(w), pathWord(w):
		return w, nil
	case strings.HasPrefix(w, "--"):
		name, value, glued := strings.Cut(w[2:], "=")
		if flagName(name) {
			if !glued || value == "" {
				return w, nil
			}
			return "--" + name + "=" + hiddenWord, []string{value}
		}
	case strings.HasPrefix(w, "-"):
		if name, value, glued := strings.Cut(w, "="); glued && knownWord(name) {
			return name + "=" + hiddenWord, []string{value}
		}
		if r, n := utf8.DecodeRuneInString(w[1:]); unicode.IsLetter(r) || unicode.IsDigit(r) {
			return w[:1+n] + hiddenWord, []string{w[1+n:], w}
		}
	}
	return hiddenWord, []string{w}
}

// shortFlag is a dash and one letter or digit (-p, -1).
func shortFlag(w string) bool {
	if len(w) < 2 || w[0] != '-' || w[1] == '-' {
		return false
	}
	r, n := utf8.DecodeRuneInString(w[1:])
	return 1+n == len(w) && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

// flagName is a long flag's name that may print: a letter, then letters,
// digits, '-', '_' or '.', and nothing the secret screen would replace.
func flagName(name string) bool {
	for i, r := range name {
		ok := unicode.IsLetter(r) || i > 0 && (unicode.IsDigit(r) || r == '-' || r == '_' || r == '.')
		if !ok {
			return false
		}
	}
	return name != "" && !secretshape.Secretish("--"+name)
}

// pathWord is a word written as a path that may print: ./ and what follows
// it (./..., ./scripts/run), or a name that ends in a file's extension as
// episode reads one (fileShaped). A flag, an assignment, quoted text and
// anything the secret screen would replace are no path here.
func pathWord(w string) bool {
	if w == "" || w[0] == '-' || strings.ContainsAny(w, "=\"'`\\") || strings.ContainsFunc(w, unicode.IsSpace) {
		return false
	}
	// A user and a password ride in a word with an '@' (name@pass.ext) or a
	// ':' before its extension (admin:my.pass), which only looks like a file.
	if strings.Contains(w, "@") || strings.Contains(strings.TrimSuffix(w, path.Ext(w)), ":") {
		return false
	}
	if !strings.HasPrefix(w, "./") && !fileShaped(w) {
		return false
	}
	return !secretshape.Secretish(w)
}

// fileShaped is a word ending in a file's extension as episode's hasExt
// reads one: a dot and one to five runes, a letter first, then letters,
// digits, '-', '_' or ':', after a name that is no number.
func fileShaped(w string) bool {
	ext := path.Ext(w)
	base := strings.TrimSuffix(w, ext)
	if len(ext) < 2 || len(ext) > 6 || base == "" || strings.HasSuffix(base, "/") || strings.Trim(base, "0123456789.") == "" {
		return false
	}
	for i, r := range ext[1:] {
		ok := unicode.IsLetter(r) || i > 0 && (unicode.IsDigit(r) || r == '-' || r == '_' || r == ':')
		if !ok {
			return false
		}
	}
	return true
}

// hideNamed is the template with each word after a secret's name masked
// (wrong password WORD, invalid api-key WORD): the name says what the next
// word is. Episode's mask has already cut the punctuation off the name's
// ends.
func hideNamed(template string) string {
	ws := strings.Fields(template)
	out := slices.Clone(ws)
	changed := false
	for i := 1; i < len(ws); i++ {
		if namesSecret(strings.TrimRight(ws[i-1], ":=")) {
			out[i], changed = hiddenWord, true
		}
	}
	if !changed {
		return template
	}
	return strings.Join(fold(out), " ")
}

// hideCommand is the template with every word masked that holds a string
// the failing command's words hide (typed): the error line that repeats a
// typed password (command not found: WORD, invalid value (WORD), user
// name:WORD) shows <*> where it stood. A hidden string is looked for two
// ways.
//
// By its parts (wordParts): a template word with the same part is <*>. A
// part under four letters or digits hides nothing, and nor does a known
// word (an error's own words, which a commit message may share), unless it
// is a part of the value after a flag that names a secret.
//
// Whole, lowercased with the signs at its ends trimmed, when it holds four
// letters or digits and a sign inside it (ab!cd#ef, whose parts are all
// short): a template word that contains it is <*>. A string with no sign
// inside is its one part already and is not looked for whole, so that a
// hidden main does not hide domain.
func hideCommand(template string, words []string) string {
	_, hidden, named := typed(words)
	var parts, whole []string
	for i, h := range slices.Concat(hidden, named) {
		spared := i < len(hidden)
		for _, p := range wordParts(h) {
			if !spared || (alnumCount(p) >= 4 && !knownWord(p)) {
				parts = append(parts, p)
			}
		}
		if t := strings.ToLower(strings.TrimFunc(h, notAlnum)); alnumCount(t) >= 4 && strings.ContainsFunc(t, breaksPart) {
			whole = append(whole, t)
		}
	}
	if len(parts)+len(whole) == 0 {
		return template
	}
	ws := strings.Fields(template)
	changed := false
	for i, w := range ws {
		low := strings.ToLower(w)
		if slices.ContainsFunc(wordParts(w), func(p string) bool { return slices.Contains(parts, p) }) ||
			slices.ContainsFunc(whole, func(t string) bool { return strings.Contains(low, t) }) {
			ws[i], changed = hiddenWord, true
		}
	}
	if !changed {
		return template
	}
	return strings.Join(fold(ws), " ")
}

// wordParts are the parts of s cut at every rune that is not a letter, a
// digit, '-' or '_', lowercased, each with the dashes and underscores at its
// ends trimmed as episode's mask trims them from a word's ends.
func wordParts(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, breaksPart) {
		if p = strings.Trim(p, "-_"); p != "" {
			out = append(out, strings.ToLower(p))
		}
	}
	return out
}

// breaksPart is a sign that wordParts cuts at: a rune that is not a letter,
// a digit, '-' or '_'.
func breaksPart(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_'
}

// notAlnum is a rune that is not a letter or a digit.
func notAlnum(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

// alnumCount is the number of letters and digits in s.
func alnumCount(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return n
}

// fold drops each <*> that follows another, as episode's mask does.
func fold(ws []string) []string {
	out := ws[:0:0]
	for _, w := range ws {
		if w == hiddenWord && len(out) > 0 && out[len(out)-1] == hiddenWord {
			continue
		}
		out = append(out, w)
	}
	return out
}

// knownWord is whether w prints as it is: a word of a runner row, of the
// shell and the tools beside it, a verb or flag of those, or a word of an
// error message. The match is exact.
func knownWord(w string) bool {
	return runnerWord(w) || shellWord(w) || verbWord(w) || flagWord(w) || errorWord(w)
}

// runnerWords are the words of every runner row (shape.RunnerNames),
// sorted, built on first use: the programs, verbs and flags of every
// language's test, lint, typecheck, scan and build commands.
var runnerWords = sync.OnceValue(func() []string {
	var out []string
	for _, row := range shape.RunnerNames() {
		out = append(out, strings.Fields(row)...)
	}
	slices.Sort(out)
	return slices.Compact(out)
})

func runnerWord(w string) bool {
	_, ok := slices.BinarySearch(runnerWords(), w)
	return ok
}

// shellWord is an operator the shell reads between words, a program of the
// shell, or a tool of version control, containers or infrastructure. None
// names a language. Switches rather than maps: a package-level map is built
// at process start.
func shellWord(w string) bool {
	switch w {
	case "|", "||", "&&", ";", "&", ">", ">>", "<", "<<", "2>", "2>>", "&>", "2>&1", "1>&2", "--", "-", "!",
		"(", ")", "{", "}", "[", "]", "[[", "]]":
		return true
	case "sh", "bash", "zsh", "env", "sudo", "time", "timeout", "nohup", "nice", "xargs", "command", "eval",
		"source", "export", "cd", "pushd", "popd", "set", "unset", "true", "false", "echo", "printf", "cat",
		"ls", "pwd", "mkdir", "rm", "rmdir", "cp", "mv", "ln", "touch", "chmod", "chown", "find", "grep", "rg",
		"sed", "awk", "head", "tail", "wc", "sort", "uniq", "cut", "tr", "tee", "diff", "patch", "tar", "zip",
		"unzip", "gzip", "jq", "yq", "curl", "wget", "ssh", "scp", "rsync", "sshpass", "kill", "pkill", "ps",
		"lsof", "sleep", "date", "which", "base64", "openssl", "shasum", "sha256sum", "md5sum", "psql",
		"mysql", "redis-cli", "sqlite3", "mongosh":
		return true
	case "git", "gh", "hg", "svn", "docker", "docker-compose", "podman", "kubectl", "helm", "kustomize",
		"minikube", "terraform", "tofu", "terragrunt", "ansible", "ansible-playbook", "packer", "vagrant",
		"pulumi", "aws", "gcloud", "az", "just", "pre-commit", "Makefile", "Dockerfile":
		return true
	}
	return false
}

// verbWord is a subcommand of the tools above or of a runner.
func verbWord(w string) bool {
	switch w {
	case "install", "add", "remove", "uninstall", "update", "upgrade", "lint", "fmt", "format", "clean",
		"start", "stop", "restart", "serve", "dev", "watch", "init", "plan", "apply", "destroy", "validate",
		"import", "output", "get", "describe", "logs", "create", "delete", "deploy", "rollout", "push",
		"pull", "commit", "status", "log", "show", "checkout", "switch", "merge", "rebase", "reset",
		"restore", "stash", "fetch", "clone", "branch", "tag", "compose", "up", "down", "verify", "package",
		"compile", "bench", "doc", "mod", "tidy", "download", "generate", "list", "migrate", "coverage",
		"ci", "publish", "release", "login", "logout", "version", "help", "config", "info", "workspace",
		"refresh", "state", "shell", "cache", "pr", "view", "cherry-pick", "revert", "blame":
		return true
	}
	return false
}

// flagWord is a flag of one dash and a long name that the tools read (the
// test runner's -race and -run, find's -name, terraform's -out): a longer
// one-dash word prints as its dash, its first rune and <*> (maskWord).
func flagWord(w string) bool {
	switch w {
	case "-race", "-run", "-count", "-cover", "-covermode", "-coverprofile", "-coverpkg", "-timeout",
		"-bench", "-benchmem", "-benchtime", "-short", "-tags", "-json", "-failfast", "-parallel", "-cpu",
		"-shuffle", "-fuzz", "-fuzztime", "-skip", "-list", "-trimpath", "-ldflags", "-gcflags", "-mod",
		"-exec", "-vet", "-name", "-iname", "-type", "-path", "-prune", "-print", "-print0", "-delete",
		"-maxdepth", "-mindepth", "-mtime", "-newer", "-size", "-out", "-var", "-var-file", "-target",
		"-auto-approve", "-input", "-lock", "-refresh", "-chdir", "-backend-config", "-upgrade",
		"-reconfigure", "-recursive", "-check", "-diff", "-write", "-jar", "-cp", "-classpath", "-version",
		"-help", "-Wall", "-Werror":
		return true
	}
	return false
}

// errorWord is a word of an error message's own, of four letters or more
// (a shorter part hides nothing unless it is a part of the value after a
// flag that names a secret; hideCommand): a commit message or a test name
// that shares one with the error line masks nothing by it.
func errorWord(w string) bool {
	switch w {
	case "error", "errors", "failed", "failing", "failure", "failures", "fail", "fails", "fatal",
		"panic", "panicked", "cannot", "unable", "found", "such", "file", "files", "directory",
		"module", "modules", "command", "unknown", "invalid", "missing", "expected", "unexpected",
		"argument", "arguments", "option", "options", "flag", "flags", "permission", "denied", "timed",
		"refused", "connection", "exit", "exited", "code", "undefined", "declared", "used", "named",
		"name", "type", "value", "values", "syntax", "warning", "warnings", "passed", "line", "usage",
		"required", "requires", "unrecognized", "unsupported", "deprecated", "killed", "aborted",
		"exception", "traceback", "assertion", "assert", "null", "pointer", "reference", "index",
		"range", "cause", "caused", "because", "does", "could", "would", "should", "have", "this", "that",
		"while", "when", "already", "exists", "exist", "empty", "access", "from", "with", "into", "only",
		"must", "been", "were", "there", "after", "before", "same", "running", "returned", "return", "call",
		"called", "function", "method", "class", "object", "string", "number", "read", "write", "open",
		"closed", "path", "user", "host", "port", "server", "request", "response":
		return true
	}
	return false
}
