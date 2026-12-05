package episode

import (
	"path"
	"path/filepath"
	"strings"
	"unicode"
)

// wrapper is whether a word runs the command after it, so the program is the
// word it wraps. Each is a POSIX or near-universal shell utility, not a
// language's tool. Switches rather than maps: a package-level map is built at
// process init, which every hook process would pay once this is linked.
func wrapper(w string) bool {
	switch w {
	case "env", "sudo", "time", "nice", "nohup", "command", "exec", "timeout", "stdbuf", "xargs":
		return true
	}
	return false
}

// valueFlag is whether a wrapper's flag takes the next word as its value
// (sudo -u deploy, timeout -s KILL), so that word is not the program.
func valueFlag(wrapper, flag string) bool {
	switch wrapper {
	case "sudo":
		switch flag {
		case "-u", "-g", "-C", "-D", "-h", "-p", "-r", "-t", "-U", "-R",
			"--user", "--group", "--close-from", "--chdir", "--host", "--prompt", "--role", "--type", "--other-user", "--chroot":
			return true
		}
	case "env":
		switch flag {
		case "-u", "-C", "-S", "--unset", "--chdir", "--split-string":
			return true
		}
	case "timeout":
		return flag == "-s" || flag == "-k" || flag == "--signal" || flag == "--kill-after"
	case "nice":
		return flag == "-n" || flag == "--adjustment"
	case "stdbuf":
		switch flag {
		case "-i", "-o", "-e", "--input", "--output", "--error":
			return true
		}
	case "xargs":
		switch flag {
		case "-n", "-P", "-I", "-L", "-d", "-s", "-E",
			"--max-args", "--max-procs", "--max-lines", "--delimiter", "--max-chars", "--eof", "--arg-file":
			return true
		}
	}
	return false
}

// keyword is the shell's own grammar at the start of a segment: strip passes
// over the word and reads the command after it (then make, ! test -f x,
// while pgrep x); skip drops the segment, which names no command (for f in
// *.py, done, fi).
func keyword(w string) (strip, skip bool) {
	switch w {
	case "do", "then", "else", "elif", "if", "while", "until", "!", "{":
		return true, false
	case "for", "select", "case", "done", "fi", "esac", "}":
		return false, true
	}
	return false, false
}

// setup is whether a word opens a shell segment that prepares the next one
// rather than doing the work.
func setup(w string) bool {
	switch w {
	case "cd", "pushd", "popd", "export", "source", ".", "set", "true", "unset", "ulimit", "umask":
		return true
	}
	return false
}

// commandSig is a command's program and verb: the program is the base name of
// the first word of the first segment that does the work (after setup
// segments, variable assignments and wrappers); the verb is up to two
// word-shaped arguments after it, stopping at the first argument that is not
// word-shaped (a path, a pattern) and, once a verb word is read, at the first
// flag: what follows a flag may be its value (go test -run TestFoo, cargo
// test --package core_lib), which would make one act two kinds of act.
//
// Flags in front of the first verb word are passed over one word at a time,
// and a number right after one is the flag's value (make -j 8 test). A
// leading flag's word value cannot be told from a verb word without knowing
// the tool, so it is still read as one (kubectl -n prod get pods -> "prod
// get", pytest -k login -> "login"); the replay benchmark measures how often.
//
//	"cd web && npx jest src/a.test.ts"  -> "npx", "jest"
//	"python -m pytest -q tests/"         -> "python", "pytest"
//	"terraform plan -out=x"              -> "terraform", "plan"
//	"npm run build"                      -> "npm", "run build"
//	"go test -run TestFoo ./pkg/a"       -> "go", "test"
func commandSig(cmd string) (program, verb string) {
	for _, seg := range segments(cmd) {
		words := unwrap(grammar(fields(seg)))
		if len(words) == 0 || setup(words[0]) {
			continue
		}
		program = path.Base(words[0])
		var verbs []string
		flag := false // the word before is a flag in front of the verb
		for _, w := range words[1:] {
			if strings.HasPrefix(w, "-") {
				if len(verbs) > 0 {
					break
				}
				flag = true
				continue
			}
			if flag && isNumber(w) {
				flag = false
				continue
			}
			if !wordShaped(w) || len(verbs) == 2 {
				break
			}
			verbs = append(verbs, w)
			flag = false
		}
		return program, strings.Join(verbs, " ")
	}
	return "", ""
}

