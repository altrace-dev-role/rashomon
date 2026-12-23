# The hook's read of its own settings entry (internal/settings/evententries.go):
# one event's entries, with the Document as the place every doubt goes. Each
# row breaks one doubt, or puts back the cost the read was written to drop.
m("HOTSET-1 the walk is never used", "internal/settings/evententries.go",
  "\tif json.Valid(data) {\n", "\tif false {\n", "TestEventEntries_AnotherEventCostsNoAllocation")
m("HOTSET-1 a file that is not JSON is walked", "internal/settings/evententries.go",
  "\tif json.Valid(data) {\n", "\tif len(data) > 0 {\n", "TestEventEntries_AgreeWithTheDocument")
m("HOTSET-1 a duplicate key is not seen", "internal/settings/evententries.go",
  "\t\t\tif bytes.Equal(s, name) {\n", "\t\t\tif false && bytes.Equal(s, name) {\n", "TestEventEntries_AgreeWithTheDocument")
m("HOTSET-1 an escaped key is read by its spelling", "internal/settings/evententries.go",
  "\t\tif c == '\\\\' || c >= 0x80 {\n", "\t\tif c >= 0x80 {\n", "TestEventEntries_AgreeWithTheDocument")
m("HOTSET-1 a key outside ASCII is read by its bytes", "internal/settings/evententries.go",
  "\t\tif c == '\\\\' || c >= 0x80 {\n", "\t\tif c == '\\\\' {\n", "TestEventEntries_AgreeWithTheDocument")
m("HOTSET-1 an event that is no array has no entries", "internal/settings/evententries.go",
  "\tif list[0] != '[' {\n\t\treturn nil, false\n", "\tif list[0] != '[' {\n\t\treturn nil, true\n", "TestEventEntries_AgreeWithTheDocument")
m("HOTSET-1 a hooks value that is no object has no entries", "internal/settings/evententries.go",
  "\tif obj[i] != '{' {\n\t\treturn nil, false\n", "\tif obj[i] != '{' {\n\t\treturn nil, true\n", "TestEventEntries_AgreeWithTheDocument")
m("HOTSET-1 an escaped quote ends a string", "internal/settings/evententries.go",
  "\t\tif b[i] == '\\\\' {\n\t\t\ti++\n\t\t}\n", "", "TestEventEntries_AgreeWithTheDocument")
m("HOTSET-1 a bracket inside a string counts", "internal/settings/evententries.go",
  "\t\t\tcase '\"':\n\t\t\t\ti = skipString(b, i)\n\t\t\t\tcontinue\n", "", "TestEventEntries_AgreeWithTheDocument")
m("HOTSET-1 a failed read has no entries and no error", "internal/settings/evententries.go",
  "\tdata, err := readSettings(path)\n\tif err != nil {\n\t\treturn nil, err\n", "\tdata, err := readSettings(path)\n\tif err != nil {\n\t\treturn nil, nil\n", "TestLoadHookEntries_ReadsAsLoadDoes")
m("HOTSET-1 an object of any size is held", "internal/settings/evententries.go",
  "\t\tif n == maxWalkedKeys || !plainKey(name) {\n", "\t\tif !plainKey(name) {\n", "TestEventEntries_AgreeWithTheDocument")
