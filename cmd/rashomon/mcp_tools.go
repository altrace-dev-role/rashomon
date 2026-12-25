package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/brief"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/intent"
	"github.com/altrace-dev-role/rashomon/internal/seed"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// mcpInstructions is the server's one paragraph to the agent.
const mcpInstructions = "Read-only facts about this repository, computed on this machine: what the project declares, " +
	"who calls or imports a file or symbol, which declared rules a plan meets. Each answer says what it could not see."

// mcpNoIndex is what the tools that read the index say without one.
const mcpNoIndex = "there is no index of this repository, so nothing was looked up; `rashomon graph index` builds one"

// mcpIndexAbove is what they say of one that is not the served project's alone.
const mcpIndexAbove = "the index found is of a folder above the project served, which may hold other repositories, so nothing was looked up; " +
	"`rashomon graph index` builds one for this project, and `rashomon mcp --dir` can serve that folder"

// mcpBadIndex is what they say of one that is there and does not load.
const mcpBadIndex = "the index of this repository does not read, so nothing was checked; `rashomon graph index` writes it again"

// mcpMaxPaths is how many paths one conflicts call takes.
const mcpMaxPaths = 50

// mcpMaxFacts is how many conflicts one answer lists.
const mcpMaxFacts = 40

// mcpTools is the tool list in steer.ExposureTools' order: what each one
// answers, and its arguments as a closed object, so a misspelled one is
// refused and not dropped.
func mcpTools() []map[string]any {
	str := func(what string) map[string]any { return map[string]any{"type": "string", "description": what} }
	tool := func(name, title, what string, required []string, props map[string]any) map[string]any {
		props["dir"] = str("A directory in the project, absolute or relative to the one served. Default: the one served.")
		schema := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
		if len(required) > 0 {
			schema["required"] = required
		}
		return map[string]any{"name": name, "title": title, "description": what, "inputSchema": schema,
			"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}}
	}
	return []map[string]any{
		tool(steer.ToolBrief, "Project brief", "What this project declares: its instruction files, manifests, test command, rules file and "+
			"whether the person trusted it, each line naming the file it was read from. With a prompt, also what the repository index holds for that task.",
			nil, map[string]any{"prompt": str("The task in the person's words. Optional.")}),
		tool(steer.ToolImpact, "Who depends on this", "Who calls a symbol, or who calls into and imports a file or package, from the repository "+
			"index. Certain callers and possible ones are listed apart, and the answer says when the index is older than the code.",
			[]string{"target"}, map[string]any{"target": str("A path, or a symbol's name such as Parse or Store.Open.")}),
		tool(steer.ToolConflicts, "Rules a plan meets", "Which of the project's path, boundary and decision rules a plan meets, before any edit. "+
			"Rules about commands are not read here. Give plan or paths, not both.",
			nil, map[string]any{
				"plan": str(fmt.Sprintf("The plan's text. The first %d paths and %d symbol names in it are read.", intent.MaxPaths, intent.MaxSymbolNames)),
				"paths": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": mcpMaxPaths,
					"description": "The files the plan changes or adds."}}),
		tool(steer.ToolAudit, "What the person corrected", "Counts of what the person corrected their agent for in their Claude Code sessions on this "+
			"machine, every project together: numbers and fixed words, with no path, command or quoted text.",
			nil, map[string]any{"days": map[string]any{"type": "integer", "minimum": 1,
				"description": fmt.Sprintf("How many days back. Default %d.", auditDays)}}),
	}
}

// call is tools/call. A tool that is not one is a protocol error; whatever a
// known tool finds wrong with its arguments or the repository is a result
// with isError, which the agent reads and can correct.
func (m *mcpServer) call(params json.RawMessage) (map[string]any, *mcpError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, &mcpError{Code: mcpInvalidParams, Message: "tools/call names no tool"}
	}
	var run func(json.RawMessage) (mcpAnswer, error)
	switch p.Name {
	case steer.ToolBrief:
		run = m.brief
	case steer.ToolImpact:
		run = m.impact
	case steer.ToolConflicts:
		run = m.conflicts
	case steer.ToolAudit:
		run = m.audit
	default:
		return nil, &mcpError{Code: mcpInvalidParams, Message: fmt.Sprintf("no tool %q", p.Name)}
	}
	a, err := run(p.Arguments)
	if err != nil {
		a.text, a.isErr = err.Error(), true
	}
	if a.dir == "" {
		a.dir = m.dir
	}
	a = m.expose(p.Name, a)
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": a.text}}, "isError": a.isErr}, nil
}

