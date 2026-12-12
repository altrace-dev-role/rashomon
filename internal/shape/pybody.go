package shape

import (
	"path"
	"regexp"
	"strings"
	"sync"
)

// pythonBodyWrites decides may_write for a line on which python runs a body
// the line itself carries: a here-document or here-string on its stdin, a -c
// argument, or a pipe from a stage that prints the body (echo, printf, or a
// stage holding a here-document). ok is false for any other line, and
// mayWrite's reading stands.
//
// Such a line may write when its shell words do -- a redirect, a writer word,
// a substitution, or a later stage outside the read class that is not itself
// a python body -- read over the line's list reading (listReading, shared
// with the masked status), whose tokens skip a here-document's body, so a
// `>` in the script is no redirection; or when the
// line's text holds a python write form (pyWriteForm). The program search
// reads a body's lines as stages whose programs (import, print) are unknown,
// so before this every such line read as may_write, and a -c body never did.
//
// The write forms are matched over the whole line, as mayWrite matches its
// words: a form outside the body over-claims, the direction to be wrong in. A
// line holding a command substitution or a backtick keeps mayWrite's reading,
// since an unquoted here-document's body is expanded by the shell and may run
// a writer no python form names. i is the line's program's index in pshaped,
// the program search's tokens; the two readings agree up to the first body.
func pythonBodyWrites(reading *listReading, pshaped []token, i int) (writes, ok bool) {
	cmd := reading.cmd
	if strings.Contains(cmd, "$(") || strings.Contains(cmd, "`") {
		return false, false
	}
	toks, err := reading.tokens()
	if err != nil || i >= len(toks) || i >= len(pshaped) || toks[i].text != pshaped[i].text {
		return false, false
	}
	other := stageMayWrite(toks, 0, len(toks))
	body := false
	for n, st := range stagesFrom(toks, i) {
		if isPy, hasBody := pythonStage(toks, st); isPy && hasBody {
			body = true
			continue
		}
		if n == 0 {
			continue // the line's program: its class says what it is
		}
		k, found := programToken(toks[st.s:st.e], false)
		if !found || !readsOrPrints(path.Base(toks[st.s+k].text)) {
			other = true
		}
	}
	if !body {
		return false, false
	}
	return other || pyWriteForm().MatchString(cmd), true
}

// pyStage is one pipeline or list stage of a tokenizeList reading, toks[s:e],
// and whether its stdin is a body the line prints into it (fed).
type pyStage struct {
	s, e int
	fed  bool
}

// stagesFrom splits toks from i into stages, at a stage separator or a
// newline, as mayWrite walks them. A stage after a `|` is fed when the stage
// before it prints a body the line carries: echo or printf, or a stage
// holding a here-document.
func stagesFrom(toks []token, i int) []pyStage {
	var out []pyStage
	start, piped := i, false
	closeAt := func(e int) {
		if e <= start {
			return
		}
		fed := false
		if piped && len(out) > 0 {
			fed = printsBody(toks, out[len(out)-1])
		}
		out = append(out, pyStage{s: start, e: e, fed: fed})
	}
	for j := i + 1; j < len(toks); j++ {
		switch {
		case stageSeparator(toks, j):
			closeAt(j)
			start, piped = j+1, toks[j].text == "|"
		case toks[j].nlBefore:
			closeAt(j)
			start, piped = j, false
		}
	}
	closeAt(len(toks))
	return out
}

// printsBody reports a stage whose output is text the line itself holds.
func printsBody(toks []token, st pyStage) bool {
	if hereDocIn(toks, st) {
		return true
	}
	k, ok := programToken(toks[st.s:st.e], false)
	if !ok {
		return false
	}
	switch path.Base(toks[st.s+k].text) {
	case "echo", "printf":
		return true
	}
	return false
}

// hereDocIn reports a `<<` operator in the stage: a here-document, or with
// a third `<` a here-string.
func hereDocIn(toks []token, st pyStage) bool {
	for x := st.s; x < st.e; x++ {
		if toks[x].meta && toks[x].text == "<<" {
			return true
		}
	}
	return false
}

