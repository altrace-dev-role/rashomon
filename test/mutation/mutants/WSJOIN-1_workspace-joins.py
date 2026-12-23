# WSJOIN-1: the joins of a workspace's repositories (internal/graph/index,
# PLAN.md W-M6.3, B2). Two repositories meet at a contract or a table only
# under a scope .rashomon/workspace.json declares, never by a name; a joined
# end is never certain; two ends that only use a contract do not bring each
# other in; a contract nothing known provides is unresolved; joining twice
# changes nothing, and an end the sibling lost goes; a sibling whose index
# does not read, or is another repository's, is named; a workspace file that
# could join the wrong ends is refused. Each break below is one of those
# undone.
J = "internal/graph/index/join.go"
m("WSJOIN-1 a joined end is as sure as its own index has it", J,
  "const confJoin = 0.7", "const confJoin = 1.0", "TestBuild_JoinsATableUnderADeclaredDatabase")
m("WSJOIN-1 an end the sibling lost stays", J,
  "\t\t_, _, foreign := graph.SplitGlobal(e.Src)\n\t\treturn foreign || moved[e.Key()]\n", "\t\treturn moved[e.Key()]\n",
  "TestJoin_Twice")
m("WSJOIN-1 the node of an end the sibling lost stays", J,
  "return n.Kind == ForeignKind }", "return false && n.Kind == ForeignKind }", "TestJoin_Twice")
m("WSJOIN-1 a sibling hands on the ends it joined", J,
  "\t\tif _, _, foreign := graph.SplitGlobal(e.Src); foreign {\n\t\t\tcontinue\n\t\t}\n", "", "TestJoin_Twice")
m("WSJOIN-1 a sibling with no index is not named", J,
  "return \"it has no index; run rashomon graph index there\"", "return \"\"", "TestJoin_ASiblingNotReadIsNamed")
m("WSJOIN-1 another repository's index is the sibling's", J,
  "case j.w.known(h.Repo) != rid:", "case false && j.w.known(h.Repo) != rid:", "TestJoin_ASiblingNotReadIsNamed")
m("WSJOIN-1 this directory under another id is let be", J,
  "} else if filepath.Join(dir, filepath.FromSlash(r.Path)) == root {",
  "} else if false && filepath.Join(dir, filepath.FromSlash(r.Path)) == root {", "TestJoin_ARootUnderAnotherIDIsRefused")
m("WSJOIN-1 a route nothing serves is asserted", J,
  "\t\tn.Status = graph.Unresolved\n", "\t\tn.Status = graph.Asserted\n", "TestContract_NoExposerIsUnresolved")
m("WSJOIN-1 a route something serves is unresolved", J,
  "\t\tif j.met[m] {\n\t\t\tn.Status = graph.Asserted\n\t\t}\n", "", "TestContract_JoinIsNeverCertain")
m("WSJOIN-1 two subscribers bring each other in", J,
  "!ok || !j.mine[m] && !e.provides() {", "!ok {", "TestContract_Events")
m("WSJOIN-1 a repository is its own sibling", J,
  "\t\tif r.RID == self {\n\t\t\tcontinue\n\t\t}\n", "", "TestContract_ScopeJoin")
m("WSJOIN-1 a table no database is declared for joins", J,
  "\t\tif e.scope == \"\" {\n\t\t\tcontinue\n\t\t}\n", "", "TestBuild_JoinsATableUnderADeclaredDatabase")
m("WSJOIN-1 a node no end is left at stays", J,
  "\tj.s.Hold(func(n graph.Node) bool { return left[n.ID] }, func(graph.Edge) bool { return false })\n", "",
  "TestContract_JoinIsNeverCertain")
W = "internal/graph/index/workspace.go"
m("WSJOIN-1 an alias is not read", W,
  "\tif now, ok := w.Aliases[rid]; ok {\n\t\treturn now\n\t}\n", "", "TestJoin_AnAliasNamesARepository")
m("WSJOIN-1 any base is a component's", W,
  "if slices.Contains(sc.Bases, base) {", "if len(sc.Bases) > 0 {", "TestContract_ABaseBindsOnlyItsOwn")
m("WSJOIN-1 another schema is read", W,
  "if w.Schema != workspaceSchema {", "if false && w.Schema != workspaceSchema {", "TestReadWorkspace_Refuses")
m("WSJOIN-1 a repository is listed twice", W,
  "\t\tcase listed[r.RID]:\n", "\t\tcase false && listed[r.RID]:\n", "TestReadWorkspace_Refuses")
m("WSJOIN-1 a path goes anywhere", W,
  "\t\tcase !beside(r.Path):\n", "\t\tcase false && !beside(r.Path):\n", "TestReadWorkspace_Refuses")
m("WSJOIN-1 a component is in two places", W,
  "if kind == \"comp\" && len(sc.In) != 1 {", "if false && kind == \"comp\" && len(sc.In) != 1 {", "TestReadWorkspace_Refuses")
m("WSJOIN-1 a scope is in a repository not listed", W,
  "if !listed[p.Repo] {", "if false && !listed[p.Repo] {", "TestReadWorkspace_Refuses")
m("WSJOIN-1 one place is in two scopes", W,
  "claimed[key]; ok && had != id {", "claimed[key]; ok && false && had != id {", "TestReadWorkspace_Refuses")
m("WSJOIN-1 one base is two components'", W,
  "bases[b]; ok && had != id {", "bases[b]; ok && false && had != id {", "TestReadWorkspace_Refuses")
m("WSJOIN-1 a scope has any name", W,
  " || name == \"\" || strings.Contains(name, \":\")", " || name == \"\" && false", "TestReadWorkspace_Refuses")
m("WSJOIN-1 an origin names no repository", W,
  "baseline.NormalizeOrigin(r.Origin)", "baseline.NormalizeOrigin(\"\")", "TestReadWorkspace_Found")
m("WSJOIN-1 a workspace is looked for past the bound", W,
  "for range graph.MaxIndexDepth + 1 {", "for range graph.MaxIndexDepth + 2 {", "TestReadWorkspace_Found")
