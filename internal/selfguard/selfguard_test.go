package selfguard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestCRIT62_EveryAgentsVariableIsASignal: each variable an agent sets in the
// processes it starts is a signal by itself, an empty one is none, and the
// refusal names that agent as the one to leave. Claude Code's wins where an
// agent runs in another's terminal.
func TestCRIT62_EveryAgentsVariableIsASignal(t *testing.T) {
	env := func(set map[string]string) func(string) string {
		return func(name string) string { return set[name] }
	}
	want := map[string]string{
		"CLAUDECODE":        "Claude Code",
		"CODEX_SANDBOX":     "Codex",
		"CODEX_CI":          "Codex",
		"CURSOR_AGENT":      "Cursor",
		"CURSOR_TRACE_ID":   "Cursor",
		"ANTIGRAVITY_AGENT": "Antigravity",
		"GEMINI_CLI":        "Gemini CLI",
	}
	for name, agent := range want {
		if got := AgentSignal(env(map[string]string{name: "1"})); got != name {
			t.Errorf("%s=1: signal %q", name, got)
		}
		if got := AgentSignal(env(map[string]string{name: ""})); got != "" {
			t.Errorf("%s set empty: signal %q, want none", name, got)
		}
		text := Refusal(name, "purge deletes your record", "purge", "removed").Error()
		if !strings.Contains(text, "in a terminal outside "+agent+": `rashomon purge`. Nothing was removed. ("+name+" is set here: "+agent+" sets it") {
			t.Errorf("%s: the refusal is %q", name, text)
		}
		if bang := strings.Contains(text, "`!`"); bang != (name == EnvClaudeCode) {
			t.Errorf("%s: the refusal speaks of a ! line: %t", name, bang)
		}
	}
	if got := len(Signals()); got != len(want) {
		t.Errorf("%d signals, want the %d named here", got, len(want))
	}
	if got := AgentSignal(env(map[string]string{"CURSOR_TRACE_ID": "x", "CLAUDECODE": "1"})); got != EnvClaudeCode {
		t.Errorf("Claude Code in Cursor's terminal: signal %q", got)
	}
}

// declare records one Bash call through the store's own writer, stamped at,
// under session: program is its shape's, "" for none, and command the
// recorded command line, "" for the null every build to date writes.
func declare(t *testing.T, root, session, program, command string, at time.Time) {
	t.Helper()
	st, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	d := store.Declaration{Type: store.TypeDeclaration, SchemaVersion: store.SchemaVersion, RecordedAtMS: at.UnixMilli(),
		ToolUseID: "toolu_1", SessionID: session, ToolName: "Bash", Shape: shape.Shape{}}
	if program != "" {
		d.Shape.Program = &program
	}
	if command != "" {
		d.Command = &command
	}
	if err := st.AppendDeclaration(d); err != nil {
		t.Fatal(err)
	}
}

// rawRecords writes text as the records of a run under root and returns the
// file's path, for what the store's writer never leaves.
func rawRecords(t *testing.T, root, text string) string {
	t.Helper()
	dir := filepath.Join(root, store.DirRuns, "raw")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, store.FileRecords)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestSG2_ADeclarationIsASignalForTheWindow: a call the store recorded is a
// signal when it ran rashomon, or when its command names rashomon and the
// verb, and its stamp is no older than 120 s and no more than 5 s ahead. The
// file is written now in every row, so the stamp alone decides the age.
func TestSG2_ADeclarationIsASignalForTheWindow(t *testing.T) {
	const ms = time.Millisecond
	for _, tc := range []struct {
		name, program, command string
		age                    time.Duration
		want                   string
	}{
		{"rashomon just now", "rashomon", "", 0, SignalRecentDeclaration},
		{"rashomon at the window's edge", "rashomon", "", 120 * time.Second, SignalRecentDeclaration},
		{"rashomon past the window", "rashomon", "", 120*time.Second + ms, ""},
		{"rashomon an hour ago", "rashomon", "", time.Hour, ""},
		{"a stamp 5 s ahead", "rashomon", "", -5 * time.Second, SignalRecentDeclaration},
		{"a stamp further ahead", "rashomon", "", -5*time.Second - ms, ""},
		{"another program", "git", "", 0, ""},
		{"no program known", "", "", 0, ""},
		{"a command naming both", "cd", "cd /src && /opt/bin/rashomon pause", 0, SignalRecentDeclaration},
		{"a command naming rashomon and another verb", "cd", "cd /src && /opt/bin/rashomon status", 0, ""},
		{"a command naming the verb alone", "git", "git commit -m pause", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, now := filepath.Join(t.TempDir(), "store"), time.Now()
			declare(t, root, "sess-1", tc.program, tc.command, now.Add(-tc.age))
			if got := RecentDeclarationSignal(root, "pause", now); got != tc.want {
				t.Errorf("signal %q, want %q", got, tc.want)
			}
		})
	}
}

