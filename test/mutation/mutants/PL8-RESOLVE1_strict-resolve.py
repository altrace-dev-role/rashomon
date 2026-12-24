# PL8-RESOLVE1: the strict resolver (PF-PL8). A name is one symbol of one
# vouched sync, by its narrowest spelling, or it is refused with every symbol
# it may be. No row drops the check that the symbols file is the one the walk
# file names: it is readSymbols', which ReadSnapshot shares.
R = "internal/platform/resolve_id.go"

m("PL8-RESOLVE1 a name of two symbols takes the first", R,
  "\t\tif len(found) == 1 {\n", "\t\tif len(found) >= 1 {\n", "TestResolve_StrictAndRefusesAllCandidates")
m("PL8-RESOLVE1 a refusal gives ten candidates", R,
  "&NameRefused{Name: name, Candidates: near}", "&NameRefused{Name: name, Candidates: near[:min(len(near), 10)]}",
  "TestResolve_StrictAndRefusesAllCandidates")
m("PL8-RESOLVE1 the message names ten candidates", R,
  'strings.Join(e.Candidates, ", ")', 'strings.Join(e.Candidates[:min(len(e.Candidates), 10)], ", ")',
  "TestResolve_StrictAndRefusesAllCandidates")
m("PL8-RESOLVE1 the widest spelling decides", R,
  "\tfor _, found := range hits {\n", "\tfor i := range hits {\n\t\tfound := hits[spellings-1-i]\n",
  "TestResolve_StrictAndRefusesAllCandidates")
m("PL8-RESOLVE1 a method resolves without its type", R,
  '\t\t\tif s != "" && s == name {\n', '\t\t\tif s != "" && (s == name || strings.HasSuffix(s, "."+name)) {\n',
  "TestResolve_StrictAndRefusesAllCandidates")
m("PL8-RESOLVE1 the digests are not checked against the walk file", R,
  "\t\tif dg.sum != v.digests {\n", "\t\tif false && dg.sum != v.digests {\n", "TestResolve_ReadsOneSyncOnly")
m("PL8-RESOLVE1 a sync with no symbols file is not told to sync", R,
  '\tif !v.on || v.symbols == "" {\n', "\tif !v.on {\n", "TestResolve_ReadsOneSyncOnly")
