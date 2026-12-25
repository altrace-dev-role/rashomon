package shape

import (
	"slices"
	"strings"
	"testing"
)

// cmdRow is one line and the commands Commands should read from it: each
// command's words joined by "|", a word that expands written with a leading
// "$!", and a command fed by a here-document or here-string ending in "<<".
type cmdRow struct {
	line string
	want []string
	ok   bool
}

func checkCommands(t *testing.T, rows []cmdRow) {
	t.Helper()
	for _, r := range rows {
		cmds, ok := Commands(r.line)
		var got []string
		for _, c := range cmds {
			if len(c.Words) != len(c.Expands) {
				t.Errorf("%q: %d words and %d expansion marks", r.line, len(c.Words), len(c.Expands))
			}
			ws := make([]string, len(c.Words))
			for i, w := range c.Words {
				if c.Expands[i] {
					w = "$!" + w
				}
				ws[i] = w
			}
			s := strings.Join(ws, "|")
			if c.Heredoc {
				s += "<<"
			}
			got = append(got, s)
		}
		if ok != r.ok || !slices.Equal(got, r.want) {
			t.Errorf("Commands(%q) = %q, %t; want %q, %t", r.line, got, ok, r.want, r.ok)
		}
	}
}

// TestSR1s_CommandsAtCommandPosition: every simple command of a line, in line
// order, from its program on: stages split at ; && || | & and a newline;
// assignments before the program, redirections with their words and fd
// prefixes left out; the shell's reserved words before a program passed over,
// and a stage of reserved words alone gives no command; quotes removed, so a
// quoted separator stays inside its word.
func TestSR1s_CommandsAtCommandPosition(t *testing.T) {
	checkCommands(t, []cmdRow{
		{"git push --force origin main", []string{"git|push|--force|origin|main"}, true},
		{"cd repo && git push -f", []string{"cd|repo", "git|push|-f"}, true},
		{"FOO=1 git push --force > out.log 2>&1", []string{"git|push|--force"}, true},
		{"make test 2>&1 | tail -5; git status", []string{"make|test", "tail|-5", "git|status"}, true},
		{"git push --force &", []string{"git|push|--force"}, true},
		{"git fetch\ngit push --force", []string{"git|fetch", "git|push|--force"}, true},
		{`git commit -m "a; b && c"`, []string{"git|commit|-m|a; b && c"}, true},
		{"echo 'git push --force'", []string{"echo|git push --force"}, true},
		{"( git push --force )", []string{"git|push|--force"}, true},
		{"if git push --force; then echo ok; fi", []string{"git|push|--force", "echo|ok"}, true},
		{"! git push --force", []string{"git|push|--force"}, true},
		{"for b in a c; do git push --force origin $b; done", []string{"for|b|in|a|c", "git|push|--force|origin|$!$b"}, true},
		{"/usr/bin/git push --force", []string{"/usr/bin/git|push|--force"}, true},
		{"", nil, true},
	})
}

// TestSR1t_CommandsMarksWhatTheShellExpands: a word the shell expands is
// marked, never read as the word the shell will run: a parameter, a command
// substitution, a backtick, an unquoted glob. A quoted glob is literal. A
// here-document or here-string feeding a command is noted on it, and the
// body is not read as commands.
func TestSR1t_CommandsMarksWhatTheShellExpands(t *testing.T) {
	checkCommands(t, []cmdRow{
		{"git push $REMOTE --force", []string{"git|push|$!$REMOTE|--force"}, true},
		{`git push "$REMOTE" --force`, []string{"git|push|$!$REMOTE|--force"}, true},
		{"git push --force-with-lease=*", []string{"git|push|$!--force-with-lease=*"}, true},
		{"git push '--force*'", []string{"git|push|--force*"}, true},
		{"psql <<'SQL'\nTRUNCATE t;\nSQL", []string{"psql<<"}, true},
		{"bash <<<'git push --force'", []string{"bash<<"}, true},
		{"cat <<EOF\ngit push --force\nEOF\ngit status", []string{"cat<<", "git|status"}, true},
	})
}

// TestSR1u_CommandsRefusesWhatItCannotRead: ok is false, and nothing past the
// refusal is listed, where the line cannot be read as the shell reads it: a
// control byte, a command substitution or an expansion at command position,
// a function definition.
func TestSR1u_CommandsRefusesWhatItCannotRead(t *testing.T) {
	for _, line := range []string{
		"git push --force\x01",
		"$(echo git) push --force",
		"`echo git` push --force",
		"$GIT push --force",
		"f() { git push --force; }; f",
	} {
		if cmds, ok := Commands(line); ok {
			t.Errorf("Commands(%q) = %+v, true; want ok false", line, cmds)
		}
	}
}

