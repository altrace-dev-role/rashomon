# PL12-CFG1: the untracked build-configuration warning (PF-PL12). A written Go
# file that no configuration of the pgraph log compiles, by its //go:build
# line, its // +build lines or its name's suffix, makes its package
# untracked_config, held by the log or not; that package owes an unknown row
# whatever ran; and the Stop and the ledger verb both warn of it.
B = "internal/platform/buildcfg.go"

m("PL12-CFG1 a //go:build line is not evaluated", B,
  "\treturn []constraint.Expr{x}, true\n", "\t_ = x\n\treturn nil, true\n", "TestPL12a_|TestPL12b_")
m("PL12-CFG1 a +build line is not evaluated", B,
  "\t\t\t\tpending = append(pending, x)\n", "\t\t\t\t_ = x\n", "TestPL12a_")
m("PL12-CFG1 a name's _GOOS and _GOARCH suffixes are not read", B,
  "\treturn !r.never && c.nameFits(r.name) &&\n", "\treturn !r.never &&\n", "TestPL12a_|TestPL12b_")
m("PL12-CFG1 only the kept records' configurations are tracked", "internal/platform/decode.go",
  "\t\tseen.note(c[5], assert)\n\t\tif keep != nil && !keep(c[1], c[3]) {\n\t\t\tcontinue\n\t\t}\n",
  "\t\tif keep != nil && !keep(c[1], c[3]) {\n\t\t\tcontinue\n\t\t}\n\t\tseen.note(c[5], assert)\n", "TestPL12b_")
m("PL12-CFG1 a package with an untracked file reads as the log has it", "internal/platform/read.go",
  "\t\t\tcase len(f.UntrackedFiles) > 0:\n", "\t\t\tcase false && len(f.UntrackedFiles) > 0:\n", "TestPL12b_|TestPL12g_")
m("PL12-CFG1 a green run meets an untracked package's row", "internal/verify/platform.go",
  "\t\tif f.Facts == FactsUntracked {\n", "\t\tif false && f.Facts == FactsUntracked {\n", "TestPL12d_|TestPL12g_")
m("PL12-CFG1 the Stop does not warn", "internal/recap/platform.go",
  "\t\treturn warning\n", "\t\treturn \"\"\n", "TestPL12e_|TestPL12g_")
m("PL12-CFG1 the ledger does not warn", "cmd/rashomon/report_ledger.go",
  "\tb.WriteString(platformWarning(v.Platform))\n", "", "TestPL12g_")
