package hook

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/arm"
	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/fault"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The steer step (card 2.3): once a post's record is durable, the call is
// judged against the run and the note it raises, if any, is returned as the
// bytes the hook prints. The hook never writes stdout; cmd prints. Nothing
// in the step reads the environment, the clock or stdout: SteerEnv carries
// all three in, so the step is a function of the store and its arguments.

// SteerReadBudget is how long the step waits for the run's locks before it
// gives up and prints nothing. It is a lock-wait deadline, not a cap on the
// read: BenchmarkPostSteer measures what the read and the evaluation cost.
const SteerReadBudget = 10 * time.Millisecond

// SteerEnv is the step's port: what cmd reads from the process for it.
// Consent is the steer_disclosure marker's reader (store.SteerDisclosureMarker,
// D84); a nil reader reads as no consent. HoldoutOff and HoldoutOn are
// EnvHoldout as HoldoutOff and HoldoutOn read it, and Arm is EnvSteerArm as
// SteerArm reads it (cmd lets it count on a lab store only). Level is
// EnvSteerLevel as SteerLevel reads it (cmd reads it under a forced arm
// only). Headless is the person's opt-in to notes in a session nobody watches,
// config.json's steer_headless, which cmd reads only where the session is one. ProjectDir is CLAUDE_PROJECT_DIR and ManagedDir the
// managed-settings directory (settings.ManagedDir), DiscoverSpec's two
// inputs beside the call's cwd (card 3.1 (c)).
type SteerEnv struct {
	HarnessID, Surface string
	MirrorInBand       bool
	AIAgent            string
	CI                 bool
	Headless           bool
	HoldoutOff         bool
	HoldoutOn          bool
	Arm                steer.Arm
	Level              steer.Pair
	Consent            func(root string) (int, error)
	Now                time.Time
	ProjectDir         string
	ManagedDir         string
	// Blast is the blast-radius read's port (card ARCH-INLINE1), cmd's
	// internal/platform; the zero port reads nothing.
	Blast BlastPort
	// Plan is the plan-check read's port (W-M2.6), cmd's PlanFacts; the zero
	// port reads nothing.
	Plan PlanPort
	// Join is the findings cmd read for the call before the step (the unit
	// brief), routed beside the blast draft; nil joins nothing.
	Join []steer.Finding
}

// steps is the trigger (card 2.3 R3; card P5B, 5.7): an execution that
// landed in the ordered stream, at a failure event that carried a runner
// digest, the one call that can raise regression-location (a success event
// is outcome ok, D61), or at either post event when the call's output read
// red (redRead): through a pipe that hid the exit (MASKED-OUTCOME1: the
// outcome a failure event would have carried; a success event only), or
// inside a wrapper with no runner digest, whose failure event carries none
// (WRAPPER-RED-STEP1), or at a success event when the call's line hid its
// runner's status (hidden, MASKED-AT-ACT1: masked-status is said at that
// call), or at either post event when the call's input names
// .claude/rashomon, the one call that can raise integrity/store-touched
// (D-B7). Every other call costs these branches and storeNamed's scan.
func steps(event string, landedSeq int64, runner, redRead, hidden, inStore bool) bool {
	failure, post := event == FailureEvent, event == string(steer.EventPostToolUse)
	return landedSeq > 0 && (failure && runner || redRead && (failure || post) ||
		hidden && post || inStore && (failure || post))
}

// storeNamed reports a tool input whose raw bytes name .claude/rashomon, its
// slash plain or escaped as JSON may write it (D-B7), or name root, the
// store root (rootNamed, D173): a byte scan, with no decode. It is a
// superset of the calls that write there, and verify says which did. A Bash
// line that reaches the store by cd and a relative path is missed here; its
// store_touched entry still reaches the ledger and the Stop view.
func storeNamed(input []byte, root string) bool {
	if rootNamed(input, root) {
		return true
	}
	return bytes.Contains(input, []byte(".claude/rashomon")) || bytes.Contains(input, []byte(`.claude\/rashomon`))
}

