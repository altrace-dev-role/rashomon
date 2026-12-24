package shape

import (
	"encoding/json"
	"path"
	"slices"
	"strings"
)

// AnyWordsRulesVersion is the first rules version whose post hook reads a call
// that names no runner and launches nothing for a failing summary. A record
// written before it keeps its reading (gateout.OtherRun).
const AnyWordsRulesVersion = 31

// ShowsText reports a shell line whose every command only shows text: it
// prints, reads or filters what is already there and starts no other program
// (rules version 31). The post hook reads the output of a line that names no
// runner and launches nothing for a failing summary only where this is false:
// an old log shown by cat is no run, and any other line may have run the tests
// in words no list of ours knows.
//
// It is a list of what is left unread, never of what is read, so a program
// missing on it costs a wrong doubt, which one plain run clears, and can hide
// no failure. It is false at every doubt: another tool, a line the tokenizer
// cannot vouch for, a program it cannot name, a command or process
// substitution, a program or a condition not listed (showsText), a variable
// set that names a program one of those listed starts (startsFrom).
//
// readsOrPrints is another question, whether a later stage may write a file,
// and stays as it is.
func ShowsText(toolName string, toolInput json.RawMessage) bool {
	if verbForTool(toolName) != VerbExecute {
		return false
	}
	cmd, ok := commandField(toolInput)
	if !ok || controlByte(cmd) {
		return false
	}
	toks, err := (&listReading{cmd: cmd}).tokens()
	if err != nil || writesIn(toks, 0, len(toks)).substitution {
		return false
	}
	if slices.ContainsFunc(toks, assignsProgram) {
		return false
	}
	// The shell runs a substitution in a here-document's body, which the tokens
	// leave out. A body whose delimiter is quoted is text as it stands.
	if _, expands := hereDocs(toks); expands && strings.ContainsAny(cmd, "$`") {
		return false
	}
	shows := true
	walked := eachCommand(toks, true, func(c Command, _ int) bool {
		shows = commandShowsText(c)
		return !shows
	})
	return walked && shows
}

// commandShowsText reports c on one of showsText's lists, under its
// program's condition where it has one.
func commandShowsText(c Command) bool {
	if len(c.Words) == 0 {
		return false
	}
	name, args := path.Base(c.Words[0]), c.Words[1:]
	if name == "export" && slices.ContainsFunc(args, exportsProgram) {
		return false
	}
	if slices.Contains(showsText.any, name) {
		return true
	}
	if refused, ok := showsText.unless[name]; ok {
		return !slices.ContainsFunc(args, func(arg string) bool {
			return slices.ContainsFunc(refused, func(r string) bool { return startsOrHoldsFlag(arg, r) })
		})
	}
	if words, ok := showsText.only[name]; ok {
		return slices.Contains(words, subcommandOf(name, args))
	}
	switch name {
	case "sed":
		return sedShowsText(args)
	case "awk", "gawk", "mawk", "nawk":
		return awkShowsText(args)
	}
	return false
}

// startsFrom are the variables whose value is a program that one of showsText's
// starts: git's pager and external diff, and the settings git reads from its
// environment or from a file it names, which may name either; the ssh git
// connects with; gh's pager; the settings file ripgrep reads, which may name a
// preprocessor (--pre); less's input filters; bat's pager; and the pagers and
// editors a program falls back to. startsFromPrefix opens the numbered names
// of git's settings (GIT_CONFIG_KEY_0).
var startsFrom = []string{
	"GIT_PAGER", "GIT_EXTERNAL_DIFF", "GIT_CONFIG_PARAMETERS", "PAGER", "BAT_PAGER", "LESSOPEN", "LESSCLOSE",
	"MANPAGER", "DIFFPROG", "EDITOR", "VISUAL",
	"GH_PAGER", "GIT_CONFIG_GLOBAL", "GIT_SSH_COMMAND", "RIPGREP_CONFIG_PATH",
}

const startsFromPrefix = "GIT_CONFIG_KEY_"

// assignsProgram reports a word that sets one of startsFrom, wherever it
// stands: before a program it is that program's, and alone it changes a
// variable the shell may export already. An argument of the same form (echo
// PAGER=x) is a wrong doubt.
func assignsProgram(t token) bool {
	return !t.meta && isShellAssignment(t) && namesProgram(variableOf(t.text))
}

// exportsProgram reports an argument of export that gives one of startsFrom to
// the programs after it, quoted or not, or whose name the shell expands, which
// may be any of them.
func exportsProgram(arg string) bool {
	if strings.HasPrefix(arg, "-") {
		return false
	}
	name := variableOf(arg)
	return !isName(name) || namesProgram(name)
}

