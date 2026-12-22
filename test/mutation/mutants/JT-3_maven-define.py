# JT-3: a bare -D or --define takes the next word as its value, as Maven's
# parser does (Java test commands card, R3: M35 to M37), so `mvn test -D
# skipTests` skips the tests and `mvn test -D maven.test.failure.ignore` hides
# their status, as the joined words do. Each break reads -D by its own word
# in one place, or drops a spelling, and names the tests that hold it. A row
# that drops mavenWord keeps k in use (args[k].text): an unused range
# variable does not build, and a row that does not build is no kill.
V = "internal/shape/verb.go"
R = "internal/shape/runner.go"
m("JT-3 a skip property apart from -D is not read", V,
  'runner == "mvn" && mavenSkip(mavenWord(args, k))', 'runner == "mvn" && mavenSkip(args[k].text)',
  "TestJT3_")
m("JT-3 the ignore property apart from -D does not hide", R,
  "\t\t\t\tw = mavenWord(args, k)\n", "\t\t\t\tw = args[k].text\n",
  "TestJT3_")
m("JT-3 mvnw's -D is read by its own word", R,
  '\t\t\tif prog == "mvn" || prog == "mvnw" {\n', '\t\t\tif prog == "mvn" {\n',
  "TestJT3_")
m("JT-3 --define is not read", V,
  '(t == "-D" || t == "--define")', 't == "-D"',
  "TestJT3_")
m("JT-3 -D is never joined", V,
  '\t\treturn "-D" + args[k+1].text\n', "\t\treturn t\n",
  "TestJT3_")
m("JT-3 a -D last on the line reads past the end", V,
  " && k+1 < len(args) {\n", " {\n",
  "TestJT3_DefineAloneIsAPlainRun")
