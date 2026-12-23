# CONTRACT-1: an event or a route is a hub of the brief as a table is. The
# index's workspace join already met a publisher and a subscriber, a server
# and a caller, of two repositories at one contract node, and `graph impact`
# read them; the brief never said them, because the traversal walked neither
# publishes nor subscribes, a contract was never outside, a record on one
# reached none of its ends, no line was keyed on one and the slot had no
# sentence for one. Each row breaks one of those and is killed by the test
# that reads it; TestCONTRACT1_TheJoinedBrief reads the whole road over a
# joined workspace.
E = "internal/graph/engine/"
S = "internal/steer/render/slot/"
C = S + "graph_contract.go"
ENDS = "\treturn []graph.Pred{graph.Exposes, graph.Publishes, graph.Consumes, graph.Subscribes}\n"

m("CONTRACT-1 the traversal does not walk publishes", E + "traverse.go",
  "graph.Exposes, graph.Consumes, graph.Publishes, graph.Subscribes,", "graph.Exposes, graph.Consumes, graph.Subscribes,",
  "TestCONTRACT1_TheTraversal")
m("CONTRACT-1 the traversal does not walk subscribes", E + "traverse.go",
  "graph.Exposes, graph.Consumes, graph.Publishes, graph.Subscribes,", "graph.Exposes, graph.Consumes, graph.Publishes,",
  "TestCONTRACT1_TheTraversal")
m("CONTRACT-1 a contract is never outside", E + "reach.go",
  "\t\tcase isContract(id):", "\t\tcase false && isContract(id):", "TestCONTRACT1_AContractIsOutside")
for pred in ("Exposes", "Publishes", "Consumes", "Subscribes"):
    less = ENDS.replace("graph." + pred + ", ", "").replace(", graph." + pred + "}", "}")
    m("CONTRACT-1 an end joined by " + pred.lower() + " is no end", E + "contract.go", ENDS, less, "TestCONTRACT1_AContractIsOutside")
m("CONTRACT-1 a record on a contract reaches none of its ends", E + "rank.go",
  "append(contractEnds(), graph.Reads, graph.Writes)...", "graph.Reads, graph.Writes", "TestCONTRACT1_ARecordOnAContract")
m("CONTRACT-1 a record on a contract reaches its ends and a table's none", E + "rank.go",
  "append(contractEnds(), graph.Reads, graph.Writes)...", "contractEnds()...", "TestCONTRACT1_ARecordOnAContract")
m("CONTRACT-1 a contract takes no line", E + "select.go",
  "\t\treturn c.ID, contractLine(c.ID)", "\t\treturn c.ID, false", "TestCONTRACT1_AContractTakes")
m("CONTRACT-1 a contract of any kind takes a line", E + "select.go",
  "\t\treturn c.ID, contractLine(c.ID)", "\t\treturn c.ID, true", "TestCONTRACT1_AContractTakes")
m("CONTRACT-1 a contract's line is a file's", E + "facts.go",
  "\tif isContract(l.Key) {", "\tif false && isContract(l.Key) {", "TestCONTRACT1_ALineNamesItsEnds")
m("CONTRACT-1 a publisher is listed as a user", E + "contract.go",
  "return p == graph.Exposes || p == graph.Publishes", "return p == graph.Exposes", "TestCONTRACT1_ALineNamesItsEnds")
m("CONTRACT-1 a server is listed as a user", E + "contract.go",
  "return p == graph.Exposes || p == graph.Publishes", "return p == graph.Publishes", "TestCONTRACT1_ALineNamesItsEnds")
m("CONTRACT-1 a contract's line drops the records that apply", E + "contract.go",
  "\t\tf.Lessons = appendKnowledge(f.Lessons, byID[m].Knowledge)", "\t\t_ = m", "TestCONTRACT1_ALineNamesItsEnds")
m("CONTRACT-1 a contract's line is named by its whole id", E + "contract.go",
  "\tname, _ := nodeName(l.Key, \"\")", "\tname := string(l.Key)", "TestCONTRACT1_ALineNamesItsEnds")
m("CONTRACT-1 the joined brief loses the other repository's end", E + "contract.go",
  "\t\t\tf.Users = appendIdent(f.Users, user(e.Src))", "\t\t\tf.Users = appendIdent(f.Users, qualified(e.Src))", "TestCONTRACT1_TheJoinedBrief")

# The order a hub's line names its ends in, a table's as a contract's: the
# line says the first few, so the order decides which are said.
N = E + "endpoints.go"
ORDER = "TestEndpoints_Order"
HUBS = "TestEndpoints_BothHubsTakeTheOrder"
m("CONTRACT-1 a test is named before the code", N,
  "\treturn append(byRepoInTurn(code), byRepoInTurn(tests)...)\n", "\treturn append(byRepoInTurn(tests), byRepoInTurn(code)...)\n", ORDER)
