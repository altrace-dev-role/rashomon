package shape

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
)

func showsTextInput(t *testing.T, line string) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(map[string]string{"command": line})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestFR31_ALineThatOnlyShowsText: a line whose every command shows text is
// left unread, so an old log with a failing summary is no run. Break: drop a
// program from the lists, or refuse a condition's plain form.
func TestFR31_ALineThatOnlyShowsText(t *testing.T) {
	for _, line := range []string{
		"cat test.log", "tail -n 40 test.log | grep FAIL", "/usr/bin/tail test.log", "cd sub && cat test.log; echo done",
		"LOG=/tmp/x.log; tail -5 $LOG", "LC_ALL=C sort test.log | uniq -c", "if [ -f test.log ]; then cat test.log; fi",
		"[[ -f test.log && -s test.log ]] && cat test.log", "find . -name '*.log'", "rg FAIL test.log", "grep -E 'FAIL|ok ' job.log > /tmp/f",
		"cat <<'E'\nFAIL\tm\t0.1s\nE", "echo $((1+2)); cat x",
		"sed -n '1,40p' test.log", "sed -n '/FAIL/,$p' test.log", "sed 's/error/e/g; 3d' test.log", "sed -E -e 's|a|b|' -e '$d' x", "sed -n '10,+5p' x",
		"awk '{print $1}' test.log", "awk -F: '/FAIL/ {n++} END {print n}' test.log", "jq -r .out run.json",
		"git show HEAD:test.log", "git -C sub --no-pager log -p", "git grep -n FAIL", "git config --get user.name", "git stash list", "git worktree list",
		"gh run view 12 --log-failed", "curl -s https://ci.test/log", "docker logs app", "kubectl -n prod logs pod", "date; ps aux | head",
		// A quoted delimiter's body is text, whatever it holds.
		"cat <<'EOF'\n$VAR\nEOF", "cat <<\"EOF\"\n`go test ./...` $(go test ./...)\nEOF", "cat <<\\EOF > notes.txt\n$HOME\nEOF", "LOG=x; cat $LOG <<'E'\n$1\nE",
		"sed -En 's/a/b/p' x", "sed -rn '/a|b/p' x", "sed -nEr p x", "sed --quiet p x", "sed --silent -e p x", "sed --regexp-extended 's/(a)/b/' x",
		"sed -n -- p x", "sed -n -- p -i", "sed -ep x", "sed -n -e's/a/b/p' -e'$d' x", "sed -ne '/FAIL/p' x", "sed -nep x", "sed -n p -",
		"sed 'y/a/b/' x", "sed 'y/abc/xyz/; p' x", "sed 'N;P;D' x", "sed -n 'H;x;g;G;h;n;p;Q' x", "sed -n '/a/{p;n;p}' x", "sed -n '/a/{s/b/c/p}' x",
		"sed -n '/a/,/b/{/c/{p;=};}' x", "sed -n '\\%/var/log%p' x", "sed '\\,a\\,b,,\\,c,d' x",
		"egrep 'a|b' x", "zcat x.gz | tac | rev", "paste a b | fold -w 80", "comm -12 a b", "cmp a b", "basename $PWD", "readlink -f x", "seq 3", "base64 -d x",
		"id; whoami; hostname; uname -a; printenv CI", "join a b | expand | pr", "hexdump -C x | col", "bat -p x.log", "fd -H -e log", "fd --type f system",
	} {
		if !ShowsText("Bash", showsTextInput(t, line)) {
			t.Errorf("%q reads as a line that may run something, want one that only shows text", line)
		}
	}
}

