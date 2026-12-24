# CRIT-6: a trust adds what it asked about to the bindings as they are once
# it is answered, under the verbs' lock, so an untrust made while it waited
# holds.
S = "cmd/rashomon/spec.go"
K = "cmd/rashomon/knowtrust.go"
m("CRIT-6 a spec trust writes what it read before it asked", S,
  "\tif err := changeSpecTrust(root, func(b *spec.Bindings) bool {\n",
  "\tif err := changeSpecTrust(root, func(now *spec.Bindings) bool {\n\t\tdefer func() { *now = *b }()\n",
  "TestCRIT6_ATrustKeepsWhatWasUntrustedMeanwhile")
m("CRIT-6 a knowledge trust writes what it read before it asked", K,
  "\tif err := changeKnowTrust(v.st.Root(), func(b *hook.KnowBindings) bool {\n",
  "\tif err := changeKnowTrust(v.st.Root(), func(cur *hook.KnowBindings) bool {\n\t\tb := v.b\n\t\tdefer func() { *cur = *b }()\n",
  "TestCRIT6_AKnowledgeTrustKeepsWhatWasUntrustedMeanwhile")
m("CRIT-6 a spec trust takes no lock", S,
  "\trelease, err := store.LockSettings(storeRoot)\n", "\trelease, err := func() {}, error(nil)\n\t_ = store.LockSettings\n",
  "TestCRIT6_ATrustWaitsForTheVerbsLock")
