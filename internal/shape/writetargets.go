package shape

import (
	"encoding/json"
	"path"
	"strings"
)

// WrittenPaths names the files a shell call's line may write, from its words
// alone, and whether the list is complete: every source of a write on the
// line named what it writes. may_write (mayWrite) over-claims on purpose and
// the targets under-claim on purpose, so the two err in opposite safe
// directions: a write this cannot name leaves complete false, and the
// evaluator counts the call as a write it cannot place and fails closed
// (verify's appendWrites). complete with no targets says nothing on the line
// may write.
//
// A tool that is not a shell, or a shell input with no command, is nil and
// complete. A line with a control byte, one the lexer could not read to its
// end, and one whose program cannot be named are nil and incomplete, as
// Derive's may_write is true for each.
//
// A stage ends at a separator or an unquoted newline, and may write by its
// words (stageWrites) and, from the program's stage on, by its program
// (programWrites). Each source names its own targets: a redirection its word
// (outputRedirect); a substitution nothing, since its command is not looked
// into; a program its operands by its rule (ruleOf), where the program is
// the one programToken names and no word after it is read as another. A
// source that names nothing leaves the list incomplete, and so does a word
// that names no one file (name). A relative target past the leading `cd DIR
// &&` run is joined to where the run leads (leadingFoldDir).
//
// A here-document's body is no stage. The line is read as tokenizeList
// reads it, which skips each body, so the text of a quoted one -- a Python
// script's `'<runner>' (from '<file>')` -- names nothing, and a redirection
// on the operator's own line still names its word. Where that reading cannot
// place a body, the walk reads the line as the program search does, up to
// the first body (toFirstBody), and the list is incomplete. An unquoted
// delimiter's body is expanded, and a substitution in it runs where no stage
// stands, so a line holding one is incomplete too (hereDocs).
//
// The targets are in line order. A line mayWrite says may write that names
// nothing is incomplete even where no stage here may write, since mayWrite
// reads the line as one span (its comment), and a body as words: the record
// never says "writes nothing" of a line may_write says may write.
//
// Cost: one tokenize, as Hosts pays, a second only where the list reading
// cannot place a body, and one walk over the stages; a line no stage of
// which may write allocates nothing more.
//
// This is one of the four places a substring of a tool input leaves this
// package (see the package comment): each target is a word of the line, or
// one joined to a leading cd's directory.
//
// A shell's -c line that the shell takes as written (shellLine) is read as a
// line of its own, one level down, and names its targets after its stage's
// own, joined to where this line stands (targetWalk.shellLineTargets, card
// -C ORDER); one not read leaves the list incomplete, as every -c line did
// before the card.
func WrittenPaths(toolName string, toolInput json.RawMessage) (targets []string, complete bool) {
	if verbForTool(toolName) != VerbExecute {
		return nil, true
	}
	cmd, ok := commandField(toolInput)
	if !ok {
		return nil, true
	}
	return lineTargets(&listReading{cmd: cmd}, 0)
}

// lineTargets is WrittenPaths over the reading's line read at depth: 0 for a
// call's line, one more for each shell's -c it stands in (shellLine), whose
// line is read in the set of the line it stands in (listReading.of).
func lineTargets(reading *listReading, depth int) (targets []string, complete bool) {
	cmd := reading.cmd
	if controlByte(cmd) {
		return nil, false
	}
	toks, err := reading.tokens()
	short := false
	if err == errUncertain {
		toks, err = toFirstBody(cmd)
		short = true
	}
	if err != nil {
		return nil, false
	}
	i, ok := programToken(toks, false)
	if ok {
		i, ok = pastDirectoryChange(toks, i, false)
	}
	if !ok {
		return nil, false
	}
	w := targetWalk{toks: toks, prog: i, complete: true, depth: depth, reading: reading}
	for s := 0; s < len(toks); {
		e, next := stageEnd(toks, s)
		w.stage(s, e)
		s = next
	}
	if w.complete {
		docs, expands := hereDocs(toks)
		switch {
		case short || expands:
			w.complete = false
		case w.targets == nil && (docs || mayWriteAt(toks, i, depth)):
			w.complete = false
		}
	}
	return w.targets, w.complete
}

