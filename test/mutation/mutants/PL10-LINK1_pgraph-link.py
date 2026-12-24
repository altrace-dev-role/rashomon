# PF-PL11 and PF-PL10: what the graph cannot follow a call past
# (pgraph/boundary.go), and the renames `pgraph link` keeps (pgraph/linkcodec.go,
# pgraph/cmd/pgraph/link.go). The tests are the pgraph module's own.
MODULE = "pgraph"

F = "pgraph/boundary.go"
T = "TestPL11_CallBoundaries"
m("PL10-LINK1 every call is a reflect boundary", F,
  "if t.Predicate == Calls && IsReflectCallTarget(t.Object) {", "if t.Predicate == Calls {", T)
m("PL10-LINK1 a file is a cgo boundary whatever it imports", F,
  "if err != nil || !importsC(f) {", "if err != nil || false && !importsC(f) {", T)

F = "pgraph/linkcodec.go"
T = "TestPL10_LinksCodecRoundTripAndRefusals"
m("PL10-LINK1 the decoder takes a link named twice", F,
  "if i > 0 && l == out[i-1] {", "if false && i > 0 && l == out[i-1] {", T)
m("PL10-LINK1 the encoder leaves links in the order given", F,
  "return linkLess(sorted[i], sorted[j])", "return false", T)

F = "pgraph/cmd/pgraph/link.go"
T = "TestPL10_PgraphLinkPersistsRenames"
m("PL10-LINK1 a link run drops the links of the runs before it", F,
  "pgraph.EncodeLinks(append(links, prior...))", "pgraph.EncodeLinks(append(links, prior[:0]...))", T)
m("PL10-LINK1 a symbol that kept its id is written as a link", F,
  "if p.From != p.To {", "if p.From != p.To || true {", T)