// mcpArgs decodes a tool's arguments into v, a key v lacks refused; none is
// an empty object.
func mcpArgs(raw json.RawMessage, v any) error {
	if len(raw) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("the arguments do not read: %s", strings.TrimPrefix(err.Error(), "json: "))
	}
	return nil
}

// at is the call's directory, absolute, and its project's root. With none named
// it is the one served, as the person spelled it. One the call names is a
// directory of the project served: the server may run where the agent asking
// cannot read, and what another repository holds is not its to hand over. It is
// asked about and given back with its links resolved, so a link changed after
// that is not followed. Every refusal is the one sentence, so an answer does not
// say whether a directory outside is there.
func (m *mcpServer) at(dir string) (abs, root string, err error) {
	name, abs, ok := cmp.Or(dir, m.dir), m.dir, true
	if dir != "" {
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(m.dir, dir)
		}
		abs, err = filepath.EvalSymlinks(dir)
		ok = err == nil && m.serves(abs)
	}
	if ok {
		root, ok = briefRoot(abs)
	}
	if !ok {
		return "", "", fmt.Errorf("%q is not a directory of the project served that this process can read", name)
	}
	return abs, root, nil
}

// serves reports whether dir, its links already resolved, is in the project m
// serves.
func (m *mcpServer) serves(dir string) bool {
	root := baseline.Key(m.dir)
	return dir == root || baseline.Encloses(root, dir)
}

// realDir is p with the links of the directory it is in resolved: a path spelled
// through a link to the project is the one the index and at have.
func realDir(p string) string {
	return filepath.Join(baseline.Resolve(filepath.Dir(p)), filepath.Base(p))
}

// index is the directory of the index that answers for dir, a directory at
// gave. One found above the project served is refused: it is of a folder of
// several repositories, and an answer from it would hand over the others'
// files, which at refuses to. Who wants that serves the folder. An agent's own
// hook (pushed) reads it as every hook does, where the agent works.
func (m *mcpServer) index(dir string) (string, error) {
	root := graph.FindIndex(dir)
	switch {
	case root == "":
		return "", errors.New(mcpNoIndex)
	case !m.pushed && !m.serves(baseline.Resolve(root)):
		return "", errors.New(mcpIndexAbove)
	}
	return root, nil
}

// mcpBindings is the knowledge the person trusts, read raw under the store
// as the person's own verbs read it; none with no store.
func mcpBindings() *hook.KnowBindings {
	st, err := openStoreForRead()
	if err != nil {
		return nil
	}
	b, _ := hook.ReadKnowBindings(st.Root())
	return b
}

