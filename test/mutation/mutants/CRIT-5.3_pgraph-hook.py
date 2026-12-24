# CRIT-5.3: pgraph's hook writes only where the person agreed and has not
# paused, ends with 0 whatever happens, and finds the project behind a long
# reply. The rows are judged by the pgraph module's own go test.
MODULE = "pgraph"
H = "pgraph/cmd/pgraph/hook.go"
R = "pgraph/cmd/pgraph/main.go"
ASK = "TestPW1b_TheHookAsksTheStoreFirst"
m("CRIT-5.3 the hook writes while paused", H,
  "pauseFile)); !errors.Is(err, fs.ErrNotExist) {\n", "pauseFile)); false && !errors.Is(err, fs.ErrNotExist) {\n", ASK)
m("CRIT-5.3 the hook writes with no consent", H,
  "consentFile))\n\treturn err == nil\n", "consentFile))\n\treturn err == nil || true\n", ASK)
m("CRIT-5.3 the hook looks for no store under XDG_STATE_HOME", H,
  "os.Getenv(\"XDG_STATE_HOME\"); v != \"\" {", "os.Getenv(\"XDG_STATE_HOME\"); false {", ASK)
m("CRIT-5.3 a panic ends the hook with 2", H,
  "\tif recover() != nil {\n", "\tif false {\n", "TestPW1b_APanicEndsTheHookWithZero")
m("CRIT-5.3 a hook's usage error ends it with 2", R,
  "\tif hookCall(args) {\n", "\tif hookCall(args) && len(args) == 2 {\n", "TestPW1b_TheHookWritesSilentlyAndAlwaysExitsZero")
m("CRIT-5.3 a long reply hides the project", H,
  "const maxPayload = 8 << 20\n", "const maxPayload = 1 << 20\n", "TestPW1b_AStopsLongReplyIsReadWhole")
