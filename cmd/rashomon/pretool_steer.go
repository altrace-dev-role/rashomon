package main

import (
	"bytes"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/harness"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/hookio"
	"github.com/altrace-dev-role/rashomon/internal/safe"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The note before a command that hands work on (subtask-gate, kinds push and
// pr): what the record holds unfinished, said once, as context, while the
// agent can still act on it. It refuses nothing.

// The two kinds, as pattern's frozen set spells them.
const (
	kindPR   steer.Kind = "pr"
	kindPush steer.Kind = "push"
)

const (
	// maxHandoffLine is the longest command line read for a push or a pull
	// request command.
	maxHandoffLine = 8 << 10
	// maxHandoffSeqs is how many of a line's failures the note cites, the
	// latest ones.
	maxHandoffSeqs = 8
)

// preToolSteer prints the note, if the call is a push or a pull request
// command and the record holds something open. It runs on every PreToolUse,
// after the call's own record is durable, so mayHandOff comes first: any other
// call costs that scan and nothing else. It returns nil always and guards its
// own panic: a note that cannot be made is no reason to disturb a tool call.
func preToolSteer(stdout io.Writer, payload *hookio.Payload, h *hook.Handler, st *store.Store, id harness.Identity, captureErr error) error {
	if captureErr != nil || !mayHandOff(payload) {
		return nil
	}
	_ = safe.Guard(func() error {
		if b := handoffNote(payload, h, st, id, time.Now()); len(b) > 0 {
			_, err := fmt.Fprintln(stdout, string(b))
			return err
		}
		return nil
	})
	return nil
}

// mayHandOff reports a Bash call whose raw input holds "gh" or "git", which
// every push and pull request command does. It reads the payload's own bytes
// and allocates nothing.
func mayHandOff(payload *hookio.Payload) bool {
	if payload == nil || string(payload.Value(hookio.ToolName)) != `"Bash"` {
		return false
	}
	input := payload.Value(hookio.ToolInput)
	return bytes.Contains(input, []byte("gh")) || bytes.Contains(input, []byte("git"))
}

// handoffNote is the bytes to print for the call, nil for none. Nothing is
// read of the store until the line is one of the two commands, and nothing of
// the run where a note could reach no one. A note's line is durable before the
// note is returned (REC-34); Flush also answers for the call's own record,
// since a store whose sync failed once never reports durability again.
func handoffNote(payload *hookio.Payload, h *hook.Handler, st *store.Store, id harness.Identity, now time.Time) []byte {
	line, ok := shape.CommandLine("Bash", payload.Value(hookio.ToolInput), maxHandoffLine)
	if !ok {
		return nil
	}
	kind := handoffKind(line)
	if kind == "" || h.DeclaredSeq() == 0 || h.PromptID() == "" || st.Flush() != nil {
		return nil
	}
	env := steerEnv(id, now, st.Root())
	if early := h.SteerContext(nil, env); withheld(&early) {
		return nil
	}
	run, err := st.ReadRunConsistent(h.SessionID(), hook.SteerReadBudget)
	if err != nil {
		return nil
	}
	sp := hook.DiscoverSpec(h.CWD(), env.ProjectDir, env.ManagedDir, hook.TrustRoot(run, st.Root(), h.DeclaredSeq()))
	f, ok := openFailure(run, st, h, kind)
	if !ok {
		f, ok = openGate(run, sp, st, h, kind, now)
	}
	if !ok {
		return nil
	}
	ctx := h.SteerContext(sp, env)
	out := steer.Route(&ctx, []steer.Finding{f})
	if st.Flush() != nil {
		return nil
	}
	b, err := out.MarshalFor(string(steer.EventPreToolUse), ctx.Client)
	if err != nil {
		return nil
	}
	return b
}

// handoffKind is the kind of the first push or pull request command on line,
// "" for none: `git push` but a dry run, and `gh pr create` but a draft or a
// dry run. The line is read as the shell reads it (shape.Commands), so a word
// inside another command's argument (`--body "git push"`) is no command. Where
// that reading stops part way, the commands before the stop still count.
func handoffKind(line string) steer.Kind {
	cmds, _ := shape.Commands(line)
	for _, c := range cmds {
		if len(c.Words) == 0 {
			continue
		}
		switch args := c.Words[1:]; path.Base(c.Words[0]) {
		case "git":
			args = afterOptions(args, "-C", "-c", "--git-dir", "--work-tree", "--namespace")
			if len(args) > 0 && args[0] == "push" && !holdsAny(args[1:], "--dry-run", "-n") {
				return kindPush
			}
		case "gh":
			args = afterOptions(args, "-R", "--repo")
			if len(args) > 1 && args[0] == "pr" && args[1] == "create" &&
				!holdsAny(args[2:], "--draft", "-d", "--draft=true", "--dry-run") {
				return kindPR
			}
		}
	}
	return ""
}

// afterOptions is args from the first word that is no option; an option among
// valued takes the word after it.
func afterOptions(args []string, valued ...string) []string {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		if slices.Contains(valued, args[0]) && len(args) > 1 {
			args = args[1:]
		}
		args = args[1:]
	}
	return args
}

// holdsAny reports a word of args that is one of words.
func holdsAny(args []string, words ...string) bool {
	return slices.ContainsFunc(args, func(a string) bool { return slices.Contains(words, a) })
}

// openFailure is the finding for the most recent command that failed with no
// passing run of it since and that the note can name: by its script where one
// was kept (hook.ReadFailedScripts; at record scope v5 only, as they are
// kept), else by its program, unless another line of that program passed
// since.
func openFailure(run *store.Run, st *store.Store, h *hook.Handler, kind steer.Kind) (steer.Finding, bool) {
	lines := verify.Unrecovered(run, h.DeclaredSeq())
	if len(lines) == 0 {
		return steer.Finding{}, false
	}
	var scripts map[string]string
	if hook.PromptRecordScope(st) == store.RecordScopeV5 {
		scripts = hook.ReadFailedScripts(st.Root(), h.SessionID())
	}
	for _, l := range lines {
		script := scripts[l.Digest]
		if script == "" && (l.Program == "" || l.ProgramPassed) {
			continue
		}
		seqs := l.Failures[max(0, len(l.Failures)-maxHandoffSeqs):]
		if f, ok := handoffFinding(h, kind, l.Digest, seqs, failureBinding(kind, script, l)); ok {
			return f, true
		}
	}
	return steer.Finding{}, false
}

// failureBinding is the slots of a failed command's note.
func failureBinding(kind steer.Kind, script string, l verify.FailedLine) any {
	count := slot.Count(len(l.Failures))
	switch {
	case script != "" && kind == kindPR:
		return render.SubtaskGatePRScriptBinding{Script: slot.Path(script), Count: count}
	case script != "":
		return render.SubtaskGatePushScriptBinding{Script: slot.Path(script), Count: count}
	case kind == kindPR:
		return render.SubtaskGatePRProgramBinding{Program: slot.Program(l.Program), Count: count}
	}
	return render.SubtaskGatePushProgramBinding{Program: slot.Program(l.Program), Count: count}
}

// openGate is the finding for a required gate that is not green at the call
// (verify.StopView.OpenGate), judged as the Stop judges it against the spec
// and the project's index. It writes neither a checkpoint nor the index, and
// reads no final message, since there is none yet.
func openGate(run *store.Run, sp *spec.Compiled, st *store.Store, h *hook.Handler, kind steer.Kind, now time.Time) (steer.Finding, bool) {
	prompt, key := h.PromptID(), baseline.Key(h.CWD())
	var idx *verify.ProjectIndex
	if key != "" {
		idx, _ = verify.ReadIndex(verify.IndexPath(st.Root(), key))
	}
	pt := verify.Point{Kind: verify.PointStop, Seq: h.DeclaredSeq(), SessionID: h.SessionID(), PromptID: &prompt, StoreRoot: st.Root()}
	v := verify.EvaluateStop(run, idx, sp, pt, now, verify.StopInput{PromptID: prompt, Key: st.Key(), Root: key, MessageUnread: true})
	name, id, seqs, ok := v.OpenGate()
	if !ok {
		return steer.Finding{}, false
	}
	var b any = render.SubtaskGatePushGateBinding{Gate: slot.Gate(name)}
	if kind == kindPR {
		b = render.SubtaskGatePRGateBinding{Gate: slot.Gate(name)}
	}
	return handoffFinding(h, kind, id, seqs, b)
}

// handoffFinding is subtask-gate's finding over seqs with binding's text, a
// note and never a refusal; false where the slots or the contract refuse it.
func handoffFinding(h *hook.Handler, kind steer.Kind, key string, seqs []int64, binding any) (steer.Finding, bool) {
	m, err := render.New(pattern.SubtaskGate, binding)
	if err != nil {
		return steer.Finding{}, false
	}
	priority, _ := pattern.Priority(pattern.SubtaskGate)
	f := steer.Finding{Pattern: pattern.SubtaskGate, Kind: kind, Key: key, Priority: priority, MaxLevel: steer.LevelNudge,
		StopForm: steer.StopFormNone, Message: m, Evidence: seqs, AfterSeq: h.DeclaredSeq()}
	return f, f.Check() == nil
}