// brief is `rashomon brief`, and with a prompt the graph brief after it. It
// names no session and reads no record scope, so graphBriefWith writes none
// of its files.
func (m *mcpServer) brief(raw json.RawMessage) (mcpAnswer, error) {
	var in struct {
		Dir    string `json:"dir"`
		Prompt string `json:"prompt"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return mcpAnswer{}, err
	}
	abs, root, err := m.at(in.Dir)
	if err != nil {
		return mcpAnswer{}, err
	}
	storeRoot, err := store.DefaultRoot()
	if err != nil {
		storeRoot = ""
	}
	b := buildBrief(abs, root, storeRoot, brief.Pointer{})
	if m.pushed {
		// That line names the session's record, and this session has none.
		b.Facts = slices.DeleteFunc(b.Facts, func(f brief.Fact) bool { return f.Kind == brief.KindVerify })
	}
	text := brief.Render(b)
	if strings.TrimSpace(in.Prompt) == "" {
		return mcpAnswer{text: text, dir: abs}, nil
	}
	if _, err := m.index(abs); err != nil {
		return mcpAnswer{text: text + "\n\n" + err.Error(), dir: abs}, nil
	}
	ib, ok := taskBrief(abs, in.Prompt)
	switch {
	case ok:
		text += "\n\n" + ib.Text()
	case ib.Unreadable:
		text += "\n\n" + mcpBadIndex
	default:
		text += "\n\nthe repository index holds nothing for that task"
	}
	if n := len(ib.Held) + len(ib.Changed); n > 0 {
		text += fmt.Sprintf("\n%s of the repository's .rashomon folder are left out: the person has not trusted them", counted(n, "row"))
	}
	return mcpAnswer{text: text, dir: abs}, nil
}

// taskBrief is what the index found from dir holds for a prompt, false for
// nothing. It names no session and no scope, so graphBriefWith writes no file.
func taskBrief(dir, text string) (indexBrief, bool) {
	prompt := []byte(text)
	cut := len(prompt) > intent.MaxPromptBytes
	if cut {
		prompt = prompt[:intent.MaxPromptBytes]
	}
	return graphBriefWith("", dir, "", "", prompt, cut, nil, nil, func() (*hook.KnowBindings, bool) { return mcpBindings(), true })
}

// audit is `rashomon audit --days`: the card, never --keep.
func (m *mcpServer) audit(raw json.RawMessage) (mcpAnswer, error) {
	in := struct {
		Dir  string `json:"dir"`
		Days int    `json:"days"`
	}{Days: auditDays}
	if err := mcpArgs(raw, &in); err != nil {
		return mcpAnswer{}, err
	}
	abs, _, err := m.at(in.Dir)
	if err != nil {
		return mcpAnswer{}, err
	}
	days, _, err := auditWindow([]string{"--days", strconv.Itoa(in.Days)})
	if err != nil {
		return mcpAnswer{}, err
	}
	s, err := auditFold(seed.New(), m.now(), days)
	if err != nil {
		return mcpAnswer{}, err
	}
	return mcpAnswer{text: strings.TrimSuffix(seed.Card(s, days), "\n"), dir: abs}, nil
}

// conflicts is the plan check over a plan's text or a list of files.
func (m *mcpServer) conflicts(raw json.RawMessage) (mcpAnswer, error) {
	var in struct {
		Dir   string   `json:"dir"`
		Plan  string   `json:"plan"`
		Paths []string `json:"paths"`
	}
	if err := mcpArgs(raw, &in); err != nil {
		return mcpAnswer{}, err
	}
	abs, _, err := m.at(in.Dir)
	if err != nil {
		return mcpAnswer{}, err
	}
	a := mcpAnswer{dir: abs}
	switch {
	case (strings.TrimSpace(in.Plan) == "") == (len(in.Paths) == 0):
		return a, errors.New("give plan, the plan's text, or paths, the files it changes")
	case len(in.Paths) > mcpMaxPaths:
		return a, fmt.Errorf("paths holds %d files; one call takes %d", len(in.Paths), mcpMaxPaths)
	}
	if _, err := m.index(abs); err != nil {
		return a, err
	}
	if in.Dir != "" { // which at gives back resolved
		for i, p := range in.Paths {
			if filepath.IsAbs(p) {
				in.Paths[i] = realDir(p)
			}
		}
	}
	n, ok := planNamesOf([]byte(in.Plan), abs, mcpBindings, in.Paths...)
	if !ok {
		return a, errors.New(mcpBadIndex)
	}
	var unread []string
	if len(in.Paths) == 0 {
		n.Unread = planUnread([]byte(in.Plan), abs, n)
		if named := len(intent.NamedPaths([]byte(in.Plan))); named > intent.MaxPaths || len(in.Plan) > intent.MaxPromptBytes {
			unread = []string{fmt.Sprintf("the rest of the plan (its first %d paths and %d bytes are read; paths takes up to %d files)",
				intent.MaxPaths, intent.MaxPromptBytes, mcpMaxPaths)}
		}
	}
	for _, p := range n.Unread[:min(len(n.Unread), mcpMaxPaths)] {
		unread = append(unread, shown(p))
	}
	if more := len(n.Unread) - mcpMaxPaths; more > 0 {
		unread = append(unread, fmt.Sprintf("and %d more", more))
	}
	if len(n.Diff.Files)+len(n.Diff.Touched)+len(n.Planned) == 0 {
		return a, errors.New("nothing named there is a file or symbol of this repository, so nothing was checked")
	}
	sp := specHere(abs)
	facts, rules := factsOf(n, sp)
	for _, f := range facts {
		a.ruleIDs = append(a.ruleIDs, f.RuleID)
	}
	a.text = conflictsText(n, sp, facts, rules, unread)
	return a, nil
}

// specHere is the specs that govern dir, as the person trusts them.
func specHere(dir string) *spec.Compiled {
	storeRoot, err := store.DefaultRoot()
	if err != nil {
		storeRoot = ""
	}
	projectDir, managedDir := specDirs()
	// NoRun: no client names its session, so there is no run to check for a
	// store write (H-142 holds the argument that this is sound here).
	return hook.DiscoverSpec(dir, projectDir, managedDir, hook.NoRun(storeRoot))
}

// hasRules reports whether dir's project has a rule conflicts could find an
// edit to meet: a path or boundary rule the person trusts, or a row of the
// .rashomon folder. It reads no index, which is what conflicts spends its time on.
func hasRules(dir string) bool {
	root := graph.FindIndex(dir)
	if root == "" {
		return false
	}
	if sp := specHere(dir); sp != nil && slices.ContainsFunc(sp.Rules, func(d spec.DeclaredRule) bool {
		k := spec.RuleKind(d.Rule.Kind)
		return (k == spec.Boundary || k == spec.ProtectPath) && engine.RuleTrust(sp.TrustOf(d.Source))
	}) {
		return true
	}
	return len(knowRowsAt(root)()) > 0
}

// withheldRules is how many path and boundary rules of the project's spec no
// check reads because the person has not trusted the file that declares them
// (engine.RulesFor drops them without a word).
func withheldRules(sp *spec.Compiled) int {
	if sp == nil {
		return 0
	}
	n := 0
	for _, d := range sp.Rules {
		k := spec.RuleKind(d.Rule.Kind)
		if (k == spec.Boundary || k == spec.ProtectPath) && !engine.RuleTrust(sp.TrustOf(d.Source)) {
			n++
		}
	}
	return n
}

// conflictsText is the answer in words. Only rules read and none met is "no
// rule covers it"; no rule to read, a rule withheld and a name not found each
// say so, since the agent may take a clean answer as leave to edit. A spec
// file that was refused is counted and its error not quoted, since that text
// can hold the file's own words.
func conflictsText(n planNames, sp *spec.Compiled, facts []PlanFact, rules int, unread []string) string {
	var b strings.Builder
	files := len(n.Diff.Files) + len(n.Planned)
	checked := fmt.Sprintf("%s and %s against %s", counted(files, "file"), counted(len(n.Diff.Touched), "package"), counted(rules, "rule"))
	switch {
	case len(facts) > 0:
		fmt.Fprintf(&b, "%s met, checking %s:\n", counted(len(facts), "conflict"), checked)
		listed := 0
		for _, f := range facts {
			if listed < mcpMaxFacts && !f.Over {
				listed++
				fmt.Fprintf(&b, "- %s\n", planFactText(f))
			}
		}
		if more := len(facts) - listed; more > 0 {
			fmt.Fprintf(&b, "- and %d more\n", more)
		}
	case rules > 0:
		fmt.Fprintf(&b, "no rule covers what was named: checked %s\n", checked)
	default:
		fmt.Fprintf(&b, "nothing to check against: no path, boundary or decision rule of this project was read (%s named)\n", counted(files, "file"))
	}
	if sp != nil && len(sp.Errors) > 0 {
		fmt.Fprintf(&b, "not read: %s refused as malformed, unreadable or not admin-owned, whose rules are not known\n", counted(len(sp.Errors), "spec file"))
	}
	if withheld := withheldRules(sp); withheld > 0 {
		fmt.Fprintf(&b, "not read: %s in a spec the person has not trusted (`rashomon spec trust`, in their own terminal)\n", counted(withheld, "rule"))
	}
	if n.Held > 0 {
		fmt.Fprintf(&b, "not read: %s of the .rashomon folder the person has not trusted\n", counted(n.Held, "row"))
	}
	if len(unread) > 0 {
		fmt.Fprintf(&b, "not checked: %s\n", strings.Join(unread, ", "))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// counted is n and its noun, plural but at one.
func counted(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return strconv.Itoa(n) + " " + noun
}
