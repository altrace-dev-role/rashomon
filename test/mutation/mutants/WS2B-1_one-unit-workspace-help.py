# WS2B-1: what a repository with one manifest is told, the workspace found
# beside it, the Ruby and PHP test commands, and the one-screen help.
#
# In an index of one unit the unit "." tells no caller from the code called,
# so the consumers are read against the target file and no not-known line is
# printed. A workspace is declared only where the provider is not in doubt,
# and never over one already there. `rake test` is named only for a Rakefile
# that declares the task, since rake exits 0 having run nothing where a
# directory is named test and no task is. The help install.sh reads keeps the
# lines it looks for. Each break below is one of those undone.
R = "internal/graph/engine/roles.go"
U = "internal/graph/engine/oneunit.go"
B = "internal/graph/engine/bands.go"
m("WS2B-1 one unit is read by its unit", U,
  "return r.OneUnit && r.File != \"\" }", "return false && r.OneUnit && r.File != \"\" }", "TestOneUnit_ANamedFileIsToldItsCallers")
m("WS2B-1 every index is read by file", R,
  "OneUnit: len(c.unitsAt) <= 1}", "OneUnit: len(c.unitsAt) <= 1 || true}", "TestOneUnit_ASecondUnitRestoresTheUnitBoundary")
m("WS2B-1 a test is a consumer in one unit", U,
  "return file != r.File && fileRole(file) == roleProd", "return file != r.File", "TestOneUnit_ANamedFileIsToldItsCallers")
m("WS2B-1 a file consumes itself", U,
  "return file != r.File && fileRole(file) == roleProd", "return fileRole(file) == roleProd", "TestOneUnit_AFileThatCallsItselfIsNoCaller")
m("WS2B-1 a symbol's callers are its whole file's", R,
  "if r.byFile() && len(order) == 0 {", "if r.byFile() {", "TestOneUnit_ANamedSymbolIsToldItsOwnCallers")
m("WS2B-1 an import of the file is no use of it", U,
  "graph.Calls, graph.MayCall, graph.References, graph.Imports)", "graph.Calls, graph.MayCall, graph.References)", "TestOneUnit_AnImportOfTheFileIsACaller")
m("WS2B-1 the one unit is consumed from inside itself", R,
  "\tif r.byFile() {\n\t\treturn role, nil\n\t}\n", "\tif r.byFile() {\n\t\treturn role, order\n\t}\n", "TestOneUnit_ANamedFileIsToldItsCallers")
m("WS2B-1 no unit claimed prints not known in one unit", B,
  "len(lines) > 0 && !r.OneUnit\n", "len(lines) > 0\n", "TestOneUnit_RelatedLinesCarryNoNotKnownLine")
m("WS2B-1 a unit withheld prints not known in one unit", B,
  "\t\t\t\tif !r.OneUnit {\n", "\t\t\t\tif true || !r.OneUnit {\n", "TestOneUnit_RelatedLinesCarryNoNotKnownLine")

D = "internal/graph/index/discover.go"
m("WS2B-1 a base two could serve is declared", D,
  "\t\t\tif len(servers[b]) == 1 {\n", "\t\t\tif len(servers[b]) >= 1 {\n", "TestDiscover_AProviderInDoubtIsNotDeclared")
m("WS2B-1 the service map is not written", D,
  "\td.Shared, d.Workspace.ServiceMap = scopesOf(ms)\n", "\td.Shared, _ = scopesOf(ms)\n", "TestDiscover_WhatItWritesIsWhatTheIndexJoins")
m("WS2B-1 a second checkout is listed", D,
  "ok := byID[m.rid]; ok && why == \"\" {", "ok := byID[m.rid]; ok && false && why == \"\" {", "TestDiscover_TheRepositoriesBesideRoot")
m("WS2B-1 a hidden directory is looked in", D,
  " || strings.HasPrefix(e.Name(), \".\") {", " || false && strings.HasPrefix(e.Name(), \".\") {", "TestDiscover_TheRepositoriesBesideRoot")
m("WS2B-1 a workspace that does not read is written", D,
  "if err := w.check(); err != nil {", "if err := w.check(); false && err != nil {", "TestWriteWorkspace_NeverReplaces")
m("WS2B-1 two databases are one", D,
  "\t\t\t\tif group[i] == g {\n", "\t\t\t\tif true || group[i] == g {\n", "TestDiscover_OneScopeToEachSetThatMeets")
m("WS2B-1 a workspace above is hidden by a closer one", "cmd/rashomon/graph_workspace.go",
  "if ask.write && declared != \"\" {", "if ask.write && declared == root {", "TestGraphWorkspace_WritesOnceAndNeverReplaces")

P = "internal/graph/lang/packages.go"
m("WS2B-1 only what an npm package runs with is needed", P,
  "\"dependencies\", \"devDependencies\", ", "\"dependencies\", ", "TestDiscover_PackagesByManifest")

G = "internal/gateinfer/rubyphp.go"
m("WS2B-1 a Rakefile with no test task names rake test", G,
  "\treturn nil, \"\", found\n", "\treturn nil, \"\", found || true\n", "TestRubyPHP_EachProjectItsOwnTestCommand")
m("WS2B-1 a namespace's task is the project's", G,
  "strings.CutPrefix(line, \"task\"); ok", "strings.CutPrefix(strings.TrimSpace(line), \"task\"); ok", "TestRubyPHP_ARakefileLineThatDeclaresTest")
m("WS2B-1 a list with no command is a script", G,
  "return err == nil && all && some", "return err == nil && all", "TestRubyPHP_EachProjectItsOwnTestCommand")
m("WS2B-1 a Pest project is PHPUnit's", G,
  " || exists(root, lang.PestConfig) || ", " || false && exists(root, lang.PestConfig) || ", "TestRubyPHP_EachProjectItsOwnTestCommand")

H = "cmd/rashomon/usage_compact.go"
m("WS2B-1 help --all prints the short screen", H,
  "if slices.Contains(args, \"--all\") {", "if false && slices.Contains(args, \"--all\") {", "TestHelp_ShortByDefaultAndFullOnRequest")
m("WS2B-1 the installer cannot find watch --agent", H,
  "  rashomon watch --agent all     brief", "  rashomon watch (--agent all)   brief", "TestHelp_IsOneScreenAndTheInstallerCanReadIt")