// rootNamed reports a tool input whose raw bytes name root, its slashes plain
// or escaped. The root's last element is looked for first: an input that
// names the root holds it, and it is short, so a call that does not name it
// is one scan. The escaped form is built only for an input that escapes a
// slash, which neither encoding/json nor Claude Code's payloads do, so the
// common path allocates nothing (each []byte conversion is read-only and
// zero-copy). A root of "" is none. A root under the home is named by the
// home's short forms too (homeNamed), and any root by the variables the store
// reads it from (envNamed). The variable that is the root names it with no
// last element beside it (`$RASHOMON_HOME/spec-trust.json`), so an input
// that holds none is asked for that variable alone: two scans.
func rootNamed(input []byte, root string) bool {
	if root == "" {
		return false
	}
	if !bytes.Contains(input, []byte(filepath.Base(root))) {
		return bytes.Contains(input, []byte(envRoot))
	}
	if bytes.Contains(input, []byte(root)) || homeNamed(input, root) || envNamed(input, filepath.Base(root)) {
		return true
	}
	return bytes.Contains(input, []byte(`\/`)) && bytes.Contains(input, []byte(strings.ReplaceAll(root, "/", `\/`)))
}

// envRoot and envState are the variables the store reads its root from
// (store.DefaultRoot): the first is the root, the second the directory the
// default root's last element stands in.
const envRoot, envState = "RASHOMON_HOME", "XDG_STATE_HOME"

// envNamed reports a tool input that names the root by a variable the store
// reads it from: envRoot anywhere, or envState with base, the root's last
// element, anywhere after it (`"$XDG_STATE_HOME"/rashomon`). The shell
// expands either where no scan sees the path, and shape names no target that
// holds a `$`. It reads no environment: a line that names a variable the
// hook's own store was not opened by is named too, on the superset's side
// (storeNamed). It allocates nothing.
func envNamed(input []byte, base string) bool {
	if bytes.Contains(input, []byte(envRoot)) {
		return true
	}
	i := bytes.Index(input, []byte(envState))
	return i >= 0 && bytes.Contains(input[i:], []byte(base))
}

// homeNamed reports a tool input that names root, a directory under the home,
// by a spelling of the home (homeAt) and root's path from the home anywhere
// after it: `~/.local/state/rashomon` is the default root, and a line that
// writes there by that spelling shows no absolute path for rootNamed to find,
// nor one the record can name (shape names no target that starts with `~` or
// holds a `$`). The path need not follow the spelling: a quote closes between
// them in `"$HOME"/.local/state/rashomon`, and a line may `cd ~` first. The
// home is the hook's own (os.UserHomeDir), as startDirectory reads it and
// with its limit: a line that sets HOME itself is not seen. An input holding
// no spelling costs three scans, reads no home and allocates nothing; one
// that holds one reads the home once.
func homeNamed(input []byte, root string) bool {
	i := homeAt(input)
	if i < 0 {
		return false
	}
	rel := underHome(root)
	return rel != "" && bytes.Contains(input[i:], []byte(rel))
}

// homeAt is where input first spells the home directory as a shell line does,
// `~`, `$HOME` or `${HOME}`, -1 where it does not. `$HOME` at the head of a
// longer name (`$HOMEBREW_PREFIX`) is another variable.
func homeAt(input []byte) int {
	first := bytes.IndexByte(input, '~')
	if i := bytes.Index(input, []byte("${HOME}")); i >= 0 && (first < 0 || i < first) {
		first = i
	}
	for from := 0; ; {
		i := bytes.Index(input[from:], []byte("$HOME"))
		if i < 0 || first >= 0 && from+i > first {
			return first
		}
		i, from = from+i, from+i+len("$HOME")
		if from == len(input) || !nameByte(input[from]) {
			return i
		}
	}
}

// nameByte reports a byte a shell variable's name may hold after its first.
func nameByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// underHome is root's path from the hook's home directory, "" where the home
// is not known or root is not under it.
func underHome(root string) string {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return ""
	}
	rel, err := filepath.Rel(home, root)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return ""
	}
	return filepath.ToSlash(rel)
}

// writtenNamed is the paths a call names as written, read as the
// declaration path reads them (handle.go): the one path a file-changing
// tool's input names, else a shell line's write targets. A line the shape
// says writes nothing is not tokenized again, so no other call pays for it.
func writtenNamed(tool string, input json.RawMessage, mayWrite bool) []string {
	if p := shape.DeclaredPath(tool, input); p != nil {
		return []string{*p}
	}
	if !mayWrite {
		return nil
	}
	paths, _ := shape.WrittenPaths(tool, input)
	return paths
}

// writtenCall is a success event's call as the stale trigger reads it: the
// tool and input writtenNamed decodes, and the shape's two answers to
// whether it may name a written path at all (a verb class of write, a shell
// line that may write), which cost nothing to keep. The paths are decoded
// only for a write the session is armed for (staleWrite).
type writtenCall struct {
	tool      string
	input     json.RawMessage
	writeVerb bool
	mayWrite  bool
}