// TestSG2_EveryRunIsRead: the call that names rashomon may be in any session,
// and after others in its own.
func TestSG2_EveryRunIsRead(t *testing.T) {
	root, now := filepath.Join(t.TempDir(), "store"), time.Now()
	declare(t, root, "sess-a", "git", "", now)
	declare(t, root, "sess-b", "rashomon", "", now.Add(-time.Hour))
	declare(t, root, "sess-b", "git", "", now)
	if got := RecentDeclarationSignal(root, "pause", now); got != "" {
		t.Fatalf("premise: signal %q before any recent call named rashomon", got)
	}
	declare(t, root, "sess-b", "rashomon", "", now)
	if got := RecentDeclarationSignal(root, "pause", now); got != SignalRecentDeclaration {
		t.Errorf("signal %q, want %q", got, SignalRecentDeclaration)
	}
}

// TestSG2_AStoreThatCannotBeReadIsNoSignal: the check fails open, so a store
// that is missing or damaged takes no command from the person, and a damaged
// line does not hide the call after it.
func TestSG2_AStoreThatCannotBeReadIsNoSignal(t *testing.T) {
	now := time.Now()
	root := filepath.Join(t.TempDir(), "absent")
	if got := RecentDeclarationSignal(root, "pause", now); got != "" {
		t.Errorf("no store: signal %q", got)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Errorf("the check made the store it looked for: %v", err)
	}

	root = t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, store.DirRuns, "s", store.FileRecords), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := RecentDeclarationSignal(root, "pause", now); got != "" {
		t.Errorf("a directory where the records go: signal %q", got)
	}

	root = t.TempDir()
	rawRecords(t, root, "{\"type\":\"declaration\",\"recor\n")
	if got := RecentDeclarationSignal(root, "pause", now); got != "" {
		t.Errorf("a torn line: signal %q", got)
	}
	declareInto(t, root, now)
	if got := RecentDeclarationSignal(root, "pause", now); got != SignalRecentDeclaration {
		t.Errorf("a call after a torn line: signal %q, want %q", got, SignalRecentDeclaration)
	}
}

// declareInto appends the records a rashomon call leaves in another store to
// the raw run under root.
func declareInto(t *testing.T, root string, at time.Time) {
	t.Helper()
	line := declaredLine(t, at)
	path := filepath.Join(root, store.DirRuns, "raw", store.FileRecords)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(before, line...), 0o600); err != nil {
		t.Fatal(err)
	}
}