// TestFR31_ALineThatMayRunSomething: every doubt reads false, so the line's
// output is read for a failing summary. Break: drop any one condition.
func TestFR31_ALineThatMayRunSomething(t *testing.T) {
	for _, line := range []string{
		"env CI=1 go test ./...", "docker compose exec app go test ./...", "docker run app", "ssh host go test ./...", "nohup go test ./...",
		"npm --prefix . test", "cat test.log; ./run", "sudo tail x.log", "unknown-program", "bash -c 'cat x'",
		"out=$(go test ./...); echo \"$out\"", "echo `go test ./...`", "echo \"$(go test ./...)\"", "diff <(go test ./a) <(go test ./b)", "tee >(go test ./...)",
		"cat <<E\n$(go test ./...)\nE", "cat <<E\n`go test ./...`\nE",
		"eval 'go test ./...'", ". ./run.env", "source ./run.env", "for p in a b; do go test ./$p; done", "while true; do go test ./...; done",
		"t() { go test ./...; }; t", "echo ./... | xargs go test", "$RUNNER ./...", "echo 'open",
		"find . -name go.mod -execdir go test ./... ';'", "find . -exec go test ';'", "find . -okdir go test ';'", "rg --pre ./run x", "sort --compress-program=./run x",
		"sed '1e go test ./...' x", "sed 's/x/go test/e' x", "sed -n '/a/e go test' x", "sed -f run.sed x", "sed -i s/a/b/ x", "sed 'w out' x", "sed", "sed 's/a' x", "sed '/a' x",
		"awk 'BEGIN {system(\"go test\")}'", "awk 'BEGIN {\"go test\" | getline}'", "awk '{\"go test\" |& getline x}'", "awk '{print | \"sh\"}' x", "awk -f run.awk x", "awk '@load \"x\"'", "gawk --file run.awk x",
		"git commit -m x", "git push", "git -c core.pager=./run log", "git -ccore.pager=./run log", "git config alias.x '!go test'", "git stash pop", "git worktree add x", "git stash", "git bisect run go test ./...", "git grep -O./run x", "git x", "git",
		"gh codespace ssh", "gh my-extension", "docker exec app go test", "kubectl exec pod -- go test", "kubectl",
		// One of two bodies expands, and a here-string's substitution runs.
		"cat <<'A' <<B\n$x\nA\n$(go test ./...)\nB", "cat <<< \"$(go test ./...)\"", "cat <<'E'\nx\nE\ngo test ./...", "bash <<'E'\ngo test ./...\nE",
		"sh -c 'cat x'", "bash x.sh", "env cat x", "sudo cat x", "xargs cat", "ssh host cat x",
		"sed -i p x", "sed -ni p x", "sed -i.bak p x", "sed -n p -i x", "sed -nf run.sed x", "sed --expression=p x", "sed --in-place p x", "sed -s p x", "sed -n -e", "sed -n --",
		"sed 'W out' x", "sed 'r in' x", "sed 'R in' x", "sed 's/a/b/w out' x", "sed 's/a/b/gpe' x", "sed -ne '1e go test' x", "sed -e'1e go test' x", "sed -- '1e go test' x",
		"sed '/a/{e go test\n}' x", "sed '/a/{p;e go test\n}' x", "sed '{p}e go test' x", "sed 'y/a/b/e' x", "sed 'y/a/b' x", "sed '\\%a%e go test' x", "sed '\\%a' x", "sed 'x;e' x",
		"bat --pager=./run x", "bat --pager ./run x", "fd -x go test", "fd -X go test", "fd -Hx go test", "fd --exec go test", "fd --exec-batch go test",
	} {
		if ShowsText("Bash", showsTextInput(t, line)) {
			t.Errorf("%q reads as a line that only shows text, want one that may run something", line)
		}
	}
	if ShowsText("Read", showsTextInput(t, "cat x")) {
		t.Error("a tool that is no shell reads as a line that only shows text")
	}
	if ShowsText("Bash", json.RawMessage(`{"command":7}`)) {
		t.Error("an input with no command reads as a line that only shows text")
	}
}

// TestFR31_AVariableMayNameAProgram: a variable that git, less, bat or a pager
// reads a program from makes a line that shows text one that may run
// something, set before the program, alone or by export; any other variable
// changes nothing. Break: drop a name from startsFrom, or read only the words
// after the assignments.
func TestFR31_AVariableMayNameAProgram(t *testing.T) {
	for _, line := range []string{
		"GIT_PAGER=pytest git log", "BAT_PAGER=pytest bat f", "LESSOPEN='|pytest' less f", "LESSCLOSE=./run less f",
		"PAGER=./run git log", "MANPAGER=./run git log", "GIT_EXTERNAL_DIFF=./run git diff", "DIFFPROG=./run git diff",
		"EDITOR=./run git log", "VISUAL=./run git log", "GIT_CONFIG_PARAMETERS=\"'core.pager=./run'\" git log",
		"GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.pager GIT_CONFIG_VALUE_0=./run git log",
		"FOO=1 GIT_PAGER=./run git log", "cat x; GIT_PAGER=./run git log", "GIT_PAGER=./run; git log",
		"export GIT_PAGER=pytest; git log", "export \"GIT_PAGER=pytest\"; git log", "export FOO=1 PAGER=./run; git log",
		"export GIT_PAGER; git log", "export \"$NAME=./run\"; git log",
		"GH_PAGER=./run gh pr view 1", "export GH_PAGER=./run; gh pr view 1",
		"GIT_CONFIG_GLOBAL=./cfg git log", "export GIT_CONFIG_GLOBAL=./cfg; git log",
		"GIT_SSH_COMMAND=./run git remote show origin", "export GIT_SSH_COMMAND=./run; git remote show origin",
		"RIPGREP_CONFIG_PATH=./cfg rg x", "export RIPGREP_CONFIG_PATH=./cfg; rg x",
	} {
		if ShowsText("Bash", showsTextInput(t, line)) {
			t.Errorf("%q reads as a line that only shows text, want one that may run something", line)
		}
	}
	for _, line := range []string{
		"FOO=1 echo hi", "export FOO=1; echo hi", "GIT_DIR=/r/.git git log", "MY_PAGER=x cat f", "echo GIT_PAGER",
		"gh pr view 1", "git remote show origin", "rg x",
	} {
		if !ShowsText("Bash", showsTextInput(t, line)) {
			t.Errorf("%q reads as a line that may run something, want one that only shows text", line)
		}
	}
}