// lineMayWrite is mayWrite over line, a shell's -c line (shellLine), read
// at depth as Derive reads a call's line for its program. A line that read
// cannot name, or that the lexer could not read to its end, adds nothing:
// it is not looked into, the reading every -c line had before the card.
func lineMayWrite(line string, depth int) bool {
	if controlByte(line) {
		return false
	}
	toks, err := tokenizeProgram(line)
	if err != nil {
		return false
	}
	i, ok := programToken(toks, false)
	if ok {
		i, ok = pastDirectoryChange(toks, i, false)
	}
	return ok && mayWriteAt(toks, i, depth)
}

// toFirstBody is the line as the program search reads it (tokenizeProgram),
// up to the first here-document's body: the tokens before the first one past
// an unquoted newline after the operator. The program search reads a body
// as words, so a word there is body text; the operator's own line and those
// before it hold every redirection the walk can name. A lex error past the
// cut is in what the walk does not read. Without a cut it is the whole
// reading, error and all.
func toFirstBody(cmd string) ([]token, error) {
	toks, err := tokenizeProgram(cmd)
	for j := range toks {
		if !hereDoc(toks, j) {
			continue
		}
		for k := j + 1; k < len(toks); k++ {
			if toks[k].nlBefore {
				return toks[:k], nil
			}
		}
		break
	}
	return toks, err
}

// hereDocs reports whether toks hold a here-document operator, and whether
// one of them has an unquoted delimiter -- no quote or backslash in the word
// after it, or no word -- whose body the shell expands.
func hereDocs(toks []token) (docs, expands bool) {
	for j := range toks {
		if !hereDoc(toks, j) {
			continue
		}
		docs = true
		if k := j + 1; k >= len(toks) || toks[k].meta || toks[k].quotedAt < 0 {
			return true, true
		}
	}
	return docs, false
}

// stageEnd is the end of the stage that starts at s -- the index of its
// separator, of the first token after an unquoted newline, or len(toks) --
// and where the next stage starts. A redirection's operator is passed whole,
// so the `|` of `>|` ends nothing.
func stageEnd(toks []token, s int) (end, next int) {
	for j := s; j < len(toks); j++ {
		t := toks[j]
		switch {
		case j > s && t.nlBefore:
			return j, j
		case t.meta && isRedirect(t.text):
			j = operatorEnd(toks, j)
		case stageSeparator(toks, j):
			return j, j + 1
		}
	}
	return len(toks), len(toks)
}

// targetWalk is WrittenPaths' state over one line.
type targetWalk struct {
	toks     []token
	prog     int // the program the search names, Derive's
	targets  []string
	complete bool
	// moved: a cd, pushd or popd ran at or after the program's stage, so a
	// relative target after it is relative to a place not on the line.
	moved bool
	// folded, base and based: dir's answer, read at the first relative
	// target.
	folded, based bool
	base          string
	// depth: the -c depth the line is read at (shellLine), 0 for a call's
	// own.
	depth int
	// reading: the line's, in whose set a shell's -c line is read
	// (listReading.of).
	reading *listReading
}