// Steer runs the step after the record's Flush succeeded and returns the
// bytes to print, or nil. It returns no error. The exit before Route, a call
// that raised nothing (no trigger, an unreadable run with no rule raised),
// prints at most the unclaimed kind's line (card LANG-REG1), a system
// message for the person alone, after a Flush (kindLineAlone). Every exit
// after Route has its line in the steer log, and the kind's line, where it
// is owed, follows Route's system message on a line of its own. A gate run's
// post arms the stale trigger first (armStale), whatever the step then does.
// A Go edit's blast-radius note joins the judged findings (blast), and its
// read marker is settled once Route has decided (settleBlast).
func (p *Post) Steer(env SteerEnv) []byte {
	p.armStale()
	ctx, view, ok := p.judge(env)
	p.keepCodeChecks(env.Now)
	draft, blasted := p.blast(env, &ctx, ok)
	if blasted {
		view.Findings, ok = append(view.Findings, draft.f), true
	}
	if pf, planned := p.plan(env, &ctx, ok); planned {
		view.Findings, ok = append(view.Findings, pf), true
	}
	if joined := p.join(env, &ctx, ok); len(joined) > 0 {
		view.Findings, ok = append(view.Findings, joined...), true
	}
	if !ok {
		// A call that raised nothing still leaves its then_checks: the Stop
		// reads a line that is no Then from its "no" (card ORDER-LIVE1). No
		// Flush unless the kind's line prints (REC-34 asks none for no note),
		// and the next sync of the file, the next call's own, carries the
		// line; one a crash loses first reads maybe, never no.
		if len(view.ThenChecks) > 0 {
			p.keepHits(nil, nil, view.ThenChecks, env.Now)
		}
		return p.kindLineAlone(ctx.Client, armOf(env))
	}
	p.keepHits(view.Hits, view.AfterHits, view.ThenChecks, env.Now)
	out := steer.Route(&ctx, view.Findings)
	if blasted {
		p.settleBlast(draft, &ctx, out)
	}
	// The line is durable before its note prints (REC-34).
	if err := fault.Fail(fault.PointSteerFlush); err != nil {
		return nil
	}
	if err := p.st.Flush(); err != nil {
		return nil
	}
	// The kind's line is taken here, after the Flush, and given back when
	// the Output does not marshal, so the next edit of the kind says it.
	line, marker := p.takeKindLine(armOf(env))
	out.SystemMessage = withKindLine(out.SystemMessage, line)
	// Route withheld any channel the client cannot carry, so an error here
	// is a contract break: print nothing.
	b, err := out.MarshalFor(p.event, ctx.Client)
	if err != nil {
		p.returnKindLine(marker)
		return nil
	}
	return b
}

// join is env.Join, the findings cmd read for the call (the unit brief),
// under the gate blast and plan pass: ctx built from contextOf when the
// judge built none (ok false), and nothing joined where the note could
// reach no one (steering off, no consent, no prompt). A finding dropped here
// leaves no line, so a once-per-key note is offered again at the next call.
func (p *Post) join(env SteerEnv, ctx *steer.Context, ok bool) []steer.Finding {
	if len(env.Join) == 0 {
		return nil
	}
	if !ok {
		*ctx = p.contextOf(env, verify.SteerView{ProjectRoot: blastRoot(p.cwd)})
	}
	if unheard(*ctx) {
		return nil
	}
	return env.Join
}

// heard is the four fields of Route's context that say whether a note could
// reach anyone, as contextOf sets them: the prompt, consent, and the user's
// switch (steerOff). contextOf takes them from here, so the join's gate and
// Post.Unheard, read before the context is built, cannot part.
func (p *Post) heard(env SteerEnv) steer.Context {
	off, unreadable := p.steerOff()
	return steer.Context{PromptID: nilIfEmpty(p.promptID), Consent: consented(env.Consent, p.st.Root()),
		SteerOff: off, ConfigUnreadable: unreadable}
}

// unheard is the join's gate: a note under ctx reaches no one.
func unheard(ctx steer.Context) bool {
	return ctx.SteerOff || ctx.ConfigUnreadable || !ctx.Consent || ctx.PromptID == nil
}