func namesProgram(name string) bool {
	return slices.Contains(startsFrom, name) || strings.HasPrefix(name, startsFromPrefix)
}

// variableOf is the name word sets: what stands before its =, += or
// subscript, or all of it where it has none.
func variableOf(word string) string {
	if i := strings.IndexAny(word, "+=["); i >= 0 {
		return word[:i]
	}
	return word
}

// startsOrHoldsFlag reports arg as refused: it starts with refused, or refused
// is a one-letter flag and arg a cluster of such flags that holds its letter
// (fd -Hx). A value attached to another flag may hold the letter too, and then
// the line is read for nothing, which costs no failure.
func startsOrHoldsFlag(arg, refused string) bool {
	if strings.HasPrefix(arg, refused) {
		return true
	}
	return len(refused) == 2 && len(arg) > 1 && arg[0] == '-' && arg[1] != '-' && strings.IndexByte(arg, refused[1]) > 0
}

// showsText are the programs that only show text (ShowsText), pinned by
// showsTextPins from version 31 on.
var showsText = struct {
	// any: whatever its arguments are.
	any []string
	// unless: where no argument starts with one of these, each of which names
	// a program to run.
	unless map[string][]string
	// only: where its first words are one of these subcommands. git commit,
	// push, merge, rebase and checkout run hooks, a gh extension or a git
	// alias runs anything, and docker exec and run are runs.
	only map[string][]string
}{
	any: []string{
		"cat", "less", "more", "head", "tail", "ls", "grep", "wc", "stat", "file", "tree", "diff", "realpath", "pwd",
		"echo", "date", "printf",
		"cut", "uniq", "tr", "jq", "yq", "column", "nl", "od", "xxd", "strings", "tee", "sha256sum", "shasum", "md5sum",
		"cd", "pushd", "popd", "test", "true", "false", ":", "sleep", "which", "type", "export", "set", "unset",
		"du", "df", "ps", "pgrep", "curl", "wget",
		"egrep", "fgrep", "zgrep", "zcat", "gzcat", "bzcat", "xzcat", "tac", "rev", "paste", "comm", "cmp", "fold", "fmt",
		"expand", "unexpand", "basename", "dirname", "readlink", "hexdump", "base64", "printenv", "seq", "uname",
		"hostname", "whoami", "id", "col", "pr", "join",
	},
	unless: map[string][]string{
		"bat":  {"--pager"},
		"fd":   {"-x", "-X", "--exec"},
		"find": {"-exec", "-ok"},
		"rg":   {"--pre"},
		"sort": {"--compress-program"},
	},
	only: map[string][]string{
		"git": {"log", "show", "diff", "status", "grep", "blame", "branch", "tag", "rev-parse", "ls-files", "ls-tree",
			"cat-file", "describe", "remote", "config --get", "config --list", "reflog", "shortlog", "rev-list",
			"merge-base", "for-each-ref", "stash list", "stash show", "worktree list"},
		"gh":      {"api", "browse", "issue", "pr", "release", "repo", "run", "search", "status", "workflow"},
		"docker":  {"logs", "ps", "images", "inspect"},
		"kubectl": {"logs", "get", "describe"},
	},
}

// subcommandOf is the subcommand args name for program: the first word past
// the flags that may stand before it (git -C DIR, --no-pager; kubectl -n NS),
// with the word after it for the git subcommands whose second word decides.
// It is "" at any other flag, git -c among them: its value may set an alias
// or a pager.
func subcommandOf(program string, args []string) string {
	for len(args) > 0 {
		switch {
		case program == "git" && (args[0] == "--no-pager" || args[0] == "-P"):
			args = args[1:]
		case len(args) > 1 && (program == "git" && args[0] == "-C" ||
			program == "kubectl" && (args[0] == "-n" || args[0] == "--namespace" || args[0] == "--context")):
			args = args[2:]
		case strings.HasPrefix(args[0], "-"):
			return ""
		default:
			if program != "git" {
				return args[0]
			}
			return gitSubcommand(args)
		}
	}
	return ""
}

// gitSubcommand is args' git subcommand, with its next word for config, stash
// and worktree, and "" for a grep that opens its hits in a program.
func gitSubcommand(args []string) string {
	switch args[0] {
	case "config", "stash", "worktree":
		if len(args) < 2 {
			return ""
		}
		return args[0] + " " + args[1]
	case "grep":
		for _, arg := range args[1:] {
			if strings.HasPrefix(arg, "-O") || strings.HasPrefix(arg, "--open-files-in-pager") {
				return ""
			}
		}
	}
	return args[0]
}