// declaredLine is the bytes the store's writer leaves for one rashomon call.
func declaredLine(t *testing.T, at time.Time) []byte {
	t.Helper()
	root := filepath.Join(t.TempDir(), "store")
	declare(t, root, "sess-1", "rashomon", "", at)
	files, err := filepath.Glob(filepath.Join(root, store.DirRuns, "*", store.FileRecords))
	if err != nil || len(files) != 1 {
		t.Fatalf("premise: the writer left %d record files, %v", len(files), err)
	}
	b, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestSG2_OnlyADeclarationCounts: another kind of record that holds the same
// keys is not a call the agent declared.
func TestSG2_OnlyADeclarationCounts(t *testing.T) {
	now := time.Now()
	line := string(declaredLine(t, now))
	for _, kind := range []string{"execution", "terminal"} {
		root := t.TempDir()
		other := strings.Replace(line, `"type":"declaration"`, `"type":"`+kind+`"`, 1)
		if other == line {
			t.Fatalf("premise: the writer's line names no declaration: %s", line)
		}
		rawRecords(t, root, other)
		if got := RecentDeclarationSignal(root, "pause", now); got != "" {
			t.Errorf("a %s record: signal %q", kind, got)
		}
	}
}

// TestSG2_ReadsNoMoreThanItMust: records last written before the window are
// not opened, whatever they hold, and of a file longer than the bound the end
// is read, where the newest call is, not the start.
func TestSG2_ReadsNoMoreThanItMust(t *testing.T) {
	root, now := t.TempDir(), time.Now()
	line := string(declaredLine(t, now))
	path := rawRecords(t, root, line)
	if got := RecentDeclarationSignal(root, "pause", now); got != SignalRecentDeclaration {
		t.Fatalf("premise: signal %q, want %q", got, SignalRecentDeclaration)
	}
	old := now.Add(-RecentWindow - time.Minute)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if got := RecentDeclarationSignal(root, "pause", now); got != "" {
		t.Errorf("a file last written before the window: signal %q", got)
	}

	filler := strings.Repeat("x", recentTailBytes+1) + "\n"
	rawRecords(t, root, filler+line)
	if got := RecentDeclarationSignal(root, "pause", now); got != SignalRecentDeclaration {
		t.Errorf("the newest call of a long file: signal %q, want %q", got, SignalRecentDeclaration)
	}
	rawRecords(t, root, line+filler)
	if got := RecentDeclarationSignal(root, "pause", now); got != "" {
		t.Errorf("a call further back than the bound: signal %q", got)
	}
}

// TestSG2_ACallAppendedDuringTheReadIsSeen: a hook may append a call after the
// file's size was taken, and that call is the newest. It is read whether the
// file is within the bound or past it. Break: read no more than recentTailBytes.
func TestSG2_ACallAppendedDuringTheReadIsSeen(t *testing.T) {
	now := time.Now()
	line := declaredLine(t, now)
	oldest, newest := now.Add(-RecentWindow).UnixMilli(), now.Add(clockSkew).UnixMilli()
	for name, before := range map[string]string{
		"a short file":                "{}\n",
		"a file longer than the tail": strings.Repeat("x", recentTailBytes+1) + "\n",
	} {
		path := rawRecords(t, t.TempDir(), before)
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close() //nolint:errcheck // read only
		tail, err := recentTail(f)
		if err != nil {
			t.Fatal(err)
		}
		w, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(line); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		if !declaredIn(tail, "pause", oldest, newest) {
			t.Errorf("%s: a call appended after its size was taken was not seen", name)
		}
	}
}

// TestSG2_TheRefusalSaysWhatWasRecorded: a recent declaration's refusal keeps
// the one form, names no agent and no variable, and says what was recorded.
// It is not one of the variables AgentSignal looks for.
func TestSG2_TheRefusalSaysWhatWasRecorded(t *testing.T) {
	const want = "purge deletes your record, so only you can run it, in a terminal outside your agent: `rashomon purge`. " +
		"Nothing was removed. (A tool call naming rashomon was recorded in the last 120 s.)"
	if got := Refusal(SignalRecentDeclaration, "purge deletes your record", "purge", "removed").Error(); got != want {
		t.Errorf("the refusal is\n%q, want\n%q", got, want)
	}
	for _, name := range Signals() {
		if name == SignalRecentDeclaration {
			t.Errorf("%s is listed as a variable", name)
		}
	}
}

// TestSG2_FinishedForegroundCallDoesNotRefuse: a completed foreground
// `rashomon status` does not lock the person out of `rashomon detach` in an
// outside terminal, while an in-flight call, a backgrounded call, a launcher,
// or an explicit command naming the verb still triggers.
func TestSG2_FinishedForegroundCallDoesNotRefuse(t *testing.T) {
	now := time.Now()
	stamp := now.Add(-10 * time.Second).UnixMilli()
	it := func(s string) string { return `"` + s + `"` }
	mk := func(id, extra string) string {
		return `{"type":"declaration","tool_use_id":` + it(id) + `,"recorded_at_unix_ms":` +
			int64Str(stamp) + `,"shape":{"program":"rashomon"}` + extra + "}\n"
	}
	execRec := func(id string, bg bool) string {
		b := "false"
		if bg {
			b = "true"
		}
		return `{"type":"execution","tool_use_id":` + it(id) + `,"backgrounded":` + b + "}\n"
	}
	for _, c := range []struct {
		name, lines, want string
	}{
		{"finished foreground status", mk("t1", "") + execRec("t1", false), ""},
		{"in-flight call", mk("t2", ""), SignalRecentDeclaration},
		{"backgrounded call", mk("t3", "") + execRec("t3", true), SignalRecentDeclaration},
		{"launcher call finished", mk("t4", `,"launch":true`) + execRec("t4", false), SignalRecentDeclaration},
		{"explicit detach finished", mk("t5", `,"command":"rashomon detach"`) + execRec("t5", false), SignalRecentDeclaration},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			rawRecords(t, root, c.lines)
			if got := RecentDeclarationSignal(root, "detach", now); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func int64Str(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [24]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
