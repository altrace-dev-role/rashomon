# BRD-4: model alone is no longer a Codex marker. Claude Code 2.1.345 and later
# sends model on PreToolUse and its siblings, so a session that shows any Claude
# Code signal (an allowlisted entry point, a transcript under the config dir's
# projects/, the projects/<dir>/<uuid>.jsonl layout, CLAUDE_PROJECT_DIR) is
# recorded, and model with none of them still stands the session down. turn_id
# keeps its rule, and the evidence key is recorded whether or not model decided
# anything. Rows 1 to 7 are judged by the table that sends model on five events;
# the last row by the test that reads the evidence.

BESIDE = "TestBRD4_ModelBesideAClaudeSignalDoesNotStandASessionDown"
RECORDED = "TestBRD4_ModelStaysRecordedAsEvidenceWhenItStandsNothingDown"

SIGNALS = ('isAllowedEntrypoint || env.ProjectDir != "" || transcriptUnderClaude || '
           'hasClaudeTranscriptShape(transcriptPath)')

# The whole narrowing is gone: model off SessionStart marks Codex again, so every
# row that holds a Claude Code signal reads as Codex.
m("BRD-4 model off SessionStart marks Codex whatever else the payload shows",
  "internal/harness/detect.go",
  "\tif modelMatch && (" + SIGNALS + ") {\n\t\tmodelMatch = false\n\t}\n",
  "",
  BESIDE)

# One signal at a time, each dropped from the test. The row that holds only that
# signal turns red: "entry point cli, no transcript", "CLAUDE_PROJECT_DIR alone",
# the claude-desktop-3p and no-entry-point rows under the config dir, and the
# projects/<dir>/<uuid>.jsonl layout under another config dir.
m("BRD-4 an allowlisted entry point no longer keeps model from standing the session down",
  "internal/harness/detect.go",
  "modelMatch && (isAllowedEntrypoint ||",
  "modelMatch && (false ||",
  BESIDE)

m("BRD-4 CLAUDE_PROJECT_DIR no longer keeps model from standing the session down",
  "internal/harness/detect.go",
  "|| env.ProjectDir != \"\" ||",
  "|| false ||",
  BESIDE)

m("BRD-4 a transcript under the config dir's projects/ no longer keeps model from standing the session down",
  "internal/harness/detect.go",
  "|| transcriptUnderClaude ||",
  "|| false ||",
  BESIDE)

m("BRD-4 the projects/<dir>/<uuid>.jsonl layout no longer keeps model from standing the session down",
  "internal/harness/detect.go",
  "|| hasClaudeTranscriptShape(transcriptPath)) {",
  "|| false) {",
  BESIDE)

# The narrowing fires every time: model never marks Codex, so the rows that hold
# no Claude Code signal (and a Codex rollout transcript) read as Unknown.
m("BRD-4 model never marks Codex, even with no Claude Code signal at all",
  "internal/harness/detect.go",
  "\tif modelMatch && (" + SIGNALS + ") {",
  "\tif modelMatch {",
  BESIDE)

# The narrowing reaches past model: turn_id yields to the same signals, so a
# Codex payload that carries turn_id and a Claude Code environment reads as Claude.
m("BRD-4 turn_id yields to a Claude Code signal as model does",
  "internal/harness/detect.go",
  "\t\tmodelMatch = false\n",
  "\t\tmodelMatch, turnIDMatch = false, false\n",
  BESIDE)

# The evidence key is recorded only when model decided something, so a Claude
# Code identity that carried model no longer says so.
m("BRD-4 model is recorded as evidence only when it stands the session down",
  "internal/harness/detect.go",
  "\tif modelMatch {\n\t\tevidence = append(evidence, EvModelOffSessionStart)\n\t}\n",
  "\tif modelMatch && !(" + SIGNALS + ") {\n\t\tevidence = append(evidence, EvModelOffSessionStart)\n\t}\n",
  RECORDED)