// keepHits appends each forbid_command rule the call matched, and each
// forbid_code rule it added a match of, to the run as a spec_event rule_hit (card SPEC-RULES-STOP1), and each order rule whose After
// pattern it matched as an after_hit (#216 ruling 1), and each order rule's
// verdict on the line as a then_check (card ORDER-LIVE1), at either post
// event and whatever Route then decides: the steer switch, the arm, the holdout,
// consent and attendance do not reach it. It runs before Route, so Steer's
// one Flush makes the hits durable before any note prints (REC-34); at a
// failure, where Route writes no line, that Flush is the one sync the hits
// add. A hit that does not land (a lock timeout, an append error) is lost,
// and the Stop then reads that rule undecided, never clear.
func (p *Post) keepHits(hits []verify.RuleHit, after []verify.AfterHit, checks []verify.ThenCheck, now time.Time) {
	for _, h := range hits {
		_ = p.st.AppendRecord(p.sessionID, store.NewRuleHit(p.sessionID, p.event, h.RuleID, h.SourceDigest, p.landedSeq, now.UnixMilli()))
	}
	for _, h := range after {
		_ = p.st.AppendRecord(p.sessionID, store.NewAfterHit(p.sessionID, p.event, h.RuleID, h.SourceDigest, p.landedSeq,
			h.Exit, h.Foreground, h.CWDDigest, h.Maybe, now.UnixMilli()))
	}
	for _, c := range checks {
		_ = p.st.AppendRecord(p.sessionID, store.NewThenCheck(p.sessionID, c.RuleID, c.SourceDigest, p.landedSeq, c.Then, now.UnixMilli()))
	}
}

// keepCodeChecks appends each forbid_code rule the call was read against and
// added no match of as a spec_event code_checked (card EDITMARKS-WIRE1),
// whatever the call raised, as the then_checks are kept: under the call's
// next Flush, or none where nothing prints. One that does not land reads as a
// write whose content was not read, never as a hit and never clear.
func (p *Post) keepCodeChecks(now time.Time) {
	for _, h := range p.codeChecks {
		_ = p.st.AppendRecord(p.sessionID, store.NewCodeChecked(p.sessionID, p.event, h.RuleID, h.SourceDigest, p.landedSeq, now.UnixMilli()))
	}
}

// armStale arms the session's stale trigger at the post of a gate run: a
// runner call, the only kind that forms a family (verify classify), landed
// at a success event. The marker is a hint (store.ArmStale), so an arm that
// failed to write is a missed nudge and nothing else.
func (p *Post) armStale() {
	if p.landedSeq > 0 && p.landedRunner && p.event == string(steer.EventPostToolUse) {
		_ = p.st.ArmStale(p.sessionID)
	}
}

// staleWrite is the stale trigger (card STALE-NUDGE1, D166): a write landed
// at a success event while the session is armed, naming a path under the
// project root that a gate counts (verify.RelevantUnder), in a project with
// an index file. It returns the project key it resolved and whether this
// call took the arm, which only one of two racing posts does. An unarmed
// write pays one Lstat and decodes no path; an armed one adds the key's
// walk, its paths' decode (writtenNamed) and a second Lstat; only the call
// that takes the arm reads the run.
func (p *Post) staleWrite() (key string, took, indexless bool) {
	w := &p.landedWrite
	if p.landedSeq == 0 || p.event != string(steer.EventPostToolUse) || !(w.writeVerb || w.mayWrite) {
		return "", false, false
	}
	if armed, _ := p.st.StaleArmed(p.sessionID); !armed {
		return "", false, false
	}
	key = baseline.Key(p.cwd)
	if key == "" || !slices.ContainsFunc(writtenNamed(w.tool, w.input, w.mayWrite), func(path string) bool { return verify.RelevantUnder(path, key, p.cwd) }) {
		return "", false, false
	}
	if _, err := os.Lstat(verify.IndexPath(p.st.Root(), key)); err != nil {
		// No index file: only a spec's declared required gate can raise the
		// note (D222), and judge takes the arm before it reads the run and
		// reads the spec after.
		return key, false, true
	}
	return key, p.st.TakeStaleArm(p.sessionID), false
}

// ruled is the spec rules' trigger (card SPEC-RULES1): an execution that
// landed, at either post event, of a Bash call or a tool that names the
// file it writes, the calls a forbid_command rule (at PostToolUse) or a
// protect_path rule raises at from the call alone (verify.RulesAtCall).
// Such a call costs the spec's discovery at every post, whether the spec
// declares a rule or not.
func ruled(event string, landedSeq int64, toolName string) bool {
	if landedSeq <= 0 || event != FailureEvent && event != string(steer.EventPostToolUse) {
		return false
	}
	switch toolName {
	case "Bash", "Edit", "MultiEdit", "NotebookEdit", "Write":
		return true
	}
	return false
}

