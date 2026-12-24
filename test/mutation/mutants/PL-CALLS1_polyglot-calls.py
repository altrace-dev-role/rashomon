# PL-CALLS1: calls read across languages by the names a file binds. In
# Python a def nested in a def's body is a scope of its own, a name it does
# not bind is the one around it, and a call whose def says what it returns is
# followed at the lower value (pylite/closure.go). In TypeScript, JavaScript
# and Rust a call ends at the declaration the file's imports, its uses and
# the type around it lead to, uncertain, never at what a local hides, and
# never at the name being declared (treesit). A compiler's index has the last
# word on a file it describes (scip). A test's route is marked as one. Each
# break below is one of those undone.
C = "internal/graph/lang/pylite/closure.go"
SCOPE = "TestClosure_ANameIsReadInItsOwnScope"
m("PL-CALLS1 a nested def binds in the outer def's scope", C,
  "\t\tf.binds[k].lexScope = w.top()\n", "\t\tf.binds[k].lexScope = 0\n", SCOPE)
m("PL-CALLS1 a nested def's calls are read in the outer scope", C,
  "\t\tf.calls[k].lexScope = w.top()\n", "\t\tf.calls[k].lexScope = 0\n", SCOPE)
m("PL-CALLS1 a nested def's body never ends", C,
  "n > 0 && indent <= w.open[n-1].indent;", "n > 0 && false && indent <= w.open[n-1].indent;", SCOPE)
m("PL-CALLS1 a nonlocal name keeps its value", C,
  "if w.top() != 0 && firstWord(", "if false && w.top() != 0 && firstWord(", SCOPE)
m("PL-CALLS1 a name is looked for in the innermost def alone", C,
  "\t\tif at == 0 {\n\t\t\treturn k, false\n\t\t}\n", "\t\tif at == 0 || true {\n\t\t\treturn k, false\n\t\t}\n", SCOPE)
m("PL-CALLS1 defs nest without a cap", C,
  "if len(w.open) >= maxNestDepth {", "if false && len(w.open) >= maxNestDepth {", "TestClosure_DefsNestedTooFarAreRefused")
m("PL-CALLS1 an annotation is believed as a constructor is", C,
  "\treturn k, true, ok\n}\n", "\treturn k, false, ok\n}\n", "TestClosure_AnExtractedGuessIsAtOneHalf")
m("PL-CALLS1 the last of two defs says what both return", C,
  "ok && was.ann != d.ret {", "ok && false && was.ann != d.ret {", "TestClosure_OverloadsThatDisagreeGiveNoClass")
m("PL-CALLS1 a coroutine is the value it gives", "internal/graph/lang/pylite/scan.go",
  "if firstWord(strings.TrimSpace(lines[i])) != \"async\" {",
  "if true || firstWord(strings.TrimSpace(lines[i])) != \"async\" {", SCOPE)

K = "internal/graph/lang/treesit/calls.go"
m("PL-CALLS1 a call by name is certain", K, "const confCall = 0.7", "const confCall = 0.9", "TestCalls_AreUncertain")
m("PL-CALLS1 a function that calls itself is its own user", K,
  "if !ok || to.id == src || seen[", "if !ok || seen[", "TestCalls_TSDeclaresNothingItCalls")
m("PL-CALLS1 a local hides nothing", K,
  "c.until[l.name] = max(c.until[l.name], l.until)", "c.until[l.name] = 0 * max(c.until[l.name], l.until)",
  "TestCalls_ALocalIsNotTheModules")
m("PL-CALLS1 a local hides its name to the file's end", K,
  "c.until[l.name] = max(c.until[l.name], l.until)", "c.until[l.name] = max(len(c.t), l.until)",
  "TestCalls_ALocalIsNotTheModules")

