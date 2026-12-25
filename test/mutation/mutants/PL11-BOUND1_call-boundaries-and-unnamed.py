# PL11-BOUND1: the call boundaries and the unnamed write (PF-PL11). A live call
# into package reflect, and a file that imports "C", are places past which the
# log cannot follow a call: the package reads call_boundary and owes an unknown
# row, no figure counts none past one, the graph's file nodes and its impact
# say so, and the Stop and the ledger verb warn. A write whose path the record
# does not hold owes one unknown row of its own in a Go project. With them, the
# prompt's read of a name (PF-PL7: both counts, the named records alone) and of
# a renamed one (PF-PL10).
B = "internal/platform/boundary.go"
F = "internal/platform/figures.go"
U = "internal/verify/platform_unnamed.go"

m("PL11-BOUND1 a retracted reflect call still counts", B,
  "\t\tif c.reflectLive[subject] > 0 {\n", "\t\tif c.reflectLive[subject] >= 0 {\n",
  "TestPL11_BoundaryDetection|TestPL11_ReflectBoundaryMakesPackageUnknown")
m("PL11-BOUND1 every package owns the whole log's reflect calls", B,
  '\ttake(pkg+".", func(path string) bool { return strings.HasPrefix(path, pkg+".") })\n',
  '\ttake("", func(path string) bool { return true })\n',
  "TestPL11_BoundaryDetection|TestPL11_ReflectBoundaryMakesPackageUnknown")
m("PL11-BOUND1 an import of C is not seen", B,
  '\t\tif im.Path.Value == `"C"` || im.Path.Value == "`C`" {\n',
  '\t\tif false && (im.Path.Value == `"C"` || im.Path.Value == "`C`") {\n',
  "TestPL11_BoundaryDetection|TestPL11_CgoBoundaryMakesPackageUnknown")
m("PL11-BOUND1 a package with a boundary reads as the log has it", "internal/platform/read.go",
  '\t\t\tcase f.Boundary != "":\n', '\t\t\tcase false && f.Boundary != "":\n',
  "TestPL11_ReflectBoundaryMakesPackageUnknown|TestPL11_CgoBoundaryMakesPackageUnknown")
m("PL11-BOUND1 a green run meets a boundary package's row", "internal/verify/platform.go",
  "\t\tif f.Facts == FactsBoundary {\n", "\t\tif false && f.Facts == FactsBoundary {\n",
  "TestPL11_BoundaryPackageOwesUnknownRow")
m("PL11-BOUND1 a zero past a boundary is a known zero", F,
  "\tf.ProvenKnown = f.ProvenKnown && f.Proven > 0\n", "\tf.ProvenKnown = f.ProvenKnown && f.Proven >= 0\n",
  "TestPL11_FiguresNeverReportsZeroWithBoundary")
m("PL11-BOUND1 the zero bound holds the whole log", F,
  "\tif bound.Depth <= 0 || bound.Nodes <= 0 {\n", "\tif false && (bound.Depth <= 0 || bound.Nodes <= 0) {\n",
  "TestPL7_ZeroBoundAllocatesOnlyNamed")
m("PL11-BOUND1 a renamed symbol is not looked up in the links", F,
  "\t\tif len(ids) == 0 {\n\t\t\tids = slices.DeleteFunc(", "\t\tif false && len(ids) == 0 {\n\t\t\tids = slices.DeleteFunc(",
  "TestPL10_ReadLinksResolvesRenamedSymbol")
m("PL11-BOUND1 an unnamed write owes no platform row", U,
  "\tif in.Platform != nil && hasUnnamedPlatformWrite(", "\tif false && in.Platform != nil && hasUnnamedPlatformWrite(",
  "TestPL11_UnnamedWriteOwesUnknownPlatformRow")
m("PL11-BOUND1 an unnamed write owes a platform row in any project", U,
  "\tif len(v.Platform.Families) == 0 && cmp.Or(", "\tif false && len(v.Platform.Families) == 0 && cmp.Or(",
  "TestPL11_UnnamedWriteOwesUnknownPlatformRow")
m("PL11-BOUND1 impact counts none past a boundary", "internal/graph/engine/impactcover.go",
  '\tif pred != graph.Calls || f.boundary == "" {\n', '\tif true || pred != graph.Calls || f.boundary == "" {\n',
  "TestPL11_ImpactMarksReflectAndCgoUnknown")
m("PL11-BOUND1 the graph's files carry no boundary", "internal/graph/lang/gopg/boundary.go",
  '\t\t\tn.Attrs[boundaryAttr] = strings.Join(kinds, ",")\n', '\t\t\t_ = n.Attrs[boundaryAttr]\n',
  "TestPL11_FileNodesCarryTheirCallBoundary")
m("PL11-BOUND1 the Stop does not warn of a boundary", "internal/recap/platform.go",
  " + BoundaryLines(v.Platform, continuation(), maxPlatformLines)\n", "\n",
  "TestPL11_TheStopWarnsOfACallBoundary")
m("PL11-BOUND1 the ledger does not warn of a boundary", "cmd/rashomon/report_platform.go",
  ' + recap.BoundaryLines(read, "", 0)\n', "\n", "TestPL11_StopAndLedgerWarnOnCallBoundary")
m("PL11-BOUND1 the unnamed row prints no family", "cmd/rashomon/report_ledger.go",
  "[]string{verify.PlatformMore, verify.PlatformUnnamed}", "[]string{verify.PlatformMore}",
  "TestPL11_LedgerPrintsUnnamedPlatformRow")
m("PL11-BOUND1 the prompt's symbol has the proven count alone", "cmd/rashomon/report_platform.go",
  ", FanIn: s.FanIn})\n", "})\n", "TestPL7_PromptSymbolsSurfacesDispatchFanIn")