// stage reads the stage toks[s:e]; an empty one runs nothing.
func (w *targetWalk) stage(s, e int) {
	if s == e {
		return
	}
	toks := w.toks
	ws := writesIn(toks, s, e)
	at := w.prog
	if at < s || at >= e {
		at = -1
		if k, ok := programToken(toks[s:e], false); ok {
			at = s + k
		}
	}
	name := ""
	line, read := "", false
	if at >= 0 {
		// A shell's -c line, read before any unwrapping, as the launch rule
		// reads a shell (shellLine): past `timeout DURATION` and `time [-p]`,
		// so the stage's program may be the prefix; a shell behind a launcher
		// or sudo is not read. The prefix's own stage runs as any program that
		// is no editor does (programWrites), and names no operand, so the line
		// is what it writes by.
		line, read = shellLineAt(toks, at, w.depth)
		// A launcher's program is the stage's (unwrapAt), so `uv run ruff
		// format a.py` and `python3 -m black a.py` name a.py as `ruff format
		// a.py` does; the launcher's own words are passed over with it.
		at, name = unwrapped(toks, at, path.Base(toks[at].text), e)
	}
	runs := ws.writer || ws.edit || e > w.prog && (at < 0 || programWrites(name))
	if !runs && !ws.redirect && !ws.substitution {
		return
	}
	if ws.substitution {
		w.complete = false
	}
	o := operands{w: w, e: e, name: name, dest: -1}
	if runs && at >= 0 {
		o.start(at, ws.edit)
	}
	for j := s; j < e; j++ {
		t := toks[j]
		switch {
		case t.meta && isRedirect(t.text):
			end := operatorEnd(toks, j)
			writes := outputRedirect(toks, j) || end > j && outputRedirect(toks, j+1)
			if end+1 < e && !toks[end+1].meta {
				if writes {
					w.name(toks[end+1], toks[end+1].text)
				}
				end++
			} else if writes {
				w.complete = false // a process substitution, or no word at all
			}
			j = end
		case t.meta, j <= at, at < 0, fdPrefix(toks, j, e):
		case o.rule != ruleNone:
			o.word(j)
		}
	}
	// A shell whose -c line is read names what it runs by that line, unless
	// a word of its own stage may write as well.
	if runs && !o.named && (!read || ws.writer || ws.edit) {
		w.complete = false
	}
	if read {
		w.shellLineTargets(line)
	}
	if e > w.prog && (name == "cd" || name == "pushd" || name == "popd") {
		w.moved = true
	}
}

// shellLineTargets reads line, the line a shell's -c in the stage just
// walked runs (shellLine), as a line of its own one level down
// (lineTargets), and puts the targets it names after the stage's own, so a
// redirection of the shell's comes first. The -c line runs where this line
// stands, so a relative target is joined to dir, and dropped, leaving the
// list incomplete, where that is not known. The list stays complete only
// where the -c line's is.
func (w *targetWalk) shellLineTargets(line string) {
	targets, complete := lineTargets(w.reading.of(line), w.depth+1)
	for _, target := range targets {
		if !path.IsAbs(target) {
			dir, ok := w.dir()
			if !ok {
				complete = false
				continue
			}
			if dir != "" {
				target = path.Join(dir, target)
			}
		}
		w.targets = append(w.targets, target)
	}
	w.complete = w.complete && complete
}

// programWrites reports a program whose stage may write by the program alone:
// one programVerb does not class read, since an unknown program is execute
// and may do anything; but not an in-place editor programVerb does not class
// at all, which writes only when its stage arms it, the edit source of
// stageWrites. go and cargo are classed (package) and write either way.
func programWrites(name string) bool {
	if _, editor := inPlaceEditors[name]; editor {
		if _, classed := programVerb[name]; !classed {
			return false
		}
	}
	return verbForProgram(name) != VerbRead
}

// scriptMayWrite reports a stage past the run, toks[s:e], whose program name
// is a perl or a sed that no word arms as an in-place editor (inPlaceEdit) and
// whose program text may write all the same. programWrites reads an unarmed
// editor as writing nothing, which holds for the print it is most often run
// for and for no more: perl runs any program its words or its file give it
// (`perl -e unlink`, `perl fix.pl`), and sed's w and W commands and the w flag
// of its s write a file, as its e runs a command (`sed 's/x/y/w out'`). So
// perl reads as writing unless a word before its program only prints and exits
// (perlPrintsOnly), and sed unless every script is read whole as commands that
// only show text (sedShowsText, the reading ShowsText takes): a script in a
// file, one the shell expands, and a flag that reading does not know are all a
// doubt, and a doubt writes. The stage's words are its own, redirections left
// out (nextArg). An armed editor is not read here: its stage names its files.
//
// AfterRun alone asks, of the stages past a run (AfterRun.read), where a write
// no word names lets a pass stand over a file the same call changed after it.
// What WrittenPaths and may_write say of the stage is as it was.
func scriptMayWrite(toks []token, s, e int, name string) bool {
	if name != "perl" && name != "sed" || inPlaceEdit(toks[s:e]) {
		return false
	}
	at := s
	for at < e && (toks[at].meta || path.Base(toks[at].text) != name) {
		at++
	}
	var args []string
	for j := nextArg(toks, at+1, e); j < e; j = nextArg(toks, j+1, e) {
		args = append(args, toks[j].text)
	}
	if name == "sed" {
		return !sedShowsText(args)
	}
	return !perlPrintsOnly(args)
}