// TestSR1v_CommandLineIsAShellToolsLineUnderTheCap: CommandLine is the line
// Derive reads, decoded, for a shell tool alone, and nothing for another
// tool's command field, a command that is no string, or a command whose
// encoded form is over the cap, which is refused before it is decoded.
func TestSR1v_CommandLineIsAShellToolsLineUnderTheCap(t *testing.T) {
	for _, c := range []struct {
		name, tool, input string
		max               int
		want              string
		ok                bool
	}{
		{"a Bash line", "Bash", `{"command": "git push --force origin main"}`, 64, "git push --force origin main", true},
		{"decoded", "Bash", `{"command": "echo \"a\tb\" é"}`, 64, "echo \"a\tb\" é", true},
		{"at the cap", "Bash", `{"command": "` + strings.Repeat("x", 16) + `"}`, 16, strings.Repeat("x", 16), true},
		{"over the cap", "Bash", `{"command": "` + strings.Repeat("x", 17) + `"}`, 16, "", false},
		{"escapes count as encoded", "Bash", `{"command": "` + strings.Repeat(`\"`, 9) + `"}`, 16, "", false},
		{"empty", "Bash", `{"command": ""}`, 16, "", true},
		{"null", "Bash", `{"command": null}`, 16, "", false},
		{"not a string", "Bash", `{"command": ["git", "push"]}`, 64, "", false},
		{"absent", "Bash", `{"description": "git push"}`, 64, "", false},
		{"a file tool's field", "Edit", `{"command": "git push", "file_path": "/p/a.go"}`, 64, "", false},
		{"an MCP tool's field", "mcp__srv__run", `{"command": "git push"}`, 64, "", false},
		{"no input", "Bash", ``, 64, "", false},
	} {
		got, ok := CommandLine(c.tool, []byte(c.input), c.max)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: CommandLine(%s, %s, %d) = %q, %v; want %q, %v", c.name, c.tool, c.input, c.max, got, ok, c.want, c.ok)
		}
	}
}

// TestBR29_ABracketGuardReadsAsTest: `[ X ]` and `[[ X ]]` read as `test X`
// wherever a line has them -- the same commands and the same expansion marks --
// so the stages after a guard are read, where the walk stopped at the guard
// before rules version 29. The `test` row of each trio is its control: it read
// so before the change. Break: stop at a bare [ or [[, keep the closing ] or
// ]] as a word, or keep the operators inside a [[ ]].
func TestBR29_ABracketGuardReadsAsTest(t *testing.T) {
	for _, c := range []struct {
		x, rest string
		want    []string
	}{
		{"-d out", " || mkdir out", []string{"test|-d|out", "mkdir|out"}},
		{"-f go.mod", " && go test ./...", []string{"test|-f|go.mod", "go|test|./..."}},
		{`"$A" = b`, " && make test", []string{"test|$!$A|=|b", "make|test"}},
		{"-n $B", "; make test 2>&1 | tail -5", []string{"test|-n|$!$B", "make|test", "tail|-5"}},
		{"! -d build", " || ./run-tests.sh | tail -5", []string{"test|!|-d|build", "./run-tests.sh", "tail|-5"}},
		{"$F == *.go", " && make", []string{"test|$!$F|==|$!*.go", "make"}},
		{"-d out", "\nmake test", []string{"test|-d|out", "make|test"}},
		{"", " || make", []string{"test", "make"}},
	} {
		checkCommands(t, []cmdRow{
			{"test " + c.x + c.rest, c.want, true},
			{"[ " + c.x + " ]" + c.rest, c.want, true},
			{"[[ " + c.x + " ]]" + c.rest, c.want, true},
		})
	}
}

