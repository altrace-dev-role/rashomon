# ENT-STUDIO1: the studio's page tests read the document a browser wrote, and
# not how the browser left. Chrome 159 on macOS wrote every page whole and then
# exited 2 when its teardown watchdog expired, which turned ten tests red on a
# page that had rendered. domOf reads a whole document whatever the exit, and
# refuses one cut short whatever the exit; TestDomOf_ holds both halves, with
# no browser, so the rows are judged on any machine.
MODULE = "enterprise"
F = "enterprise/studio/page_test.go"
T = "TestDomOf_"
m("ENT-STUDIO1 a whole document is refused when the browser left with an error", F,
  "\tif err != nil && !whole {", "\tif err != nil {", T)
m("ENT-STUDIO1 a document cut short is read when the browser left with an error", F,
  "\tif err != nil && !whole {", "\tif false && err != nil && !whole {", T)
m("ENT-STUDIO1 a document cut short is read after a clean exit", F,
  "\tif !whole {\n\t\treturn \"\", errors.New(", "\tif false && !whole {\n\t\treturn \"\", errors.New(", T)
m("ENT-STUDIO1 a document is whole wherever it stops", F,
  "whole := strings.HasSuffix(strings.TrimSpace(string(out)), \"</html>\")",
  "whole := strings.Contains(string(out), \"<html>\")", T)
