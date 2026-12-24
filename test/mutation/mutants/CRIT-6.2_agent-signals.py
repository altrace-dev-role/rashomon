# CRIT-6.2: every agent that names itself in the environment is told from a
# person, and none of them resumes what the person paused.
G = "internal/selfguard/selfguard.go"
ALL = "TestCRIT62_EveryAgentsVariableIsASignal"
m("CRIT-6.2 Codex's sandbox is no agent", G, "\t{\"CODEX_SANDBOX\", \"Codex\"},\n", "", ALL)
m("CRIT-6.2 Codex's own run is no agent", G, "\t{\"CODEX_CI\", \"Codex\"},\n", "", ALL)
m("CRIT-6.2 Cursor's agent is no agent", G, "\t{\"CURSOR_AGENT\", \"Cursor\"},\n", "", ALL)
m("CRIT-6.2 Cursor's trace is no agent", G, "\t{\"CURSOR_TRACE_ID\", \"Cursor\"},\n", "", ALL)
m("CRIT-6.2 Antigravity is no agent", G, "\t{\"ANTIGRAVITY_AGENT\", \"Antigravity\"},\n", "", ALL)
m("CRIT-6.2 Gemini CLI is no agent", G, "\t{\"GEMINI_CLI\", \"Gemini CLI\"},\n", "", ALL)
m("CRIT-6.2 every refusal speaks of Claude Code's ! lines", G,
  "\tif signal == EnvClaudeCode {\n", "\tif signal != \"\" {\n", ALL)
m("CRIT-6.2 an agent resumes what the person paused", "cmd/rashomon/resume.go",
  "\tif signal := selfguard.AgentSignal(os.Getenv); signal != \"\" {\n",
  "\tif signal := selfguard.AgentSignal(os.Getenv); signal != \"\" && false {\n", "TestCRIT62_AnAgentCannotResumeWhatThePersonPaused")