m("CONTRACT-1 a repository's name marks a test", N,
  "strings.Cut(s, \"#\"); ok {", "strings.Cut(s, \"#\"); false && ok {", ORDER)
m("CONTRACT-1 the repositories come as the graph gives them", N,
  "\tslices.Sort(repos)\n", "\tslices.Sort(repos[:0])\n", ORDER)
m("CONTRACT-1 this repository's ends come first", N,
  "\tgroups = append(groups, local)\n", "\tgroups = append([][]slot.Ident{local}, groups...)\n", ORDER)
for a, b, end in (("f.Providers", "f.Users", "providers"), ("f.Users", "f.Providers", "users")):
    m("CONTRACT-1 a contract's " + end + " keep the graph's order", E + "contract.go",
      "\tf.Providers, f.Users = orderEndpoints(f.Providers), orderEndpoints(f.Users)\n", "\t" + b + " = orderEndpoints(" + b + ")\n", HUBS)
for a, b, end in (("f.Writers", "f.Readers", "writers"), ("f.Readers", "f.Writers", "readers")):
    m("CONTRACT-1 a table's " + end + " keep the graph's order", E + "facts.go",
      "\tf.Writers, f.Readers = orderEndpoints(f.Writers), orderEndpoints(f.Readers)\n", "\t" + b + " = orderEndpoints(" + b + ")\n", HUBS)

m("CONTRACT-1 a line of any contract kind binds", C,
  "func ContractKind(kind string) bool { return kind == ContractEvent || kind == ContractHTTP }",
  "func ContractKind(kind string) bool { return true }", "TestCONTRACT1_BindLeavesOut")
for what, old in (("the secret screens", "\tif err := screened(\"contract name\", s); err != nil {"),
                  ("the host screen", "\tif err := RefuseHosts(s); err != nil {\n\t\treturn err\n\t}\n\tif urlSchemeRE"),
                  ("the URL scheme screen", "\tif urlSchemeRE.get().MatchString(s) {\n\t\treturn errors.New(\"slot: contract name"),
                  ("the banned words", "\tif w, ok := firstWordOf(s, approvedBanned); ok {\n\t\treturn fmt.Errorf(\"slot: contract name")):
    new = old.replace("; err != nil {", "; false && err != nil {", 1) if "err != nil" in old else old.replace("\tif ", "\tif false && ", 1)
    if "; ok {" in old:
        new = old.replace("; ok {", "; false && ok {", 1)
    m("CONTRACT-1 a contract's name skips " + what, C, old, new, "TestCONTRACT1_ANameIsScreened")
m("CONTRACT-1 a contract's name has twice the cap", C, "[A-Za-z0-9_./:{}*-]{0,127}$", "[A-Za-z0-9_./:{}*-]{0,255}$", "TestCONTRACT1_ANameIsScreened")
m("CONTRACT-1 a contract's name may hold a space anywhere", C, "[A-Za-z0-9_./:{}*-]{0,127}$", "[A-Za-z0-9_ ./:{}*-]{0,127}$", "TestCONTRACT1_ANameIsScreened")
m("CONTRACT-1 a route renders in the graph's form", C,
  "\tif c.Kind == ContractHTTP {\n\t\thead = noun", "\tif false && c.Kind == ContractHTTP {\n\t\thead = noun", "TestCONTRACT1_ALineNamesBothEnds")
m("CONTRACT-1 an event's topic renders as a route", C,
  "\tif c.Kind == ContractHTTP {\n\t\thead = noun", "\tif true || c.Kind == ContractHTTP {\n\t\thead = noun", "TestCONTRACT1_ALineNamesBothEnds")
m("CONTRACT-1 a path-shaped name of this repository is refused", C,
  "\treturn Path(i).Validate()\n}\n\nfunc (f ContractFact) validate", "\treturn i.Validate()\n}\n\nfunc (f ContractFact) validate", "TestCONTRACT1_ALineNamesBothEnds")
m("CONTRACT-1 another repository's end is read as a path", C,
  "; ok || i.Validate() == nil {", "; false && (ok || i.Validate() == nil) {", "TestCONTRACT1_ALineNamesBothEnds")
m("CONTRACT-1 bind takes a kind outside the two", C,
  "\tc, m := *l.contract, l.more\n\tif !ContractKind(c.Kind) {", "\tc, m := *l.contract, l.more\n\tif false && !ContractKind(c.Kind) {", "TestCONTRACT1_BindLeavesOut")
m("CONTRACT-1 bind takes a name its check refuses", C,
  "\tif err := c.Name.Validate(); err != nil {\n\t\treturn nil, err", "\tif err := c.Name.Validate(); false && err != nil {\n\t\treturn nil, err", "TestCONTRACT1_ANameIsScreened")
