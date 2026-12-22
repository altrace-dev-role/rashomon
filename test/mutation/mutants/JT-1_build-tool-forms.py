# JT-1: a Maven or Gradle line whose test row's words are not at its front is
# read word by word, as the tool reads it (buildToolRuns; Java test commands
# card, R1, R2, R4, R5 and R6, R7 held), and mvn -version is no run (M39). Each
# break drops one reading; the comment names a card row that kills it. Every
# replacement builds: an unused package-level table or struct field is no
# error, and each local a row stops reading is still read elsewhere.
B = "internal/shape/buildtool.go"
R = "internal/shape/runner.go"
V = "internal/shape/verb.go"
m("JT-1 only test is a Maven test phase", B,  # M18 mvn verify
  "\tcase slices.Contains(mavenTestPhases, word):\n", '\tcase word == "test":\n',
  "TestJT1_")
m("JT-1 a plugin goal runs its phase", B,  # M13 mvn surefire:test
  '\tcase strings.Contains(word, ":"):\n\t\treturn true, false\n',
  '\tcase strings.Contains(word, ":"):\n\t\treturn true, true\n',
  "TestJT1_")
m("JT-1 any Maven word is a goal", B,  # mvn foo test
  "\treturn slices.Contains(mavenOtherPhases, word), false\n", "\treturn true, false\n",
  "TestJT1_")
m("JT-1 an option's value is read as a goal", B,  # M38 mvn -P test compile
  "\t\t\tn++\n", "",
  "TestJT1_")
m("JT-1 a task left out with -x is still run", B,  # G07 ./gradlew build -x test
  "\t\t\tif slices.Contains(t.exclude, w) && ", "\t\t\tif false && slices.Contains(t.exclude, w) && ",
  "TestJT1_")
m("JT-1 a task left out with --exclude-task= is still run", B,  # G28 --exclude-task=test
  "\t\t\tif slices.Contains(t.exclude, name) && ", "\t\t\tif false && slices.Contains(t.exclude, name) && ",
  "TestJT1_")
m("JT-1 --define= is read though the skip check cannot see it", B,  # mvn --define=skipTests clean test
  ' && name != "--define" && ', " && ",
  "TestJT1_")
m("JT-1 an option on no list is passed over", B,  # G25 ./gradlew -p app test
  "\t\tdefault:\n\t\t\treturn false\n", "\t\tdefault:\n",
  "TestJT1_")
m("JT-1 a switch is no option", B,  # M26 mvn -V test
  "\t\tcase slices.Contains(t.switches, w):\n", "\t\tcase false:\n",
  "TestJT1_")
m("JT-1 a later goal undoes an earlier one", B,  # mvn verify site
  "\t\t\truns = runs || tests\n", "\t\t\truns = tests\n",
  "TestJT1_")
m("JT-1 a project path is not read as its task", B,  # G18 ./gradlew :app:test
  'strings.HasSuffix(word, ":"+n)', "false",
  "TestJT1_")
m("JT-1 a quoted or expanded word is read", B,  # mvn clean "test"
  "\treturn !toks[k].nlBefore && literalWord(toks, k)\n", "\treturn true\n",
  "TestJT1_")
m("JT-1 a whole read is never tried", R,  # M16 mvn clean test
  "if whole = buildToolRuns(toks, i, prog, end, c); !whole {", "if whole = false; !whole {",
  "TestJT1_")
m("JT-1 the arguments start where the positional search stopped", R,  # mvn -DskipTests install
  "\t\t\tat = i + 1\n", "\t\t\tat = from + 1\n",
  "TestJT1_")
m("JT-1 mvn -version runs", V,  # M39 mvn -version
  '\t"mvn":     {"-v", "-version"},\n', '\t"mvn":     {"-v"},\n',
  "TestJT1_")