// TestFR31_ASedBracketHoldsItsDelimiter: a delimiter inside a bracket
// expression ends the regex for one sed and is a character for another, so a
// line with one may run something; a bracket with none, or an escaped one,
// changes nothing, and a [ outside a regex opens none. Break: end the regex at
// the first delimiter whatever is open, or open a bracket in a replacement.
func TestFR31_ASedBracketHoldsItsDelimiter(t *testing.T) {
	for _, line := range []string{
		`sed '/[a/s#]/e;#p#' x`, `sed '/[]/s#]/e;#p#' x`, `sed '/[^]/s#]/e;#p#' x`, `sed '/[[:alpha:]/s#]/e;#p#' x`,
		`sed '\,[a,s#],e;#p#' x`, `sed 's/[a/b/;#]/x/e' x`, `sed '/[a' x`, `sed '/[[:alpha/p' x`,
		// In a replacement the [ is a character, so the e after it is a flag.
		`sed 's/a/[/e;s/b/]/' x`,
	} {
		if ShowsText("Bash", showsTextInput(t, line)) {
			t.Errorf("%q reads as a line that only shows text, want one that may run something", line)
		}
	}
	for _, line := range []string{
		`sed 's/[^\/]*$//' x`, `sed -n '/[[:space:]]/p' x`, `sed '/[]a]/d' x`, `sed '/[^]a]/d' x`, `sed 's,[a-z/]*,,' x`,
		`sed 'y/[/]/' x`, `sed 's/a/[/' x`, `sed 's/\[/x/' x`,
	} {
		if !ShowsText("Bash", showsTextInput(t, line)) {
			t.Errorf("%q reads as a line that may run something, want one that only shows text", line)
		}
	}
}

// TestFR31_AwksAlternationIsNoPipe: a | inside a regex of an awk program
// starts nothing, so the line only shows text; a | anywhere else, or after a
// / that may divide, or in a regex whose end is in doubt, may run something.
// Break: refuse every |, or take any two slashes for a regex.
func TestFR31_AwksAlternationIsNoPipe(t *testing.T) {
	for _, line := range []string{
		`awk '/FAIL|PASS/' log.txt`,
		`awk '$1 ~ /a|b/ && !/c|d/ {print $2}' log.txt`,
		`awk '/a/ {n++} /b|c/ {m++} END {print n, m}' log.txt`,
		`awk '{gsub(/x\/y|z{1,3}/, "-"); print}' log.txt`,
		`awk '/[^]0-9]|ok/' /var/log/x.log`,
		`awk '{print $1 / $2}' /tmp/x`,
		// A logical or is no pipe, before a regex or after a division.
		`awk '$1 == 1 || $2 == 2' log.txt`,
		`awk '/a/ || /b|c/ {print}' log.txt`,
		`awk '$1 / 2 > 1 || $2 > 3' log.txt`,
		// A | inside a string.
		`awk '{print $1 "|" $2}' log.txt`,
		`awk '{print "say \"a|b\" and /"; n++}' log.txt`,
		`awk 'BEGIN {OFS="|"} /x|y/ {print $1, $2}' log.txt`,
		// Only the program is read for what starts one.
		`awk '{print $1}' /tmp/system.log getline.txt a@b 'x|y'`,
		`awk -F'|' '{print $2}' x`, `awk -F '|' '{print $2}' x`, `awk -v 'who=a@b' '{print who}' x`, `awk -vn=2 'NR == n' x`,
		`gawk '{print $1}' x`, `mawk '/a|b/' x`, `nawk 'NR > 2' x`, `/usr/bin/gawk '$1 || $2' x`,
	} {
		if !ShowsText("Bash", showsTextInput(t, line)) {
			t.Errorf("%q reads as a line that may run something, want one that only shows text", line)
		}
	}
	for _, line := range []string{
		`awk 'BEGIN {"go test" | getline}'`,
		`awk '{"go test" |& getline x}'`,
		`awk '{print | "sh"}' x`,
		`awk '/a|b/ {print | "sh"}' x`,
		`awk '/unclosed|foo' x`,
		`awk '{print a / b; print | "sh"}' x`,
		`awk '$1 / $2 | "sh"' x`,
		// A pipe to a program named by a variable, between two slashes.
		`awk -v c=sh '{x = a / b; print | c; y = d / e}' x`,
		`awk -v c=sh '{print "; /"; print | c; print "; /"}' x`,
		// A bracket expression whose / one awk takes for the close.
		`awk -v c=sh '/[/,]x,/ {print | c} /z/' x`,
		`awk -v c=sh '/[\]/,]x,/ {print | c} /z/' x`,
		`awk -v c=sh '/[[:space:]/,]x,/ {print | c} /z/' x`,
		// A / in a comment.
		"awk -v c=sh '{x = 1 # (/\nprint | c # /\n}' x",
		"awk -v c=sh '{x = 1 # (/ \\\nprint | c # /\n}' x",
		`awk '/a|b/ {system("go test")}' x`,
		`awk '/a|b/ {@f()}' x`,
		`awk '{print | c}' c=sh x`,
		`awk '{print |& c}' c=sh x`,
		`awk '{print "a" ||| c}' c=sh x`,
		// A quote inside a regex opens no string.
		`awk '/"a|b"/' x`,
		`awk '$1 || /"/ {print | c} /"/' c=sh x`,
		`awk '{print /"/; print | c; print /"/}' c=sh x`,
		// A / that may open a regex or divide, with a real one past it.
		`awk '{print /,/; print | c; print /,/}' c=sh x`,
		`awk '{x = a / b || /c/; print | c; y = /d/}' c=sh x`,
		// A string that ends in an escaped \, one with no end, and one in a comment.
		`awk '{print "a\\"; print | c; print "b"}' c=sh x`,
		`awk '{print "a|b}' x`,
		"awk '{x = 1 # \"\nprint | c # \"\n}' c=sh x",
		"awk '{x = 1 # \" \\\nprint | c # \"\n}' c=sh x",
		`awk`, `awk -F:`, `awk -v`, `awk -v x=1`, `awk -W exec x`, `awk -F: -f run.awk x`, `awk '{print}' x -f run.awk`, `awk '{print}' --file=run.awk`,
		`awk -F '|' '{system($1)}' x`, `gawk 'BEGIN {system("go test")}'`, `mawk '{print | "sh"}' x`, `nawk 'BEGIN {"go test" | getline}'`, `gawk -e '{print}' x`,
	} {
		if ShowsText("Bash", showsTextInput(t, line)) {
			t.Errorf("%q reads as a line that only shows text, want one that may run something", line)
		}
	}
}