// judge is the step's compute before Route: the triggers, the run read once
// where steps (or the stale trigger) fires, the spec discovered from the
// payload's cwd (per trigger, not per call: D128), the project index read
// from the cwd's project key as the Stop path reads it (recap_stop.go; card
// INDEX-POST1), the key walked once for both (discoverSpecAt), the run judged
// at the landed seq against both, the call judged against the spec's rules,
// and Route's context for the call. The rules read the call and the spec,
// never the run, so a run that could not be read drops the step's findings
// and keeps theirs. An index that cannot be read, or is over its cap, reads
// as none (ReadIndex). ok is false when neither trigger fires, or when no run
// was read and the rules neither raised nor hit anything. It writes nothing
// but the stale trigger's disarm, so BenchmarkPostSteer's eval rows measure
// it apart from the append and the sync; the view's hits are Steer's to
// keep.
func (p *Post) judge(env SteerEnv) (steer.Context, verify.SteerView, bool) {
	var key string
	var indexless bool
	stepped := steps(p.event, p.landedSeq, p.landedRunner || p.landedLaunch, p.landedRed, p.landedHidden, p.landedStore)
	if !stepped {
		var took bool
		if key, took, indexless = p.staleWrite(); took {
			stepped = true
		}
	}
	// The index-less path takes the arm before the read, as the indexed path
	// does in staleWrite: a read that errors (budget) must not leave it set,
	// or every later relevant write would read the run and discover the spec
	// again for the same answer. A taken arm reads the run, as a step does,
	// only where a spec file is: with no index, only a spec's required gate
	// can stand the step (D222), and with no file there is none, so the run
	// is not read (STALE-NOINDEX1). A lost arm reads no run either way, and
	// still goes on to the call's rules.
	tookIndexless := indexless && p.st.TakeStaleArm(p.sessionID)
	readRun := stepped || tookIndexless && specFileAt(p.cwd, key, env.ProjectDir, env.ManagedDir)
	if p.landedStore {
		p.st.ClearNoSpec(p.sessionID)
	}
	if !readRun && (!ruled(p.event, p.landedSeq, p.toolName) || p.noSpecNoted(env)) {
		return steer.Context{}, verify.SteerView{}, false
	}
	var run *store.Run
	if readRun {
		if r, err := p.st.ReadRunConsistent(p.sessionID, SteerReadBudget); err == nil {
			run = r
		}
	}
	if key == "" {
		key = baseline.Key(p.cwd)
	}
	root := p.st.Root()
	p.sp = p.discoverFor(env, key, run, readRun)
	if tookIndexless && !verify.DeclaresRequired(p.sp) {
		run = nil // the stale write's step stands only on a required gate; the rules still judge
	}
	pt := verify.Point{Seq: p.landedSeq, SessionID: p.sessionID, PromptID: nilIfEmpty(p.promptID), AgentID: nilIfEmpty(p.agentID),
		StoreRoot: root}
	rules := verify.RulesAtCall(p.sp, p.ruleCall(run), pt, p.event)
	rules.Findings = p.firstFacts(rules.Findings)
	p.codeChecks = rules.CodeChecks
	if run == nil {
		if len(rules.Findings) == 0 && len(rules.Hits) == 0 && len(rules.AfterHits) == 0 {
			return steer.Context{}, verify.SteerView{ThenChecks: rules.ThenChecks}, false
		}
		return p.contextOf(env, rules), rules, true
	}
	var idx *verify.ProjectIndex
	if key != "" {
		idx, _ = verify.ReadIndex(verify.IndexPath(p.st.Root(), key))
	}
	// The root is key, the cwd's, where p.sp was discovered: never this
	// call's own Project, which may be another repository's (PROJECT-RESOLVE1).
	view := verify.SteerAt(run, idx, p.sp, p.st.Key(), key, pt, env.Now, p.event, p.toolUseID)
	if p.event == FailureEvent {
		view.Findings = append(view.Findings, verify.FailedLoop(run, pt, p.toolUseID, scriptNamed(p.toolName, p.toolInput, p.cwd, key))...)
	}
	view.Findings = append(view.Findings, rules.Findings...)
	view.Dropped += rules.Dropped
	view.Hits, view.AfterHits, view.ThenChecks = rules.Hits, rules.AfterHits, rules.ThenChecks
	return p.contextOf(env, view), view, true
}

