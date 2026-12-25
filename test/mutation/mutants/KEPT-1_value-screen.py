# KEPT-1: an episode row is checked for a secret value by value (O1 of the
# lane 1 review, fix "a"; Slice 2 item 3). AppendRow reads each string of
# the row by itself (screenValues), so the punctuation between two values is
# no part of either, and a word a person typed meets the check a note's
# words meet. The one value not read is the id the row opens with, in the
# miner's form (cutRowID). A row that is not one JSON value is checked as
# the line it is. One break per rule; the kill row is the named test's.
K = "internal/learn/kept.go"
VALUES = "TestKept_AppendRowChecksARowsValuesOneByOne"

m("KEPT-1 AppendRow checks a row as one line", K,
  "\t_, err := appendRow(root, project, name, row, screenValues)\n", "\t_, err := appendRow(root, project, name, row, screen)\n", VALUES)
m("KEPT-1 no word of a row is checked", K,
  "\t\tif secretshape.Secretish(w) {\n", "\t\tif false && secretshape.Secretish(w) {\n", VALUES)
m("KEPT-1 a row's strings are not read", K,
  "\t\tcase string:\n\t\t\twords = append(words, v)\n", "\t\tcase string:\n\t\t\t_ = v\n", VALUES)
m("KEPT-1 the row's own id is read as a value", K,
  "\tdec := json.NewDecoder(bytes.NewReader(cutRowID(row)))\n", "\tdec := json.NewDecoder(bytes.NewReader(row))\n", VALUES)
m("KEPT-1 an id longer than the miner's is cut", K,
  "\tif !ok || len(rest) <= rowIDLen || rest[rowIDLen] != '\"' {\n", "\tif !ok || len(rest) <= rowIDLen {\n", VALUES)
m("KEPT-1 an id of any letters is cut", K,
  "\t\tif (c < '0' || c > '9') && (c < 'a' || c > 'f') {\n", "\t\tif false && (c < '0' || c > '9') && (c < 'a' || c > 'f') {\n", VALUES)
m("KEPT-1 a line cut short is not checked", K,
  "\t\tif err != nil {\n\t\t\treturn screen(row)\n\t\t}\n", "\t\tif err != nil {\n\t\t\treturn nil\n\t\t}\n", VALUES)
m("KEPT-1 a second value after the first is not checked as a line", K,
  "\t\tif depth == 0 && dec.More() {\n", "\t\tif false && depth == 0 && dec.More() {\n", VALUES)
