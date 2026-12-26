package main

// hookUsage is the usage screen's second part: the entries Claude Code
// invokes and a person never runs. A constant of its own, which usage joins on
// its closing line, so that usage stays under Law 10's limit as the commands a
// person runs grow (card 4.1b); the screen it prints is unchanged.
const hookUsage = `invoked by Claude Code, never by hand:
  rashomon hook [--install ID]   handle one PreToolUse invocation
  rashomon hook --agent NAME --event EVENT [--install ID]
                               answer one hook of Codex, Cursor or Antigravity
                               (gemini) with what rashomon mcp would say;
                               records nothing of the call, never exits
                               non-zero
  rashomon post [--install ID]   handle one PostToolUse invocation
  rashomon probe start [--install ID]
                               handle SessionStart: print the project brief
                               (rashomon brief) on stdout as a systemMessage
                               at startup and clear, one line at resume
  rashomon probe end [--install ID]
                               handle SessionEnd
  rashomon probe subagent [--install ID]
                               handle SubagentStart / SubagentStop: mark that
                               the event ran in the session, and nothing else
  rashomon recap [--install ID]  handle Stop / StopFailure: print an
                               exception-only line on stdout as a
                               systemMessage when a turn has something worth
                               looking at, and nothing otherwise; never
                               exits non-zero
  rashomon recap pending [--install ID]
                               handle UserPromptSubmit: print that line for
                               the turn that just ended if no recap reached
                               it, as when a refused permission prompt
                               interrupted it; never exits non-zero

--install names the install whose entry is running. An entry belonging to
another install stands down: it records nothing in this environment.
`

// watchUsage is the usage screen's first entry. It names every event watch
// installs, so it grows with them; it stands here because main.go may only
// shrink (Law 10).
const watchUsage = `  rashomon watch [--yes] [--show] [--full] [--index]
                               show what installing does, then, after y on
                               the terminal, install the PreToolUse,
                               PostToolUse and PostToolUseFailure recorders,
                               the SessionStart/SessionEnd liveness probe, the
                               Stop/StopFailure exception-only recap, its
                               UserPromptSubmit catch-up, and the
                               SubagentStart/SubagentStop marker; --show
                               prints that screen, --full every detail,
                               writing nothing; --yes installs unasked (never
                               from an agent); --index then indexes the git
                               repository you are in (graph index --source)
  rashomon watch --agent <all|claude|codex|cursor|gemini> [--yes] [--show]
                 [--index]
                               the same for another agent on this machine:
                               its hooks are answered with the project brief,
                               what the index holds for a prompt and the
                               rules an edit met, rashomon mcp is added to its
                               MCP servers, and its sessions are not
                               recorded; all is every agent found here,
                               claude (Claude Code) is what watch alone does,
                               gemini is Antigravity
`
