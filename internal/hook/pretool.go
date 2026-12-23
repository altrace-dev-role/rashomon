package hook

import (
	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// What a note made at PreToolUse reads of the call its Handler captured. Each
// is what the declaration was recorded under, never a second read of the
// payload.

// DeclaredSeq is the seq the call's declaration landed at in the ordered
// stream, 0 where it did not land there.
func (h *Handler) DeclaredSeq() int64 { return h.declaredSeq }

// SessionID is the session the call is recorded under.
func (h *Handler) SessionID() string { return h.sessionID }

// CWD is the call's working directory as the payload names it.
func (h *Handler) CWD() string { return h.cwd }

// PromptID is the prompt the call was made for, "" where the payload names
// none.
func (h *Handler) PromptID() string { return h.promptID }

// SteerContext is Route's context for a note made before the call runs, a
// post's context (contextOf) at PreToolUse. sp is the spec discovered for the
// call's directory, whose holdout object sets the share; nil is none. The
// line's project follows the record scope, as a prompt's does: "" at v4.
func (h *Handler) SteerContext(sp *spec.Compiled, env SteerEnv) steer.Context {
	p := &Post{st: h.st, sp: sp, sessionID: h.sessionID, promptID: h.promptID, agentID: h.agentID,
		permissionMode: h.permissionMode, cwd: h.cwd, event: string(steer.EventPreToolUse)}
	project := ""
	if recordScope(h.st) == store.RecordScopeV5 {
		project = baseline.Key(h.cwd)
	}
	return p.contextOf(env, verify.SteerView{ProjectRoot: project})
}
