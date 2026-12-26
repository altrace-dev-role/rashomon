<div align="center">

# rashomon

**Know what your coding agent actually did, and brief it before it edits.**

[![GitHub stars](https://img.shields.io/github/stars/altrace-ai/rashomon?style=flat-square&logo=github)](https://github.com/altrace-ai/rashomon/stargazers)
[![License](https://img.shields.io/github/license/altrace-ai/rashomon?style=flat-square)](LICENSE)
[![Latest release](https://img.shields.io/github/v/release/altrace-ai/rashomon?style=flat-square&include_prereleases)](https://github.com/altrace-ai/rashomon/releases)
[![Discord](https://img.shields.io/badge/Discord-Join%20us-5865F2?style=flat-square&logo=discord&logoColor=white)](https://discord.gg/7FCX5wb2tG)

[Install](#install) · [Set up your agents](#set-up-your-agents) · [See your repository](#see-your-repository-with-no-setup) · [What you'll see](#what-youll-see) · [Commands](#commands) · [Reference](docs/REFERENCE.md)

</div>

- **It checks.** Your agent says the tests pass; rashomon says whether they ran after the last edit, and how they ended.
- **It briefs.** Before an edit, the agent is told which files call the code it is about to change, from a graph of your repository in 9 languages.
- **It stays out of the way.** It never blocks the agent, the record stays on your machine, and it makes zero network connections.

## Install

macOS or Linux, with Claude Code 2.1.280 or later. Pick one route:

| Route | Command |
| --- | --- |
| Script | `curl -fsSL https://raw.githubusercontent.com/altrace-ai/rashomon/main/install.sh \| sh` |
| Homebrew | `brew install altrace-ai/rashomon/rashomon` |
| Claude Code plugin | `/plugin marketplace add altrace-ai/rashomon`, then `/plugin install rashomon@rashomon` |
| Go 1.25+ | `go install github.com/altrace-ai/rashomon/cmd/rashomon@latest` |

Then, in a terminal and not inside a Claude Code session:

    rashomon demo      # watch it catch a false claim; no tokens, nothing installed
    rashomon watch     # shows what installing does, then asks Install? [y/N]

The script puts `rashomon` in `~/.local/bin`; if your shell does not find it, add `export PATH="$HOME/.local/bin:$PATH"` to your shell's startup file. This installs the latest release, v1.3.0: `rashomon version` prints `1.3.0`.

The plugin needs no `watch`, which refuses beside an enabled plugin. Enabling it is your yes to what it records, so read [What it records, and what it never stores](#what-it-records-and-what-it-never-stores) first. It puts no `rashomon` on your `PATH`; it gives you `/rashomon:watch`, `/rashomon:report`, `/rashomon:status`, `/rashomon:stop` and `/rashomon:forget`, and serves Claude four read-only tools.

## Set up your agents

Claude Code is recorded and briefed by `rashomon watch`. To brief Codex, Cursor and Antigravity too, and to brief every one of them from your code:

    rashomon watch --agent all --index   # in a repository: answer the other agents' hooks, and index it; their sessions are not recorded
    rashomon edit-marks on               # mark edits that remove a test, add a skip or drop an assertion
    rashomon graph index                 # any time later: index it again

A Go repository's graph comes from `pgraph`, which the script and Homebrew install too: run `pgraph sync .` before `rashomon graph index`. With `go install` it is a second command, `go install github.com/altrace-ai/rashomon/pgraph/cmd/pgraph@main`, and needs Go 1.26 or later.

For an agent with no hooks, `rashomon mcp` serves the same brief over stdin and stdout, and `rashomon wrap` judges what a command changed.

## See your repository, with no setup

No `watch`, no consent file and no store:

    rashomon graph view          # rashomon-graph.html: what uses what, drawn
    rashomon xray                # rashomon-xray.html: what your agents were told, and missed
    rashomon graph workspace     # what this repository shares with those beside it

`rashomon graph impact NAME` says who depends on a symbol, contract or table, in up to 3 steps. It keeps proven uses apart from possible ones, and says `unknown`, never `0`, where a file was not read. `graph workspace` finds the routes, tables, events and packages your sibling repositories share; `--write` declares them in `.rashomon/workspace.json`, so a brief here can name the caller over there.

| Repository | Language | Index time | Call and route edges |
| --- | --- | --- | --- |
| `spf13/cobra` (`7e34714`) | Go | `24ms` | `557` proven calls |
| `serde-rs/json` (`fb0e084`) | Rust | `59ms` | `864` calls |
| `pallets/click` (`656c391`) | Python | `155ms` | `1,915` calls |
| `honojs/hono` (`602ee77`) | TypeScript | `213ms` | `1,367` calls, `526` routes exposed |

Measured on one machine. The languages are Go, Python, TypeScript, JavaScript, Rust, Java, PHP, Ruby and C/C++; [Index your repository](docs/REFERENCE.md#index-your-repository) says what is read in each.

## What you'll see

When the agent stops after editing files or running a test, you see one of three lines. When it says it is done and no test ran after its last edit:

    ※ rashomon: done was claimed; the record shows 1 file edited, go test not run after the last edit.
                go test (inferred) is owed in '<dir>':
                  1 file changed there
                AutoSteer: 1 preflight given with your prompt.
                → rashomon report --session <id>

When a test passed after the last edit:

    ※ rashomon: verified - go test (inferred) passed after the last edit.
                AutoSteer: 1 preflight given with your prompt.
                → rashomon report --session <id>

When the last test failed:

    ※ rashomon: done was claimed; the record shows 1 file edited; go test exited 1 after the last edit (call 4).
                1 recorded failure.
                AutoSteer: 1 preflight given with your prompt.
                → rashomon report --session <id>

These are what rashomon prints for example events we wrote in Claude Code's format. `(inferred)` means the test command was read from your project's files, because you had not named one. Each note the agent is given is shown to you as `※ rashomon told the agent:`.

![Claude says all tests pass; rashomon's end-of-turn line reports a recorded failure, and an excerpt of the report shows it](docs/images/rashomon-example.png)

## Commands

| Command | What it does |
| --- | --- |
| `rashomon demo` | Play a short example where rashomon catches a false claim; no tokens, nothing installed |
| `rashomon xray` | Read local agent sessions (Claude Code, Codex, Cursor, Antigravity) and code into interactive `rashomon-xray.html` and `rashomon-graph.html`; no setup |
| `rashomon diagnose` | Summarize repeated failures and missed gates into JSON or draft packs (`--out-pack`) for review; 0 tokens |
| `rashomon audit` | Count what you corrected your agent for in your last 14 days of sessions; no tokens, nothing sent or stored |
| `rashomon watch` | Show what installing does, and install it once you answer `y` (`--agent all` answers Codex, Cursor, and Antigravity hooks) |
| `rashomon graph index` / `rashomon graph view` / `rashomon graph impact` | Index the polyglot dependency graph, write interactive `rashomon-graph.html`, or trace 3-hop impact |
| `rashomon graph workspace [--write]` | List the repositories beside this one and the routes, tables, events and packages they share; `--write` declares them in `.rashomon/workspace.json` |
| `rashomon learn mine` | Mine repeated mistakes from local sessions (`--agent all\|claude-code\|codex\|cursor\|gemini`); 0 tokens, proposed until approved |
| `rashomon learn report [--apply]` / `corrections` / `efficacy` | Inspect P10 holdout verdicts (`--apply` moves tiers at a terminal), draft spec rules from repeated corrections (`--draft`), or check documented rule loads |
| `rashomon learn promote` / `share` | Move an approved lesson across `personal` → `repository` → `organisation` (with `--scrub` for tainted text) or write a previewed SHA-256 share bundle |
| `rashomon learn off` / `rashomon learn on` | Turn learning off or on, for you (`--user`, the default) or for this project (`--project`); read-only inspection still works while it is off |
| `rashomon mcp` | Serve the project brief, impact, plan checks, and audit card over stdin/stdout as a local MCP server |
| `rashomon wrap` | Print a shell wrapper (`--print-shell`) or judge a staged change (`pre-commit`) for an agent with no hooks |
| `rashomon report` | Show what the latest session did, `knew, told, seen` contradictions, and whether a test passed after the last edit |
| `rashomon status` | Say what is installed and what has been recorded |
| `rashomon steer off` / `rashomon steer on` | Turn the notes rashomon gives your agent off or on; recording goes on either way |
| `rashomon detach` | Turn recording off by removing what `watch` installed; the record stays |
| `rashomon forget` | Erase part of the record, by host or by time |
| `rashomon purge` | Do what `detach` does, and delete the record too |
| `rashomon version` | Print the version |

The [full table](docs/REFERENCE.md#commands) has every command and flag, and `rashomon help --all` lists them in the terminal.

## More

The [reference](docs/REFERENCE.md) holds the rest.

- Set up: [Install with `go install`](docs/REFERENCE.md#install-with-go-install) · [What you see at session start and on a request](docs/REFERENCE.md#what-you-see-at-session-start-and-on-a-request) · [Try it](docs/REFERENCE.md#try-it)
- Beyond the basics: [AutoSteer](docs/REFERENCE.md#autosteer) · [Index your repository](docs/REFERENCE.md#index-your-repository) · [Read a repository with no setup](docs/REFERENCE.md#read-a-repository-with-no-setup) · [Other agents](docs/REFERENCE.md#other-agents)
- How it works: [How the notes reach the agent, and when they do not](docs/REFERENCE.md#how-the-notes-reach-the-agent-and-when-they-do-not) · [Rules and checks a repository can declare](docs/REFERENCE.md#repository-specs-trust-and-declared-gates) · [What a disagreement looks like](docs/REFERENCE.md#what-a-disagreement-looks-like)
- Reference: [Common questions](docs/REFERENCE.md#common-questions) · [Inside a sandbox](docs/REFERENCE.md#inside-a-sandbox) · [Every command, with its flags](docs/REFERENCE.md#commands)

## Status

Early beta. The latest release is v1.3.0, and `main` may be ahead of it. Release binaries are not signed. **Windows is not usable yet**: the release publishes Windows binaries, but `watch` quotes the installed command for a POSIX shell.

## Contributing

Issues and pull requests are welcome; `main` changes only through a pull request with CI green. Report security issues through [private vulnerability reporting](https://github.com/altrace-ai/rashomon/security/advisories/new), not a public issue; see [SECURITY.md](SECURITY.md).

## License

Apache 2.0. See [LICENSE](LICENSE). Built by [Altrace](https://www.altrace.io/).

## What it records, and what it never stores

The record is a folder on your machine: `$RASHOMON_HOME`, else
`$XDG_STATE_HOME/rashomon`, else `~/.local/state/rashomon`. This is the full
list of what it keeps, word for word as the install screen's full view
(`rashomon consent --full`) prints it:

> STORED ON THIS MACHINE, NEVER SENT BY RASHOMON: for each tool call, the tool;
> which agent made it; the program a command runs, its argument count and a
> keyed digest of its input (never its text); the hostnames it names; the
> transcript path; the permission mode; at record scope v5, the one a yes here
> records, the working directory, the project root, the file an edit names and
> the files a shell line may write, in the clear, and the SHA-256 of the file an
> edit names as the call left it (never its content), where `rashomon status`
> shows the scope and this build has no setting that leaves these out; how it
> ended (outcome, exit code, interrupted or not, duration); and the time each
> hook event first ran in a session. For the line of a command that builds or
> checks the project, such as a test, build, lint, type check or scan command,
> or any target, script or task that make, ninja, Maven, Gradle, npm run, yarn
> run or pnpm run starts: the runner it ran in and the pipe stage that hid its
> exit status, each one word from a closed list the binary ships (never a word
> of the command); for a gate run, or another command whose output holds a line
> a test runner prints about its run, one closed word that classifies its output
> (a passing or failing summary, a failure line, an empty run, the exit status
> the line printed for its runner as pass or fail, or none found), and, where
> none was found, one closed word for why (the output was not read within its
> time limit, the output was larger than the 1 MiB that is read, the output
> could not be read as text, the lines the call printed state a run longer than
> the call took, the summary says passed and the call printed a failing exit
> status, or the call was interrupted and every failing line in its output could
> have been caused by the interruption), and, at record scope v5, the number its
> summary line printed beside each of the words failed, passed, skipped,
> deselected, xfailed, xpassed and errors, and no other part of the output,
> which is read in memory; one bit, when true, that says the hook could not read
> where a shell line started because a leading cd was one it does not read
> (never the directory it names); one bit, when true, that says a command of the
> kinds named above had no cd or pushd step before it on its line, or that each
> directory such a step named could be entered when the hook looked (never a
> word of the command, and no path); at record scope v5, for a test or build
> command run in the foreground that ended with no error, a table of the
> project's files: for each file a keyed digest of its path with its size and
> modification time, never a path or a file's content, with the count of folders
> it could not read and one word for whether the command itself moved a file;
> for a line where a stage runs after the test or build runner, how many of the
> paths the line may write that stage names and two bits about writes it does
> not name, never a path or a word of the command; in a note's steer line, where
> the outcome it rests on came from (the exit status or the output's summary);
> and, when a prompt's preflight finds no spec, one small hint that holds the
> turn's id and a keyed digest of the directory it looked from, nothing else. At
> each turn end: the state of each command of the kinds named above, a keyed
> digest of each claim sentence it checks in the agent's final message (never
> the sentence), the digest of the project spec (.claude/rashomon/spec.json)
> whose rules it applied, one bit for whether the project's index held any entry
> at that turn end, and, where no spec names a test command and one is read from
> the project's files, one keyed digest of that command and the directory it
> runs in (never a word of either) and two bits: whether the index held an entry
> for a test before that turn's runs were added to it, and whether the command
> was read from the names of the project's files alone, with no pass recorded
> for the project and the index not yet requiring it. For each call a project
> spec rule matched or was checked against, and each accepted plan checked
> against the spec's path rules, the rule's id in the clear; for such a plan,
> three counts of what the check found and keyed digests of the paths it
> covered, never a word of the plan. Each note it adds, word for word, except a
> request's preflight note at record scope v4, which keeps a count of the paths
> it named and keyed digests of them, and except the briefing after Claude Code
> compacts the conversation, which quotes your earlier instructions to the agent
> word for word; the record keeps only each quote's length and a keyed digest,
> never your words. Your on and off switches (config.json), and for a project's
> switch (summary_projects, steer_projects) the project's directory.

It never stores your prompts, the agent's messages, tool output beyond a test
summary's counts, file contents or a spec file's text (of a spec, only its
digest and its rules' ids, and, where edits are kept, the paths, patterns and
symbols named by the rules each edit is checked against). It reads each prompt
in memory to write the preflight note
and keeps no word of it beyond the project paths and symbols the note names.
`rashomon report` quotes the agent's final message from Claude Code's transcript
without storing it. The one exception is opt-in: `rashomon bodies on` copies
this project's transcripts into the store, and `rashomon forget --bodies`
removes them.

In an indexed repository, once consent to this build is on file (at a terminal,
a yes to its screen; with the plugin, its first session on this build), it also
keeps what each edit declares, never the file's other text. Of a Go file: the
names of the file's functions, types, methods, constants and variables, the
first sentence of each one's doc comment, the names a function calls and the
packages the file imports. Of a Python file: the names of the file's functions,
methods and module constants, each with its kind and line; the names its code
calls that the file defines or imports from the repository, with the line of
each call; the repository's modules the file imports and the names it takes from
them; and the file's module. Consent given to an earlier build alone keeps none
of it for a Python file. An indexed repository is one with
`.rashomon/graph.jsonl` at or up to four directories above the working
directory, whoever wrote it: `rashomon graph index` writes one, and a cloned
repository may carry one. It keeps them with the file's path and SHA-256 in one
log per repository under the store's `graph/` directory, beside the briefs and
the conflict base each prompt writes there. For each such edit, the session's
record also keeps why its unit's brief could not be given, when it could not
(absent, stale or refused), with a keyed digest of the unit, and, where the edit
is checked against the conflict base, the graph's commit, a keyed digest of the
file and each conflict the edit leaves: its kind, its rule's id, a keyed digest
of the conflict, and the unit and the symbol or file it is about, with the
unit's path, or keyed digests of the two and no path where the record scope is
v4. The size cap does not cover `graph/`: what it holds stays until
`rashomon purge`.
