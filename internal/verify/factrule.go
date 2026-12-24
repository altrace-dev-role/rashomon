package verify

import (
	"path"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// FactKey opens a declared_fact rule's steer key, the rule's id after it: the
// hook gives each rule once in a session.
const FactKey = "fact:"

// factRules is sp's declared_fact rules the call met: the write of a file in
// the rule's paths that is neither source nor test, whose reader has no code
// to learn the fact from, or a failure of the rule's gate. rel is the file's
// path in the project, where inside. A rule nobody trusted goes to the person
// alone, without its clause: a repository's text never reaches the agent
// unread. A rule with no clause states nothing.
func factRules(sp *spec.Compiled, call RuleCall, rel string, inside bool, pt Point, event string) []steer.Finding {
	var out []steer.Finding
	for i := range sp.Rules {
		dr := &sp.Rules[i]
		if dr.Source == spec.SourceImplied || spec.RuleKind(dr.Rule.Kind) != spec.FactRule || dr.Rule.Clause == "" {
			continue
		}
		id := strings.TrimPrefix(dr.ID, "spec:")
		rule, clause := slot.RuleID(id), slot.Approved(dr.Rule.Clause)
		record := []any{render.FactBinding{Rule: rule, Clause: clause}}
		var forms []any
		switch {
		case event == string(steer.EventPostToolUse) && fileTool(call.ToolName) && inside && protects(&dr.Rule, rel) && !codeFile(rel):
			forms = append(forms, render.FactPathBinding{Path: slot.Path(rel), Rule: rule, Clause: clause})
		case event == string(steer.EventPostToolUseFailure) && dr.Rule.Gate != "" && failedGate(sp, dr.Rule.Gate, call):
			forms = append(forms, render.FactGateBinding{Gate: slot.Gate(dr.Rule.Gate), Rule: rule, Clause: clause})
		default:
			continue
		}
		f := steer.Finding{Pattern: pattern.DeclaredFact, Kind: steer.KindFactRule, Key: FactKey + id, MaxLevel: steer.LevelNudge,
			StopForm: steer.StopFormNone, AfterSeq: pt.Seq}
		if !binding(sp.TrustOf(dr.Source)) {
			f.MaxLevel, record, forms = steer.LevelFlag, []any{render.FactUntrustedBinding{Rule: rule}}, nil
		}
		f.Message = firstForm(pattern.DeclaredFact, append(forms, record...))
		f.Record = firstForm(pattern.DeclaredFact, record)
		f.Priority, _ = pattern.Priority(pattern.DeclaredFact)
		if pt.AgentID != nil {
			f.AgentID = *pt.AgentID
		}
		out = append(out, f)
	}
	return out
}

// codeFile reports a file whose reader learns its rules from the code around
// it: a test, one a generator wrote, or source. ClassOf calls every file it
// cannot place source, a list in plain text (api/approved.txt) among them,
// which is what a declared fact is most often about, so those are told apart
// here by extension.
func codeFile(rel string) bool {
	switch ClassOf(rel) {
	case ClassTest, ClassGenerated:
		return true
	case ClassSource:
		switch strings.ToLower(path.Ext(rel)) {
		case "", ".txt", ".text", ".list", ".csv", ".tsv":
			return false
		}
		return true
	}
	return false
}

// failedGate reports a call that ran the declared gate id and nothing beside
// it but a change of directory, and ended with a failure of the gate's own: of
// two commands, the exit status names neither.
func failedGate(sp *spec.Compiled, id string, call RuleCall) bool {
	if call.ToolName != "Bash" || call.Command == "" ||
		call.Exit != nil && (*call.Exit == exitNotFound || *call.Exit == exitNotRunnable) {
		return false
	}
	cmds, ok := call.Cmds, call.CmdsOK
	if !call.CmdsRead {
		cmds, ok = shape.Commands(call.Command)
	}
	var ran *shape.Command
	for i := range cmds {
		if cmds[i].Words[0] == "cd" {
			continue
		}
		if ran != nil {
			return false
		}
		ran = &cmds[i]
	}
	if !ok || ran == nil {
		return false
	}
	for i := range sp.Gates {
		g := &sp.Gates[i]
		if strings.TrimPrefix(g.ID, "spec:") != id {
			continue
		}
		for _, argv := range append([][]string{g.Gate.Argv}, g.Gate.Aliases...) {
			if gateArgv(argv, g.Gate.Match == "exact", *ran) {
				return true
			}
		}
	}
	return false
}

// gateArgv reports a command that is argv, with more words after it unless
// exact.
func gateArgv(argv []string, exact bool, c shape.Command) bool {
	if len(argv) == 0 || len(c.Words) < len(argv) || exact && len(c.Words) != len(argv) ||
		path.Base(argv[0]) != path.Base(c.Words[0]) {
		return false
	}
	for k := 1; k < len(argv); k++ {
		if c.Expands[k] || c.Words[k] != argv[k] {
			return false
		}
	}
	return true
}