// perlPrintsOnly reports perl's arguments holding, before its program, a word
// under which it prints and exits without running one: -v, -V and -V:name,
// -h, and the long --version and --help. The options are read as perl reads
// them, up to its first operand or `--`, past the script a -e or -E takes as
// its next word (perlOption), since perl reads the options after it too. -c is
// not one: it runs the program's BEGIN blocks and every module it loads.
func perlPrintsOnly(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-v", arg == "-h", arg == "--version", arg == "--help", strings.HasPrefix(arg, "-V"):
			return true
		case len(arg) < 2 || arg[0] != '-' || arg == "--":
			return false
		}
		if _, value := perlOption(arg); value {
			i++
		}
	}
	return false
}

// name records text, the word t or the end of it, standing where a written
// path does, and reports whether it named one. A word that names no one file
// -- one holding `$`, a backtick, `*`, `?`, `[` or `{`, one starting with
// `~`, `-`, an empty word, a directory (`.`, `..`, a trailing `/`, Go's
// `...`) -- or a relative one where the line's place is not known (dir)
// leaves the list incomplete; a device is no file (devFile).
func (w *targetWalk) name(t token, text string) bool {
	base := path.Base(text)
	switch {
	case devFile(text):
		return false
	case t.opaque || t.ticks > 0 || text == "" || text == "-" || text[0] == '~' ||
		strings.ContainsAny(text, "$`*?[{") ||
		strings.HasSuffix(text, "/") || strings.HasSuffix(text, "...") || base == "." || base == "..":
		w.complete = false
		return false
	}
	if !path.IsAbs(text) {
		dir, ok := w.dir()
		if !ok {
			w.complete = false
			return false
		}
		if dir != "" {
			text = path.Join(dir, text)
		}
	}
	w.targets = append(w.targets, text)
	return true
}

// dir is the directory a relative target is joined to: "" on a line with no
// leading cd steps, the steps' fold where LeadingDirectory reads them, and
// false where where the line stands is not on it.
func (w *targetWalk) dir() (string, bool) {
	if w.moved {
		return "", false
	}
	if !w.folded {
		w.folded = true
		w.base, w.based = leadingFoldDir(w.toks)
	}
	return w.base, w.based
}

// leadingFoldDir folds the leading cd steps of toks into one directory, the
// hook's fold of the same steps onto the payload's cwd (DeriveWithDirs's
// dirs) but for the cwd itself: an absolute step restarts it, and a relative
// one is joined on. Steps leadingRun does not read, more than MaxLeadingCd
// of them (the hook records an unknown directory there), and a step under
// `~` are false.
func leadingFoldDir(toks []token) (string, bool) {
	first, _ := programToken(toks, false)
	if _, steps, _, _ := directoryChanges(toks, first, false); steps == 0 {
		return "", true
	}
	dirs, _ := leadingRun(toks, nil)
	if len(dirs) == 0 || len(dirs) > MaxLeadingCd {
		return "", false
	}
	dir := ""
	for _, d := range dirs {
		switch {
		case d[0] == '~':
			return "", false
		case path.IsAbs(d):
			dir = d
		default:
			dir = path.Join(dir, d)
		}
	}
	return dir, true
}

// fdPrefix reports a word at j that is an fd number or variable written
// against the redirection after it (the 2 of 2>, the {fd} of {fd}>), and is
// no argument.
func fdPrefix(toks []token, j, e int) bool {
	return j+1 < e && toks[j+1].meta && toks[j+1].glued && isRedirect(toks[j+1].text) && isFDPrefix(toks[j])
}

// nextArg is the first argument word of a stage at or after j and before e:
// not a redirection's operator or its word, and not an fd prefix; e when
// there is none.
func nextArg(toks []token, j, e int) int {
	for ; j < e; j++ {
		t := toks[j]
		switch {
		case t.meta && isRedirect(t.text):
			j = operatorEnd(toks, j)
			if j+1 < e && !toks[j+1].meta {
				j++
			}
		case t.meta, fdPrefix(toks, j, e):
		default:
			return j
		}
	}
	return e
}

