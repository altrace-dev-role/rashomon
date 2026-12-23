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
  "\tif err := screened(\"repository name\", repo); err != nil {\n", "\tif err := screened(\"repository name\", repo); false && err != nil {\n", ONLY)
m("PF-L5 the repository's name may be a host", E,
  "\tif err := RefuseHosts(repo); err != nil {\n", "\tif err := RefuseHosts(repo); false && err != nil {\n", ONLY)
m("PF-L5 the repository's name may hold any byte", E,
  "\tif err := charset(\"repository name\", repo, repoNameRE); err != nil {\n",
  "\tif err := charset(\"repository name\", repo, repoNameRE); false && err != nil {\n", ONLY)
m("PF-L5 a foreign name prints as one of this repository's", E,
  "\t\treturn quoted(name) + \" in repo \" + quoted(repo)\n", "\t\t_ = repo\n\t\treturn quoted(name)\n", ONLY)
m("PF-L5 a code line names another repository's code", G,
  "\treturn keptNames(items, more, cap, Ident.Validate)\n", "\treturn keptNames(items, more, cap, Ident.validateUser)\n", ONLY)
