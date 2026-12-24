package hook

import (
	"github.com/altrace-dev-role/rashomon/internal/harness"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// PromptContext is Route's context for a note made at UserPromptSubmit
// outside a Post: recap's catch-up, which delivers the request's preflight.
// It is a post's context (contextOf) for the new prompt, drawn the same way,
// so a held-out session's preflight goes to the user only, like its other
// notes. sp is the spec discovered for the prompt's cwd, whose holdout
// object sets the share; project is the project root the note is about, and
// the cwd the call's switches are read for.
func PromptContext(st *store.Store, sp *spec.Compiled, sessionID, promptID, project, permissionMode string, env SteerEnv) steer.Context {
	return PromptContextAt(st, sp, sessionID, promptID, project, project, permissionMode, env)
}

// PromptContextAt is PromptContext with the project the line is filed under
// apart from the cwd (card PREFLIGHT1b): the steer switches read the cwd's
// project, and the line's project follows the record scope, "" at v4 as a
// post's line carries it there.
func PromptContextAt(st *store.Store, sp *spec.Compiled, sessionID, promptID, cwd, project, permissionMode string, env SteerEnv) steer.Context {
	p := &Post{st: st, sp: sp, sessionID: sessionID, promptID: promptID, permissionMode: permissionMode, cwd: cwd,
		event: string(steer.EventUserPromptSubmit)}
	return p.contextOf(env, verify.SteerView{ProjectRoot: project})
}

// StartContextAt is Route's context for a note made at SessionStart, the
// continuity briefing at a compaction (card COMPACT-SLOT1): PromptContextAt's
// with no prompt and the start's source. The source is the second half of
// SessionStart's channel row (steer's keyOf), so a compact start reads the
// row P-TRU-1 opened for compact and no other; it attends as a prompt does
// (attendanceOf).
func StartContextAt(st *store.Store, sp *spec.Compiled, sessionID, cwd, project, permissionMode, source string, env SteerEnv) steer.Context {
	p := &Post{st: st, sp: sp, sessionID: sessionID, cwd: cwd, permissionMode: permissionMode,
		event: string(steer.EventSessionStart), startSource: source}
	return p.contextOf(env, verify.SteerView{ProjectRoot: project})
}

// StopCall is what a Stop's payload gives its Route context: the session and
// the prompt whose turn ends, the cwd the switches are read for, the project
// its line is filed under ("" at record scope v4), the permission mode, and
// stop_hook_active, true where a Stop hook already continued this turn.
type StopCall struct {
	SessionID, PromptID, CWD, Project, PermissionMode string
	HookActive                                        bool
}

// StopContextAt is Route's context for the one finding a Stop routes, the
// continue: PromptContextAt's for the prompt whose turn ends, with the
// caller's ask that a stop_continue finding continue it
// (steer.Context.ContinueAtStop). It attends as a post does (attendanceOf):
// the person's line is the mirror of what the agent is told, and under CI or
// dontAsk nobody reads it.
func StopContextAt(st *store.Store, sp *spec.Compiled, c StopCall, env SteerEnv) steer.Context {
	p := &Post{st: st, sp: sp, sessionID: c.SessionID, promptID: c.PromptID, permissionMode: c.PermissionMode, cwd: c.CWD,
		event: string(steer.EventStop)}
	ctx := p.contextOf(env, verify.SteerView{ProjectRoot: c.Project})
	ctx.ContinueAtStop, ctx.StopHookActive = true, c.HookActive
	return ctx
}

// PreToolContextAt is Route's context for the note before a push or a pull
// request: a post's for the prompt and the agent whose call it is, attended as
// a post is.
func PreToolContextAt(st *store.Store, sp *spec.Compiled, c StopCall, agentID string, env SteerEnv) steer.Context {
	p := &Post{st: st, sp: sp, sessionID: c.SessionID, promptID: c.PromptID, agentID: agentID, permissionMode: c.PermissionMode,
		cwd: c.CWD, event: string(steer.EventPreToolUse)}
	return p.contextOf(env, verify.SteerView{ProjectRoot: c.Project})
}

// PromptRecordScope is the record scope the prompt path files its line
// under: the marker the post path reads (recordScope), v4 when it is absent
// or unreadable, so an unknown scope withholds.
func PromptRecordScope(st *store.Store) string {
	return recordScope(st)
}

// attendanceOf is who the call reaches (card PREFLIGHT1b, D207). A post's
// is unattended under CI or the dontAsk permission mode (ED-9). The prompt
// path's follows whether a person is at the prompt instead, harness.Caps'
// CapPersonAtPrompt for the call's harness and surface: the note there is
// context for the model, not a mirror for a watcher, so CI alone does not
// silence it, and only a surface Caps says no one is at (No: an SDK
// program, or a harness Caps claims nothing for) does (PREFLIGHT-CLOUD1).
// Claude Code on the web and the GitHub Action are attended. dontAsk stays
// unattended on both paths. SessionStart's follows the prompt path's: its
// one note, the continuity briefing (COMPACT-SLOT1), quotes what a person
// typed back to the model. harness.Cap reads the one capability without
// building Caps' table.
func attendanceOf(event string, env SteerEnv, permissionMode string) steer.Attendance {
	unattended := env.CI
	if event == string(steer.EventUserPromptSubmit) || event == string(steer.EventSessionStart) {
		unattended = harness.Cap(harness.ID(env.HarnessID), harness.Surface(env.Surface), harness.CapPersonAtPrompt) == harness.No
	}
	if unattended || permissionMode == "dontAsk" {
		return steer.AttendanceUnattended
	}
	return steer.AttendanceAttended
}
