# PL-3 at cha@v2: an interface's method taken as a value (x.M with no call, or
# the method expression I.M) is dispatch that the function writing the value
# owns. The compiler makes the interface call in a wrapper it writes, reached
# through a func value, and who calls a func value is CHA's
# every-function-of-that-signature answer, which this tier does not publish.
# cha@v1 let that answer through: it credited every function calling a func
# value of the wrapper's signature. The repository's own index.provenOnly
# (extract: lang.Resolver.Extract) was the first such value in scanned code,
# and the extractor and its oracle disagreed on it from dc229e03 until this.
# The rows run in the pgraph module, whose tests `go test ./...` from the root
# never enters.
MODULE = "pgraph"
F = "pgraph/cha.go"
T = "TestPL3_AMethodTakenAsAValueIsItsWritersDispatch"
m("PL-3v2 a method value's dispatch goes to whoever calls a func value of its signature", F,
  "\tif valueWrapper(fn) {\n\t\tfor _, w := range c.writers(fn) {",
  "\tif false && valueWrapper(fn) {\n\t\tfor _, w := range c.writers(fn) {", T)
m("PL-3v2 a method expression's thunk is not a method taken as a value", F,
  "return strings.HasPrefix(fn.Synthetic, \"thunk for \") || strings.HasPrefix(fn.Synthetic, \"bound method wrapper for \")",
  "return strings.HasPrefix(fn.Synthetic, \"bound method wrapper for \")", T)
m("PL-3v2 a bound method is not a method taken as a value", F,
  "return strings.HasPrefix(fn.Synthetic, \"thunk for \") || strings.HasPrefix(fn.Synthetic, \"bound method wrapper for \")",
  "return strings.HasPrefix(fn.Synthetic, \"thunk for \")", T)
m("PL-3v2 a writer is found only where the value is a call's operand", F,
  "\t\t\t\t\tops = in.Operands(ops[:0])\n",
  "\t\t\t\t\tif _, call := in.(ssa.CallInstruction); !call {\n\t\t\t\t\t\tcontinue\n\t\t\t\t\t}\n\t\t\t\t\tops = in.Operands(ops[:0])\n", T)
m("PL-3v2 the rules changed and their version did not", F,
  "const CHAVersion = \"v2\"", "const CHAVersion = \"v1\"",
  "TestPL3_FactsAreAlgorithmicNeverProven")
