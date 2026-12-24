# CRIT-3.1: the folder a wrapped run is carried in holds no secret once the
# run has settled, runs no gates.sh the watched command left there, and is
# gone however the script ends.
R = "internal/wrap/run.go"
M = "internal/wrap/mask.go"
S = "internal/wrap/script.go"
SAVED = "TestCRIT31_ASavedRunHoldsNoSecret"
RUN = "TestCRIT31_WrapperScriptRunsNoPlantedGatesAndCleansUp"
m("CRIT-3.1 a saved run holds the words as they were run", M,
  "w.broke(c), maskWords(c.Argv), true\n", "w.broke(c), c.Argv, true\n", SAVED)
m("CRIT-3.1 what the shims wrote down stays", R,
  "\treturn os.RemoveAll(filepath.Join(r.s.Dir, callDir))\n", "\treturn nil\n", SAVED)
m("CRIT-3.1 a masked call is judged by its masked words", M,
  "\tif c.Masked || w.calls == nil {\n", "\tif w.calls == nil {\n", SAVED)
m("CRIT-3.1 an act of a masked call breaks nothing", "internal/wrap/report.go",
  "\ttouched(s.Acts, rd.calls)\n", "", SAVED)
m("CRIT-3.1 the gates run after a settle that failed", S,
  "\"$_rashomon_exit\" </dev/null >&2; then\n", "\"$_rashomon_exit\" </dev/null >&2 || :; then\n", RUN)
m("CRIT-3.1 a script that ends early leaves the folder", S,
  "trap 'rm -rf \"$_rashomon_dir\"' EXIT\n", "", RUN)
m("CRIT-3.1 a termination leaves the folder", S, "trap 'exit 143' TERM\n", "", RUN)
m("CRIT-3.1 a hangup leaves the folder", S, "trap 'exit 129' HUP\n", "", RUN)
