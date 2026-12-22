# OF-1: a gate whose own command failed does not read green because a run of
# its runner in other words passed after it: the row is the one the runs up to
# the failed run read, which is red (ownRed). Each break removes one condition
# of ownRed and names the tests that hold it. Each row keeps every variable
# and import in use: an edit that drops the last use of one does not build,
# and a row that does not build is no kill.
F = "internal/verify/ownfailed.go"
D = "internal/verify/declared.go"
S = "internal/verify/snapshot.go"
m("OF-1 a red row is rebuilt too", F,
  "\tif s.State != Green || !g.otherWords(&fr[n-1]) {\n", "\tif !g.otherWords(&fr[n-1]) {\n", "TestOF1f_")
m("OF-1 a last run in the gate's own words is rebuilt", F,
  "\tif s.State != Green || !g.otherWords(&fr[n-1]) {\n", "\tif s.State != Green {\n", "TestOF1e_")
m("OF-1 the first run is read as the last", F,
  "!g.otherWords(&fr[n-1])", "!g.otherWords(&fr[0])", "TestOF1a_|TestOF1b_")
m("OF-1 the walk starts one run too early", F,
  "\tj := n - 2\n", "\tj := n - 3\n", "TestOF1a_")
m("OF-1 the walk goes back over the gate's own runs", F,
  "\tfor j >= 0 && g.otherWords(&fr[j]) {\n", "\tfor j >= 0 && !g.otherWords(&fr[j]) {\n", "TestOF1a_|TestOF1b_")
m("OF-1 a lone run in other words is walked back", F,
  "\tif j < 0 || resultOf(", "\tif false || resultOf(", "TestOF1n_")
m("OF-1 an unnamed write before the failed run keeps the row", F,
  "u > fr[j].Seq && u <= at", "u <= at", "TestOF1p_")
m("OF-1 an unnamed write after the point keeps the row", F,
  "u > fr[j].Seq && u <= at", "u > fr[j].Seq", "TestOF1j_")
m("OF-1 an unnamed write after the failed run keeps no row", F,
  "u > fr[j].Seq && u <= at", "false", "TestOF1i_")
m("OF-1 a row that is not red replaces the green one", F,
  "red.State != Red || ", "", "TestOF1m_")
m("OF-1 a red row after writes replaces the green one", F,
  " || red.Reason == RedThenWrites", "", "TestOF1h_")
m("OF-1 the row is rebuilt without the failed run", F,
  "fr[:j+1]", "fr[:j]", "TestOF1a_|TestOF1g_")
m("OF-1 the rebuilt row is not returned", F,
  "\treturn red\n", "\treturn s\n", "TestOF1a_")
m("OF-1 the gate's state is not rebuilt", D,
  "\t\ts = g.ownRed(s, fr, writes, unnamed, root, at, pt)\n", "", "TestOF1a_")
m("OF-1 the verify version is left at 2", S,
  "\tVersion         = 3\n", "\tVersion         = 2\n", "TestOF1o_")
