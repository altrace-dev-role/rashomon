package gateinfer

import (
	"path"
	"strings"
)

// The reader of a CI file's lines, apart from gateinfer.go, which holds the
// closed grammar one command line is read by (Law 10).

// runLines reads the test commands a CI file runs, one line at a time, in
// file order: the value of a `run:` key, each command of a `run: |` block,
// the one command a folded `run: >` block makes, and each item of a `script:`
// list, each read by command's closed grammar: into out where a row of
// commands leads, else into late where a row of late does. Nothing is read
// that the shell would not run as that command:
//
//   - a block line that ends in a backslash goes on in the next, so the two
//     are one command (`go test \` and `-race ./...`), and `echo \` before
//     `go test ./...` runs no test;
//   - a folded scalar's lines are one line, joined by a space, to its next
//     blank line; a line indented past its first stands alone, as YAML keeps
//     it;
//   - a here-document's body is the text a command reads, to the line that is
//     its delimiter, and no command of the step;
//   - only a scalar's own quotes are YAML's (`run: "go test ./..."`): a block
//     line's are the shell's, and `'go test ./...'` there is one word.
//
// A step's `working-directory:` is where its commands run, whichever of the
// two keys comes first, so it is joined before the directory a `cd` sets; one
// outside the checkout, or that holds a $, a matrix's ${{ }}, makes the step's
// commands unknown. One that stands in no step is a default for every step of
// a job or of the file, which this does not track: the whole file is then
// unknown, never read as running at the root.
type runLines struct {
	out, late []found
	// block and list are one more than the key's column while inside its
	// block or list, and 0 outside: a `run:` key's own column, past the dash
	// that may lead it, so a sibling key of a dash-led `- run: |` ends the
	// block, and for an item of a script list the column of its dash.
	block, list int
	// folded: the block is a folded scalar. first is the indent of the
	// block's first line, -1 before it.
	folded bool
	first  int
	// pending is the command gathered so far from a block's lines, and over
	// that it outgrew MaxLine, which makes it unknown.
	pending strings.Builder
	over    bool
	// docs are the delimiters of the here-documents whose bodies come next.
	docs []string
	// step is one more than the indent of the dash that starts the list item
	// being read, 0 outside one, and item the item's number from 1.
	step, item int
	// dir is the working-directory of item dirItem, and dirKnown whether it
	// is a directory in the checkout.
	dir      string
	dirItem  int
	dirKnown bool
	// void: a default working-directory made the file unknown.
	void bool
}

// line reads one line of the file, and asks for the next unless the file is
// unknown.
func (r *runLines) line(line string) bool {
	text := strings.TrimSpace(line)
	indent := len(line) - len(strings.TrimLeft(line, " "))
	if text == "" {
		// A blank line ends a folded paragraph, and a line a backslash
		// carried on.
		if len(r.docs) == 0 {
			r.flush()
		}
		return true
	}
	if r.block > 0 && indent < r.block {
		r.end(false)
	}
	if r.block > 0 {
		r.blockLine(text, indent)
		return true
	}
	if strings.HasPrefix(text, "#") {
		return true
	}
	r.key(text, indent)
	return !r.void
}

// key reads a line outside any block: a list's item, or one of the keys this
// reads, a dash before it or not.
func (r *runLines) key(text string, indent int) {
	dash := strings.HasPrefix(text, "-")
	if r.list > 0 && (indent < r.list-1 || indent == r.list-1 && !dash) {
		r.list = 0
	}
	if r.step > 0 && (indent < r.step-1 || indent == r.step-1 && !dash) {
		r.step = 0
	}
	if (text == "-" || strings.HasPrefix(text, "- ")) && (r.step == 0 || indent < r.step) {
		r.step, r.item = indent+1, r.item+1
	}
	item := strings.TrimSpace(strings.TrimPrefix(text, "-"))
	value, isRun := strings.CutPrefix(item, "run:")
	workdir, isDir := strings.CutPrefix(item, "working-directory:")
	switch {
	case r.list > 0 && dash:
		r.scalar(item, indent)
	case isRun:
		// The key's column: text holds the dash and the blanks before it.
		r.scalar(strings.TrimSpace(value), indent+len(text)-len(item))
	case item == "script:":
		r.list = indent + 1
	case isDir:
		r.workdir(workdir)
	}
}

