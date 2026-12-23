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
		"git commit -m x", "git push", "git -c core.pager=./run log", "git config alias.x '!go test'", "git stash pop", "git worktree add x", "git stash", "git bisect run go test ./...", "git grep -O./run x", "git x", "git",
		"gh codespace ssh", "gh my-extension", "docker exec app go test", "kubectl exec pod -- go test", "kubectl",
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
