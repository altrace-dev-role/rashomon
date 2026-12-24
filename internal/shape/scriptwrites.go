// This file is AfterRun's reading of a perl's or a sed's program text for a
// write no word of the line names (scriptMayWrite), moved here from
// writetargets.go when that file passed Law 10's five hundred lines.

package shape

import (
	"slices"
	"strings"
)

// scriptMayWrite reports a stage past the run whose program, the token at at
// in a stage that ends at e, is a perl or a sed whose program text may write
// a file no word of the stage names. name is the program's, read through the
// launchers that run it (unwrapped): `uv run perl -e unlink` is perl's stage.
//
// programWrites reads an unarmed editor as writing nothing, which holds for
// the print it is most often run for and for no more: perl runs any program
// its words or its file give it (`perl -e unlink`, `perl fix.pl`), and sed's
// w and W commands and the w flag of its s write a file, as its e runs a
// command (`sed 's/x/y/w out'`). So perl reads as writing unless a word before
// its program only prints and exits (perlPrintsOnly), and sed unless every
// script is read whole as commands that only show text (sedShowsText, the
// reading ShowsText takes): a script in a file and a flag that reading does
// not know are a doubt, and a doubt writes. The stage's words are its own,
// redirections left out (nextArg).
//
// An armed editor (inPlaceEdit) is read too. Its stage names the files it
// edits and nothing of what its program text does beside: `sed -i 's/a/b/w
// src/b.py' src/a.py` writes b.py, and `perl -pi -e 'BEGIN{unlink "b.py"}'
// a.py` removes it (RT6-1b H4). sed's scripts are read as an unarmed sed's,
// the words that arm it left out (sedUnarmed); perl's must be substitutions
// and nothing else (perlEditsOnly).
//
// A word the shell rewrites (shellExpanded) is a doubt wherever it stands in
// either's stage: `sed "$cmd" a.py` runs whatever $cmd holds, and read as
// written its `$c` was the last line's address.
//
// AfterRun alone asks, of the stages past a run (AfterRun.read), where a write
// no word names lets a pass stand over a file the same call changed after it.
// What WrittenPaths and may_write say of the stage is as it was.
func scriptMayWrite(toks []token, at, e int, name string) bool {
	if name != "perl" && name != "sed" {
		return false
	}
	var args []string
	for j := nextArg(toks, at+1, e); j < e; j = nextArg(toks, j+1, e) {
		if shellExpanded(toks[j]) {
			return true
		}
		args = append(args, toks[j].text)
	}
	armed := inPlaceEdit(toks[at:e])
	switch {
	case name == "sed" && armed:
		return !sedShowsText(sedUnarmed(args))
	case name == "sed":
		return !sedShowsText(args)
	}
	return !perlPrintsOnly(args) && !(armed && perlEditsOnly(args))
}

// shellExpanded reports a word the shell may rewrite before its program reads
// it: one the tokenizer cannot vouch for, one with a backtick that opens a
// substitution, or one with a `$` that opens an expansion. A `$` before
// anything else is the program's own (`sed -n "/x$/p"`), and so is the one `$`
// of a word whose `$` the shell prints as it is (token.litDollar: `sed -n
// '$p'`). The flag is the word's and not the `$`'s, so where such a word holds
// a second `$` that opens an expansion, which of the two is quoted is not
// known, and it reads as expanded: `sed '$!N;$!D'` is a doubt, the over-claim.
func shellExpanded(t token) bool {
	if t.opaque || t.ticks > 0 {
		return true
	}
	n := strings.Count(t.text, "$")
	if n == 0 || n == 1 && t.litDollar {
		return false
	}
	for i := 0; i+1 < len(t.text); i++ {
		if c := t.text[i+1]; t.text[i] == '$' && (nameByte(c, false) || strings.IndexByte("{(?!#$@*-", c) >= 0) {
			return true
		}
	}
	return false
}

// sedUnarmed is an armed sed's arguments with the words that arm it left out,
// for sedShowsText, to which -i is a flag it does not know: --in-place and
// its suffix; a cluster's in-place letter with the suffix after it, the
// letters before it kept (`-ni.bak` is `-n`); and the empty word after a bare
// -i or -I, BSD sed's suffix as a word of its own, as operands.option reads
// it. A cluster whose e or f comes first holds no in-place letter (clusterHas)
// and stays as it is.
func sedUnarmed(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case strings.HasPrefix(arg, "--in-place"):
			continue
		case clusterHas(arg, shortClusters["sed"]):
			if (arg == "-i" || arg == "-I") && i+1 < len(args) && args[i+1] == "" {
				i++
			}
			if arg = arg[:strings.IndexAny(arg, "iI")]; arg == "-" {
				continue
			}
		}
		out = append(out, arg)
	}
	return out
}

