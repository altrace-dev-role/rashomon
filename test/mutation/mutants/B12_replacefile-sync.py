# B12 -- rootio.ReplaceFile syncs its temporary before the rename, as
# CreateFile and store.ReplaceFile do, so the index and a knowledge row file
# are the old file or the new one after a crash, never a part. A missing sync
# is seen through syncFile, the variable the test replaces: it records the
# file synced and can refuse the sync.
R = "internal/rootio/rootio.go"
m("B12 the temporary is renamed over name unsynced", R,
  "\tif err := syncFile(f); err != nil {\n", "\tif err := error(nil); err != nil {\n",
  "TestWS1_RF11_")
m("B12 a failed sync's file is renamed over name", R,
  "\tif err := syncFile(f); err != nil {\n", "\tif err := syncFile(f); false && err != nil {\n",
  "TestWS1_RF11_")
m("B12 a failed sync leaves its temporary file beside name", R,
  "\t\tr.Remove(tmp) //nolint:errcheck // best effort: the sync's error is the one to report\n", "",
  "TestWS1_RF11_")