T = "internal/graph/lang/treesit/ts_calls.go"
m("PL-CALLS1 a member declared is a call", T,
  "if recv == \"\" && !made && c.declaresTS(i, k) {", "if false && recv == \"\" && !made && c.declaresTS(i, k) {",
  "TestCalls_TSDeclaresNothingItCalls")
m("PL-CALLS1 an interface's members are calls", T,
  "\t\t\ti, types = c.t[i].pair, false\n", "\t\t\ttypes = false\n", "TestCalls_TSDeclaresNothingItCalls")
m("PL-CALLS1 a type's arguments hide the call", T,
  "if c.is(k, \"<\") && c.skip[k] > k && c.is(c.skip[k], \"(\") {", "if false && c.is(k, \"<\") && c.skip[k] > k && c.is(c.skip[k], \"(\") {",
  "TestCalls_TS")
m("PL-CALLS1 a chain's last name is called on its middle one", T,
  "if !c.isWord(i-2) || c.in(i-3, \".\", \"?.\") {", "if !c.isWord(i-2) || false && c.in(i-3, \".\", \"?.\") {",
  "TestCalls_AMethodOfAnotherValue")
m("PL-CALLS1 a module required and called gives nothing", T,
  "\t\t\tb.name = \"default\" // a module called is what it exports whole\n", "", "TestCalls_TS")
m("PL-CALLS1 a star export gives nothing", T,
  "\t\t\tif len(todo) < maxHops {\n", "\t\t\tif false && len(todo) < maxHops {\n", "TestCalls_TS")

R = "internal/graph/lang/treesit/rust_calls.go"
m("PL-CALLS1 a use's alias is not its name here", R,
  "\tif alias == \"\" {\n", "\tif alias == \"\" || true {\n", "TestCalls_Rust")
m("PL-CALLS1 a closure's commas part arguments", R,
  "\t\t\t\tc.skip[open[n]] = i + 1\n", "", "TestCalls_Rust")
m("PL-CALLS1 a macro's rules are code", R,
  "case c.is(i, \"macro_rules\") &&", "case false && c.is(i, \"macro_rules\") &&", "TestCalls_Rust")
m("PL-CALLS1 a method of any value is self's", R,
  "if !c.is(i-2, \"self\") || c.is(i-3, \".\") {", "if false && (!c.is(i-2, \"self\") || c.is(i-3, \".\")) {", "TestCalls_AMethodOfAnotherValue")
m("PL-CALLS1 a method called by its path states its arguments", R,
  "\tif s.kind == \"method\" {\n\t\tc.Argc = -1\n\t}\n", "", "TestCalls_Rust")
m("PL-CALLS1 a module written in a file does not see the file", R,
  "\t\t\t\ts.scope = outer(s.scope)\n", "", "TestCalls_Rust")

m("PL-CALLS1 a call by name stands beside the index's word", "internal/graph/lang/scip/prove.go",
  "case r.Edge.Pred == graph.Calls && told[r.Edge.Src]:", "case false && r.Edge.Pred == graph.Calls && told[r.Edge.Src]:",
  "TestExtract_AFileNewerThanTheIndex")

J = "internal/graph/lang/treesit/joins.go"
m("PL-CALLS1 a test's route is the program's", J,
  "\t\tif scope != \"\" && (", "\t\tif false && scope != \"\" && (", "TestContracts_ATestsRouteIsMarked")
m("PL-CALLS1 a test's route is as sure as any", J, "const confScoped = 0.3", "const confScoped = 0.7",
  "TestContracts_ATestsRouteIsMarked")
m("PL-CALLS1 the outermost directory says what a file is run for", J,
  "for k := len(dirs) - 1; k >= 0; k-- {", "for k := range dirs {", "TestRouteScope")
m("PL-CALLS1 every language says its calls are read", "internal/graph/lang/treesit/treesit.go",
  "if sp := specOf(r.Of); sp != nil && sp.calls != nil {", "if sp := specOf(r.Of); sp != nil {",
  "TestUses_CallsWhereTheyAreRead")