// showsTextPins is, per RulesVersion from 31 on, the sha256 of the lists
// ShowsText reads (showsTextDigest). A bump adds a pin; a pin is never edited.
var showsTextPins = map[int]string{
	31: "97e0964bcb8ae9e9a9edb8abb3ab45621d24e1655176ab735e34beeebef6fa02",
	32: "97e0964bcb8ae9e9a9edb8abb3ab45621d24e1655176ab735e34beeebef6fa02",
	33: "97e0964bcb8ae9e9a9edb8abb3ab45621d24e1655176ab735e34beeebef6fa02",
	34: "4fb51ee22a73f45b3514d51fd66684022b09bb66cc9f3496b7986194a4e47b8d", // RulesVersion 34 adds programs that only show text, and fd and bat where they start no other program
	35: "4fb51ee22a73f45b3514d51fd66684022b09bb66cc9f3496b7986194a4e47b8d", // RulesVersion 35 adds four variables to startsFrom, which this digest does not hold; it repeats the digest of version 34
	36: "4fb51ee22a73f45b3514d51fd66684022b09bb66cc9f3496b7986194a4e47b8d", // RulesVersion 36 adds dotnet test's row to gateout's table (dotnet); it repeats the digest of version 35
	37: "4fb51ee22a73f45b3514d51fd66684022b09bb66cc9f3496b7986194a4e47b8d", // RulesVersion 37 adds mix test's row to gateout's table (mix) and names cp -t's sources and zsh's >! target among the write targets; it repeats the digest of version 36
}

func showsTextDigest() string {
	var b strings.Builder
	b.WriteString(strings.Join(showsText.any, "\x1f"))
	for _, m := range []map[string][]string{showsText.unless, showsText.only} {
		b.WriteByte('\x1d')
		for _, k := range slices.Sorted(maps.Keys(m)) {
			b.WriteString(strings.Join(append([]string{k}, m[k]...), "\x1f"))
			b.WriteByte('\x1e')
		}
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// TestRulesVersion_ShowsText: the lists of ShowsText cannot change without a
// RulesVersion bump. Break: add or drop a word and leave RulesVersion.
func TestRulesVersion_ShowsText(t *testing.T) {
	got := showsTextDigest()
	if want, ok := showsTextPins[RulesVersion]; !ok || want != got {
		t.Fatalf("the show-text lists digest to %s, and RulesVersion %d pins %q: a list changed without a bump. "+
			"Bump RulesVersion and add its pin here.", got, RulesVersion, want)
	}
}