// scalar reads v, the value of a run key or an item of a script list at
// column: the indicator that opens a block, which ends at the first line
// indented no further than column, or one command.
func (r *runLines) scalar(v string, column int) {
	switch v {
	case "|", "|-", "|+", ">", ">-", ">+":
		r.block, r.folded, r.first = column+1, v[0] == '>', -1
	default:
		r.run(unquote(v))
	}
}

// blockLine reads one line of a block, text at indent.
func (r *runLines) blockLine(text string, indent int) {
	if len(r.docs) > 0 {
		if text == r.docs[0] {
			r.docs = r.docs[1:]
		}
		return
	}
	if r.first < 0 {
		r.first = indent
	}
	switch {
	case r.folded && indent > r.first:
		r.flush()
		r.run(text)
	case r.folded:
		r.gather(text, " ")
	case r.pending.Len() == 0 && strings.HasPrefix(text, "#"):
		// A comment line of the script.
	default:
		// A backslash before the newline joins the next line with nothing
		// between them but that line's own indent.
		sep := ""
		if indent > r.first {
			sep = " "
		}
		more := continues(text)
		if more {
			text = text[:len(text)-1]
		}
		r.gather(text, sep)
		if !more {
			r.flush()
		}
	}
}

// continues reports a line that ends in a backslash no backslash before it
// escapes: the shell joins the next line to it.
func continues(text string) bool {
	n := len(text) - len(strings.TrimRight(text, `\`))
	return n%2 == 1
}

// gather adds text to the command being gathered, after sep where there is
// one already. A command past MaxLine is unknown.
func (r *runLines) gather(text, sep string) {
	if r.pending.Len() == 0 {
		sep = ""
	}
	if r.over = r.over || r.pending.Len()+len(sep)+len(text) > MaxLine; r.over {
		return
	}
	r.pending.WriteString(sep)
	r.pending.WriteString(text)
}

// flush reads the command gathered from a block's lines, where there is one.
func (r *runLines) flush() {
	cmd, over := r.pending.String(), r.over
	r.pending.Reset()
	r.over = false
	if cmd == "" || over {
		return
	}
	if !r.folded {
		r.docs = hereDocs(cmd)
	}
	r.run(cmd)
}

// end ends the block being read, and with it the file's last command: the
// reader's caller ends the file by it. cut is a file the read's bound cut
// short (scanCut): the command still being gathered is then the start of
// one, its next line past the bound, and is dropped unread. `cargo test \`
// before a `--no-run` the bound cut off would read as a test run the file
// does not make.
func (r *runLines) end(cut bool) {
	if cut {
		r.pending.Reset()
	}
	r.flush()
	r.block, r.folded, r.docs = 0, false, nil
}

// run reads cmd, one command line, by the closed grammar, and keeps the test
// command it runs, under its step's working-directory.
func (r *runLines) run(cmd string) {
	segs, ok := segments(cmd)
	if !ok || r.void {
		return
	}
	f, ok := firstRow(segs, commands)
	into := &r.out
	if !ok {
		if f, ok = firstRow(segs, late); !ok || holdsDollar(segs) {
			return
		}
		into = &r.late
	}
	if r.step > 0 {
		f.step = r.item
		if r.dirItem == r.item {
			if !r.dirKnown {
				return
			}
			if len(*into) == 0 {
				f.dir = path.Join(r.dir, f.dir)
			}
		}
	}
	*into = append(*into, f)
}

// maxDir is the most bytes a directory a CI file names may hold: no system
// this runs on opens a longer path, so a longer one is not known. Commands
// after a file's first keep no copy of their step's directory (found), so a
// file costs one join however many commands its steps hold. Before, each held
// its own, and a step of thousands of short commands under one long directory
// held over a gigabyte read from a file of MaxRead.
const maxDir = 4 << 10

// workdir reads v, the value of a working-directory key. In a step it is
// where the step's commands run, those already read and those to come. In no
// step it makes the file unknown (runLines). A step's second one is not
// known: YAML gives a key one value, so it is no directory under the first,
// which it was read as, one more join for each.
func (r *runLines) workdir(v string) {
	if r.step == 0 {
		r.void, r.out, r.late = true, nil, nil
		return
	}
	v, _, _ = strings.Cut(strings.TrimSpace(v), " #")
	dir := path.Clean(unquote(strings.TrimSpace(v)))
	again := r.dirItem == r.item
	r.dir, r.dirItem = dir, r.item
	r.dirKnown = !again && v != "" && len(dir) <= maxDir && !path.IsAbs(dir) && dir != ".." && !strings.HasPrefix(dir, "../") && !strings.ContainsAny(dir, "$~`\\")
	if dir == "." {
		r.dir = ""
	}
	r.out, r.late = r.under(r.out), r.under(r.late)
}

// under is fs with the commands of the item being read dropped where its
// working-directory is not known, or else, where the file's first command is
// one of them, that one moved under it. The item's commands are the last of
// fs, so no earlier one is looked at.
func (r *runLines) under(fs []found) []found {
	at := len(fs)
	for at > 0 && fs[at-1].step == r.item {
		at--
	}
	switch {
	case !r.dirKnown:
		return fs[:at]
	case at == 0 && len(fs) > 0:
		fs[0].dir = path.Join(r.dir, fs[0].dir)
	}
	return fs
}

// hereDocs is the delimiters of the here-documents cmd opens, in order: the
// word after each unquoted `<<` or `<<-`, its quotes taken off. A here-string
// (`<<<`) opens none. An operator with no word after it gives a delimiter no
// line is, so the rest of its block is read as body: unknown, never a
// command.
func hereDocs(cmd string) []string {
	var docs []string
	for i := 0; i < len(cmd); i++ {
		switch c := cmd[i]; {
		case c == '\\':
			i++
		case c == '\'' || c == '"':
			for i++; i < len(cmd) && cmd[i] != c; i++ {
				if c == '"' && cmd[i] == '\\' {
					i++
				}
			}
		case strings.HasPrefix(cmd[i:], "<<<"):
			i += 2
		case strings.HasPrefix(cmd[i:], "<<"):
			word := strings.TrimLeft(strings.TrimPrefix(cmd[i+2:], "-"), " \t")
			if end := strings.IndexAny(word, " \t;&|<>()"); end >= 0 {
				word = word[:end]
			}
			if word = strings.NewReplacer(`'`, "", `"`, "", `\`, "").Replace(word); word == "" {
				word = "\x00"
			}
			docs = append(docs, word)
			i++
		}
	}
	return docs
}

// moves reports a command that changes the directory the ones after it run
// in.
func moves(program string) bool {
	return program == "cd" || program == "pushd" || program == "popd"
}

// moveTo is the directory argv, a cd, pushd or popd, moves to, and whether
// the line says it: `cd DIR` and `cd -- DIR`, and pushd the same. A cd with
// no directory goes home, `cd -` goes back, a `~` is the home directory, an
// option (-P, -L, pushd's +N) is not read, and popd returns to a directory
// the line may not hold: each is not known, and none is read as the
// checkout's root.
func moveTo(argv []string) (string, bool) {
	args := argv[1:]
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	} else if len(args) > 0 && (strings.HasPrefix(args[0], "-") || strings.HasPrefix(args[0], "+")) {
		return "", false
	}
	if argv[0] == "popd" || len(args) != 1 || args[0] == "" || strings.HasPrefix(args[0], "~") {
		return "", false
	}
	return args[0], true
}