// discoverFor is the spec the call is judged against. With the run read,
// it is discovered under TrustRoot's root (D173); a step whose run could not
// be read has none to check and takes the path below. A rules-only call reads no
// run, so it is discovered once with no trust, and a repository spec the bindings
// hold is checked: the run is read and, if it names a write under the store
// root or cannot be read, the spec stays untrusted, so a session that could
// have written its own binding never raises a model-visible rule (D173). A
// spec that binds nothing, the common case, costs no run read.
func (p *Post) discoverFor(env SteerEnv, key string, run *store.Run, stepped bool) *spec.Compiled {
	root := p.st.Root()
	if stepped && run != nil {
		return discoverSpecAt(p.cwd, key, env.ProjectDir, env.ManagedDir, TrustRoot(run, root, p.landedSeq))
	}
	sp := discoverSpecAt(p.cwd, key, env.ProjectDir, env.ManagedDir, TrustedRoot{})
	if sp == nil || !boundSource(sp, root) {
		return sp
	}
	if r, err := p.st.ReadRunConsistent(p.sessionID, SteerReadBudget); err == nil {
		if t := TrustRoot(r, root, p.landedSeq); t != (TrustedRoot{}) {
			return discoverSpecAt(p.cwd, key, env.ProjectDir, env.ManagedDir, t)
		}
	}
	return sp
}

// boundSource reports that the bindings file under root holds a source of sp
// that was discovered with no trust. A session's own record is read before it
// is believed (TrustRoot), so discoverFor discovers first under no root, and
// only a spec the bindings could make trusted pays for the run read and a
// second discovery.
func boundSource(sp *spec.Compiled, root string) bool {
	var b *spec.Bindings
	for _, s := range sp.Sources {
		if s.Trust != spec.Untrusted {
			continue
		}
		if b == nil {
			var err error
			if b, err = spec.ReadBindings(spec.OSFS{}, root); err != nil {
				return false
			}
		}
		if b.Holds(SpecProject(s.Path), s.Path, s.Digest) {
			return true
		}
	}
	return false
}

// ruleCall is the call the spec's rules judge, read from the input only as
// far as a discovered rule reads it: a Bash call's line, under the cap a
// recorded command keeps whole, where a forbid_command or an order rule is
// declared, and a file tool's path, with the project key baseline.Key of the
// cwd, where a protect_path rule is. That key can differ from the Project
// the call's declaration records, which an absolute file path can move
// (store.DeclarationV5). At record scope v5 alone, where a forbid_code rule is
// declared, an Edit, MultiEdit or Write also carries its path and its input,
// which verify reads in memory and no record holds (card EDITMARKS-WIRE1).
//
// An order rule reads the run at a call that touches it: a Bash call whose
// line may run the rule's then or its after (verify.OrderTouches), the Then
// to judge it against the after_hits the run holds, the After for the
// directory digest its own hit carries. The run is the one this judge read,
// else its own read, which is no step's (the step's findings stand on its
// own run). Any other Bash call reads no run for the rule. A run that cannot
// be read leaves the Then raising nothing, and the After's hit with no
// directory, which no Then compares equal to.
func (p *Post) ruleCall(run *store.Run) verify.RuleCall {
	c := verify.RuleCall{Seq: p.landedSeq, ToolName: p.toolName, CWD: p.cwd, ToolUseID: p.toolUseID,
		Exit: p.exitCode, Foreground: !p.backgrounded}
	if p.event == string(steer.EventPostToolUse) {
		zero := 0
		c.Exit = &zero
	}
	command, path := ruleReads(p.sp)
	order := p.toolName == "Bash" && declaresOrder(p.sp)
	if command || order {
		c.Command, _ = shape.CommandLine(p.toolName, p.toolInput, store.MaxCommandBytes)
	}
	if order && c.Command != "" {
		c.Cmds, c.CmdsOK = shape.Commands(c.Command)
		c.CmdsRead = true
		if verify.OrderTouches(p.sp, c.Cmds, c.CmdsOK) {
			if run == nil {
				run, _ = p.st.ReadRunConsistent(p.sessionID, SteerReadBudget)
			}
			c.Run = run
		}
	}
	if p.scopeV5 && codeRuleDeclared(p.sp) && fileTool(p.toolName) {
		path, c.Input = true, p.toolInput
	}
	if path {
		if fp := shape.DeclaredPath(p.toolName, p.toolInput); fp != nil {
			c.FilePath, c.Project = *fp, baseline.Key(p.cwd)
		}
	}
	return c
}

// declaresOrder reports an order rule among sp's own, the kind that reads
// the run at a post.
func declaresOrder(sp *spec.Compiled) bool { return declaresKind(sp, spec.Order) }

