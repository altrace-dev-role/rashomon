# FOLD-13: session.FoldSteps digests an intent under the caller's key (F5
# of the lane 1 review; D160). A typed line is short and low in entropy, so
# a plain hash of one is reversed by guessing the line: the fold hashes no
# words itself, and `rashomon learn fold` keys the digest under the store's
# own key or prints none. One break per rule; the kill row is the named
# test's.
F = "internal/graph/session/foldsteps.go"
V = "cmd/rashomon/learn_fold.go"
KEYED = "TestFold13_AnIntentsDigestIsTheCallersKeyedOne"
VERB = "TestFold13_TheVerbPrintsAKeyedDigestOrNone"
KEY = "TestFold13_TheVerbsKeyIsTheStoresOrNone"

m("FOLD-13 the fold hashes the words itself", F,
  "\t\tif digest != nil {\n\t\t\tin.Digest = digest(s.Text)\n\t\t}\n",
  "\t\tif digest != nil {\n\t\t\tin.Digest = graph.ContentDigest([]byte(s.Text))\n\t\t}\n", KEYED)
m("FOLD-13 with no digest the fold writes a plain hash", F,
  "\t\tif digest != nil {\n\t\t\tin.Digest = digest(s.Text)\n\t\t}\n",
  "\t\tif digest != nil {\n\t\t\tin.Digest = digest(s.Text)\n\t\t} else {\n\t\t\tin.Digest = graph.ContentDigest([]byte(s.Text))\n\t\t}\n", KEYED)
m("FOLD-13 the verb keys the digest under nothing", V,
  "\t\tdigest = func(w string) string { return intent.SaidDigest(k, w) }\n",
  "\t\tdigest = func(w string) string { return intent.SaidDigest(k[:0], w) }\n", VERB)
m("FOLD-13 the verb prints a digest where there is no key", V,
  "\tif k, ok := key(); ok {\n", "\tif k, ok := key(); ok || true {\n", VERB)
m("FOLD-13 the verb does not say why a root has no digest", V,
  "\tcase fr.Intents[0].Digest == \"\":\n", "\tcase false && fr.Intents[0].Digest == \"\":\n", VERB)
m("FOLD-13 the verb has a key on a machine with no store", V,
  "\tif err != nil {\n\t\treturn nil, false\n\t}\n\treturn st.Key(), true\n",
  "\tif err != nil {\n\t\treturn nil, true\n\t}\n\treturn st.Key(), true\n", KEY)
m("FOLD-13 the verb is not handed the store's key", "cmd/rashomon/learn.go",
  "\t\treturn learnFold(rest[0], foldKey, stdout)\n",
  "\t\treturn learnFold(rest[0], func() ([]byte, bool) { return nil, false }, stdout)\n", KEY)