m("CONTRACT-1 bind counts the users left out as providers", C,
  "\tc.Users, m.Readers = keptNames(c.Users, m.Readers,", "\tc.Users, m.Writers = keptNames(c.Users, m.Writers,", "TestCONTRACT1_BindLeavesOut")
m("CONTRACT-1 bind lists every provider", C,
  "keptNames(c.Providers, m.Writers, maxLineIdents, Ident.validateEnd)", "keptNames(c.Providers, m.Writers, maxLineIdents+9, Ident.validateEnd)", "TestCONTRACT1_BindLeavesOut")
m("CONTRACT-1 bind keeps a record id its check refuses", C,
  "\tc.Lessons, m.Lessons = keptIDs(c.Lessons, m.Lessons)\n", "", "TestCONTRACT1_BindLeavesOut")
m("CONTRACT-1 an unbound line's users are not checked", C,
  "slices.Concat(f.Providers, f.Users) {", "slices.Concat(f.Providers) {", "TestCONTRACT1_BindLeavesOut")
m("CONTRACT-1 an unbound line's providers are not checked", C,
  "slices.Concat(f.Providers, f.Users) {", "slices.Concat(f.Users) {", "TestCONTRACT1_BindLeavesOut")
m("CONTRACT-1 an unbound line's records are not checked", C,
  "\t\t}\n\t}\n\treturn validIDs(f.Lessons)\n}", "\t\t}\n\t}\n\treturn nil\n}", "TestCONTRACT1_BindLeavesOut")
m("CONTRACT-1 an unbound line's name is not checked", C,
  "\tif err := f.Name.Validate(); err != nil {\n\t\treturn err", "\tif err := f.Name.Validate(); false && err != nil {\n\t\treturn err", "TestCONTRACT1_ANameIsScreened")
m("CONTRACT-1 the record form counts no provider", C, "out.more.Writers += len(c.Providers)", "out.more.Writers += 0", "TestCONTRACT1_TheRecordForm")
m("CONTRACT-1 the record form counts no user", C, "out.more.Readers += len(c.Users)", "out.more.Readers += 0", "TestCONTRACT1_TheRecordForm")
m("CONTRACT-1 the record form keeps the contract's name", C,
  "out.contract = &ContractFact{Kind: c.Kind, Lessons:", "out.contract = &ContractFact{Kind: c.Kind, Name: c.Name, Lessons:", "TestCONTRACT1_TheRecordForm")
m("CONTRACT-1 the record form drops its lessons", C,
  "Lessons: slices.Clone(c.Lessons)}", "Lessons: nil}", "TestCONTRACT1_TheRecordForm")
m("CONTRACT-1 a record form may hold the contract's name", C,
  "\tif f.Name != \"\" || len(f.Providers)+len(f.Users) > 0 {", "\tif len(f.Providers)+len(f.Users) > 0 {", "TestCONTRACT1_TheRecordForm")
m("CONTRACT-1 a record form may hold an end's name", C,
  "\tif f.Name != \"\" || len(f.Providers)+len(f.Users) > 0 {", "\tif f.Name != \"\" {", "TestCONTRACT1_TheRecordForm")
m("CONTRACT-1 a record form may hold a provider's name", C,
  "\tif f.Name != \"\" || len(f.Providers)+len(f.Users) > 0 {", "\tif f.Name != \"\" || len(f.Users) > 0 {", "TestCONTRACT1_TheRecordForm")
m("CONTRACT-1 a record form needs no kind", C,
  "\t\treturn errors.New(\"slot: keyed graph line holds a contract's name or a name\")\n\t}\n\tif !ContractKind(f.Kind) {",
  "\t\treturn errors.New(\"slot: keyed graph line holds a contract's name or a name\")\n\t}\n\tif false && !ContractKind(f.Kind) {", "TestCONTRACT1_TheRecordForm")
m("CONTRACT-1 a record form's lessons are not checked", C,
  "\t\treturn errors.New(\"slot: contract line has a kind outside event and http\")\n\t}\n\treturn validIDs(f.Lessons)\n}\n\n// contractWords",
  "\t\treturn errors.New(\"slot: contract line has a kind outside event and http\")\n\t}\n\treturn nil\n}\n\n// contractWords", "TestCONTRACT1_TheRecordForm")
