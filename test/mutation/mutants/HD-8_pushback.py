# HD-8 (PF-HD8): a line the person typed that turns the agent back is a
# correction wherever a finished session is read (learn replay, learn mine,
# xray), a "no" that answers the agent's question is not, and diagnose counts
# the corrections by kind.
S = "internal/episode/session.go"
D = "internal/episode/detect.go"
G = "internal/diagnose/diagnose.go"
ANSWER = "TestCorrection_ANoToAQuestionIsAnAnswer"
COUNTS = "TestCorrections_AreCountedByKindAndSaidInOneLine"

m("HD-8 a no to a question is a correction", D,
  "\t\tcase l.afterQuestion && l.sig == trace.SignalNone", "\t\tcase false && l.afterQuestion && l.sig == trace.SignalNone", ANSWER)
m("HD-8 any pushback after a question is an answer", D,
  "l.sig == trace.SignalNone && StartsNo(strings.TrimSpace(l.text)):", "l.sig == trace.SignalNone && (true || StartsNo(strings.TrimSpace(l.text))):", ANSWER)
m("HD-8 a call leaves the question open", S,
  "\t\t\tasked = asked && st.Sidechain\n", "\t\t\tasked = asked && (true || st.Sidechain)\n", ANSWER)
m("HD-8 a subagent's call withdraws the question", S,
  "\t\t\tasked = asked && st.Sidechain\n", "\t\t\tasked = asked && false && st.Sidechain\n", ANSWER)
m("HD-8 a subagent's question is the agent's", S,
  "t != \"\" && !st.Sidechain {", "t != \"\" && (true || !st.Sidechain) {", ANSWER)
m("HD-8 the replay reads no pushback", "cmd/rashomon/learn_replay.go",
  "Pushback: episode.DefaultPushback}", "Pushback: nil}", "TestLearnReplay_CountsAPushback")
m("HD-8 the miner has no default lexicon", "internal/learn/mine.go",
  "\tif m.o.Pushback == nil {\n", "\tif false && m.o.Pushback == nil {\n", "TestMine_APushbackIsKept")
m("HD-8 the miner ignores the lexicon it is given", "internal/learn/mine.go",
  "\tif m.o.Pushback == nil {\n", "\tif true || m.o.Pushback == nil {\n", "TestMine_APushbackIsKept")
m("HD-8 the X-Ray reads no pushback", "internal/xray/session.go",
  "Pushback: episode.DefaultPushback}", "Pushback: nil}", "TestAPushbackIsACorrectionAndNoRefusal")
m("HD-8 a pushback is named a refusal", "internal/xray/mistakes.go",
  "\t\tcase \"pushback\":\n", "\t\tcase \"\":\n", "TestAPushbackIsACorrectionAndNoRefusal")
m("HD-8 diagnose drops the pushbacks", G,
  "\t\tc.PushedBack++\n", "\t\tc.PushedBack += 0\n", COUNTS)
m("HD-8 diagnose drops the rule blocks", G,
  "\t\tc.Blocked++\n", "\t\tc.Blocked += 0\n", COUNTS)
m("HD-8 the line is printed with nothing to count", "internal/diagnose/render.go",
  "c != (Corrections{}) {", "true || c != (Corrections{}) {", COUNTS)