// awkShowsText reports an awk whose program is on the line and holds nothing
// that starts another one (awkStartsNothing). The program is the first word
// past the options -F and -v; the words after it are files and assignments, so
// a log named system.log is no doubt. Any other option is one, and so is an -f
// or a -- word anywhere: a program file's text is not on the line.
func awkShowsText(args []string) bool {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		switch flag := args[0]; {
		case (flag == "-F" || flag == "-v") && len(args) > 1:
			args = args[2:]
		case len(flag) > 2 && (flag[1] == 'F' || flag[1] == 'v'):
			args = args[1:]
		default:
			return false
		}
	}
	return len(args) > 0 && awkStartsNothing(args[0]) && !slices.ContainsFunc(args[1:], func(arg string) bool {
		return strings.HasPrefix(arg, "-f") || strings.HasPrefix(arg, "--")
	})
}

// awkStartsNothing reports an awk program with no system, getline or pipe (a |
// of a regex, a string or a || is none) and no gawk @ (an indirect call or an
// extension).
func awkStartsNothing(arg string) bool {
	return !(strings.Contains(arg, "system") || strings.Contains(arg, "getline") || strings.ContainsRune(arg, '@') || awkPipeOutsideRegex(arg))
}

// awkPipeOutsideRegex reports a | in s that may be a pipe: any but the two of
// a || and one inside a /regex/ or a "string". A / opens a regex only where no
// operand can stand before it, at the start or after one of awkRegexAfter,
// blanks aside; after anything else it may be a division or a regex, so from
// there on nothing is passed over: a " or a / past it may be inside or outside
// of either. A regex awkRegexEnd or a string awkStringEnd cannot vouch for is
// a doubt too.
func awkPipeOutsideRegex(s string) bool {
	if !strings.ContainsRune(s, '|') {
		return false
	}
	const awkRegexAfter = "(,;!~{}=&"
	opens, divided := true, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '|' && i+1 < len(s) && s[i+1] == '|':
			i++
			opens = !divided
		case c == '|':
			return true
		case c == '/' && opens:
			n := awkRegexEnd(s[i+1:])
			if n < 0 {
				return true
			}
			i += n + 1
			opens = false
		case c == '/':
			opens, divided = false, true
		case c == '"' && !divided:
			n := awkStringEnd(s[i+1:])
			if n < 0 {
				return true
			}
			i += n + 1
			opens = false
		case c != ' ' && c != '\t' && c != '\n':
			opens = !divided && strings.IndexByte(awkRegexAfter, c) >= 0
		}
	}
	return false
}

// awkStringEnd is the index in s, the text past a string's opening ", of the "
// that closes it, and -1 where none does before the line ends: an escaped
// newline is a doubt too, since the " may stand in a comment, which no \
// carries on.
func awkStringEnd(s string) int {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			return i
		case '\n':
			return -1
		case '\\':
			if strings.HasPrefix(s[i+1:], "\n") {
				return -1
			}
			i++
		}
	}
	return -1
}

// awkRegexEnd is the index in s, the text past a regex's opening /, of the /
// that closes it, and -1 at every doubt: no close; a newline, which no regex
// holds; a quote, since a / inside a string would run on past the string's
// end into the program; a bracket expression that holds a /, which some awks
// take for the close and some do not, or a \ or a [, which move its end.
func awkRegexEnd(s string) int {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '/':
			return i
		case '"', '\n':
			return -1
		case '\\':
			if i++; i < len(s) && s[i] == '\n' {
				return -1
			}
		case '[':
			from := i + 1
			if from < len(s) && s[from] == '^' {
				from++
			}
			// A ] that comes first is one of the characters.
			end := -1
			if from < len(s) {
				end = strings.IndexByte(s[from+1:], ']')
			}
			if end < 0 || strings.ContainsAny(s[from:from+1+end], "/\"\\[\n") {
				return -1
			}
			i = from + 1 + end
		}
	}
	return -1
}

// sedShowsText reports a sed whose every script is read whole by sedCommandsShowText:
// GNU sed's e command, and the e flag of its s, run a command. A flag other
// than -n, -E and -r, alone, in one word or by their long names, and -e, whose
// script may be attached or follow them (-ne), is a doubt: -i, -f and -s among
// them. Past a -- every word is a script or a file.
func sedShowsText(args []string) bool {
	scripts, flags := 0, true
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if flags && len(arg) > 1 && arg[0] == '-' {
			switch arg {
			case "--":
				flags = false
				continue
			case "--quiet", "--silent", "--regexp-extended":
				continue
			}
			rest := strings.TrimLeft(arg[1:], "nEr")
			if rest == "" {
				continue
			}
			if rest[0] != 'e' {
				return false
			}
			if arg = rest[1:]; arg == "" {
				if i++; i == len(args) {
					return false
				}
				arg = args[i]
			}
		} else if scripts > 0 {
			continue
		}
		if !sedCommandsShowText(arg) {
			return false
		}
		scripts++
	}
	return scripts > 0
}