m("CONTRACT-1 an event is worded as a route", C, "\tif kind == ContractHTTP {\n\t\treturn \"route\"", "\tif kind != ContractHTTP {\n\t\treturn \"route\"", "TestCONTRACT1_ALineNamesBothEnds")
m("CONTRACT-1 the record form prints the name", C, "\tif l.keyed {\n\t\thead = onRecord", "\tif false && l.keyed {\n\t\thead = onRecord", "TestCONTRACT1_TheRecordForm")
m("CONTRACT-1 an event's subscribers ride under the publishers' verb", C,
  "\"is subscribed to by\", \"subscribers\"", "\"is published by\", \"subscribers\"", "TestCONTRACT1_ALineNamesBothEnds")
m("CONTRACT-1 a route's consumers ride under the providers' verb", C,
  "\"is consumed by\", \"consumers\"", "\"is exposed by\", \"consumers\"", "TestCONTRACT1_ALineNamesBothEnds")
m("CONTRACT-1 the users listed are the providers", C,
  "phrase(used, userTexts(c.Users), m.Readers, users)", "phrase(used, userTexts(c.Providers), m.Readers, users)", "TestCONTRACT1_ALineNamesBothEnds")
m("CONTRACT-1 the providers left out are the users' count", C,
  "phrase(provided, userTexts(c.Providers), m.Writers, providers)", "phrase(provided, userTexts(c.Providers), m.Readers, providers)", "TestCONTRACT1_BindLeavesOut")

m("CONTRACT-1 a contract line has no kind", S + "graph.go",
  "\tcase l.contract != nil:\n\t\treturn KindContract", "\tcase false && l.contract != nil:\n\t\treturn KindContract", "TestCONTRACT1_ALineNamesBothEnds")
m("CONTRACT-1 a contract line lists nothing", S + "graph.go",
  "l.table != nil || l.contract != nil || l.know != nil", "l.table != nil || l.know != nil", "TestCONTRACT1_ALineNamesBothEnds")
m("CONTRACT-1 a contract beside another fact is one fact", S + "graph.go",
  "l.table != nil, l.contract != nil, l.know != nil,", "l.table != nil, l.know != nil,", "TestCONTRACT1_BindLeavesOut")
m("CONTRACT-1 an unbound contract line is never checked", S + "graph.go",
  "\tcase l.contract != nil:\n\t\treturn l.contract.validate()", "\tcase false && l.contract != nil:\n\t\treturn l.contract.validate()", "TestCONTRACT1_ANameIsScreened")
m("CONTRACT-1 a contract line renders as none", S + "graph_text.go",
  "\tcase l.contract != nil:\n\t\treturn l.contractText()", "\tcase false && l.contract != nil:\n\t\treturn l.contractText()", "TestCONTRACT1_ALineNamesBothEnds")
m("CONTRACT-1 a contract line has no record form", S + "graph_record.go",
  "\tcase l.contract != nil:\n\t\tout.more = m\n\t\treturn l.recordContract(out)", "\tcase false && l.contract != nil:\n\t\tout.more = m\n\t\treturn l.recordContract(out)", "TestCONTRACT1_TheRecordForm")
m("CONTRACT-1 the record form loses the counts bind left", S + "graph_record.go",
  "\tcase l.contract != nil:\n\t\tout.more = m\n\t\treturn l.recordContract(out)", "\tcase l.contract != nil:\n\t\treturn l.recordContract(out)", "TestCONTRACT1_BindLeavesOut")
m("CONTRACT-1 a contract's record form is never checked", S + "graph_record.go",
  "\tcase l.contract != nil:\n\t\treturn l.contract.validateRecord()", "\tcase false && l.contract != nil:\n\t\treturn l.contract.validateRecord()", "TestCONTRACT1_TheRecordForm")

m("CONTRACT-1 the steer line records a contract as a knowledge line", "internal/steer/slots_graph.go",
  "\tcase l.Kind() == slot.KindContract:", "\tcase false && l.Kind() == slot.KindContract:", "TestCONTRACT1_TheSteerLine")
m("CONTRACT-1 the steer line swaps a contract's ends", "internal/steer/slots_graph.go",
  "identStrings(c.Providers), identStrings(c.Users), idStrings(c.Lessons)", "identStrings(c.Users), identStrings(c.Providers), idStrings(c.Lessons)", "TestCONTRACT1_TheSteerLine")
m("CONTRACT-1 a stored line drops its contract", "cmd/rashomon/graph_unitbrief.go",
  "\tif f, ok := l.Slot.Contract(); ok {", "\tif f, ok := l.Slot.Contract(); false && ok {", "TestCONTRACT1_AStoredLine")
m("CONTRACT-1 a stored contract builds no line", "cmd/rashomon/graph_unitbrief.go",
  "\tif l.Contract != nil {\n\t\tout, n = slot.NewContractLine(*l.Contract), n+1", "\tif false && l.Contract != nil {\n\t\tout, n = slot.NewContractLine(*l.Contract), n+1", "TestCONTRACT1_AStoredLine")
