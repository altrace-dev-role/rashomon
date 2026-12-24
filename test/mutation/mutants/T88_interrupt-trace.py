# T88 (rulings 157 to 159): the output of a call a signal ended, whose only
# failing lines are the ones go prints for a stop, is read unread under the
# reason interrupt_trace, and no gate is red by it. One break per piece of the
# chain: the verdict line (gateout), the reason's word and its readers, each of
# the three places the hook reads a call's output, each of the four conditions
# of the read, the gate row (verify), and the count (report). The red steer's
# own break, an interrupted wrapper that reads red, is RS-1's. The file claims
# no row identity: its killers are T88's own tests, named by the card's id.
GO = "internal/gateout/gateout.go"
ST = "internal/gateout/stated.go"
P = "internal/hook/post.go"
G = "internal/verify/gates.go"
S = "internal/verify/state.go"
R = "internal/report/testbending.go"
LI = "internal/graph/lang/interrupttrace.go"
GP = "internal/graph/lang/gopg/gopg.go"
SV = "internal/verify/steer.go"
RI = "internal/steer/render/render_interrupted.go"

# gateout: what a verdict line is.
m("T88 a --- FAIL line is no verdict", GO,
  '\treturn bytes.HasPrefix(line, []byte("--- FAIL")) || bytes.HasPrefix(line, []byte("*** Test killed"))\n',
  '\treturn bytes.HasPrefix(line, []byte("*** Test killed"))\n',
  "TestT88_AVerdictLineIsOneOfTwoPrefixes")
m("T88 a Test killed line is no verdict", GO,
  '\treturn bytes.HasPrefix(line, []byte("--- FAIL")) || bytes.HasPrefix(line, []byte("*** Test killed"))\n',
  '\treturn bytes.HasPrefix(line, []byte("--- FAIL"))\n',
  "TestT88_AVerdictLineIsOneOfTwoPrefixes")
m("T88 a verdict line is one with the words anywhere", GO,
  '\treturn bytes.HasPrefix(line, []byte("--- FAIL")) || ',
  '\treturn bytes.Contains(line, []byte("--- FAIL")) || ',
  "TestT88_AVerdictLineIsOneOfTwoPrefixes")
m("T88 the last line decides the verdict", GO,
  '\t\tif facts != nil && !facts.Verdict {\n',
  '\t\tif facts != nil && true {\n',
  "TestT88_AVerdictLineIsOneOfTwoPrefixes")
m("T88 the verdict is read where no facts are asked", GO,
  '\t\tif facts != nil && !facts.Verdict {\n',
  '\t\tif !facts.Verdict {\n',
  "TestT88_ClassifyReadsNoVerdictWhereNoFactsAreAsked")

# gateout: the reason and its readers.
m("T88 the reasons leave out interrupt_trace", GO,
  'ReasonLongerThanCall, ReasonPassAndPrintedFail, ReasonInterruptTrace}',
  'ReasonLongerThanCall, ReasonPassAndPrintedFail}',
  "TestT88_ReasonsIsTheSixWordsTheCheckReads")
m("T88 the trace keeps the failing summary", ST,
  '\treason := ReasonInterruptTrace\n\treturn Output{GateOutput: store.GateOutput{Kind: "unread", Parser: parser',
  '\treason := ReasonInterruptTrace\n\treturn Output{GateOutput: store.GateOutput{Kind: "summary_fail", Parser: parser',
  "TestT88_TheTraceIsOneUnreadReasonUnderTheRunnersWord")
m("T88 the trace is under go's word whatever the runner", ST,
  '\treason := ReasonInterruptTrace\n\treturn Output{GateOutput: store.GateOutput{Kind: "unread", Parser: parser',
  '\treason := ReasonInterruptTrace\n\treturn Output{GateOutput: store.GateOutput{Kind: "unread", Parser: "go"',
  "TestT88_TheTraceIsOneUnreadReasonUnderTheRunnersWord")
