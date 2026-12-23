# KEEP-1: directive.Read returns what ReadAt reads (Slice 1 of the lane 1
# sprint: Read was a stub that returned none, so the briefing said nothing).
m("KEEP-1 Read returns no directive", "internal/directive/directive.go",
  "\tr, err := ReadAt(transcriptPath, capBytes)\n\treturn r.Directives, err\n",
  "\tr, err := ReadAt(transcriptPath, capBytes)\n\t_ = r\n\treturn nil, err\n",
  "TestKEEP1_ReadIsReadAtsDirectives")
