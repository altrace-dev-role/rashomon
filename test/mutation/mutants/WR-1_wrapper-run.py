# WR-1 (card WRAPPER-RUN1): a test run launched through a wrapper (a script,
# a shell, make's build target) is found by its output: a runner's row reads
# the output only where the runner's signature is in it; the post hook keeps
# only a runner's read; a declared gate binds a wrapper's run by the parser at
# its location, decided by the output and never by the wrapper's exit; an
# unread wrapper after the last edit leaves the gate unknown, never "not
# run"; the Stop and the report say it ran in a wrapper.
G = "internal/gateout/gateout.go"
T = "internal/gateout/tables.go"
P = "internal/hook/post.go"
O = "internal/hook/gateoutput.go"
S = "internal/shape/gaterun.go"
V = "internal/verify/gates.go"
D = "internal/verify/declared.go"
STOP = "internal/verify/stop.go"
R = "internal/recap/value.go"
RG = "internal/recap/gateset.go"
RGG = "internal/recap/gateset_greens.go"  # the greens' words (LAW10: gateset.go stays under 500)
RW = "internal/recap/wrapped.go"  # the unknown row's wrapper wording (LAW10: value.go stays under 500)
REP = "internal/report/testbending.go"

# gateout: the signature rule.
m("WR-1 a wrapper's output counts the rows with no signature", G,
  "\t\tcase !wrapper:\n", "\t\tdefault:\n", "TestWR1_AnOutputNoRunnerSignedIsNoRun")
m("WR-1 every runner row reads as signed", G,
  "\t\t\tif matches(rows[i].sig, line) || ", "\t\t\tif true || matches(rows[i].sig, line) || ",
  "TestWR1_AnOutputNoRunnerSignedIsNoRun|TestWR1_ADelegateCountsARunnerOnlyWhereItSigned")
m("WR-1 a delegate counts a runner it never signed (D3)", G,
  "\t\tcase len(rows[i].sig) > 0, ", "\t\tcase wrapper && len(rows[i].sig) > 0, ",
  "TestWR1_ADelegateCountsARunnerOnlyWhereItSigned")
m("WR-1 vitest's indented summary is not read", T,
  r"pass: compile(`^\s*Tests\s+.*\b[1-9]\d* passed`)", r"pass: compile(`^Tests\s+.*\b[1-9]\d* passed`)",
  "TestWR1_AWrapperIsReadByTheRunnerThatSignedIt")
m("WR-1 a signed run with no outcome names the wrapper", G,
  "\tif wrapper {\n\t\t// A runner signed the output", "\tif false {\n\t\t// A runner signed the output",
  "TestWR1_AnOutputNoRunnerSignedIsNoRun")

# hook: what is read, and what is kept.
m("WR-1 a wrapper call's output is never read", P,
  "} else if shape.WrapperRun(", "} else if false && shape.WrapperRun(",
  "TestWR1_AWrapperCallKeepsOnlyARunnersRead")
m("WR-1 a wrapper's unsigned read is kept", P,
  "p.now, true); gateout.Runner(out.Parser) {", "p.now, true); out.Parser != \"\" {",
  "TestWR1_AWrapperCallKeepsOnlyARunnersRead")
m("WR-1 a launcher's build target is never read", P,
  "if kind == shape.RunnerBuild && delegate {",
  "if false && kind == shape.RunnerBuild && delegate {",
  "TestWR1_AWrapperCallKeepsOnlyARunnersRead")
m("WR-1 an empty stderr overwrites stdout's signed read", O,
  "i == 0 || worse(&next, &out) {", "true {",
  "TestWR1_AWrapperCallKeepsOnlyARunnersRead")
m("WR-1 the consent screen keeps a wrapper's word unnamed", "internal/disclose/paragraphs.go",
  "or another command whose output holds a line a test runner prints about its run, ", "",
  "TestWR1_TheDisclosureNamesTheWrapperRead")
m("WR-1 a line of any program is read as a wrapper", S,
  "toolName == \"Bash\" && launch && !GateRun(", "toolName == \"Bash\" && !GateRun(",
  "TestWR1_AWrapperRunStartsWithAShellOrAScript")
m("WR-1 a shell is no wrapper", S,
  "\tcase \"bash\", \"sh\", \"zsh\", \"dash\", \"ksh\":\n\t\treturn true\n", "\tcase \"bash\", \"sh\", \"zsh\", \"dash\", \"ksh\":\n\t\treturn false\n",
  "TestWR1_AWrapperRunStartsWithAShellOrAScript")
m("WR-1 a script named by its extension is no wrapper", S,
  "return strings.HasSuffix(p, \".sh\") || strings.HasSuffix(p, \".bash\")",
  "return false && (strings.HasSuffix(p, \".sh\") || strings.HasSuffix(p, \".bash\"))",
  "TestWR1_AWrapperRunStartsWithAShellOrAScript")