// codeRuleDeclared reports a forbid_code rule among sp's own, the kind that
// reads a file tool's input.
func codeRuleDeclared(sp *spec.Compiled) bool { return declaresKind(sp, spec.ForbidCode) }

func declaresKind(sp *spec.Compiled, kind spec.RuleKind) bool {
	if sp == nil {
		return false
	}
	for i := range sp.Rules {
		if sp.Rules[i].Source != spec.SourceImplied && spec.RuleKind(sp.Rules[i].Rule.Kind) == kind {
			return true
		}
	}
	return false
}

// fileTool reports the tools whose input holds the text they write as a
// forbid_code rule reads it. A NotebookEdit's cell source is not read.
func fileTool(name string) bool {
	return name == "Edit" || name == "MultiEdit" || name == "Write"
}

// ruleReads reports whether sp declares a rule that reads a call's line
// (forbid_command, a declared_fact with a gate) and one that reads its path
// (protect_path, a declared_fact with paths); the
// implied task-file rule reads none (RulesAtCall passes it over).
func ruleReads(sp *spec.Compiled) (command, path bool) {
	if sp == nil {
		return false, false
	}
	for i := range sp.Rules {
		if sp.Rules[i].Source == spec.SourceImplied {
			continue
		}
		switch spec.RuleKind(sp.Rules[i].Rule.Kind) {
		case spec.ForbidCommand:
			command = true
		case spec.ProtectPath:
			path = true
		case spec.FactRule:
			command = command || sp.Rules[i].Rule.Gate != ""
			path = path || len(sp.Rules[i].Rule.Paths) > 0
		}
	}
	return command, path
}

// contextOf is Route's context for this call (card 2.3 R4.5). Attendance is
// attendanceOf's: CI or the dontAsk permission mode, and on the prompt path
// the surface. Consent is the marker
// at or over the disclosure this build shows. The project is the view's
// root only: under record scope v4 the record holds none and the line
// follows the record, so the payload's cwd is never a fallback. Arm is
// armOf's, LevelOverride is env's Level, and Holdout is the session's draw
// (heldOut).
func (p *Post) contextOf(env SteerEnv, view verify.SteerView) steer.Context {
	version, source := steer.ClientVersion(env.AIAgent)
	attendance := attendanceOf(p.event, env, p.permissionMode)
	h := p.heard(env)
	client := steer.Client{Version: version, Source: source, MirrorInBand: env.MirrorInBand, Subagent: p.agentID != "",
		StartSource: p.startSource}
	return steer.Context{
		Event:            steer.Event(p.event),
		Client:           client,
		Store:            p.st,
		SessionID:        p.sessionID,
		PromptID:         h.PromptID,
		AgentID:          p.agentID,
		Project:          view.ProjectRoot,
		HarnessID:        env.HarnessID,
		Surface:          env.Surface,
		NowUnixMS:        env.Now.UnixMilli(),
		Consent:          h.Consent,
		SteerOff:         h.SteerOff,
		ConfigUnreadable: h.ConfigUnreadable,
		Arm:              armOf(env),
		LevelOverride:    env.Level,
		Attendance:       attendance,
		Headless:         env.Headless,
		Holdout:          p.heldOut(env),
	}
}

// steerOff is the user's steering switch for this call (card STEER-CLI1): the
// store's config.json read once, at one Lstat when the file is absent, and the
// user's key or the key of the call's project (baseline.Key of the cwd,
// walked only when the file names a project) set to off. A file that does not
// read is off: the notes reach the model, so a switch that cannot be read is
// not one to override, and the second result says that is why (each finding is
// logged config_unreadable, so the person is told to fix the file). Off is a
// clamp (clampReason): nothing reaches the agent, the user still sees a flag,
// and each finding is logged steer_off.
func (p *Post) steerOff() (off, unreadable bool) {
	c, err := store.ReadConfig(p.st.Root())
	if err != nil {
		return true, true
	}
	if c.SteerOffUser() {
		return true, false
	}
	return len(c.SteerProjects) > 0 && c.SteerOffFor(baseline.Key(p.cwd)), false
}

// armOf is the context's arm: the operator's forced arm when env names one,
// else live, the arm of every install no operator forced.
func armOf(env SteerEnv) steer.Arm {
	if env.Arm != "" {
		return env.Arm
	}
	return steer.ArmLive
}

// holdoutFeature is the arm feature the steer holdout draws under: one
// name, so every reader of a session's arm draws the same answer.
const holdoutFeature = "steer"

