# Wave X-C L3: how many names an assignment assigns is part of a body. The test is
# the pgraph module's own.
MODULE = "pgraph"
m("W10C an assignment's sides are one run", "pgraph/link.go", "fmt.Sprintf(\" %v %d\", x.Tok, len(x.Lhs))", "fmt.Sprintf(\" %v\", x.Tok)",
  "TestPL10_FingerprintTellsWhatIsAssigned")
