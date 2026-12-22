package shape

import (
	"encoding/json"
	"path"
	"testing"
)

// TestLP1_BothReadersTakeTheSamePrefix: the reader of tokens that finds a
// runner behind `timeout DURATION` and `time [-p]` (runnerPrefix) and the
// reader of a command's words that finds a launch there (prefixIn) step past
// the same words and refuse the same lines. Each line below is read by both,
// and both must return the same answer: whether a program stands after the
// prefix, the index of its word and its name. The named differences are the
// only lines where they part, and only where a Command differs from its
// tokens: a Command keeps no quote and no redirection, so a script behind
// `timeout "60"` or `timeout >/dev/null 60` launches all the same, and
// runnerPrefix refuses what it cannot vouch for. Break: step past a prefix
// that is not there, step past one prefix twice, read an option before the
// duration, accept a duration isDuration refuses, accept a word plainWord
// refuses, or change one reader and not the other.
func TestLP1_BothReadersTakeTheSamePrefix(t *testing.T) {
	type read struct {
		ok   bool
		at   int
		name string
	}
	// A reading that stops is the zero read: its index and name mean nothing.
	tokens := func(line string) read {
		toks, err := (&listReading{cmd: line}).tokens()
		if err != nil || len(toks) == 0 {
			t.Fatalf("tokens of %q: %d tokens, %v", line, len(toks), err)
		}
		at, name, ok := runnerPrefix(toks, 0, path.Base(toks[0].text))
		if !ok {
			return read{}
		}
		return read{true, at, name}
	}
	words := func(line string) read {
		cmds, ok := Commands(line)
		if !ok || len(cmds) != 1 {
			t.Fatalf("Commands(%q) = %v, %v; want one command", line, cmds, ok)
		}
		c := cmds[0]
		at, name, ok := prefixIn(c.word, 0, path.Base(c.Words[0]), len(c.Words))
		if !ok {
			return read{}
		}
		return read{true, at, name}
	}
	for _, c := range []struct {
		line string
		want read
	}{
		{"timeout 60 ./t.sh", read{true, 2, "t.sh"}},
		{"timeout 1.5m bash x.sh", read{true, 2, "bash"}},
		{"timeout 60 go test ./...", read{true, 2, "go"}},
		{"time ./t.sh", read{true, 1, "t.sh"}},
		{"time -p ./t.sh", read{true, 2, "t.sh"}},
		{"timeout 60 time ./t.sh", read{true, 3, "t.sh"}},
		{"timeout 60 time -p ./t.sh", read{true, 4, "t.sh"}},
		// The second prefix is not read: `time timeout` names timeout.
		{"time timeout 60 ./t.sh", read{true, 1, "timeout"}},
		{"env timeout 60 ./t.sh", read{true, 0, "env"}},
		{"./t.sh", read{true, 0, "t.sh"}},
		{"go test ./...", read{true, 0, "go"}},
		// An option before the duration changes the status timeout exits with.
		{"timeout -k 5 60 ./t.sh", read{}},
		{"timeout -s KILL 60 ./t.sh", read{}},
		{"timeout --preserve-status 60 ./t.sh", read{}},
		// A prefix with no program word after it that a search can vouch for.
		{"timeout 60", read{}},
		{"timeout ./t.sh", read{}},
		{"time", read{}},
		{"time -p", read{}},
		{"timeout 60 time", read{}},
		{"timeout 60 $X", read{}},
		{`timeout 60 "$X"`, read{}},
		{"timeout $D ./t.sh", read{}},
		{"timeout 60 ./t/", read{}},
		{"timeout 60 7", read{}},
	} {
		if got := tokens(c.line); got != c.want {
			t.Errorf("runnerPrefix over the tokens of %q = %+v, want %+v", c.line, got, c.want)
		}
		if got := words(c.line); got != c.want {
			t.Errorf("prefixIn over the words of %q = %+v, want %+v", c.line, got, c.want)
		}
	}
	// The named differences: the words are read, the tokens are refused.
	for _, c := range []struct {
		line string
		want read
	}{
		{`timeout "60" ./t.sh`, read{true, 2, "t.sh"}},
		{`timeout 60 "./t.sh"`, read{true, 2, "t.sh"}},
		{"timeout >/dev/null 60 ./t.sh", read{true, 2, "t.sh"}},
	} {
		if got := tokens(c.line); got != (read{}) {
			t.Errorf("runnerPrefix over the tokens of %q = %+v, want a refusal", c.line, got)
		}
		if got := words(c.line); got != c.want {
			t.Errorf("prefixIn over the words of %q = %+v, want %+v", c.line, got, c.want)
		}
	}
}