m("T88 any unread output with a reason is a trace", ST,
  '\treturn out != nil && out.Kind == "unread" && out.Reason != nil && *out.Reason == ReasonInterruptTrace\n',
  '\treturn out != nil && out.Kind == "unread" && out.Reason != nil\n',
  "TestT88_TheTraceIsOneUnreadReasonUnderTheRunnersWord")
m("T88 a trace is a runner's read of a wrapper's output", ST,
  ' && !PrintedFail(out) && !Trace(out)\n', ' && !PrintedFail(out)\n',
  "TestT88_ATraceIsNoRunnersReadOfAWrappersOutput")

# hook: the three places a call's output is read, and the flag that asks for
# the verdict.
m("T88 an interrupted call is read for its verdict only where delegated", P,
  'deadline, p.now, delegate || interrupted)\n', 'deadline, p.now, delegate)\n',
  "TestT88_TheTraceOfAnInterruptIsKeptUnreadAtEverySite")
m("T88 the call is never read as interrupted", P,
  '\t\tinterrupted := rec.Outcome == store.ExecInterrupted\n', '\t\tinterrupted := false\n',
  "TestT88_TheTraceOfAnInterruptIsKeptUnreadAtEverySite|TestT88_EveryPackageFailLineOfAGoRunIsATraceWithNoVerdict")
m("T88 a gate run's first read keeps the trace", P,
  '\t\tcase tracedInterrupt(out, facts, interrupted):\n', '\t\tcase false:\n',
  "TestT88_TheTraceOfAnInterruptIsKeptUnreadAtEverySite|TestT88_EveryPackageFailLineOfAGoRunIsATraceWithNoVerdict")
m("T88 a delegate's build re-read keeps the trace", P,
  '\t\t\t\tcase tracedInterrupt(w, wf, interrupted):\n\t\t\t\t\tw = gateout.InterruptTrace(w.Parser)\n\t\t\t\tcase hiddenOK',
  '\t\t\t\tcase false:\n\t\t\t\t\tw = gateout.InterruptTrace(w.Parser)\n\t\t\t\tcase hiddenOK',
  "TestT88_TheTraceOfAnInterruptIsKeptUnreadAtEverySite")
m("T88 a wrapper's read keeps the trace", P,
  '\t\t\tcase tracedInterrupt(out, facts, rec.Outcome == store.ExecInterrupted):\n', '\t\t\tcase false:\n',
  "TestT88_TheTraceOfAnInterruptIsKeptUnreadAtEverySite")

# hook: each of the four conditions of the read.
m("T88 a call no interruption ended is a trace", P,
  '\treturn interrupted && out.Kind == "summary_fail" && !facts.Verdict && wiredRegistry().TracesInterrupt(out.Parser)\n',
  '\treturn out.Kind == "summary_fail" && !facts.Verdict && wiredRegistry().TracesInterrupt(out.Parser)\n',
  "TestT88_ATraceIsTheReadOfAnInterruptAlone|TestT88_TracedInterruptNeedsAllFourOfItsConditions")
m("T88 a read that is no failing summary is a trace", P,
  '\treturn interrupted && out.Kind == "summary_fail" && !facts.Verdict && wiredRegistry().TracesInterrupt(out.Parser)\n',
  '\treturn interrupted && !facts.Verdict && wiredRegistry().TracesInterrupt(out.Parser)\n',
  "TestT88_TracedInterruptNeedsAllFourOfItsConditions")
m("T88 another runner's failing summary is a trace", P,
  '\treturn interrupted && out.Kind == "summary_fail" && !facts.Verdict && wiredRegistry().TracesInterrupt(out.Parser)\n',
  '\treturn interrupted && out.Kind == "summary_fail" && !facts.Verdict\n',
  "TestT88_ATraceIsTheReadOfAnInterruptAlone|TestT88_TracedInterruptNeedsAllFourOfItsConditions")
