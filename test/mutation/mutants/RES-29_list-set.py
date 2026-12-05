# RES-29, card RES29b: the readings one call makes are one set, so a shell's
# -c line is read once whichever walks of the call read it, and the set keeps
# the call's own line and keptLines more, so what it holds does not grow with
# the lines its walks meet. A set handing out a new reading on every ask,
# keeping no line but the call's, or keeping every line is each the
# regression.
T = "internal/shape/tokenize.go"
m("RES-29 a set hands out a new reading on every ask", T,
  "\to, ok := r.set[line]\n", "\to, ok := r.set[line], false\n",
  "TestRES29_DeriveReadsAShellsCLineOnce|TestRES29_ASetKeepsItsCallsLineAndOneMore")
m("RES-29 a set keeps no line but the call's", T,
  "const keptLines = 1\n", "const keptLines = 0\n",
  "TestRES29_DeriveReadsAShellsCLineOnce")
m("RES-29 a set keeps every line", T,
  "\t\tif len(r.set) < 1+keptLines {\n", "\t\tif true {\n",
  "TestRES29_ASetKeepsItsCallsLineAndOneMore")