// TestLP1_AScriptBehindATimeOrATimeoutIsALaunch: a script, a shell or a tox or
// nox target behind `timeout DURATION` or `time [-p]` is a launch from rules
// version 29, as it is without them, in every command of the line. The prefix
// is read as the runner reader reads it (prefixIn), so a launch is refused
// where the runner's line is: an option before the duration, a second prefix
// (`time timeout 60`), a program word it cannot name, and env, sudo and the
// other launchers of a line, which this reader does not step past. A prefix
// does not make a launch of what is none: a report word, `bash -n`, a -c line
// that runs nothing, a plain tox, a runner. Break: read no prefix, step past
// a prefix with an option, step past env or sudo, read the prefix past the
// first command only, or let the launch rule skip the prefix check.
func TestLP1_AScriptBehindATimeOrATimeoutIsALaunch(t *testing.T) {
	for _, c := range []struct {
		command string
		want    bool
	}{
		{"timeout 60 ./t.sh", true},
		{"timeout 60 bash ./t.sh", true},
		{"timeout 60 bash -c './t.sh'", true},
		{"timeout 60 sh -c 'go test ./...'", true},
		{"time ./t.sh", true},
		{"time -p ./t.sh", true},
		{"time bash t.sh", true},
		{"timeout 60 time ./t.sh", true},
		{"timeout 60 tox -e py312", true},
		{"timeout 1.5m nox -s tests", true},
		{"timeout 60 uv run tox -e py312", true},
		{"FOO=1 timeout 60 ./t.sh", true},
		{"mkdir -p out && timeout 60 ./run-tests.sh", true},
		{`timeout "60" ./t.sh`, true},
		{"timeout 60 ./t.sh | tail -5", true},
		{"timeout 0 ./t.sh", true},
		{"time timeout 60 ./t.sh", false},
		{"timeout -k 5 60 ./t.sh", false},
		{"timeout -s KILL 60 ./t.sh", false},
		{"timeout --preserve-status 60 ./t.sh", false},
		{"env timeout 60 ./t.sh", false},
		{"sudo timeout 60 ./t.sh", false},
		{"nohup timeout 60 ./t.sh", false},
		{"timeout 60 ./t.sh --help", false},
		{"timeout 60 ./t.sh status", false},
		{"timeout 60 bash -n x.sh", false},
		{"timeout 60 bash -c 'echo hi'", false},
		{"timeout 60 tox", false},
		{"timeout 60 uv run ./t.sh", false},
		{"timeout 60 ls ./t.sh", false},
		{"timeout 60 go test ./...", false},
		{"timeout 60 $S", false},
		{"timeout 60", false},
		{"timeout", false},
		{"time", false},
	} {
		if got := launches(&listReading{cmd: c.command}); got != c.want {
			t.Errorf("launches(%q) = %v, want %v", c.command, got, c.want)
		}
		in, err := json.Marshal(map[string]string{"command": c.command})
		if err != nil {
			t.Fatal(err)
		}
		if s := Derive("Bash", in, []byte("k")); s.Launch != c.want {
			t.Errorf("Derive(%q).Launch = %v, want %v", c.command, s.Launch, c.want)
		}
	}
}
