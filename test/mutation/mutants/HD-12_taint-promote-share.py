# HD-12 (PF-HD12, PF-HD6; P09): a lesson is promoted one tier at a time, text a
# tool printed crosses no tier and enters no bundle until a person clears it,
# another machine's word that it is clear is not taken, the digest of a shared
# bundle is of the bytes written, and a pack's lesson is delivered as one. The
# kill row is the named test's.
P = "internal/learn/promote.go"
S = "internal/learn/share.go"
D = "internal/learn/ledger.go"
V = "internal/learn/deliver.go"
TAINT = "TestHD12_TaintedLessonCannotCrossTierBoundary"

m("HD-12 a tainted lesson is promoted uncleared", P,
  "\tif ls.IsTainted() && !scrubConfirmed {\n", "\tif false && ls.IsTainted() && !scrubConfirmed {\n", TAINT)
m("HD-12 a tainted lesson is shared", S,
  "\tif ls.IsTainted() {\n", "\tif false && ls.IsTainted() {\n", TAINT)
m("HD-12 a promotion skips a tier", P,
  "\tif to == \"\" || to != nextScope(from) {\n", "\tif to == \"\" || false && to != nextScope(from) {\n",
  "TestHD12_TierSkipRefused")
m("HD-12 an import keeps the claim that a text is clear", D,
  "TaintScrubbed: false})", "TaintScrubbed: ls.TaintScrubbed})", "TestHD12_ImportResetsTaintScrubbed")
m("HD-12 the digest is not of the bytes written", S,
  "\tb = append(b, '\\n')\n\treturn bundle, b, digestHex(b), nil\n",
  "\treturn bundle, append(b, '\\n'), digestHex(b), nil\n", "TestHD12_ShownBytesEqualWrittenBytes")
m("HD-12 a pack's lesson is delivered as local", V,
  "\tif ls.Source == SourcePack {\n", "\tif false && ls.Source == SourcePack {\n",
  "TestHD6_PackLessonDeliversWithPackKind")
