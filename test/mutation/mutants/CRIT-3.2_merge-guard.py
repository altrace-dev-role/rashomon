# CRIT-3.2: the merge guard runs what the base branch declares, inside the
# repository, and prints nothing of the note's a CI log would obey.
P = "scripts/mergeguard/main.go"
G = "scripts/mergeguard/mergeguard.sh"
m("CRIT-3.2 a gate runs outside the repository", P,
  "\tif c.dir != \"\" && !filepath.IsLocal(c.dir) {\n", "\tif false && !filepath.IsLocal(c.dir) {\n",
  "TestCRIT32_AGateRunsInsideTheRepository")
LINE = "TestCRIT32_TheNoteStartsNoLineOfItsOwn"
m("CRIT-3.2 a gate's state is printed as the note has it", P,
  "\tif !printable(id) || !printable(state) {\n", "\tif !printable(id) {\n", LINE)
m("CRIT-3.2 a gate's name is printed as the note has it", P,
  "\tif !printable(id) || !printable(state) {\n", "\tif !printable(state) {\n", LINE)
m("CRIT-3.2 a workflow command is printed", P,
  "\treturn !strings.Contains(s, \"::\") && ", "\treturn ", LINE)
m("CRIT-3.2 an escape sequence is printed", P,
  " && !strings.ContainsFunc(s, unicode.IsControl)\n", "\n", LINE)
m("CRIT-3.2 a quoted trailer prints two lines", P,
  "\t\tif unicode.IsControl(r) {\n", "\t\tif false && unicode.IsControl(r) {\n", LINE)
m("CRIT-3.2 the pull request's spec names the commands", G,
  "\tspec=$tmp/spec.json\n\trev=", "\trev=", "TestCRIT32_BaseNamesTheCommands")
m("CRIT-3.2 a base with no spec falls through", G,
  " || none \"$base declares no spec\"\n", " || :\n", "TestCRIT32_BaseNamesTheCommands")