// segments splits a command line on the shell's list and pipe operators,
// outside quotes.
func segments(cmd string) []string {
	var out []string
	var b strings.Builder
	var quote rune
	rs := []rune(cmd)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
			b.WriteRune(r)
		case r == '\'' || r == '"':
			quote = r
			b.WriteRune(r)
		case r == ';' || r == '|' || r == '&' || r == '\n':
			if s := strings.TrimSpace(b.String()); s != "" {
				out = append(out, s)
			}
			b.Reset()
		default:
			b.WriteRune(r)
		}
	}
	if s := strings.TrimSpace(b.String()); s != "" {
		out = append(out, s)
	}
	return out
}

// fields splits a segment into words, keeping quoted text whole without its
// quotes.
func fields(seg string) []string {
	var out []string
	var b strings.Builder
	var quote rune
	in := false
	for _, r := range seg {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				b.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, in = r, true
		case unicode.IsSpace(r):
			if in {
				out = append(out, b.String())
				b.Reset()
				in = false
			}
		default:
			b.WriteRune(r)
			in = true
		}
	}
	if in {
		out = append(out, b.String())
	}
	return out
}

// grammar passes over the shell keywords in front of a segment's command,
// and the parentheses of a subshell written against its words ((cd web,
// test)); a segment that is all grammar yields no words.
func grammar(words []string) []string {
	if n := len(words); n > 0 {
		words = append([]string(nil), words...)
		words[0] = strings.TrimLeft(words[0], "(")
		words[n-1] = strings.TrimRight(words[n-1], ")")
		if words[0] == "" {
			words = words[1:]
		}
		if n := len(words); n > 0 && words[n-1] == "" {
			words = words[:n-1]
		}
	}
	for len(words) > 0 {
		strip, skip := keyword(words[0])
		switch {
		case skip:
			return nil
		case strip:
			words = words[1:]
		default:
			return words
		}
	}
	return words
}

// unwrap passes over the variable assignments and wrappers in front of a
// segment's program, in any order (sudo env X=1 tool).
func unwrap(words []string) []string {
	for len(words) > 0 {
		switch {
		case isAssignment(words[0]):
			words = words[1:]
		case wrapper(path.Base(words[0])):
			words = skipWrapperArgs(path.Base(words[0]), words[1:])
		default:
			return words
		}
	}
	return words
}

func isAssignment(w string) bool {
	i := strings.IndexByte(w, '=')
	return i > 0 && !strings.ContainsAny(w[:i], "/-.")
}

// skipWrapperArgs passes over a wrapper's own flags, the value of a flag that
// takes one, and, for one that takes a number first (timeout 30, nice -n 5),
// that number.
func skipWrapperArgs(wrapper string, words []string) []string {
	for len(words) > 0 {
		switch w := words[0]; {
		case valueFlag(wrapper, w) && len(words) > 1:
			words = words[2:]
		case strings.HasPrefix(w, "-") || isNumber(w):
			words = words[1:]
		default:
			return words
		}
	}
	return words
}

// isNumber is a number, or a duration with one unit letter (30, 1.5, 10s,
// 2m).
func isNumber(w string) bool {
	if w == "" || w[0] < '0' || w[0] > '9' {
		return false
	}
	n := strings.TrimRight(w, "smhd")
	return len(w)-len(n) <= 1 && strings.Trim(n, "0123456789.") == ""
}

