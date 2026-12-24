# CRIT-2.3: a key is made once, where nothing is, and never replaced: what it
# signed or digested is under no other. One break per promise: a read of a
# store makes none, a link is refused, a key that does not read or is of
# another length is an error and is left, and the pause mark is read capped.
K = "internal/store/keyfile.go"
S = "internal/store/store.go"
m("CRIT-2.3 a read of a store with no key makes one", S,
  "\tkey, err := installKey(root).load()\n", "\tkey, err := installKey(root).loadOrCreate()\n", "TestCRIT23_OpenExistingNeverMakesAKey")
m("CRIT-2.3 a key is read through a link", K,
  "regfile.ReadNoLink(k.path, maxKeyFileBytes)", "regfile.ReadCapped(k.path, maxKeyFileBytes)", "TestCRIT23_AKeyIsNeverALink")
m("CRIT-2.3 a key that did not read is made again", K,
  "\t\tif !errors.Is(err, fs.ErrNotExist) {\n\t\t\treturn key, err\n", "\t\tif err == nil {\n\t\t\treturn key, err\n",
  "TestCRIT23_SecretKeyLeavesWhatItCannotRead")
m("CRIT-2.3 a key of another length is taken", K,
  "\t\tcase err == nil && len(key) == k.n:\n", "\t\tcase err == nil:\n", "TestCRIT23_SecretKeyLeavesWhatItCannotRead")
m("CRIT-2.3 the pause mark is read whatever its size", "internal/store/pause.go",
  "regfile.ReadCapped(filepath.Join(root, FileRecordingPaused), maxPauseBytes)",
  "regfile.ReadCapped(filepath.Join(root, FileRecordingPaused), maxPauseBytes<<20)", "TestCRIT23_APauseMarkerOverItsCapStillPauses")
