m("H-15 forget deletes without a gap record", "internal/store/gaps.go", "\tg.RemovedRecords = removedRec + removedSpill\n\tif err := s.AppendGap(g); err != nil {\n\t\treturn nil, err\n\t}\n", "\tg.RemovedRecords = removedRec + removedSpill\n", "TestH15_ForgetLeavesAGap")
m("H-15 eviction deletes without a gap record", "internal/store/evict.go", "\t\tif err := appendHealed(gf, line, true); err != nil {", "\t\tif err := appendHealed(gf, line[:0], true); err != nil {", "TestH15_SizeCap")
m("H-15 eviction does not count the executions it removed", "internal/store/evict.go",
  "g.RemovedRecords = len(run.Declarations) + len(run.Executions) + len(run.Terminals)\n",
  "g.RemovedRecords = len(run.Declarations) + len(run.Terminals)\n", "TestH15_SizeCap")
m("H-15 forget --before behaves like --since", "cmd/rashomon/forget.go",
  "\t\t\tif flag == \"--since\" {\n\t\t\t\tfrom = &t\n\t\t\t} else {\n\t\t\t\tto = &t\n\t\t\t}", "\t\t\tfrom = &t",
  "TestH15_Forget")
m("H-15 forget takes both windows and resolves them itself", "cmd/rashomon/forget.go",
  "\tcase from != nil && to != nil:\n\t\treturn errors.New(\"--since and --before name opposite ends of the store's timeline; pass one or the other\")\n",
  "", "TestH15_ForgetRefusesBothWindows")
m("H-15 executions are not part of forget's doomed plan", "internal/store/gaps.go",
  "\t\tvar h lineHead\n\t\tif json.Unmarshal(line, &h) != nil {\n\t\t\tcontinue\n\t\t}",
  "\t\tvar h lineHead\n\t\tif json.Unmarshal(line, &h) != nil || bytes.Contains(line, []byte(`\"type\":\"execution\"`)) {\n\t\t\tcontinue\n\t\t}",
  "TestH15_ForgetTakesTheExecutionWithThePair")
IMPORTS["H-15 executions are not part of forget's doomed plan"] = ("internal/store/gaps.go", '\t"encoding/json"\n', '\t"bytes"\n\t"encoding/json"\n')
m("H-15 forget --before writes no gap record", "internal/store/gaps.go",
  "\tg.RemovedRecords = removedRec + removedSpill\n\tif err := s.AppendGap(g); err != nil {\n\t\treturn nil, err\n\t}",
  "\tg.RemovedRecords = removedRec + removedSpill\n\tif !w.openBelow() {\n\t\tif err := s.AppendGap(g); err != nil {\n\t\t\treturn nil, err\n\t\t}\n\t}",
  "TestH15_Forget")
m("H-15 the gap's open end is closed by the bound nobody named", "internal/store/gaps.go",
  "\tif w.openBelow() {\n\t\tfrom = earliest\n\t}", "", "TestH15_ForgetBeforeLeavesAGap")
# A record with no tool_use_id belongs to no call: grouped by its empty id,
# one such record in the window took every other one in the run with it,
# past the bound the gap names.
m("H-15 a window forget dooms the empty tool_use_id", "internal/store/gaps.go",
  "\t\tinWindow = true\n\t\tif h.ToolUseID != \"\" {",
  "\t\tinWindow = true\n\t\tif h.ToolUseID != \"\" || true {",
  "TestForgetWindowRemovesRecordsWithoutAnIDByTheirOwnInstant|TestForgetWindowGroupsCallsAndNotRecordsWithoutAnID")
m("H-15 a window forget keeps every record with no tool_use_id", "internal/store/gaps.go",
  "!(h.ToolUseID == \"\" && w.holds(h.RecordedAtMS))",
  "!(h.ToolUseID == \"\" && w.holds(h.RecordedAtMS) && false)",
  "TestForgetWindowRemovesRecordsWithoutAnIDByTheirOwnInstant|TestForgetWindowGroupsCallsAndNotRecordsWithoutAnID")
m("H-15 a host forget dooms the empty tool_use_id", "internal/store/gaps.go",
  "\t\tnamed = true\n\t\tif h.ToolUseID != \"\" {",
  "\t\tnamed = true\n\t\tif h.ToolUseID != \"\" || true {",
  "TestForgetHostRemovesADeclarationWithoutAnIDAlone")
m("H-15 a host forget keeps a declaration with no tool_use_id that named the host", "internal/store/gaps.go",
  "!(h.ToolUseID == \"\" && h.Type == TypeDeclaration && namesHost(h, name))",
  "!(h.ToolUseID == \"\" && h.Type == TypeDeclaration && namesHost(h, name) && false)",
  "TestForgetHostRemovesADeclarationWithoutAnIDAlone")
