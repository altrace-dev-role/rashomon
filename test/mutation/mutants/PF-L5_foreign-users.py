# PF-L5: a table line names the code of another repository that writes or
# reads the table, by its name there and the repository's, and counts one it
# cannot name. Each break below names it as this repository's, prints what
# the screens refuse, or lets the form past the table line.
F = "internal/graph/engine/facts.go"
E = "internal/steer/render/slot/elsewhere.go"
G = "internal/steer/render/slot/graph.go"
NAMES = "TestForeign_ATableLineNamesItInItsRepository"
ONLY = "TestElsewhere_OnlyATableLinesUsersTakeIt"

m("PF-L5 a foreign reader takes this repository's name form", F,
  "\t\t\tf.Readers = appendIdent(f.Readers, user(e.Src))\n",
  "\t\t\tf.Readers = appendIdent(f.Readers, qualified(e.Src))\n", NAMES)
m("PF-L5 the repository's name keeps its host", F,
  "\t_, repo, _ := strings.Cut(rid, \"/\")\n", "\trepo := rid\n", NAMES)
m("PF-L5 the repository's name keeps every segment", F,
  "parts[max(0, len(parts)-2):]", "parts[0:]", NAMES)
m("PF-L5 a repository with no origin is named by nothing", F,
  "\tif repo == \"\" {\n\t\treturn string(id)\n\t}\n", "\tif repo == \"\" {\n\t\treturn qualified(local)\n\t}\n", NAMES)
m("PF-L5 a file of another repository is not named", E,
  "\treturn Path(name).Validate()\n", "\treturn Ident(name).Validate()\n", NAMES)
m("PF-L5 the repository's name is not screened for a secret", E,
  "\tif err := screenRepo(repo); err != nil {\n", "\tif err := screenRepo(repo); false && err != nil {\n", ONLY)
m("PF-L5 the repository's name skips the deny list", E,
  "\tif err := denied(\"repository name\", repo); err != nil {\n",
  "\tif err := denied(\"repository name\", repo); false && err != nil {\n", ONLY)
m("PF-L5 the repository's name is entropy-checked across '/'", E,
  "\tfor _, seg := range strings.Split(repo, \"/\") {\n",
  "\tfor _, seg := range []string{repo} {\n", "TestElsewhere_MultiSegmentRepoNamesAndLocalPaths")
m("PF-L5 a long single repo word skips entropy", E,
  "\t\tif len(p) < 2 || len(p) >= entropyMinRun {\n",
  "\t\tif len(p) < 2 {\n", "TestElsewhere_MultiSegmentRepoNamesAndLocalPaths")
m("PF-L5 mixed-case hyphenated repo words skip entropy", E,
  "\t\t\tif p[i] < 'a' || p[i] > 'z' {\n",
  "\t\t\tif p[i] < 'A' || p[i] > 'z' {\n", "TestElsewhere_MultiSegmentRepoNamesAndLocalPaths")
m("PF-L5 doubled hyphens pass as repo words", E,
  "if len(parts) < 2 || len(strings.Join(parts, \"\"))+len(parts)-1 != len(seg) {",
  "if len(parts) < 2 {", "TestElsewhere_MultiSegmentRepoNamesAndLocalPaths")
m("PF-L5 a path-shaped user of this repository is refused", E,
  "\t\treturn Path(i).Validate()\n\t}\n\tif err := charset",
  "\t\treturn i.Validate()\n\t}\n\tif err := charset", "TestElsewhere_MultiSegmentRepoNamesAndLocalPaths")
m("PF-L5 the repository's name may be a host", E,
  "\tif err := RefuseHosts(repo); err != nil {\n", "\tif err := RefuseHosts(repo); false && err != nil {\n", ONLY)
m("PF-L5 the repository's name may hold any byte", E,
  "\tif err := charset(\"repository name\", repo, repoNameRE); err != nil {\n",
  "\tif err := charset(\"repository name\", repo, repoNameRE); false && err != nil {\n", ONLY)
m("PF-L5 a foreign name prints as one of this repository's", E,
  "\t\treturn quoted(name) + \" in repo \" + quoted(repo)\n", "\t\t_ = repo\n\t\treturn quoted(name)\n", ONLY)
m("PF-L5 a code line names another repository's code", G,
  "\treturn keptNames(items, more, cap, Ident.Validate)\n", "\treturn keptNames(items, more, cap, Ident.validateUser)\n", ONLY)