// pythonStage reports a stage whose program is python (python, python3,
// pythonN.M, or one under `uv run` or `poetry run`), and whether what it runs
// is a body the line carries: a -c argument, or stdin (no script operand, or
// `-`) fed by a here-document, a here-string or a printing stage. A script
// operand or -m names code the line does not show.
func pythonStage(toks []token, st pyStage) (isPy, body bool) {
	k, ok := programToken(toks[st.s:st.e], false)
	if !ok {
		return false, false
	}
	j := st.s + k
	name := path.Base(toks[j].text)
	if (name == "uv" || name == "poetry") && j+1 < st.e && !toks[j+1].meta && toks[j+1].text == "run" {
		j = skipRunOptions(toks, j+2, st.e)
		if j >= st.e || toks[j].meta {
			return false, false
		}
		name = path.Base(toks[j].text)
	}
	if !pythonName().MatchString(name) {
		return false, false
	}
	stdin := st.fed || hereDocIn(toks, st)
	for x := j + 1; x < st.e; x++ {
		t := toks[x]
		if t.meta {
			break // a redirect: no operand follows that python reads
		}
		w := t.text
		switch {
		case w == "-c":
			return true, true
		case w == "-m":
			return true, false
		case w == "-X" || w == "-W":
			x++
		case w == "-":
			return true, stdin
		case strings.HasPrefix(w, "--"):
		case strings.HasPrefix(w, "-") && len(w) > 1:
			if c := strings.IndexAny(w[1:], "cmXW"); c >= 0 {
				switch w[1+c] {
				case 'c':
					return true, true
				case 'm':
					return true, false
				default:
					if 1+c == len(w)-1 {
						x++ // -X or -W ends the cluster and takes the next word
					}
				}
			}
		default:
			return true, false // a script operand
		}
	}
	return true, stdin
}

// skipRunOptions steps over the options of `uv run` or `poetry run` from j,
// with the values of the ones that take a separate word, to the command they
// run.
func skipRunOptions(toks []token, j, e int) int {
	for ; j < e && !toks[j].meta; j++ {
		w := toks[j].text
		if w == "--" {
			return j + 1
		}
		if !strings.HasPrefix(w, "-") {
			return j
		}
		if onExact(w, runValueOptions) {
			j++
		}
	}
	return j
}

// runValueOptions are the options of `uv run` that take the next word as
// their value.
var runValueOptions = []string{
	"--with", "--with-editable", "--with-requirements", "--python", "-p",
	"--extra", "--group", "--only-group", "--no-group", "--project",
	"--directory", "--package", "--env-file", "--index", "--index-url",
	"--default-index", "--extra-index-url", "--find-links", "-f", "--script",
}

// The state of pythonName: a sync.Once and a nil pointer, which are zero
// values and cost nothing at package init. A sync.OnceValue made there would
// hold a state and a closure on the heap at every start of the binary.
var (
	pythonNameOnce sync.Once
	pythonNameRE   *regexp.Regexp
)

// pythonName matches a python interpreter's program name. It and pyWriteForm
// are compiled on first use, not at package init (RES-2): every start of the
// binary would compile them there, whether it reads a command or not.
func pythonName() *regexp.Regexp {
	pythonNameOnce.Do(func() {
		pythonNameRE = regexp.MustCompile(`^python(?:[23](?:\.[0-9]+)?)?$`)
	})
	return pythonNameRE
}

// The state of pyWriteForm, as pythonName's: zero values.
var (
	pyWriteFormOnce sync.Once
	pyWriteFormRE   *regexp.Regexp
)

// pyWriteForm is a python form that writes or removes a file or runs a
// command: open or Path.open with a write, append, exclusive or update mode;
// write_text and write_bytes; a pathlib, os or shutil call that changes
// files; os's command runners; any subprocess call; and an import from
// shutil or subprocess, or of a changing call from os. str.replace shares
// its name with Path.replace, which is left out: it rewrites text far more
// often than it moves a file.
func pyWriteForm() *regexp.Regexp {
	pyWriteFormOnce.Do(func() {
		pyWriteFormRE = regexp.MustCompile(strings.Join([]string{
			`\bopen\s*\((?:[^()]|\([^()]*\))*,\s*(?:mode\s*=\s*)?['"][rbt]*[wax+][rbt+]*['"]`,
			`\.open\s*\(\s*(?:mode\s*=\s*)?['"][rbt]*[wax+][rbt+]*['"]`,
			`\.write_(?:text|bytes)\s*\(`,
			`\.(?:unlink|rename|rmdir|mkdir|touch|symlink_to|hardlink_to|chmod)\s*\(`,
			`\bshutil\.(?:copy\w*|move|rmtree|make_archive|unpack_archive|chown)\s*\(`,
			`\bos\.(?:remove|unlink|rename|renames|replace|rmdir|removedirs|mkdir|makedirs|symlink|link|truncate|ftruncate|chmod|chown|lchown|utime|write|open|system|popen|exec\w*|spawn\w*|posix_spawn\w*)\s*\(`,
			`\bsubprocess\.\w+\s*\(`,
			`\bfrom\s+(?:shutil|subprocess)\s+import\b`,
			`\bfrom\s+os\s+import\b[^\n;]*\b(?:remove|unlink|rename|renames|replace|rmdir|removedirs|mkdir|makedirs|symlink|link|truncate|chmod|chown|utime|write|system|popen|exec\w*|spawn\w*)\b`,
		}, "|"))
	})
	return pyWriteFormRE
}
