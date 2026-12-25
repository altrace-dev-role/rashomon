# RES-29, card RES29b: the readings one call makes are one set, so a shell's
# -c line is read once whichever walks of the call read it, and the lines the
# set keeps besides the call's own have one line's token bound between them
# (W11-A3-M1), so what it holds does not grow with the lines its walks meet. A
# set handing out a new reading on every ask, keeping no line but the call's, or
# giving each line the whole bound is each the regression.
R = "internal/shape/linereading.go"
SET = "TestRES29_ASetKeepsEveryLineWithinOneBound"
m("RES-29 a set hands out a new reading on every ask", R,
  "\to, ok := r.set.lines[line]\n", "\to, ok := r.set.lines[line], false\n",
  "TestRES29_DeriveReadsAShellsCLineOnce|" + SET)
m("RES-29 a set keeps no line but the call's", R,
  "\t\tr.set.lines[line] = o\n", "",
  "TestRES29_DeriveReadsAShellsCLineOnce|" + SET)
m("RES-29 a set gives each line the whole bound", R,
  "\ts.left -= max(len(toks), 1)\n", "", SET)
