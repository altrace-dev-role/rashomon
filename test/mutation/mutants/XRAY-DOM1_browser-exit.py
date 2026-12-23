# XRAY-DOM1: the X-Ray and graph page tests read the document a browser wrote,
# and not how the browser left (ENT-STUDIO1 is the same rule for the studio's
# pages, in the enterprise module). Chrome 159 on macOS wrote every page whole
# and then exited 2 when its teardown watchdog expired, which turned twelve
# tests of internal/xray red on pages that had rendered. domOf reads a whole
# document whatever the exit and refuses one cut short whatever the exit;
# TestDomOf_ holds both halves with no browser.
F = "internal/xray/gad_test.go"
T = "TestDomOf_"
m("XRAY-DOM1 a whole document is refused when the browser left with an error", F,
  "\tif err != nil && !whole {", "\tif err != nil {", T)
m("XRAY-DOM1 a document cut short is read when the browser left with an error", F,
  "\tif err != nil && !whole {", "\tif false && err != nil && !whole {", T)
m("XRAY-DOM1 a document cut short is read after a clean exit", F,
  "\tif !whole {\n\t\treturn \"\", errors.New(", "\tif false && !whole {\n\t\treturn \"\", errors.New(", T)
m("XRAY-DOM1 a document is whole wherever it stops", F,
  "whole := strings.HasSuffix(strings.TrimSpace(string(out)), \"</html>\")",
  "whole := strings.Contains(string(out), \"<html>\")", T)
