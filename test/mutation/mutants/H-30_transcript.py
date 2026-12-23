# H-30 -- denials. Both halves of the conjunction get a mutation, because each
# is wrong in its own direction: dropping is_error turns any output that quotes
# the sentence into a denial (hiding a real execution), and dropping the prefix
# turns every failed command into one.
m("H-30 a denial is recognised on the prefix alone, without is_error", "internal/report/transcript.go",
  "\tif !isError {\n\t\treturn false\n\t}",
  "", "TestTranscript_|TestH30")
m("H-30 every failed call is treated as a denial", "internal/report/transcript.go",
  "\tif !isError {\n\t\treturn false\n\t}",
  "\tif !isError {\n\t\treturn false\n\t}\n\treturn true", "TestTranscript_|TestH30")
m("H-30 denials are counted as results again", "internal/report/transcript.go",
  "\t\t\t\t\tdenied[b.ToolUseID] = true\n\t\t\t\t\tcontinue\n\t\t\t\t}\n",
  "\t\t\t\t\tdenied[b.ToolUseID] = true\n\t\t\t\t}\n",
  "TestH30")
# The line's own denial kind (2.1.280), and 2.1.354's refusals of a command it
# cannot check, whose words a command that ran may have printed.
KIND = "b.IsError && line.DenialKind != \"\" || isDenial(b.IsError, text)"
m("H-30 the line's denial kind is not read", "internal/report/transcript.go",
  KIND, "false && line.DenialKind != \"\" || isDenial(b.IsError, text)", "TestTranscript_TheDenialKind")
m("H-30 a denial kind needs no error", "internal/report/transcript.go",
  KIND, "line.DenialKind != \"\" || isDenial(b.IsError, text)", "TestTranscript_TheDenialKind")
for line in ("This Bash command contains multiple operations. The following part",
             "This command changes directory before running a version-control command",
             "Parser skipped input between top-level statements"):
    m("H-30 no refusal opens with: " + line, "internal/report/transcript.go",
      "\t\"" + line + "\",\n", "", "TestTranscript_ResultClassReads")
UNCHECKED = "if strings.Contains(text, \" in this command can't be checked before it runs\") && !strings.HasPrefix(text, \"Exit code \") {"
m("H-30 an unchecked construct's refusal is a result", "internal/report/transcript.go",
  UNCHECKED, UNCHECKED.replace("if ", "if false && ", 1), "TestTranscript_ResultClassReads")
m("H-30 a failed command that printed the refusal is one", "internal/report/transcript.go",
  UNCHECKED, UNCHECKED.replace(" && !strings.HasPrefix(text, \"Exit code \")", ""), "TestTranscript_ResultClassReads")