// wordShaped is a word that names something: letters first, then letters,
// digits, '-', '_' or ':'.
func wordShaped(w string) bool {
	for i, r := range w {
		switch {
		case unicode.IsLetter(r):
		case i > 0 && (unicode.IsDigit(r) || r == '-' || r == '_' || r == ':'):
		default:
			return false
		}
	}
	return w != ""
}

// cmdPath is a word of a command that looks like a path, and the directory
// the shell reads it in: the call's working directory, or where a cd before
// it in the same command line went.
type cmdPath struct {
	word, dir string
}

// pathWords are the words of a command that look like paths: they hold a
// separator or end in a file extension. A word that names a part of a file
// (file::name) is the file, and a pattern for everything below a directory
// (dir/...) is the directory, so a run narrowed to one test or one package
// lies inside the run it narrows.
//
// Some words have a path's shape and name no file in the repository, and are
// passed over: a URL or an address (://, @), the target of a redirection
// (> out.log, 2>err.log), and every line of a here-document's body. A cd or
// pushd moves dir for the segments after it; one to a directory that cannot
// be read from the command (cd -, cd ~, cd $DIR) ends the words, since what
// follows is read in an unknown place. Whether a word that is left is a path
// is for the session to say (session.admits).
func pathWords(cmd, dir string) []cmdPath {
	var out []cmdPath
	for _, seg := range segments(heredocHead(cmd)) {
		words := fields(seg)
		if g := grammar(words); len(g) > 0 && (g[0] == "cd" || g[0] == "pushd") {
			to := ""
			for _, w := range g[1:] {
				if !strings.HasPrefix(w, "-") {
					to = w
					break
				}
			}
			if to == "" || strings.HasPrefix(to, "~") || strings.ContainsAny(to, "$`") {
				return out
			}
			if path.IsAbs(filepath.ToSlash(to)) {
				dir = to
			} else {
				dir = path.Join(filepath.ToSlash(dir), filepath.ToSlash(to))
			}
			continue
		}
		target := false
		for _, w := range words {
			if target {
				target = false
				continue
			}
			if op, glued := redirection(w); op {
				target = glued == ""
				continue
			}
			if strings.Contains(w, "://") || strings.Contains(w, "@") {
				continue
			}
			if strings.HasPrefix(w, "-") {
				if i := strings.IndexByte(w, '='); i > 0 {
					w = w[i+1:]
				} else {
					continue
				}
			}
			if strings.ContainsFunc(w, unicode.IsSpace) {
				continue // quoted text, such as a message, not a path
			}
			if i := strings.Index(w, "::"); i > 0 {
				w = w[:i]
			}
			w = strings.TrimSuffix(w, "/...")
			if strings.Contains(w, "/") || hasExt(w) {
				out = append(out, cmdPath{word: w, dir: dir})
			}
		}
	}
	return out
}

// redirection is whether a word is a redirection operator (>, >>, 2>, &>,
// <, <<), and the target written against it (>out.log), "" when the target
// is the next word.
func redirection(w string) (op bool, glued string) {
	r := strings.TrimLeft(w, "0123456789&")
	if r == "" || r[0] != '>' && r[0] != '<' {
		return false, ""
	}
	return true, strings.TrimLeft(r, "<>|&")
}

// heredocHead is a command line up to the end of the line that opens a
// here-document (<<EOF, <<'EOF', <<-EOF): the lines after it are the
// document's body, text fed to the command rather than words of it, until
// the delimiter, and are dropped whole along with whatever follows them.
func heredocHead(cmd string) string {
	var quote rune
	open := false
	for i, r := range cmd {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
		case r == '<' && strings.HasPrefix(cmd[i:], "<<") && !strings.HasPrefix(cmd[i:], "<<<") && (i == 0 || cmd[i-1] != '<'):
			open = true
		case r == '\n' && open:
			return cmd[:i]
		}
	}
	return cmd
}

func hasExt(w string) bool {
	ext := path.Ext(w)
	return len(ext) > 1 && len(ext) <= 6 && wordShaped(ext[1:]) && !isNumber(strings.TrimSuffix(w, ext))
}
