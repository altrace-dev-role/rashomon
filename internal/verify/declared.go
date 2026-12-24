package verify

import (
	"cmp"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The words a declared gate's row carries (snapshot.go: Family "declared",
// Source declared | ci_commands).
const (
	familyDeclared   = "declared"
	sourceDeclared   = "declared"
	sourceCICommands = "ci_commands"
)

// The gate an InferredGate makes (card GATE-INFER1): one closed id, so no
// word of the project's files reaches the record, and SourceInferred as its
// Source and its trust.
const (
	InferredGateID = "inferred:test"
	SourceInferred = "inferred"
)

// declaredGate is one gate a trusted or managed spec declares, as the
// evaluator matches it to runs (card DECLARED-GATES1). runners holds the
// runner keys of its argv and aliases matched at their runner (shape.RunnerKey:
// the runner's row name, so a run's arguments never unbind it, or a launcher's
// exact words; GATE-BIND1), but none of one whose test row is read whole
// (shape.ReadWhole: mvn verify), words those argv's exact-words runner digests,
// which say whether a bound run was the gate's own words, written the same
// digests with every word kept as the line was written, its verdict flags
// among them, which a run whose digest kept every word is compared with
// (wordsOf), and lines the whole-line digests of those matched exactly or
// naming no runner (G4, G5).
// location is the CWDDigest a run must carry: the project root joined with
// the gate's Dir, the root itself where Dir is empty (D158); "" where no root
// is known, which matches no run (G7). program is the table word of the
// runner its first argv matched by prefix names (gateout.ProgramFor), the
// parser whose read of a wrapper's output binds the run to the gate (readBy);
// "" where no runner row names one, as for make test, which binds none, and
// where every argv is read whole (mvn verify), which binds by its words only.
// pending marks the inferred gate while InferredGate.Pending (card PYGATE1);
// the inferred gate's row, pending or not, says whether a pass at the point
// was its own (ownGreen). delegate marks a gate whose argv, matched at its
// runner, names a delegate (make test, npm test): it has no program, and a
// failing test run in another call is a doubt of it (doubtedBy).
type declaredGate struct {
	id, kind, source, trust        string
	required, pending, delegate    bool
	runners, words, written, lines map[string]bool
	location, program              string
}

// addWords puts now, the runner digest of one of the gate's lines, in words,
// and was, the same line's digest with every word kept as it was written
// (gateShape), in written: one call, so neither set is filled without the
// other. was is nil where that reading names no runner.
func (g *declaredGate) addWords(now, was *string) {
	g.words[*now] = true
	if was != nil {
		g.written[*was] = true
	}
}

// wordsOf is the gate's own words as r's record digests them: written for a
// run whose digest kept every word as the line was written
// (gateRun.wordsWritten: an execution before shape.VerdictFlagsRulesVersion,
// or a declaration at any version), else words. Neither set is the other's
// union: a run of `pytest` so read is not the own words of a gate `pytest
// -q`, as it was not before 28, and a replay of a record before 28 reads as
// it read then.
func (g *declaredGate) wordsOf(r *gateRun) map[string]bool {
	if r.wordsWritten() {
		return g.written
	}
	return g.words
}

// declaredGates is sp's gates whose source is trusted or managed, each argv
// and alias digested as a Bash line under key, the install key the hook
// digested every run with. A nil spec or an empty key declares nothing: no
// line digests as the hook's did. A gate whose Source is outside Sources (a
// hand-built Compiled) is untrusted (G1). Cost: one Derive per argv and
// alias, a second where its runner's words leave a verdict flag out
// (gateShape), and for one matched at its runner one more lexing
// (shape.ReadWhole).
func declaredGates(sp *spec.Compiled, key []byte, root string) []declaredGate {
	if sp == nil || len(key) == 0 {
		return nil
	}
	var out []declaredGate
	for _, d := range sp.Gates {
		if d.Source < 0 || d.Source >= len(sp.Sources) {
			continue
		}
		tr := sp.Sources[d.Source].Trust
		if tr != spec.Trusted && tr != spec.Managed {
			continue
		}
		g := declaredGate{id: d.ID, kind: d.Gate.Kind, source: sourceDeclared, trust: string(tr),
			required: d.Gate.Required == nil || *d.Gate.Required, runners: map[string]bool{}, words: map[string]bool{}, written: map[string]bool{},
			lines: map[string]bool{}}
		if strings.HasPrefix(d.ID, "ci:") {
			g.source = sourceCICommands
		}
		if root != "" {
			g.location = shape.CWDDigest(key, filepath.Join(root, d.Gate.Dir))
		}
		for _, argv := range append([][]string{d.Gate.Argv}, d.Gate.Aliases...) {
			if len(argv) == 0 {
				continue
			}
			s, was := gateShape(argv, key)
			if k, ok := shape.RunnerKey(nameOf(s.RunnerName), s.RunnerDigest); d.Gate.Match != "exact" && ok {
				g.addWords(s.RunnerDigest, was)
				// A line whose test row is read whole, not at its front
				// (shape.ReadWhole: mvn verify, ./gradlew build), binds by
				// its own words only, as 1.2 bound mvn verify: its row is
				// mvn test's, and a declared mvn verify is not met by mvn
				// test. So it names no runner and no reader (readBy). Each
				// argv and alias is judged on its own line.
				if !shape.ReadWhole(gateLine(argv)) {
					g.runners[k] = true
					g.program = cmp.Or(g.program, runnerProgram(s))
					g.delegate = g.delegate || delegates(s)
				}
			} else {
				g.lines[s.Digest] = true
			}
		}
		out = append(out, g)
	}
	return out
}

// runnerProgram is the table word of the runner s names, where it is a runner
// row's (gateout.Runner): go for `go test ./...`, pytest for `python3 -m
// pytest`; "" for a delegate's (make test, npm test) and for none.
func runnerProgram(s shape.Shape) string {
	if p := gateout.ProgramFor("", nameOf(s.RunnerName)); gateout.Runner(p) {
		return p
	}
	return ""
}

// delegates reports s's runner a delegate's row: make test, npm test.
func delegates(s shape.Shape) bool {
	return gateout.Delegated(gateout.ProgramFor("", nameOf(s.RunnerName)))
}

// inferredGate is inf as the gate InferredGateID (card GATE-INFER1, W1):
// its argv keyed as a declared gate's matched by prefix is (lineShape,
// shape.RunnerKey, the one key function), at the project root joined with
// its Dir, required (W2'), with trust builtin once the index has learned a
// test family and SourceInferred before (W3'). name is its runner's row from
// the same derivation, which names the row (W4): the line is derived once
// per Stop (INFER-BUDGET1), and each same-work spelling of it once more
// (sameWords). No inf, or no key, is none.
func inferredGate(inf *InferredGate, key []byte, root string) (g declaredGate, name string, ok bool) {
	if inf == nil || len(inf.Argv) == 0 || len(key) == 0 {
		return declaredGate{}, "", false
	}
	g = declaredGate{id: InferredGateID, kind: "test", source: SourceInferred, trust: SourceInferred, required: true,
		runners: map[string]bool{}, words: map[string]bool{}, written: map[string]bool{}, lines: map[string]bool{}}
	if inf.Learned {
		g.trust = trustBuiltin
	}
	if root != "" {
		g.location = shape.CWDDigest(key, filepath.Join(root, inf.Dir))
	}
	s, was := gateShape(inf.Argv, key)
	if k, ok := shape.RunnerKey(nameOf(s.RunnerName), s.RunnerDigest); ok {
		g.runners[k] = true
		g.addWords(s.RunnerDigest, was)
		sameWords(&g, inf.Argv, nameOf(s.RunnerName), k, key)
		g.program, g.delegate = runnerProgram(s), delegates(s)
	} else {
		g.lines[s.Digest] = true
	}
	return g, nameOf(s.RunnerName), true
}

// InferredName is the name a note to the model gives inf: its runner's row,
// the name the Stop's line gives the gate (inferredGate, W4). The row is the
// binary's own words (shape.RunnerNames), so no word of the project's files is
// in it, whatever a CI line put after its command. "" for no gate or no key,
// and for a command no runner row names (zig test, flutter test, dart
// test): such a gate binds a run by its exact line, so a name alone would be
// a command that can never clear it. A run of the row with any arguments, at
// the gate's location, binds the gate (matches). It is read from the two
// functions the gate's own derivation reads (lineShape, shape.RunnerKey) and
// builds no gate: one derivation of the line, no same-work spelling of it
// (sameWords), and no table of the gate's output (runnerProgram), which a
// prompt that reaches no Stop view would otherwise build in every process.
func InferredName(inf *InferredGate, key []byte) string {
	if inf == nil || len(inf.Argv) == 0 || len(key) == 0 {
		return ""
	}
	s := lineShape(inf.Argv, key)
	name := nameOf(s.RunnerName)
	if _, ok := shape.RunnerKey(name, s.RunnerDigest); !ok {
		return ""
	}
	return name
}

// sameWords adds to g.words, and to g.written with every word kept
// (addWords), the runner digest of each row that runs name's work
// (shape.SameWorkRows) followed by argv's own arguments, the words after
// name's: python3 -m pytest -q gives pytest -q, python -m pytest -q, uv run
// pytest -q and poetry run pytest -q (F-614-3 (b), the PM's option (2) of
// 6:45:46 PM 11-28). It adds nothing where argv does not start with name's
// words (python3 -u -m pytest), and it adds a spelling only where its runner
// key is k, the gate's. A newer run of such a spelling already binds by its
// runner (matches); the set says that run is the gate's own words, and it
// binds a run recorded before call schema 8, which names no runner, as the
// exact words did. Other arguments (-s added, a path, python3.12) stay
// other; from shape.VerdictFlagsRulesVersion a verdict flag added (-q) is no
// other argument for a run read from its execution, since the runner's words
// leave it out there. In memory only. Cost: one gateShape per spelling, at
// most four, each one derivation, or two where a verdict flag is left out;
// for a row no pair names (go test) the list is read first and nothing is
// allocated, so the Stop still derives such a line once (INFER-BUDGET1).
func sameWords(g *declaredGate, argv []string, name, k string, key []byte) {
	rows := shape.SameWorkRows(name)
	if len(rows) == 0 {
		return
	}
	own := strings.Fields(name)
	if len(own) == 0 || len(argv) < len(own) || !slices.Equal(argv[:len(own)], own) {
		return
	}
	args := argv[len(own):]
	for _, row := range rows {
		s, was := gateShape(append(strings.Fields(row), args...), key)
		if k2, ok := shape.RunnerKey(nameOf(s.RunnerName), s.RunnerDigest); ok && k2 == k {
			g.addWords(s.RunnerDigest, was)
		}
	}
}

// DeclaresRequired reports whether sp declares a required gate from a trusted
// or managed source, as declaredGates reads one, with no digest built (D222).
func DeclaresRequired(sp *spec.Compiled) bool {
	if sp == nil {
		return false
	}
	for _, d := range sp.Gates {
		if d.Source < 0 || d.Source >= len(sp.Sources) {
			continue
		}
		if tr := sp.Sources[d.Source].Trust; (tr == spec.Trusted || tr == spec.Managed) && (d.Gate.Required == nil || *d.Gate.Required) {
			return true
		}
	}
	return false
}

// lineShape is the shape of the Bash line argv's words make (gateLine).
func lineShape(argv []string, key []byte) shape.Shape {
	return shape.Derive("Bash", gateInput(argv), key)
}

// gateShape is lineShape, and was, the runner digest the same line has with
// every word kept (shape.DeriveWritten), as a record before
// shape.VerdictFlagsRulesVersion and a declaration at every version hold it,
// for the runs read from them (wordsOf). The line is derived a second
// time only where its runner's words leave a verdict flag out: `go test
// ./...` is still derived once (INFER-BUDGET1).
func gateShape(argv []string, key []byte) (s shape.Shape, was *string) {
	return shape.DeriveWritten("Bash", gateInput(argv), key)
}

// gateInput is the Bash tool_input whose command is gateLine(argv).
func gateInput(argv []string) json.RawMessage {
	input, _ := json.Marshal(struct {
		Command string `json:"command"`
	}{gateLine(argv)})
	return input
}

// gateLine is the Bash line argv's words make, joined by one space, each
// quoted as a shell reads it back to the same word (shellWord).
func gateLine(argv []string) string {
	words := make([]string, len(argv))
	for i, w := range argv {
		words[i] = shellWord(w)
	}
	return strings.Join(words, " ")
}

// shellWord is w as it stands where every byte is one no shell treats
// specially, else in single quotes, each quote in it closed, escaped and
// reopened. A run matches a quoted word only where its line quoted it the
// same way.
func shellWord(w string) string {
	plain := w != ""
	for i := 0; i < len(w) && plain; i++ {
		c := w[i]
		plain = 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("%+,-./:=@_", c) >= 0
	}
	if plain {
		return w
	}
	return "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
}

// lineRuns is every Bash call with a picked execution, read as it ran and
// as it ended (newRun), in record order: what a declared gate matches, a line no runner
// names as well as classify's gate runs (G4). A rewritten line ran from a
// location the record does not hold, as classify reads it, so no declared
// gate takes it.
func lineRuns(run *store.Run, picked map[string]*store.Execution) []lineRun {
	var out []lineRun
	ended := taskEnds(run)
	for i := range run.Declarations {
		d := &run.Declarations[i]
		e := picked[d.ToolUseID]
		if e == nil || d.ToolName != "Bash" {
			continue
		}
		masked, runner, kind, _, written := asRan(d, e)
		g := newRun(d, e, masked, runner, written, ended[d.ToolUseID])
		// The recorded runner kind, as classify reads it, so a declared
		// gate's run is judged by its line's kind where the kind decides
		// (buildLonger). No family is named from it here: a declared gate
		// carries its own kind.
		if kind != nil {
			g.Kind, g.KindRecorded = *kind, true
		}
		if e.ExecutedDigest != "" && e.ExecutedDigest != d.Shape.Digest {
			g.Location = ""
		}
		other := gateout.OtherRun(d, e, runner, masked)
		wrapper := other || shape.WrapperRun(d.ToolName, gateout.WrapperLaunch(d, e.GateOutput),
			runner, masked, d.Shape.VerbClass) ||
			isGateRun(d, masked, runner) && gateout.Delegated(g.Program)
		c := lineRun{gateRun: g, digest: cmp.Or(e.ExecutedDigest, d.Shape.Digest), wrapper: wrapper, background: e.Backgrounded}
		c.readLater(other, e)
		out = append(out, c)
	}
	return out
}

// lineRun is a candidate run for a declared gate: the run, and its line's
// shape digest as it ran, the execution's where it saw a tool_input, else
// the declaration's, which a gate matched exactly reads. The digest lives
// here, built only where a trusted spec declares gates, not on gateRun,
// which every evaluation builds for every gate run (D209: a field there grew
// every run by a string and every runs slice with it, as D173d's raw did).
// wrapper: the line may have run a gate it does not name, and the post hook
// read its output for one (shape.WrapperRun, a delegate's run: make, npm, or
// a failing run in words no list reads: gateout.OtherRun, which other marks).
// background: the call was launched in the background (its execution's
// backgrounded, before any end joined it), so its post saw no output at all
// (BG-OUTCOME phase 2a); in the padding wrapper leaves. failedRun: a runner's
// failing summary was read in it (readLater).
type lineRun struct {
	gateRun
	digest     string
	wrapper    bool
	background bool
	other      bool
	failedRun  bool
}

// matches: the run is where the gate binds it, never at another location,
// and its runner key (shape.RunnerKey, the same function the gate's argv went
// through) is one of the gate's runners, its runner's words are the gate's
// as its record digests them (wordsOf; the rule before GATE-BIND1, and the
// one a run recorded with no runner_name, before call schema 8, can meet), or
// its whole line is one of the gate's lines.
func (g *declaredGate) matches(r *lineRun) bool {
	if g.location == "" || r.Location != g.location {
		return false
	}
	k, ok := shape.RunnerKey(shape.RunnerNameOf(r.RunnerID), r.Runner)
	return ok && (g.runners[k] || g.wordsOf(&r.gateRun)[*r.Runner]) || r.digest != "" && g.lines[r.digest]
}

// readBy: a wrapper's run (lineRun.wrapper) at the gate's location whose
// output the gate's runner's row read (WRAPPER-RUN1): the runner signed it,
// so it ran there, though no word of the line names it. A gate with no
// runner row binds none, and neither does another location (D6). An output
// refused as longer than the call is no runner's read (gateout.RunnerRead).
func (g *declaredGate) readBy(r *lineRun) bool {
	return r.wrapper && g.program != "" && g.location != "" && r.Location == g.location &&
		gateout.RunnerRead(r.Output) && r.Output.Parser == g.program
}

// refusedBy: a wrapper's run readBy would bind but that its output's own
// lines state a run longer than the call took (gateout.Longer): the gate's
// runner's row read the summary, and the call ran no run of it. Never bound;
// its gate reads as for a wrapper's call that named no run, and only this
// gate's line says why (state).
func (g *declaredGate) refusedBy(r *lineRun) bool {
	return r.wrapper && g.program != "" && g.location != "" && r.Location == g.location &&
		gateout.Longer(r.Output) && r.Output.Parser == g.program
}

// printedFailBy: a wrapper's run readBy would bind but whose line printed
// its launch's exit status, not 0, over the pass the gate's runner's row read
// (gateout.PrintedFail): the summary says passed and the launch failed, so
// the record does not know how the gate's run ended. Never bound, as
// refusedBy's run is not; its gate reads as for a wrapper's call that named
// no run, and only this gate's line says why (state).
func (g *declaredGate) printedFailBy(r *lineRun) bool {
	return r.wrapper && g.program != "" && g.location != "" && r.Location == g.location &&
		gateout.PrintedFail(r.Output) && r.Output.Parser == g.program
}

// unreadCandidate: a wrapper's call a gate it did not bind may read as the
// call it may have run in (state's unread). A tox or nox line whose output no
// runner's row read is not one: its output was read and held no test
// runner's lines, so it ran no run the record can name (`tox -e docs`, a
// plain tox whose envs ran no runner), and the gate reads as it did before
// such a line was read (item 11b). A refused read (gateout.Longer) is a
// runner's row's and stays a candidate, so its gate says why.
//
// A call whose record names python and keeps no launch is a wrapper's only
// where a runner's word signed its output (gateout.WrapperLaunch), so it
// reaches here signed, and one no runner's row signed (`python3 main.py`) is
// no wrapper's, as before card PY-FILE of 11-27.
//
// An output nobody read (notRead) stays a candidate: the call may have run
// the gate, and "not run" would be a guess. Only a runner's line keeps such
// a read (a plain tox or nox); a wrapper's line keeps only a read a runner's
// row signed, so there an output not read and one read and unsigned leave
// the same record, and both read as no candidate.
//
// A call in other words (lineRun.other) is none: its output was read, as the
// failing run of the runner that signed it, and names no other gate.
// outputSeen reports a foreground call whose runner was another kind (e.g.
// `go test ./... && go build ./...` or `go test ./... && go vet ./...`),
// whose output positively carried a pass summary from g's own runner at g's
// location (T60 case 4, T65). It turns absent/stale into unknown, never green.
func (g *declaredGate) outputSeen(c *lineRun) bool {
	return !c.background && g.kind == kindTest && g.program != "" && g.location != "" &&
		c.Location == g.location && gateout.RunnerRead(c.Output) && c.Output.Parser == g.program &&
		(c.Output.Kind == outSummaryPass || c.Output.Kind == outPrintedPass)
}

func unreadCandidate(c *lineRun) bool {
	if !c.wrapper || c.other {
		return false
	}
	if p := filepath.Base(c.Program); p == "tox" || p == "nox" {
		return c.Output != nil && (gateout.Runner(c.Output.Parser) || notRead(c.Output))
	}
	return true
}

// notRead: an output the post hook did not read, over its time, over the
// size it scans, or not decoded as text (gateout's budget, too_large and
// decode reasons), which names no runner.
func notRead(out *store.GateOutput) bool {
	if out.Kind != outUnread || out.Reason == nil {
		return false
	}
	switch *out.Reason {
	case gateout.ReasonBudget, gateout.ReasonTooLarge, gateout.ReasonDecode:
		return true
	}
	return false
}

// wrapperWord is the tox or nox call r was read in (RunRef.Wrapper): the
// runner_name a plain form records, else the line's program, which is all a
// target form (`tox -e py3.12`) has; 0 for any other wrapper.
func wrapperWord(r *gateRun) RunnerWord {
	switch p := filepath.Base(cmp.Or(shape.RunnerNameOf(r.RunnerID), r.Program)); p {
	case "tox", "nox":
		return RunnerWord(shape.RunnerNameID(p))
	}
	return 0
}

// exitStands: a wrapper's call readBy binds that failed by its exit status
// while its runner's summary did not say failed (a plain tox whose lint env
// failed and whose pytest passed). The runner's read cannot say why the call
// failed, so the call is not absorbed: a learned row of its runs keeps the
// call's red beside the gate that read it, which reads not known (the PM's
// row: plain tox failing still leads with tox's red gate, as on the release).
func exitStands(c *lineRun) bool {
	return failedByExit(&c.gateRun) && c.Output.Kind != outSummaryFail
}

// wrapped is r as the run of the gate its output was read by (readBy): its
// outcome is the output's where the summary said passed, failed or ran
// nothing (FromOutput), and not known otherwise (gates.go).
func wrapped(r gateRun) gateRun {
	r.Wrapped = true
	switch r.Output.Kind {
	case outSummaryPass, outSummaryFail, outEmptyRun:
		r.FromOutput = true
	default:
		r.FromOutput = false
	}
	return r
}

// nameOf is a shape's RunnerName, "" for none.
func nameOf(name *string) string {
	if name == nil {
		return ""
	}
	return *name
}

// state is the gate's row from its matched runs at the point, in Seq order:
// the learned table's (stateOf), or Absent with none, under the gate's own
// words. Its last run is marked OtherArgs where that run was bound at its
// runner with words none of the gate's argv has, so no line says the gate
// passed of a run that was not the gate's own (GATE-BIND1, D-c); a wrapped
// run carries Wrapped instead. root is the project it is placed in, whose
// files it covers (STALE-COVER1). A pass in other words after the gate's own
// command failed, with nothing since that could have fixed it, does not make
// the row Green: ownRed reads the row of the runs up to the failed one.
//
// unread is the last wrapper call at the point the gate bound nothing of, nil
// with none. Where it follows the last edit the state counts and the gate
// would read absent or stale, the gate is Unknown, OutcomeUnknown, and its
// last run is that call, marked unread: the call may have run the gate and
// its output does not say, so "not run" would be a guess (WRAPPER-RUN1, D5).
// A call launched in the background is marked background instead: its post
// saw no output, so the line names the call and says nothing of an output
// (BG-OUTCOME phase 2a). A call this gate's runner's row read and whose lines
// state a run longer than the call took (refusedBy) is marked WrapLonger, so
// the line says the summary's run is not the call's; one whose pass that row
// read under a failing printed status (printedFailBy) is marked
// WrapPrintedFail, so the line says both; any other gate reads it as unread.
//
// doubt is the last failing test run at the point that a delegate's gate did
// not bind (doubtedBy), nil with none; it is read first, since it says more.
func (g *declaredGate) state(fr []gateRun, unread, doubt *lineRun, writes []write, unnamed []int64, root string, at int64, pt *Point) GateState {
	var s GateState
	if len(fr) > 0 {
		s = stateOf(familyKey{runner: g.id}, g.kind, fr, writes, unnamed, root, at, pt)
		s = g.ownRed(s, fr, writes, unnamed, root, at, pt)
	} else {
		s = absentState(writes, unnamed, root, at)
	}
	s.Gate, s.Kind, s.Family, s.Source, s.Trust, s.Required = g.id, g.kind, familyDeclared, g.source, g.trust, g.required
	if s.LastRun != nil {
		for i := range fr {
			if r := &fr[i]; r.Seq == s.LastRun.Seq && g.otherWords(r) {
				s.LastRun.OtherArgs = true
			}
		}
	}
	s.doubt(doubt)
	if unread != nil && (s.State == Absent || s.State == Stale) && s.LastWrite != nil && unread.Seq > s.LastWrite.Seq {
		s.State, s.Reason, s.LastRun = Unknown, OutcomeUnknown, runRef(&unread.gateRun)
		s.LastRun.Wrapped = WrapUnread
		switch {
		case unread.background:
			s.LastRun.Wrapped = WrapBackground
		case g.refusedBy(unread):
			s.LastRun.Wrapped = WrapLonger
		case g.printedFailBy(unread):
			s.LastRun.Wrapped = WrapPrintedFail
		}
	}
	return s
}

// otherWords reports r bound at its runner with words none of the gate's argv
// has (GATE-BIND1, D-c), as r's record digests them (wordsOf): the run state
// marks OtherArgs, and one that is no pass of the gate's own (ownGreen), by
// the one predicate. A wrapped run is the gate's by its reader and never
// marked.
func (g *declaredGate) otherWords(r *gateRun) bool {
	return !r.Wrapped && r.Runner != nil && len(g.words) > 0 && !g.wordsOf(r)[*r.Runner]
}

// ownGreen reports a green run among fr, the runs the gate bound at the
// point, that otherWords does not mark: the gate's own words or a same-work
// spelling of them (sameWords), a run bound by its whole line, or a pass its
// runner's row read from a wrapper's output (the PM's word of 4:38:36 PM
// 11-28). Only such a pass writes the inferred gate's passed file, pending
// or made required by the index (F-614-3 (b), card ROW7-A).
func (g *declaredGate) ownGreen(fr []gateRun) bool {
	return slices.ContainsFunc(fr, func(r gateRun) bool { return green(&r) && !g.otherWords(&r) })
}

// absentState is a declared gate's row with no run at the point (G8):
// Absent, never_run_after_write where a relevant named write root covers is
// at or before at, every one counted as after a green that never was, else
// empty_run.
func absentState(writes []write, unnamed []int64, root string, at int64) GateState {
	var counted []write
	for _, w := range writes {
		if w.Path != nil && Relevant(w.Class) && w.Seq <= at && covers(root, &w) {
			counted = append(counted, w)
		}
	}
	g := GateState{State: Absent, Reason: EmptyRun, WritesSinceGreen: len(counted), LastWrite: lastWrite(counted), root: root}
	if len(counted) > 0 {
		g.Reason = NeverRunAfterWrite
	}
	g.WritersSinceGreen, g.WritersOmitted = writers(counted)
	for _, s := range unnamed {
		if s <= at {
			g.UnknownTarget++
			g.unknownLast = max(g.unknownLast, s)
		}
	}
	return g
}

// withDeclared is gates, the learned rows at the point, with each declared
// gate's row joined (G2) and every learned row whose runs at the point some
// declared gate matched, all of them, dropped (absorption): a family with one
// unmatched run keeps its row, and a call a gate read whose exit status
// stands (exitStands) is not matched. cands is lineRuns', runs classify's; a run
// counts at the point when it landed at or before at, as in gateStates, and
// a gate's runs are read in Seq order, so the result depends on the order of
// no input; it is sorted by Gate then Family. root is the project every
// declared gate is placed in (declaredGates' root). Cost: O(G x R) over the
// candidates, and a sort of each gate's runs.
func withDeclared(gates []GateState, dgs []declaredGate, cands []lineRun, runs []gateRun, writes []write, unnamed []int64, root string, at int64, pt *Point) []GateState {
	matched := map[int64]bool{}
	for i := range dgs {
		var fr []gateRun
		var unread, doubt *lineRun
		for j := range cands {
			c := &cands[j]
			if s, _ := landed(c.gateRun); s > at {
				continue
			}
			switch {
			case dgs[i].matches(c):
				fr = append(fr, c.gateRun)
			case dgs[i].readBy(c):
				fr = append(fr, wrapped(c.gateRun))
				if exitStands(c) {
					continue
				}
			default:
				if unreadCandidate(c) || dgs[i].outputSeen(c) {
					unread = later(unread, c)
				}
				if dgs[i].doubtedBy(c) {
					doubt = later(doubt, c)
				}
				continue
			}
			matched[c.Seq] = true
		}
		slices.SortFunc(fr, func(a, b gateRun) int { return cmp.Compare(a.Seq, b.Seq) })
		row := dgs[i].state(fr, unread, doubt, writes, unnamed, root, at, pt)
		row.markOther(cands)
		row.ran = len(fr) > 0
		row.watched = watchOf(fr, at)
		if dgs[i].id == InferredGateID {
			row.pending, row.ownGreen = dgs[i].pending, dgs[i].ownGreen(fr)
		}
		gates = append(gates, row)
	}
	open := map[string]bool{}
	for _, r := range runs {
		if k, ok := r.family(); ok && !matched[r.Seq] {
			if s, _ := landed(r); s <= at {
				open[k.runner+"@"+k.location] = true
			}
		}
	}
	gates = slices.DeleteFunc(gates, func(g GateState) bool { return g.Source == sourceLearned && !open[g.Family] })
	slices.SortFunc(gates, func(a, b GateState) int {
		return cmp.Or(cmp.Compare(a.Gate, b.Gate), cmp.Compare(a.Family, b.Family))
	})
	return gates
}