// TestBR29_ABracketGuardIsOneCommandInItsPlace: a guard is read in the place
// it stands -- after if, while or a negation, inside a group, between and-or
// operators, with a redirection after it, and alone. A `[[ ]]` holds && || and
// < >, which are no separators or redirections there, and its test is one
// command. Break: end a `[[ ]]` command at the && inside it, read < as a
// redirection, or lose the `)` after it.
func TestBR29_ABracketGuardIsOneCommandInItsPlace(t *testing.T) {
	checkCommands(t, []cmdRow{
		{"if [ -f go.mod ]; then go test ./...; fi", []string{"test|-f|go.mod", "go|test|./..."}, true},
		{"if [[ -f go.mod && -d cmd ]]; then go test ./...; fi", []string{"test|-f|go.mod|-d|cmd", "go|test|./..."}, true},
		{"while [ -d a ]; do make; done", []string{"test|-d|a", "make"}, true},
		{"! [ -d out ] || mkdir out", []string{"test|-d|out", "mkdir|out"}, true},
		{"[ -d a ] && [ -d b ] || [[ -d c ]] && make test", []string{"test|-d|a", "test|-d|b", "test|-d|c", "make|test"}, true},
		{"( [[ -d out ]] ) && make test", []string{"test|-d|out", "make|test"}, true},
		{"[ -d out ] 2>/dev/null && make test", []string{"test|-d|out", "make|test"}, true},
		{"[[ $a < $b ]] && make", []string{"test|$!$a|$!$b", "make"}, true},
		{"cd app && [ -d out ] || mkdir out", []string{"cd|app", "test|-d|out", "mkdir|out"}, true},
		{"[ -d out ]; ./run-tests.sh", []string{"test|-d|out", "./run-tests.sh"}, true},
		{"[ -d x ]", []string{"test|-d|x"}, true},
		{"[[ -d x ]]", []string{"test|-d|x"}, true},
	})
}

// TestW8_ACommandIsHiddenByWhatStandsAfterIt: Hidden marks each command whose
// status is not the line's own, whatever program it runs: a `|`, a `||` or a
// `&` stands after its stage, or a `;` or a newline with more of the line
// after it. `&&` carries a status on, a redirection's `|` and `&` end no
// stage, a quoted operator is a word, and a `;` or a newline that ends the
// line hides nothing. A compound's closing word after a `;` is more of the
// line, so its commands are hidden: a body that did not run exits 0 too.
// Break: mark by the separator that ends the command's own stage alone, and
// `make a && make b || true` leaves make a unhidden.
func TestW8_ACommandIsHiddenByWhatStandsAfterIt(t *testing.T) {
	for _, r := range []struct {
		line   string
		hidden []bool
	}{
		{"make check", []bool{false}},
		{"make check | tee log", []bool{true, false}},
		{"make check |& tee log", []bool{true, false}},
		{"make check || true", []bool{true, false}},
		{"make check; echo done", []bool{true, false}},
		{"make check\necho done", []bool{true, false}},
		{"make check &", []bool{true}},
		{"make a & make b", []bool{true, false}},
		{"make check;", []bool{false}},
		{"make check\n", []bool{false}},
		{"cd x && make check", []bool{false, false}},
		{"make check && echo ok", []bool{false, false}},
		{"make a && make b || true", []bool{true, true, false}},
		{"make a | tee log && make b", []bool{true, false, false}},
		{"make a; make b && make c", []bool{true, false, false}},
		{"make check >| log", []bool{false}},
		{"make check > log 2>&1", []bool{false}},
		{"make check &> log", []bool{false}},
		{"echo 'a | b; c' && make check", []bool{false, false}},
		{"if make check; then echo ok; fi", []bool{true, true}},
	} {
		cmds, ok := Commands(r.line)
		got := make([]bool, len(cmds))
		for i, c := range cmds {
			got[i] = c.Hidden
		}
		if !ok || !slices.Equal(got, r.hidden) {
			t.Errorf("Commands(%q): hidden %v, ok %t; want %v, true", r.line, got, ok, r.hidden)
		}
	}
}

// TestBR29_ABracketStopsWhereItCannotBeRead: the walk still stops, with the
// commands before it listed, at a bracket it cannot read as a test: a `[`
// whose stage does not end in a bare `]` of its own, a word that only starts
// with one or holds a glob, a `[[` with no `]]` or a newline inside it, an
// operator in it a test has no use for, an expansion the tokenizer splits, and
// anything after its `]]` but a separator, a `)` or the end. A quoted [ is no
// stop: it was read as a command named [ and still is. Break: lift a bracket
// that has no closing one, or read on past a `[[` with a `;` in it.
func TestBR29_ABracketStopsWhereItCannotBeRead(t *testing.T) {
	checkCommands(t, []cmdRow{
		{"[ -d x && make test", nil, false},
		{"[ -d x]  && make test", nil, false},
		{"git fetch && [ -d x", []string{"git|fetch"}, false},
		{"[x -d y ] && make test", nil, false},
		{"a[bc] -d y && make test", nil, false},
		{"[[ -d x && make test", nil, false},
		{"[[ -d x\n]] && make test", nil, false},
		{"[[ -d x ]] make test", nil, false},
		{"[[ -d x; ]] && make test", nil, false},
		{"[[ $(git status) = x ]] && make test", nil, false},
		{"[[ -d x ]] > f && make test", nil, false},
		{`"[" -d x ] && make test`, []string{"[|-d|x|]", "make|test"}, true},
	})
}
