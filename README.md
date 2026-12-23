<div align="center">

# rashomon

**Know what your coding agent actually did, and brief it before it starts.**

[![GitHub stars](https://img.shields.io/github/stars/altrace-dev-role/rashomon?style=flat-square&logo=github)](https://github.com/altrace-dev-role/rashomon/stargazers)
[![Forks](https://img.shields.io/github/forks/altrace-dev-role/rashomon?style=flat-square)](https://github.com/altrace-dev-role/rashomon/forks)
[![License](https://img.shields.io/github/license/altrace-dev-role/rashomon?style=flat-square)](LICENSE)
[![Latest release](https://img.shields.io/github/v/release/altrace-dev-role/rashomon?style=flat-square&include_prereleases)](https://github.com/altrace-dev-role/rashomon/releases)
[![Last commit](https://img.shields.io/github/last-commit/altrace-dev-role/rashomon?style=flat-square)](https://github.com/altrace-dev-role/rashomon/commits/main)
[![Discord](https://img.shields.io/badge/Discord-Join%20us-5865F2?style=flat-square&logo=discord&logoColor=white)](https://discord.gg/7FCX5wb2tG)

[Get Started](#get-started) · [Read with no setup](#read-a-repository-with-no-setup) · [AutoSteer](docs/REFERENCE.md#autosteer) · [Index your repository](docs/REFERENCE.md#index-your-repository) · [Other agents](#other-agents) · [Discord](https://discord.gg/7FCX5wb2tG) · [Issues](https://github.com/altrace-dev-role/rashomon/issues)

</div>

**Your coding agent says done. rashomon checks.**

An agent can say it is done before a test has run, and you find out in review or
in CI. rashomon records what the agent ran and tells you, in one line when it
stops, whether a test or build passed after its last edit.

It never blocks the agent. The record is a folder on your machine, and
rashomon makes no network connection.

## Get started

Needs Claude Code 2.1.280 or later, on macOS or Linux. Installing needs no
Go. In a terminal, not inside a Claude Code session:

    curl -fsSL https://raw.githubusercontent.com/altrace-dev-role/rashomon/main/install.sh | sh
    ~/.local/bin/rashomon demo
    ~/.local/bin/rashomon watch

The install script puts `rashomon` in `~/.local/bin`. `demo` plays a short
example we wrote, in which the agent says all its tests pass after its last test
run had failed, and shows what rashomon says; it uses no tokens. `watch` shows
what installing does and asks `Install? [y/N]`; answer `y`. Recording works
before your `PATH` is set up.

To type `rashomon` on its own, put `~/.local/bin` on your `PATH`; skip this if
`rashomon version` already prints `1.2.1-AutoSteer`. In zsh:

    export PATH="$HOME/.local/bin:$PATH"
    echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc

The first line is for this terminal, the second keeps it for the next ones. In
bash, append the same export line to `~/.bash_profile` on macOS or to `~/.bashrc`
on Linux; in fish, run `fish_add_path "$HOME/.local/bin"`.

Then run `claude` in a repository that has a test, and look for a line that
starts `※ rashomon:` when the agent stops. [What you'll see](#what-youll-see)
shows each one, and [Try it](docs/REFERENCE.md#try-it) gives a scratch project
to start with. `rashomon report` shows the record, and `rashomon detach` turns
recording off.

This installs the latest release, v1.2.1-AutoSteer: `rashomon version` prints
`1.2.1-AutoSteer`.

Or install it as a Claude Code plugin, in a terminal:

    claude plugin marketplace add altrace-dev-role/rashomon
    claude plugin install rashomon@rashomon
    claude plugin enable rashomon@rashomon

Then use `claude` as usual. Enabling the plugin is your yes to what it
records, so read [What it records, and what it never stores](#what-it-records-and-what-it-never-stores)
first; the plugin stores that yes at its first session. `claude plugin list`
shows `Version: 1.2.1-AutoSteer`. The plugin puts no `rashomon` on your `PATH`;
inside Claude Code it gives you five slash commands, which stand in for the
terminal commands above:

- `/rashomon:watch` starts recording.
- `/rashomon:report` renders the report, as `rashomon report` does.
- `/rashomon:status` says what is installed.
- `/rashomon:stop` stops recording and keeps what was recorded.
- `/rashomon:forget` erases recorded activity: a host, or a time window.

The rest of the [Commands](#commands) table is terminal commands, and the
plugin does not put them on your `PATH`. Use one route: `watch` refuses beside
an enabled plugin.

## What you'll see

On a first run, rashomon records what the agent does and tells you. It also
gives the agent short notes, and shows you each one as `※ rashomon told the
agent:`. The first comes before the agent starts, when your request names a
file and rashomon can tell how your tests run: the file names, and the test it
will check when the agent stops. These lines are what
rashomon prints for example events we wrote in Claude Code's format, with
`<dir>` for the project's directory and `<id>` for the session id.

When the agent stops after editing files or running a test or build, you see one
of three lines. When it says it is done and no test ran after its last edit:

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

`(inferred)` means rashomon took the test command from your project's files
(here `go.mod`) because you had not named one. The `AutoSteer` line counts what
rashomon has given the agent in the session so far. The arrow names the report;
on the plugin route it reads `→ /rashomon:report`.

![Claude says all tests pass; rashomon's end-of-turn line reports a recorded failure, and an excerpt of the report shows it](docs/images/rashomon-example.png)

## Read a repository with no setup

Three commands read a repository as it stands, with no `watch`, no consent on
file and no store:

    rashomon xray
    rashomon graph view
    rashomon graph impact NAME

`xray` reads the sessions your coding agents (Claude Code, Codex, Cursor and
Antigravity) left on this machine for the repository in the working directory,
and its code, and writes `rashomon-xray.html`: what was known, what the agent
was told and did not follow, and what it was never told, with
`rashomon-graph.html` beside it. `graph view` writes `rashomon-graph.html`
alone, and `graph impact` prints who depends on one symbol, contract or table
in up to 3 steps, keeping proven uses apart from possible ones. Each writes a
file or prints to the terminal and opens nothing.

To brief the agent from your repository's dependency graph on each request and
check edits against it, run `rashomon graph index` once (`pgraph sync .` first
in a Go repository). The index reads Go, Python, and the declarations, imports
and string literals (routes, requests, events and tables) of TypeScript and
JavaScript, Rust, Java, PHP, Ruby, and C and C++, plus calls from an
`index.scip` file when a compiler's indexer wrote one, and cross-repository
tables, events and routes declared in `.rashomon/workspace.json`; see
[Index your repository](docs/REFERENCE.md#index-your-repository).

## Other agents

`rashomon watch` installs into Claude Code and records its sessions. Three
commands reach other coding agents:

- `rashomon watch --agent all` answers the hooks of Codex, Cursor and
  Antigravity (`gemini`) with the project brief, what the index holds for a
  prompt and the rules an edit met, without recording their sessions.
- `rashomon mcp` serves the project brief, dependency impact, plan rule checks
  and the audit card as a read-only Model Context Protocol server over stdin
  and stdout, opening no socket.
- `rashomon wrap --print-shell` prints a shell wrapper (and
  `rashomon wrap pre-commit` judges a staged change) for a command or agent
  with no hooks.

## Commands

| Command | What it does |
| --- | --- |
| `rashomon demo` | Play a short example where rashomon catches a false claim; no tokens, nothing installed |
| `rashomon xray` | Read the sessions your coding agents left for this repository and its code, and write `rashomon-xray.html` and `rashomon-graph.html`; no setup |
| `rashomon audit` | Count what you corrected your agent for in your last 14 days of sessions; no tokens, nothing sent or stored |
| `rashomon watch` | Show what installing does, and install it once you answer `y` (`--agent all` answers Codex, Cursor and Antigravity hooks) |
| `rashomon graph index` / `rashomon graph view` | Index this repository's dependency graph, or write `rashomon-graph.html` with no setup |
| `rashomon mcp` | Serve the project brief, impact, plan checks and audit card over stdin and stdout as a local MCP server |
| `rashomon wrap` | Print a shell wrapper (`--print-shell`) or judge a staged change (`pre-commit`) for an agent with no hooks |
| `rashomon report` | Show what the latest session in this project did, and whether a test passed after the last edit |
| `rashomon status` | Say what is installed and what has been recorded |
| `rashomon steer off` / `rashomon steer on` | Turn the notes rashomon gives your agent off or on; recording goes on either way |
| `rashomon detach` | Turn recording off by removing what `watch` installed; the record stays |
| `rashomon forget` | Erase part of the record, by host or by time |
| `rashomon purge` | Do what `detach` does, and delete the record too |
| `rashomon version` | Print the version |

The [full table](docs/REFERENCE.md#commands) has every command and flag, and
`rashomon --help` lists them in the terminal.

## More

The [reference](docs/REFERENCE.md) holds the rest.

- Set up: [Install with `go install`](docs/REFERENCE.md#install-with-go-install) · [What you see at session start and on a request](docs/REFERENCE.md#what-you-see-at-session-start-and-on-a-request) · [Try it](docs/REFERENCE.md#try-it)
- Beyond the basics: [AutoSteer](docs/REFERENCE.md#autosteer) · [Index your repository](docs/REFERENCE.md#index-your-repository) · [Read a repository with no setup](docs/REFERENCE.md#read-a-repository-with-no-setup) · [Other agents](docs/REFERENCE.md#other-agents)
- How it works: [How the notes reach the agent, and when they do not](docs/REFERENCE.md#how-the-notes-reach-the-agent-and-when-they-do-not) · [Rules and checks a repository can declare](docs/REFERENCE.md#repository-specs-trust-and-declared-gates) · [What a disagreement looks like](docs/REFERENCE.md#what-a-disagreement-looks-like)
- Reference: [Common questions](docs/REFERENCE.md#common-questions) · [Inside a sandbox](docs/REFERENCE.md#inside-a-sandbox) · [Every command, with its flags](docs/REFERENCE.md#commands)

## Status

Early beta. The latest release is v1.2.1-AutoSteer, and `main` may be ahead of it. Release
binaries are not signed, and there is no Homebrew formula. **Windows is not
usable yet**: the release publishes Windows binaries, but `watch` quotes the
installed command for a POSIX shell.

## Contributing

Issues and pull requests are welcome; `main` changes only through a pull
request with CI green. Report security issues through
[private vulnerability reporting](https://github.com/altrace-dev-role/rashomon/security/advisories/new),
not a public issue; see [SECURITY.md](SECURITY.md).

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