// holdoutBP is the field holdout's share in basis points when EnvHoldout is
// "on" and no spec's holdout object gives one (PRD PF-MS5). With neither, the
// share is 0 and no session is held out: the alpha is opt-in, and MEASURE's
// sessions opt in.
const holdoutBP = 1000

// EnvHoldout names the operator's switch for the field holdout: "on" draws
// every session at holdoutBP where no spec's holdout object sets the share,
// and "off" skips the draw, so every session is treatment, whatever a spec
// says. The project file's holdout object (5.6, with 3.1 PR 2's discovery)
// is the configured form (PRD PF-MS5); this is the operator's override,
// kept after 5.6 as the organisation's switch until the organisation file
// PF-MS5 names exists.
const EnvHoldout = "RASHOMON_HOLDOUT"

// HoldoutOff reads EnvHoldout's value: true for "off" exactly. Any other
// value, "OFF" and "0" among them, is ignored, with no error and no log.
func HoldoutOff(v string) bool {
	return v == "off"
}

// HoldoutOn reads EnvHoldout's value: true for "on" exactly. Any other
// value, "ON" and "1" among them, is ignored, with no error and no log.
func HoldoutOn(v string) bool {
	return v == "on"
}

// EnvSteerArm names the operator's forced arm for a paired run: "off" decides
// every note and logs it as shadow with nothing printed, "steer" delivers as
// live. Either is written on each steer line as the arm, and a forced arm
// skips the holdout draw, so a forced session never reads as a drawn one.
const EnvSteerArm = "RASHOMON_STEER_ARM"

// SteerArm reads EnvSteerArm's value: steer.ArmOff for "off" and
// steer.ArmSteer for "steer" exactly, else "" (no forced arm). Any other
// value, "live" and "OFF" among them, is ignored, with no error and no log.
func SteerArm(v string) steer.Arm {
	switch v {
	case "off":
		return steer.ArmOff
	case "steer":
		return steer.ArmSteer
	}
	return ""
}

// EnvSteerLevel names the operator's level override for a paired run: one
// held pattern and kind, "<pattern>/<kind>", whose notes keep their own
// level under either arm, so the steer arm delivers them and the off arm
// withholds them as it withholds any note (W-M3.4). A pattern with no kind
// is "<pattern>/".
const EnvSteerLevel = "RASHOMON_STEER_LEVEL"

// SteerLevel reads EnvSteerLevel's value: the pair it names when that pair
// is held at flag (steer.HeldAtFlag), else the zero Pair (no override). Any
// other value, a pair no row holds and a pattern with no "/" among them, is
// ignored, with no error and no log.
func SteerLevel(v string) steer.Pair {
	pat, kind, ok := strings.Cut(v, "/")
	p := steer.Pair{Pattern: steer.PatternID(pat), Kind: steer.Kind(kind)}
	if !ok || !steer.HeldAtFlag(p) {
		return steer.Pair{}
	}
	return p
}

// heldOut is the session's draw into the field holdout (card 2.5, D109):
// arm's keyed draw for the session, the same on each of its calls, at the
// share the discovered spec's holdout object gives at env.Now (On: none when
// it is off or its window has closed), else at holdoutBP under EnvHoldout
// "on", else at none (5.6). A spec with no holdout object reads as none: the
// parser never leaves an object's rate at 0 (spec.Holdout), so a rate of 0
// is no object. The operator's off and a forced arm are above all of them: a
// forced arm decides, not the draw. A draw arm refuses
// is treatment, and nothing records it: the store's key exists on every
// opened store. With no share, no draw is made.
func (p *Post) heldOut(env SteerEnv) bool {
	if env.HoldoutOff || env.Arm != "" {
		return false
	}
	bp := 0
	if env.HoldoutOn {
		bp = holdoutBP
	}
	if p.sp != nil && p.sp.Holdout.RateBP != 0 {
		on, rate := p.sp.Holdout.On(env.Now)
		if !on {
			return false
		}
		bp = rate
	}
	if bp == 0 {
		return false
	}
	a, err := arm.New(p.st.Key())
	if err != nil {
		return false
	}
	got, err := a.Assign(holdoutFeature, p.sessionID, bp)
	return err == nil && got == arm.Holdout
}

// consented reads the marker; no reader, a read error or a value below
// steer.DisclosureVersion is no consent, which Route clamps to a flag.
func consented(read func(root string) (int, error), root string) bool {
	if read == nil {
		return false
	}
	n, err := read(root)
	return err == nil && n >= steer.DisclosureVersion
}
