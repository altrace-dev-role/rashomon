// Package selfguard tells a command typed by a person from one run inside an
// agent session, so an expansion -- watch, consent -- is never accepted on
// the agent's behalf (Technical spec 7.2.4).
//
// The commands that refuse an agent session: watch and consent (an
// expansion, and consent <unit> off), spec trust and untrust, graph
// knowledge trust (with ids or --all) and untrust, steer on and off, learn
// on and off, learn approve, learn withdraw, learn import, learn label,
// learn promote, learn share, learn report --apply, summary on and off,
// edit-marks on and off, bodies on and off, purge, detach, pause,
// resume, audit --keep, learn replay --label, learn mine, learn propose, learn
// ingest, diagnose --out-pack, and measure --prepare of a store in use (an
// empty scratch folder is any script's). Each reads AgentSignal before it opens or
// writes anything, and returns Refusal.
//
// It detects and announces; it does not prevent. A process running as the
// user can still edit rashomon's files directly.
//
// This build checks two of the specification's three agent signals: the
// variables an agent sets in the processes it starts (signals), and after it
// a declaration recorded in the last 120 s that names the verb or binary
// (RecentDeclarationSignal), for an agent that cleared its variables. The
// third, a claude (or listed harness) ancestor process, needs a process-table
// walk, and is added with the rest of the guard.
package selfguard

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// EnvClaudeCode is the variable Claude Code sets in the environment of every
// process it runs.
const EnvClaudeCode = "CLAUDECODE"

// signals are the variables that say an agent started this process, each with
// the agent. Claude Code's is first: an agent run in another's terminal
// inherits that one's variables, and Claude Code's is the one measured
// (2.1.280). The rest are each agent's own names, not measured here.
//
// CURSOR_TRACE_ID errs toward refusing: Cursor sets it in the terminal it
// opens for a person too, and the refusal then says to use another one.
var signals = [...]struct{ env, agent string }{
	{EnvClaudeCode, "Claude Code"},
	{"CODEX_SANDBOX", "Codex"},
	{"CODEX_CI", "Codex"},
	{"CURSOR_AGENT", "Cursor"},
	{"CURSOR_TRACE_ID", "Cursor"},
	{"ANTIGRAVITY_AGENT", "Antigravity"},
	{"GEMINI_CLI", "Gemini CLI"},
}

// AgentSignal returns the name of the agent signal present, or "" when none
// is. getenv is os.Getenv in production.
func AgentSignal(getenv func(string) string) string {
	for _, s := range signals {
		if getenv(s.env) != "" {
			return s.env
		}
	}
	return ""
}

// Signals are the names AgentSignal looks for, for a caller that starts a
// process which is no agent's.
func Signals() []string {
	names := make([]string, len(signals))
	for i, s := range signals {
		names[i] = s.env
	}
	return names
}

// SignalRecentDeclaration is what RecentDeclarationSignal returns. It is no
// variable's name, so AgentSignal never returns it.
const SignalRecentDeclaration = "recent_declaration"

// RecentWindow is how long a recorded call that names rashomon is a signal.
const RecentWindow = 120 * time.Second

// clockSkew is how far past now a record's stamp may sit and still count.
const clockSkew = 5 * time.Second

// recentTailBytes bounds what is read of one run's records: the last 4 MiB.
// The file is in the order it was appended, so the newest calls are there; a
// call further back than that is not seen.
const recentTailBytes = 4 << 20

// recentReadBytes bounds one read of that tail: a hook may append while it is
// read, and the call it appends is the newest, so the read goes on to the
// file's end, and past twice the tail it stops rather than follow a writer.
const recentReadBytes = 2 * recentTailBytes

// binaryName is the program the shape of a rashomon command line names.
const binaryName = "rashomon"

// RecentDeclarationSignal returns SignalRecentDeclaration when a run under
// storeRoot declared, within RecentWindow of now, a call whose program is
// rashomon or whose recorded command names both rashomon and verb, and ""
// when none did. No build to date records the command (store.DeclarationV5),
// so the program decides, whatever the verb.
//
// It only reads, and it fails open: a missing store, or a run that cannot be
// read, is no signal, so a damaged file never takes a command from the
// person. A run last written before the window costs one stat.
func RecentDeclarationSignal(storeRoot, verb string, now time.Time) string {
	runs := filepath.Join(storeRoot, store.DirRuns)
	entries, err := os.ReadDir(runs)
	if err != nil {
		return ""
	}
	oldest, newest := now.Add(-RecentWindow), now.Add(clockSkew)
	for _, e := range entries {
		path := filepath.Join(runs, e.Name(), store.FileRecords)
		info, err := os.Stat(path)
		if err != nil || info.ModTime().Before(oldest) {
			continue
		}
		if declaredBetween(path, verb, oldest.UnixMilli(), newest.UnixMilli()) {
			return SignalRecentDeclaration
		}
	}
	return ""
}