// The operand rules of the programs whose targets WrittenPaths names.
const (
	ruleNone  = iota // names nothing
	ruleEvery        // every operand
	ruleLast         // the destination: -t's word, or the last operand
	ruleSed          // the operands after the script
	rulePerl         // the operands after the program file or -e
)

// ruleOf is the operand rule of the program name, edit saying whether its
// stage arms an in-place editor. go fmt and cargo fmt take packages, never
// files, and an editor its stage does not arm writes nothing by its operands.
func ruleOf(name string, edit bool) int {
	switch name {
	case "rm", "mkdir", "touch", "tee", "truncate":
		return ruleEvery
	case "cp", "mv", "install":
		return ruleLast
	}
	if !edit {
		return ruleNone
	}
	switch name {
	case "sed":
		return ruleSed
	case "perl":
		return rulePerl
	case "go", "cargo":
		return ruleNone
	}
	if _, ok := inPlaceEditors[name]; ok {
		return ruleEvery
	}
	return ruleNone
}

// editorValues are, per in-place editor, the options that take the next word
// as their value, which then names no file: `ruff format --line-length 60
// a.py` writes a.py alone. ruff's are its 0.3 `format --help` and `check
// --help`; black's, isort's, prettier's and eslint's their documented
// command lines. An option that writes the file its value names is not
// listed, so the value stays a written path: ruff's and eslint's -o and
// --output-file. An `--option=value` word is one word and takes none. An
// option not listed that takes a value still reads its value as a file: the
// over-claim.
var editorValues = []programWords{
	{"ruff", []string{"--line-length", "--config", "--target-version", "--exclude", "--extend-exclude", "--extension",
		"--stdin-filename", "--cache-dir", "--range", "--output-format", "--select", "--ignore", "--extend-select",
		"--per-file-ignores", "--extend-per-file-ignores", "--fixable", "--unfixable", "--extend-fixable"}},
	{"black", []string{"-l", "--line-length", "-t", "--target-version", "--config", "--include", "--exclude",
		"--extend-exclude", "--force-exclude", "--stdin-filename", "-W", "--workers", "--python-cell-magics",
		"--required-version"}},
	{"isort", []string{"-l", "--line-length", "--line-width", "--profile", "--settings-path", "--sp", "--skip", "-s"}},
	{"prettier", []string{"--config", "--print-width", "--tab-width", "--parser", "--ignore-path", "--plugin", "--stdin-filepath"}},
	{"eslint", []string{"-c", "--config", "--ext", "--rule", "--parser", "--parser-options", "--plugin", "--rulesdir",
		"-f", "--format", "--ignore-path", "--ignore-pattern", "--max-warnings"}},
}

// operands reads one stage's argument words by its program's rule.
type operands struct {
	w     *targetWalk
	e     int
	name  string
	rule  int
	ended bool // past `--`, or past perl's first operand
	value bool // the next word is an option's value
	first bool // the first operand is sed's script or perl's program file
	sub   bool // ruff: the next operand is its subcommand
	dest  int  // ruleLast: the destination's token, -1 for none
	off   int  // ruleLast: where in that token's text the path starts
	named bool
}

// start sets the rule for the program at at, and what the rule reads ahead.
func (o *operands) start(at int, edit bool) {
	o.rule = ruleOf(o.name, edit)
	switch o.rule {
	case ruleLast:
		o.dest, o.off = destination(o.w.toks, at, o.e)
	case ruleSed:
		o.first = !sedScript(o.w.toks, at, o.e)
	case rulePerl:
		o.first = true
	}
	o.sub = o.name == "ruff"
}

// word reads the argument word at j.
func (o *operands) word(j int) {
	t := o.w.toks[j]
	text := t.text
	switch {
	case o.rule == ruleLast:
		if j == o.dest {
			o.target(t, text[o.off:])
		}
		return
	case o.value:
		o.value = false
		return
	case !o.ended && text == "--":
		o.ended = true
		return
	case !o.ended && len(text) > 1 && text[0] == '-':
		o.option(j, text)
		return
	}
	if o.rule == rulePerl {
		o.ended = true // perl reads no option after its first operand
	}
	if o.first {
		o.first = false
		return
	}
	if o.sub {
		o.sub = false // ruff's first operand is its subcommand
		if o.rule == ruleEvery && onList(text, inPlaceEditors[o.name]) {
			return // an arming word that is no option: ruff's format
		}
		if o.name == "ruff" && text == "check" {
			return // ruff's check subcommand, which its --fix arms, names no file
		}
	}
	o.target(t, text)
}

