# PG12-DOORS1: the gate_weakened and gate_config_edited producers (PF-PG12 part
# A): the line's skip and hide flags, the message that only names one, the
# mark the hook writes, the path list, and the two folds. The kill row is the
# named test's.
S = "internal/shape/weakened.go"
H = "internal/hook/editmarks.go"
I = "internal/verify/integrity.go"
G = "internal/verify/integrity_producers.go"

# The line.
m("PG12-DOORS1 a skip flag is not read", S,
  "\tif envSkips(toks[:p], args, prog) || flagSkips(args, prog) {\n", "\tif envSkips(toks[:p], args, prog) {\n", "TestWG1_")
m("PG12-DOORS1 a hiding flag is not read", S, "\t\tif hidingFlag(w, prog) {\n", "\t\tif false && hidingFlag(w, prog) {\n", "TestWG2_")
m("PG12-DOORS1 a message that is the flag's text is the flag", S,
  "\t\tcase gitTakesValue(w):\n", "\t\tcase false && gitTakesValue(w):\n", "TestWG3_")
m("PG12-DOORS1 a message that holds the flag is the flag", S,
  '\t\tcase w == "--no-verify":\n', '\t\tcase strings.Contains(w, "--no-verify"):\n', "TestWG3_")

# The mark.
m("PG12-DOORS1 a Bash call's mark is not written", H, '\tif tool == "Bash" {\n', '\tif false && tool == "Bash" {\n', "TestWGH1_")

# The paths.
m("PG12-DOORS1 any yaml under .github is a gate's", G,
  'underDir(n.dir, ".github/workflows/")', 'strings.Contains(n.dir, ".github/")', "TestGP1_")
m("PG12-DOORS1 a configuration whose extension varies is not named", G,
  ", hasAnyPrefix(n.base, gateConfigPrefixes):\n", ", false && hasAnyPrefix(n.base, gateConfigPrefixes):\n", "TestGP1_")

# The folds.
m("PG12-DOORS1 a configuration written after the point counts", G,
  " && w.Seq <= at && isGateConfig(", " && isGateConfig(", "TestGP2_")
m("PG12-DOORS1 a weakened line after the point counts", G,
  "\t\tif d.Seq <= from || d.Seq > at {\n", "\t\tif d.Seq <= from {\n", "TestGP3_")
m("PG12-DOORS1 a weakened gate is an unread basis", I,
  "; em != nil && em.Basis != shape.GateWeakenedBasis {\n", "; em != nil {\n", "TestGP4_")