# verify: how a wrapped run is decided and bound.
m("WR-1 a wrapped run is red by the wrapper's exit", V,
  "\tif r.Wrapped {\n\t\treturn r.Output.Kind == outSummaryFail", "\tif false {\n\t\treturn r.Output.Kind == outSummaryFail",
  "TestWR1_AWrappedRunIsDecidedByItsOutput")
m("WR-1 a masked line hides a wrapped run", V,
  "\treturn statusHidden(r) && !r.FromOutput && !r.FromPrinted && !r.Wrapped && !testLonger(r)\n", "\treturn statusHidden(r) && !r.FromOutput && !r.FromPrinted && !testLonger(r)\n",
  "TestWR1_AWrappedRunIsDecidedByItsOutput")
m("WR-1 a wrapped run whose output did not say is green", V,
  " || r.Wrapped && !r.FromOutput", "",
  "TestWR1_AWrappedRunIsDecidedByItsOutput")
m("WR-1 a wrapped red reads failed by exit", V,
  "if f.last.Wrapped || !failedByExit(f.last) || f.last.MaskedByBits.stopped() {", "if !failedByExit(f.last) || f.last.MaskedByBits.stopped() {",
  "TestWR1_AWrappedRunIsDecidedByItsOutput")
m("WR-1 a wrapper binds at any location (D6)", D,
  "func (g *declaredGate) readBy(r *lineRun) bool {\n\treturn r.wrapper && g.program != \"\" && g.location != \"\" && r.Location == g.location &&\n", "func (g *declaredGate) readBy(r *lineRun) bool {\n\treturn r.wrapper && g.program != \"\" && g.location != \"\" &&\n",
  "TestWR1_AWrapperBindsOnlyByItsRunnerAtTheGatesLocation")
m("WR-1 any runner's read binds the gate", D,
  "\t\tgateout.RunnerRead(r.Output) && r.Output.Parser == g.program\n", "\t\tgateout.RunnerRead(r.Output) && r.Output.Parser != \"\"\n",
  "TestWR1_AWrapperBindsOnlyByItsRunnerAtTheGatesLocation")
m("WR-1 a wrapped run reads as other arguments", D,
  "!r.Wrapped && r.Runner != nil", "r.Runner != nil",
  "TestWR1_AWrapperBindsOnlyByItsRunnerAtTheGatesLocation")
m("WR-1 an unread wrapper leaves the gate not run (D5)", D,
  "if unread != nil && (", "if false && unread != nil && (",
  "TestWR1_AnUnreadWrapperAfterTheLastEditIsUnknown")
m("WR-1 a delegate's run is no wrapper", D,
  " ||\n\t\t\tisGateRun(d, masked, runner) && gateout.Delegated(g.Program)\n", "\n",
  "TestWR1_AWrappedRunIsFoundByItsOutput")
m("WR-1 a wrapped run names its gate by the wrapper", STOP,
  " && g.LastRun.Wrapped == WrapNone", "",
  "TestWR1_AWrappedRunIsFoundByItsOutput")

# recap and report: what the person reads.
m("WR-1 a wrapped green reads passed after the last edit", RGG,
  "case wrap(g) == verify.WrapRead:", "case false:",
  "TestWR1_AWrappedRunIsFoundByItsOutput")
m("WR-1 an unread wrapper reads as a run whose result is lost", RW,
  "\tswitch wrap(g) {\n", "\tswitch verify.WrapNone {\n",
  "TestWR1_AWrappedRunIsFoundByItsOutput")
# #234 ruling (a): a delegate line that printed its status keeps that status,
# not the go summary inside it, so the gate's line says only the status was
# read, never that the output named no run.
m("WR-1 a printed status reads as an output that names no run", RW,
  "\t\tif printedStatus(g.LastRun) {\n", "\t\tif false {\n",
  "TestWR1_APrintedStatusOutranksTheWrapperRead")
m("WR-1 a wrapped red reads as the wrapper's exit", R,
  "\tif wrap(g) == verify.WrapRead {\n\t\t// Its runner's summary said failed, whatever the wrapper exited.\n", "\tif false {\n\t\t// Its runner's summary said failed, whatever the wrapper exited.\n",
  "TestWR1_AWrappedRunIsFoundByItsOutput")
m("WR-1 a wrapped green carries the pipe's clause", RG,
  "\t\tif g.State != verify.Green || wrap(g) != verify.WrapNone {\n\t\t\t// A wrapped green says where it was read in its own words.\n", "\t\tif g.State != verify.Green {\n\t\t\t// A wrapped green says where it was read in its own words.\n",
  "TestWR1_AWrappedRunIsFoundByItsOutput")
m("WR-1 a wrapped run is not counted as one", REP,
  "\tout.Wrapped++\n", "",
  "TestWR1_AWrappedRunIsFoundByItsOutput")
m("WR-1 a pass beside a failed call counts ok", REP,
  "case rec.GateOutput.Kind == \"summary_pass\" && o == store.ExecOK:", "case rec.GateOutput.Kind == \"summary_pass\":",
  "TestWR1_AWrappedRunIsFoundByItsOutput")
