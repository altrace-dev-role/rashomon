# VS-1: a write is read where it lands (internal/verify/pathclean.go), and a
# line that may have written what the record cannot name is an unnamed write
# (internal/verify/blindwrite.go). One break per rule.
P = "internal/verify/pathclean.go"
B = "internal/verify/blindwrite.go"
C = "internal/verify/classify.go"
R = "internal/verify/rules.go"

# Where a path lands.
m("VS-1 a relative path keeps its climbs inside", P,
  "\tp = path.Clean(p)\n\tif project", "\tif project", "TestVS1a_|TestVS1b_|TestVS1c_")
m("VS-1 a rooted path keeps its climbs", P,
  "\t\treturn cleanRooted(p)\n\t}\n\tp = path", "\t\treturn p\n\t}\n\tp = path", "TestVS1a_")
m("VS-1 a path written below the project is not joined", P,
  "\treturn joined\n", "\t_ = joined\n\treturn p\n", "TestVS1a_|TestVS1c_")
m("VS-1 a climb from the project's root back into it is not joined", P,
  "!below && (dir != proj || !climbs(p))", "!below", "TestVS1a_")
m("VS-1 a path joined out of the project is absolute", P,
  "\tif _, in := under(joined, proj); !in {", "\tif _, in := under(joined, proj); false && !in {", "TestVS1a_")
m("VS-1 a drive letter is a folder", P,
  "\tcase !strings.HasPrefix(p, \"/\") && isRooted(p):", "\tcase false:", "TestVS1a_")
m("VS-1 a UNC path loses its slash", P,
  "\tcase strings.HasPrefix(p, \"//\"):", "\tcase false:", "TestVS1a_")
m("VS-1 a climb out of the project clears a path rule", R,
  "out.undecided = out.undecided || climbs(*w.Path)", "out.undecided = out.undecided || false && climbs(*w.Path)", "TestVS1c_")

# What may have written.
m("VS-1 a withheld list is no write", B,
  "d.Shape.MayWrite || d.WrittenPathsWithheld != nil:", "d.Shape.MayWrite || false && d.WrittenPathsWithheld != nil:", "TestVS2a_")
m("VS-1 an incomplete list says nothing", B,
  "\tcase d.WrittenPathsComplete == nil || *d.WrittenPathsComplete:", "\tcase true:", "TestVS2a_")
m("VS-1 a complete list of none is a write", B,
  "\tcase d.WrittenPathsComplete == nil || *d.WrittenPathsComplete:", "\tcase d.WrittenPathsComplete == nil:", "TestVS2a_")
m("VS-1 a gate run is an unnamed write", B,
  "\tcase shape.GateRun(d.Shape.RunnerDigest,", "\tcase false && shape.GateRun(d.Shape.RunnerDigest,", "TestVS2a_")
m("VS-1 a writing program that names nothing is no write", B,
  "\tcase d.Shape.VerbClass == shape.VerbWrite:\n", "\tcase false:\n", "TestVS2a_")
m("VS-1 a printing program is a write", B,
  " && !slices.Contains(readOnly, *d.Shape.Program)", " && (true || !slices.Contains(readOnly, *d.Shape.Program))", "TestVS2a_")
m("VS-1 any class may have written", B,
  "\treturn d.Shape.VerbClass == shape.VerbExecute && d.", "\treturn d.", "TestVS2a_")
m("VS-1 a missing call_state reads as nothing moved", C,
  "\treturn d.Shape.AfterRun, *x.Seq, true\n", "\treturn d.Shape.AfterRun, *x.Seq, x.CallState != nil\n", "TestVS2b_")

# What may have written and is still no edit (edits).
m("VS-1 an opaque call opens the done window", "internal/verify/stop.go",
  "\tfor _, s := range edits(run, c.unnamed) {\n\t\tif s <= at {", "\tfor _, s := range c.unnamed {\n\t\tif s <= at {", "TestVS2d_")
m("VS-1 an opaque call is an edit of the turn", "internal/verify/stop.go",
  "\tfor _, s := range edits(run, c.unnamed) {\n\t\tif window[s] {", "\tfor _, s := range c.unnamed {\n\t\tif window[s] {", "TestVS2d_")
m("VS-1 a line that may write is opaque", B,
  "blindShell(d) && !d.Shape.MayWrite && d.WrittenPathsWithheld", "blindShell(d) && d.WrittenPathsWithheld", "TestVS2d_")