m("T88 a run that printed a verdict is a trace", P,
  '\treturn interrupted && out.Kind == "summary_fail" && !facts.Verdict && wiredRegistry().TracesInterrupt(out.Parser)\n',
  '\treturn interrupted && out.Kind == "summary_fail" && wiredRegistry().TracesInterrupt(out.Parser)\n',
  "TestT88_TheTraceOfAnInterruptIsKeptUnreadAtEverySite|TestT88_TracedInterruptNeedsAllFourOfItsConditions")

# hook and lang: the runner's word is the language's to state, and the hook
# names none. Each piece of that answer has a break: the hook naming go again,
# the registry answering for any word or the empty one, go stating another.
m("T88 the hook names go's word again", P,
  'out.Kind == "summary_fail" && !facts.Verdict && wiredRegistry().TracesInterrupt(out.Parser)\n',
  'out.Kind == "summary_fail" && !facts.Verdict && out.Parser == "go"\n',
  "TestT88_TheRegistryNamesTheRunnerAndTheHookNamesNone")
m("T88 the registry answers for any word a tracer might state", LI,
  'ok && t.InterruptTraceParser() == parser {\n',
  'ok && t.InterruptTraceParser() != "" {\n',
  "TestInterruptTracer_TheRegistryAnswersByTheWordAResolverStates|TestT88_TheRegistryNamesTheRunnerAndTheHookNamesNone")
m("T88 the registry takes the empty word", LI,
  '\tif parser == "" {\n\t\treturn false\n\t}\n',
  '',
  "TestInterruptTracer_TheRegistryAnswersByTheWordAResolverStates")
m("T88 go states another word", GP,
  'func (Resolver) InterruptTraceParser() string { return "go" }\n',
  'func (Resolver) InterruptTraceParser() string { return "gofmt" }\n',
  "TestInterruptTrace_GoStatesTheWordOfItsTestRow|TestT88_TheRegistryNamesTheRunnerAndTheHookNamesNone|TestT88_TheTraceOfAnInterruptIsKeptUnreadAtEverySite")

# verify: the gate row.
m("T88 the trace row is dropped", G,
  '\t{lastInterruptTrace, Unknown, func(*fam) Reason { return InterruptTrace }},\n', '',
  "TestT88_TheTraceOfAnInterruptionIsNotKnownAndSaysSo")
m("T88 the trace row says outcome_unknown", G,
  '{lastInterruptTrace, Unknown, func(*fam) Reason { return InterruptTrace }}',
  '{lastInterruptTrace, Unknown, func(*fam) Reason { return OutcomeUnknown }}',
  "TestT88_TheTraceOfAnInterruptionIsNotKnownAndSaysSo")
m("T88 the trace row ranks below the questioned row", G,
  '\t{lastInterruptTrace, Unknown, func(*fam) Reason { return InterruptTrace }},\n\t{lastQuestioned, Unknown, func(*fam) Reason { return OutcomeUnknown }},\n',
  '\t{lastQuestioned, Unknown, func(*fam) Reason { return OutcomeUnknown }},\n\t{lastInterruptTrace, Unknown, func(*fam) Reason { return InterruptTrace }},\n',
  "TestT88_TheTraceOfAnInterruptionIsNotKnownAndSaysSo")
m("T88 any unread output is a trace", G,
  'return gateout.Trace(f.last.Output)', 'return f.last.Output != nil && f.last.Output.Kind == outUnread',
  "TestT88_TheTraceOfAnInterruptionIsNotKnownAndSaysSo")
m("T88 the reasons leave out interrupt_trace in verify", S,
  'OutcomeUnknown, InterruptTrace, RecordingIncomplete,', 'OutcomeUnknown, RecordingIncomplete,',
  "TestDEL22_GateReasonsAreDistinct")

# report: the count of a call a signal ended.
m("T88 an interrupted failing summary is no failed run", R,
  '\tif o == store.ExecInterrupted && rec != nil && rec.GateOutput != nil && rec.GateOutput.Kind == "summary_fail" {\n\t\treturn store.ExecFailed\n\t}\n',
  '',
  "TestT88_ReportCountsAnInterruptedSummaryAsAFailedRun|TestT88_TestOutcomeReadsOnlyAnInterruptedSummaryAsFailed")