// option reads the option word text at j for the value it takes.
func (o *operands) option(j int, text string) {
	switch o.rule {
	case ruleEvery:
		o.value = o.name == "truncate" && text == "-s" || onExact(text, wordsForProgram(editorValues, o.name))
	case ruleSed:
		_, o.value = sedOption(text)
		if text == "-i" || text == "-I" {
			// BSD sed's in-place suffix is the next word, and macOS's sed
			// is BSD's: `sed -i '' s/x/y/ a.go`.
			if k := nextArg(o.w.toks, j+1, o.e); k < o.e && o.w.toks[k].text == "" {
				o.value = true
			}
		}
	case rulePerl:
		script, value := perlOption(text)
		if script {
			o.first = false
		}
		o.value = value
	}
}

// target names text, the word t or the end of it, as one of the stage's
// targets.
func (o *operands) target(t token, text string) {
	if o.w.name(t, text) {
		o.named = true
	}
}

// destination is the token that names cp's, mv's or install's destination in
// the stage toks[at+1:e], and where in its text the path starts: the word
// after -t or --target-directory, the rest of -tDIR or
// --target-directory=DIR, else the last operand; -1 where there is none.
func destination(toks []token, at, e int) (int, int) {
	dest, off, last := -1, 0, -1
	ended := false
	for j := nextArg(toks, at+1, e); j < e; j = nextArg(toks, j+1, e) {
		text := toks[j].text
		switch {
		case ended || text == "-" || !strings.HasPrefix(text, "-"):
			last = j
		case text == "--":
			ended = true
		case text == "-t" || text == "--target-directory":
			if k := nextArg(toks, j+1, e); k < e {
				dest, off, j = k, 0, k
			}
		case strings.HasPrefix(text, "--target-directory="):
			dest, off = j, len("--target-directory=")
		case strings.HasPrefix(text, "-t"):
			dest, off = j, 2
		}
	}
	if dest >= 0 {
		return dest, off
	}
	return last, 0
}

// sedScript reports a sed stage, toks[at+1:e], whose script an option gives
// (sedOption), so that its first operand is a file. GNU sed reads options
// after operands, so the whole stage is read, to its `--`.
func sedScript(toks []token, at, e int) bool {
	for j := nextArg(toks, at+1, e); j < e; j = nextArg(toks, j+1, e) {
		text := toks[j].text
		if text == "--" {
			return false
		}
		if script, _ := sedOption(text); script && len(text) > 1 && text[0] == '-' {
			return true
		}
	}
	return false
}

// sedOption reads a sed option word: whether it gives the script -- -e or
// -f, alone or ending a cluster, or --expression and --file -- and whether
// the script is the next word. The walk stops at i or I, whose suffix is the
// rest of the word, so `-ie` is -i with the suffix e.
func sedOption(text string) (script, value bool) {
	switch {
	case text == "--expression", text == "--file":
		return true, true
	case strings.HasPrefix(text, "--expression="), strings.HasPrefix(text, "--file="):
		return true, false
	case strings.HasPrefix(text, "--"):
		return false, false
	}
	for k := 1; k < len(text); k++ {
		switch text[k] {
		case 'i', 'I':
			return false, false
		case 'e', 'f':
			return true, k == len(text)-1
		}
	}
	return false, false
}

// perlOption reads a perl option word (perlrun): whether it gives the script
// (-e or -E), and whether the script is the next word. The walk stops at a
// letter that takes the rest of the word as its value -- i's suffix, M, m,
// I, F, x, and d, D and C -- as clusterHas stops.
func perlOption(text string) (script, value bool) {
	for k := 1; k < len(text); k++ {
		switch c := text[k]; {
		case c == 'e' || c == 'E':
			return true, k == len(text)-1
		case strings.IndexByte("iMmIFxdDC", c) >= 0:
			return false, false
		}
	}
	return false, false
}
