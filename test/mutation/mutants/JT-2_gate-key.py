# JT-2: a declared gate's argv or alias whose test row is read whole
# (shape.ReadWhole: mvn verify, ./gradlew build) binds by its own words only
# and names no runner (the gate-key ruling of 5:13 AM 12-22 on PR 454); one
# found at its front keys its runner's row, as before. Each break drops one
# condition; the comment names the row that kills it. Every replacement
# builds: each local a row stops reading is still read, and a named result
# is never an unused local. The program condition is read through Maven's
# and Gradle's rows: runnerProgram is mvn or gradle for a line found at its
# front and none for one read whole, or a wrapper's output that row read
# would bind a declared mvn verify or gradle build (readBy; TestJT2h_ is
# Maven's row, TestJT2i_ Gradle's).
D = "internal/verify/declared.go"
B = "internal/shape/buildtool.go"
R = "internal/shape/runner.go"
m("JT-2 a line read whole keys its runner", D,  # declared mvn verify, run mvn test: not bound
  "\t\t\t\tif !shape.ReadWhole(gateLine(argv)) {\n", "\t\t\t\tif true {\n",
  "TestJT2a_|TestJT2c_")
m("JT-2 no line keys its runner", D,  # declared mvn test, run mvn clean verify: bound
  "\t\t\t\tif !shape.ReadWhole(gateLine(argv)) {\n", "\t\t\t\tif false {\n",
  "TestJT2e_|TestJT2f_")
m("JT-2 an alias is judged by its gate's argv", D,  # an alias is judged on its own line
  "\t\t\t\tif !shape.ReadWhole(gateLine(argv)) {\n", "\t\t\t\tif !shape.ReadWhole(gateLine(d.Gate.Argv)) {\n",
  "TestJT2f_")
m("JT-2 a line read whole names its program", D,  # declared mvn verify, a wrapper read by mvn: not bound
  "\t\t\t\t\tg.runners[k] = true\n\t\t\t\t\tg.program = cmp.Or(g.program, runnerProgram(s))\n",
  "\t\t\t\t\tg.runners[k] = true\n\t\t\t\t}\n\t\t\t\tg.program = cmp.Or(g.program, runnerProgram(s))\n\t\t\t\tif false {\n",
  "TestJT2a_|TestJT2h_|TestJT2i_")
m("JT-2 a line's own words do not bind it", D,  # declared mvn verify, run mvn verify: bound
  "\t\t\t\tg.addWords(s.RunnerDigest, was)\n\t\t\t\t// A line whose test row is read whole",
  "\t\t\t\t_ = was\n\t\t\t\t// A line whose test row is read whole",
  "TestJT2b_|TestJT2a_")
m("JT-2 ReadWhole reads no line whole", B,  # declared mvn verify, run mvn test: not bound
  "\treturn whole\n", "\treturn whole && false\n",
  "TestJT2_|TestJT2a_")
m("JT-2 runnerMatch drops the whole read", R,  # ReadWhole of mvn verify
  "\t\t\treturn row, args, hides, whole\n", "\t\t\treturn row, args, hides, whole && false\n",
  "TestJT2_|TestJT2a_")
m("JT-2 rowOf drops the whole read", R,  # ReadWhole of mvn verify
  "\t\treturn n, at, hides, false, whole\n", "\t\treturn n, at, hides, false, false\n",
  "TestJT2_|TestJT2a_")