m("T88 any interrupted read is a failed run", R,
  'o == store.ExecInterrupted && rec != nil && rec.GateOutput != nil && rec.GateOutput.Kind == "summary_fail" {',
  'o == store.ExecInterrupted && rec != nil && rec.GateOutput != nil {',
  "TestT88_ReportCountsAnInterruptedSummaryAsAFailedRun|TestT88_TestOutcomeReadsOnlyAnInterruptedSummaryAsFailed")
m("T88 a backgrounded interrupted summary is a failed run", R,
  'o == store.ExecInterrupted && rec != nil && rec.GateOutput != nil && rec.GateOutput.Kind == "summary_fail" {',
  'rec != nil && rec.Outcome == store.ExecInterrupted && rec.GateOutput != nil && rec.GateOutput.Kind == "summary_fail" {',
  "TestT88_ReportCountsAnInterruptedSummaryAsAFailedRun|TestT88_TestOutcomeReadsOnlyAnInterruptedSummaryAsFailed")

# verify and render: the note of a gate red by an interrupted call's summary.
m("T88 an interrupted summary is no regression candidate", SV,
  '\t\treturn g.LastRun.OutcomeFrom == SourceOutput || interruptedRed(g.LastRun)\n',
  '\t\treturn g.LastRun.OutcomeFrom == SourceOutput\n',
  "TestT88_AnInterruptedRedByItsSummaryIsARegressionCandidate")
m("T88 an interrupted fail line is a regression candidate", SV,
  'r.GateOutput != nil && r.GateOutput.Kind == outSummaryFail\n',
  'r.GateOutput != nil && (r.GateOutput.Kind == outSummaryFail || r.GateOutput.Kind == outFailLine)\n',
  "TestT88_AnInterruptedRedByItsSummaryIsARegressionCandidate")
m("T88 an interrupted call read in a wrapper is a regression candidate", SV,
  'r.Outcome == store.ExecInterrupted && r.Wrapped != WrapRead &&',
  'r.Outcome == store.ExecInterrupted &&',
  "TestT88_AnInterruptedRedByItsSummaryIsARegressionCandidate")
m("T88 any call that did not end ok is an interrupted red", SV,
  'r.Outcome == store.ExecInterrupted && r.Wrapped',
  'r.Outcome != store.ExecOK && r.Wrapped',
  "TestT88_AnInterruptedRedByItsSummaryIsARegressionCandidate")
m("T88 the fact of an interrupted red keeps the stop's exit code", SV,
  'g.LastRun.OutcomeFrom == SourceExit && !interrupted {',
  'g.LastRun.OutcomeFrom == SourceExit {',
  "TestT88_TheNoteOfAnInterruptedRedSaysSoAndNamesNoExit")
m("T88 the fact of an interrupted red carries no flag", SV,
  'fact.OutcomeFrom, fact.RedInterrupted = OutcomeFromOutput, true',
  'fact.OutcomeFrom = OutcomeFromOutput',
  "TestT88_TheNoteOfAnInterruptedRedSaysSoAndNamesNoExit")
m("T88 the full row of an interrupted red is the pipe's", SV,
  'render.RegressionLocationInterruptedBinding{',
  'render.RegressionLocationOutputBinding{',
  "TestT88_TheNoteOfAnInterruptedRedSaysSoAndNamesNoExit")
m("T88 the degraded row of an interrupted red is the pipe's", SV,
  'render.RegressionLocationInterruptedDegradedBinding{',
  'render.RegressionLocationOutputDegradedBinding{',
  "TestT88_TheNoteOfAnInterruptedRedSaysSoAndNamesNoExit")
m("T88 the interrupted row says the pipe hid the status", RI,
  'which was interrupted. " +\n\t\t\t\t"Files written',
  '(read from its output; the pipe hid the exit status). " +\n\t\t\t\t"Files written',
  "TestT88_InterruptedRowsSayTheCallWasInterrupted")