// perlPrintsOnly reports perl's arguments holding, before its program, a word
// under which it prints and exits without running one: -v, -h, and the long
// --version and --help. The options are read as perl reads them, up to its
// first operand or `--`, past the word a -e, a -E or a bare -I takes as its
// next (perlOption), since perl reads the options after it too. -c is not one:
// it runs the program's BEGIN blocks and every module it loads.
//
// -V and -V:name print the configuration from a program perl runs, in front
// of the one its other words give it and not in place of it, so they count
// only where every word is one of them (`perl -V:osname`): `perl -e CODE -V`
// and `perl -V -e CODE` are read as running CODE (RT6-1b M1).
func perlPrintsOnly(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-v", arg == "-h", arg == "--version", arg == "--help":
			return true
		case strings.HasPrefix(arg, "-V"):
			return i == 0 && !slices.ContainsFunc(args, func(a string) bool { return !strings.HasPrefix(a, "-V") })
		case len(arg) < 2 || arg[0] != '-' || arg == "--":
			return false
		}
		if _, value := perlOption(arg); value {
			i++
		}
	}
	return false
}

// perlEditsOnly reports an armed perl's arguments as ones under which it
// rewrites the files it names and does nothing else: every option word, up to
// the first operand or `--`, a cluster of -p, -n, -l, -a, -w and -0 with
// their digits, an -i with its suffix, or a -e or -E whose script is
// substitutions alone (perlSubstitutes), and one script at least. Any other
// letter is a doubt -- -M loads a module and runs what follows its name, -I,
// -x, -s, -d -- and so is a program in a file, whose text is not on the line.
func perlEditsOnly(args []string) bool {
	scripts := 0
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if len(arg) < 2 || arg[0] != '-' || arg == "--" {
			break
		}
		k := 1 + len(arg[1:]) - len(strings.TrimLeft(arg[1:], "pnlaw0123456789"))
		switch {
		case k == len(arg), arg[k] == 'i':
			continue
		case arg[k] != 'e' && arg[k] != 'E':
			return false
		}
		script := arg[k+1:]
		if script == "" {
			if i++; i == len(args) {
				return false
			}
			script = args[i]
		}
		if !perlSubstitutes(script) {
			return false
		}
		scripts++
	}
	return scripts > 0
}

// perlSubstitutes reports s, a perl program, as s///, tr/// and y///
// statements and nothing else, split by `;` or a newline, none of which runs
// code: the s takes the flags g, i, m, s and x and not e, which evaluates its
// replacement; the delimiter is one punctuation byte, not a bracket's pair;
// and no statement has a modifier or a second expression after it.
//
// An s interpolates its pattern and its replacement, and an interpolation
// runs code where it holds a block or a subscript: `@{[ unlink "b.py" ]}`,
// `${\ ... }`, `$h{...}`, `$a[...]`, and the pattern's own `(?{ ... })`. So
// the program holds no `@`, `{` or backtick at all, and a `$` is the last
// line's anchor or a plain variable (`$1`, `$&`): a name, and then no `[`,
// `-`, `:`, `#` or `$` (plainDollars). A quantifier's braces and an escaped
// `\@` are refused with them, the over-claim.
func perlSubstitutes(s string) bool {
	if strings.ContainsAny(s, "@{`") {
		return false
	}
	for {
		if s = strings.TrimLeft(s, " \t;\n"); s == "" {
			return true
		}
		flags, parts := "gimsx", s
		switch {
		case strings.HasPrefix(s, "tr"):
			flags, s = "cdsr", s[2:]
		case s[0] == 'y':
			flags, s = "cdsr", s[1:]
		case s[0] == 's':
			s = s[1:]
		default:
			return false
		}
		if s == "" || strings.IndexByte("/|,!#%:=+~^.?'\"", s[0]) < 0 {
			return false
		}
		d, ok := s[0], false
		if s, ok = pastDelimiter(s[1:], d); ok {
			s, ok = pastDelimiter(s, d)
		}
		if !ok || !plainDollars(parts[:len(parts)-len(s)]) {
			return false
		}
		s = strings.TrimLeft(strings.TrimLeft(s, flags), " \t")
		if s != "" && s[0] != ';' && s[0] != '\n' {
			return false
		}
	}
}

// plainDollars reports text, one substitution of a perl program, each of
// whose `$` is followed by a `&` or a name, which may be empty (the anchor),
// and then by no `[`, `-`, `:`, `#` or `$` (perlSubstitutes): a subscript, an
// arrow, a package's name, an array's last index or a dereference.
func plainDollars(text string) bool {
	for i := 0; i < len(text); i++ {
		if text[i] != '$' {
			continue
		}
		j := i + 1
		if j < len(text) && text[j] == '&' {
			j++
		}
		for j < len(text) && nameByte(text[j], false) {
			j++
		}
		if j < len(text) && strings.IndexByte("[-:#$", text[j]) >= 0 {
			return false
		}
	}
	return true
}
