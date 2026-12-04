# B10: a /clear arm left again (internal/store/clearlink.go). armClear makes
# a new arm with the filesystem's time and stamps an arm already there, the
# same side of the same session clearing again before its earlier arm aged
# out, with the call's now, so a resumed session's second /clear pairs. A
# visit still sweeps an arm past ClearKeep that nobody left again. Each break
# below undoes one of those promises, and the test named beside it fails
# under it.
L = "internal/store/clearlink.go"

# A zero time leaves the file's time as it was: the re-arm keeps the old
# arm's time, as opening it alone did.
m("B10 a re-armed arm keeps its old time", L,
  "\t\tif err := os.Chtimes(path, now, now); !errors.Is(err, fs.ErrNotExist) {\n",
  "\t\tif err := os.Chtimes(path, time.Time{}, time.Time{}); !errors.Is(err, fs.ErrNotExist) {\n",
  "TestMeetClear_ReArmRefreshesTheArm")

m("B10 a first arm is stamped with the call's now", L,
  "\t\tif err == nil {\n\t\t\treturn f.Close()\n\t\t}\n",
  "\t\tif err == nil {\n\t\t\tf.Close()\n\t\t\treturn os.Chtimes(path, now, now)\n\t\t}\n",
  "TestMeetClear_FirstArmTakesTheFilesystemTime")

m("B10 an arm past ClearKeep is never swept", L,
  "\t\tif age > ClearKeep {\n",
  "\t\tif age > ClearKeep && false {\n",
  "TestMeetClear_ReArmTouchesOnlyItsOwnArm")
