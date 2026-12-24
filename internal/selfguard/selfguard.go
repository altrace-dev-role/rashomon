// Package selfguard tells a command typed by a person from one run inside an
// agent session, so an expansion -- watch, consent -- is never accepted on
// the agent's behalf (Technical spec 7.2.4).
//
// The commands that refuse an agent session: watch and consent (an
// expansion, and consent <unit> off), spec trust and untrust, graph
// knowledge trust (with ids or --all) and untrust, steer on and off, summary
// on and off, bodies on and off, purge, detach, pause, resume, audit --keep,
// learn replay --label, learn mine, learn propose, learn ingest and diagnose
// --out-pack. Each reads AgentSignal before it opens or writes anything, and
// returns Refusal.
//
// It detects and announces; it does not prevent. A process running as the
// user can still edit rashomon's files directly.
//
// This build checks one of the specification's three agent signals, the
// variables an agent sets in the processes it starts (signals). The other two
// -- a recorded declaration in the last 120 s naming the verb or binary, and
// a claude (or listed harness) ancestor process -- need the record reader and
// a process-table walk, and are added with the rest of the guard.
package selfguard

import "fmt"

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
// sentence speaks of `!` lines for Claude Code alone, whose they are.
func Refusal(signal, why, command, nothing string) error {
	who, bang := agent(signal), ""
	if signal == EnvClaudeCode {
		bang = ", a `!` line included"
	}
	return fmt.Errorf("%s, so only you can run it, in %s: `rashomon %s`. Nothing was %s. (%s is set here: %s sets it for every command it runs%s.)",
		why, place+who, command, nothing, signal, who, bang)
}