// sedCommandsShowText reports s as commands, split by `;`, a newline or a
// block's braces, each an optional address or two and one of the commands that
// only move, print or drop lines (p, P, d, D, q, Q, =, n, N, h, H, g, G, x), a
// y, or an s with the flags g, p, i, I and digits. Anything else is a doubt:
// e runs a command, w and W write a file, r and R read one.
func sedCommandsShowText(s string) bool {
	for {
		s = strings.TrimLeft(s, " \t;\n")
		if s == "" {
			return true
		}
		var ok bool
		if s, ok = sedAddress(s); !ok {
			return false
		}
		if strings.HasPrefix(s, ",") {
			if s, ok = sedAddress(strings.TrimLeft(s[1:], " +")); !ok {
				return false
			}
		}
		s = strings.TrimLeft(s, " !")
		if s == "" {
			return false
		}
		switch command := s[0]; command {
		case '{':
			s = s[1:]
			continue
		case 'p', 'P', 'd', 'D', 'q', 'Q', '=', 'n', 'N', 'h', 'H', 'g', 'G', 'x', '}':
			s = s[1:]
		case 's', 'y':
			if len(s) < 2 {
				return false
			}
			// A [ opens a bracket only in an s's regex: in its replacement and
			// in a y's strings it is a character.
			past := pastDelimiter
			if command == 's' {
				past = pastRegex
			}
			rest, ok := past(s[2:], s[1])
			if !ok {
				return false
			}
			if rest, ok = pastDelimiter(rest, s[1]); !ok {
				return false
			}
			if s = rest; command == 's' {
				s = strings.TrimLeft(s, "gpiI0123456789")
			}
		default:
			return false
		}
		if s = strings.TrimLeft(s, " \t"); s != "" && strings.IndexByte(";\n}", s[0]) < 0 {
			return false
		}
	}
}

// sedAddress is s past one address: a line number, `$`, a /pattern/ or a
// \%pattern%, whose delimiter is any character; s itself where it starts with
// none, and false for a pattern with no end.
func sedAddress(s string) (string, bool) {
	switch {
	case strings.HasPrefix(s, "/"):
		return pastRegex(s[1:], '/')
	case len(s) > 1 && s[0] == '\\':
		return pastRegex(s[2:], s[1])
	case strings.HasPrefix(s, "$"):
		return s[1:], true
	}
	return strings.TrimLeft(s, "0123456789"), true
}

// pastRegex is s, the text past a regex's opening delimiter, past the one that
// closes it, false at every doubt: no close, or a bracket expression
// sedBracketEnd cannot vouch for.
func pastRegex(s string, delimiter byte) (string, bool) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case delimiter:
			return s[i+1:], true
		case '[':
			n := sedBracketEnd(s[i+1:], delimiter)
			if n < 0 {
				return "", false
			}
			i += n + 1
		}
	}
	return "", false
}

// sedBracketEnd is the index in s, the text past a bracket expression's [, of
// the ] that closes it, and -1 at every doubt: no close, a class with none
// ([:alpha:], [.x.], [=x=]), and the delimiter inside it with no backslash
// before it, which one sed takes for the regex's end and another for one of
// the characters. A ] that comes first, or after a leading ^, is a character;
// so is a backslash, which hides no ].
func sedBracketEnd(s string, delimiter byte) int {
	i := 0
	if delimiter != '^' && strings.HasPrefix(s, "^") {
		i++
	}
	if delimiter != ']' && strings.HasPrefix(s[i:], "]") {
		i++
	}
	for ; i < len(s); i++ {
		switch {
		case s[i] == delimiter:
			return -1
		case s[i] == ']':
			return i
		case s[i] == '\\' && i+1 < len(s) && s[i+1] != ']':
			i++
		case s[i] == '[' && i+1 < len(s) && strings.IndexByte(":.=", s[i+1]) >= 0:
			n := strings.Index(s[i+2:], s[i+1:i+2]+"]")
			if n < 0 || strings.IndexByte(s[i:i+2+n+2], delimiter) >= 0 {
				return -1
			}
			i += 2 + n + 1
		}
	}
	return -1
}

// pastDelimiter is s past its first delimiter that no backslash escapes.
func pastDelimiter(s string, delimiter byte) (string, bool) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case delimiter:
			return s[i+1:], true
		}
	}
	return "", false
}
