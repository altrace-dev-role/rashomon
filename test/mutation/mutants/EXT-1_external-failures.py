# EXT-1: an external tool's failure is counted apart from the agent's
# mistakes (Slice 1 of the lane 1 sprint). A key of an act failure of an
# external tool names neither the tool nor the server, so a lesson of it
# would fit every external tool there is, and a session does not say whose
# failure it was. episode.Split keeps those episodes out of Detect's list,
# learn.Replay counts them apart and makes no candidate of one, whichever
# list of its session holds it, and the report prints the count and the
# lines they printed, masked and screened. One break per rule; the kill row
# is the named test's.
E = "internal/episode/external.go"
D = "internal/episode/episode.go"
R = "internal/learn/replay.go"
X = "internal/learn/replayexternal.go"
C = "cmd/rashomon/learn_replay.go"
APART = "TestExternal_AFailedExternalCallIsNoMistake"
OWN = "TestExternal_TheAgentsOwnToolStillCounts"
ONLY = "TestExternal_OnlyAnActFailureOfAnExternalToolIsExternal"
COUNTED = "TestReplay_ExternalFailuresAreCountedApart"
BEFORE = "TestReplay_AnExternalRowKeptBeforeTheRuleMakesNoCandidate"
PRINTS = "TestReplayWrite_PrintsExternalFailuresApart"
VERB = "TestLearnReplay_CountsExternalFailuresApart"

# The key and the split.
m("EXT-1 every act failure is an external tool's", E,
  "{ return k.Kind == ActFailure && k.Act.Class == trace.ActExternal }", "{ return k.Kind == ActFailure }", OWN)
m("EXT-1 every key of an external tool's act is external", E,
  "{ return k.Kind == ActFailure && k.Act.Class == trace.ActExternal }", "{ return k.Act.Class == trace.ActExternal }", ONLY)
m("EXT-1 an external tool's failure is the agent's mistake", E,
  "\t\tif e.Key.External() {\n\t\t\texternal = append(external, e)\n", "\t\tif false && e.Key.External() {\n\t\t\texternal = append(external, e)\n", APART)
m("EXT-1 an external tool's failure is in both lists", E,
  "\t\t\texternal = append(external, e)\n\t\t\tcontinue\n", "\t\t\texternal = append(external, e)\n", APART)
m("EXT-1 Detect returns the failures kept apart too", D,
  "\town, _ := Split(steps, o)\n\treturn own\n", "\town, external := Split(steps, o)\n\treturn append(own, external...)\n", APART)

# The replay's count.
m("EXT-1 a session's external failures are not counted", R,
  "\t\tfor _, e := range s.External {\n", "\t\tfor _, e := range s.External[:0] {\n", COUNTED)
m("EXT-1 an external row kept before the rule makes a candidate", R,
  "\t\t\tif e.Key.External() {\n\t\t\t\tapart.add(i, e)\n", "\t\t\tif false && e.Key.External() {\n\t\t\t\tapart.add(i, e)\n", BEFORE)
m("EXT-1 the report holds no count of them", R,
  "\trep.Keys, rep.External = len(groups), apart.count()\n", "\trep.Keys, rep.External = len(groups), ExternalCount{}\n", COUNTED)

# What the report prints.
m("EXT-1 the report does not print the failures kept apart", R,
  "\tr.External.write(bw)\n", "", PRINTS)
m("EXT-1 a line holds what its command typed", X,
  "\ttext := hideNamed(hideCommand(e.Template, e.Words))\n", "\ttext := e.Template\n", PRINTS)
m("EXT-1 a line prints unscreened", X,
  "l.Episodes, l.Sessions, screened(l.Text))\n", "l.Episodes, l.Sessions, l.Text)\n", PRINTS)
m("EXT-1 every line prints, not the top three", X,
  "\tif len(c.Top) > externalTop {\n", "\tif false && len(c.Top) > externalTop {\n", PRINTS)

# The verb.
m("EXT-1 learn replay gives the report no external failures", C,
  "Episodes: own, External: external}", "Episodes: own, External: external[:0]}", VERB)