// declaration is what the check reads of a declaration or execution record.
type declaration struct {
	Type         string  `json:"type"`
	ToolUseID    string  `json:"tool_use_id"`
	RecordedAtMS int64   `json:"recorded_at_unix_ms"`
	Command      *string `json:"command"`
	Launch       bool    `json:"launch"`
	Backgrounded bool    `json:"backgrounded"`
	Shape        struct {
		Program *string `json:"program"`
	} `json:"shape"`
}

// declaredBetween reads the tail of the records at path for a declaration
// stamped from oldest to newest that names rashomon. A line that does not
// decode is passed over, the one the tail starts inside among them. A call
// whose foreground execution has already finished no longer triggers unless
// its command explicitly names verb or it launched a script/shell, so a
// completed foreground `rashomon status` does not lock the user out of
// `rashomon detach` for two minutes.
func declaredBetween(path, verb string, oldest, newest int64) bool {
	f, err := regfile.Open(path)
	if err != nil {
		return false
	}
	defer f.Close() //nolint:errcheck // read only, nothing buffered to lose
	tail, err := recentTail(f)
	return err == nil && declaredIn(tail, verb, oldest, newest)
}

// recentTail is the records f holds from recentTailBytes before the end it has
// now, and what is appended to it while they are read.
func recentTail(f *os.File) (io.Reader, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if over := info.Size() - recentTailBytes; over > 0 {
		if _, err := f.Seek(over, io.SeekStart); err != nil {
			return nil, err
		}
	}
	return io.LimitReader(f, recentReadBytes), nil
}

// declaredIn is declaredBetween over the lines of tail.
func declaredIn(tail io.Reader, verb string, oldest, newest int64) bool {
	lines := bufio.NewScanner(tail)
	// No line of the read is longer than the read, so none stops the scan.
	lines.Buffer(nil, recentReadBytes+1)
	var pending []declaration
	closed := map[string]bool{}
	for lines.Scan() {
		var d declaration
		if json.Unmarshal(lines.Bytes(), &d) != nil {
			continue
		}
		if d.Type == store.TypeExecution {
			if d.ToolUseID != "" && !d.Backgrounded {
				closed[d.ToolUseID] = true
			}
			continue
		}
		if d.Type != store.TypeDeclaration {
			continue
		}
		if d.RecordedAtMS >= oldest && d.RecordedAtMS <= newest && d.names(verb) {
			pending = append(pending, d)
		}
	}
	for _, d := range pending {
		if d.commandNames(verb) || d.Launch || d.ToolUseID == "" || !closed[d.ToolUseID] {
			return true
		}
	}
	return false
}

// commandNames reports whether the recorded command text names both rashomon
// and verb.
func (d declaration) commandNames(verb string) bool {
	return d.Command != nil && strings.Contains(*d.Command, binaryName) && strings.Contains(*d.Command, verb)
}

// names reports whether the call ran rashomon, or its command names both
// rashomon and verb.
func (d declaration) names(verb string) bool {
	if d.Shape.Program != nil && *d.Shape.Program == binaryName {
		return true
	}
	return d.commandNames(verb)
}

// agent is the agent whose variable signal is.
func agent(signal string) string {
	for _, s := range signals {
		if s.env == signal {
			return s.agent
		}
	}
	return "your agent"
}

// place is where a person runs a command an agent session may not. A `!`
// line typed into Claude Code carries CLAUDECODE as the agent's own commands
// do (2.1.280, measured), so "your own terminal" would read as the place the
// person already is.
const place = "a terminal outside "

// Refusal is the error a guarded command returns when signal is set (#177
// review D1, D2): why the command is the person's alone, then the command and
// where to run it, then what was left as it was, and the signal last, for the
// person who asks how the session was told apart. why is a clause, "purge
// deletes your record"; command is what follows "rashomon "; nothing is the
// participle for what was not done, "written" or "removed", which a caller
// may follow with a sentence of its own, as watch's refusal does. The last
// sentence speaks of `!` lines for Claude Code alone, whose they are. A recent
// declaration is no variable and names no agent, so its last sentence says
// what was recorded.
func Refusal(signal, why, command, nothing string) error {
	if signal == SignalRecentDeclaration {
		return fmt.Errorf("%s, so only you can run it, in %s: `rashomon %s`. Nothing was %s. (A tool call naming rashomon was recorded in the last %d s.)",
			why, place+"your agent", command, nothing, int(RecentWindow.Seconds()))
	}
	who, bang := agent(signal), ""
	if signal == EnvClaudeCode {
		bang = ", a `!` line included"
	}
	return fmt.Errorf("%s, so only you can run it, in %s: `rashomon %s`. Nothing was %s. (%s is set here: %s sets it for every command it runs%s.)",
		why, place+who, command, nothing, signal, who, bang)
}
