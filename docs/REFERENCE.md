# rashomon reference

This is the reference for the [README](../README.md): everything its first page
leaves out, in the order it stood there, except [what rashomon records and what
it never stores](../README.md#what-it-records-and-what-it-never-stores), which
stays in the README.

## Install with go install

Building `main` yourself needs Go 1.25 or later. `pgraph`, which a Go
repository's graph needs, is a module of its own that needs Go 1.26 or later,
and `go install` does not bring it
([Index your repository](#index-your-repository)):

    go install github.com/altrace-ai/rashomon/cmd/rashomon@main
    rashomon watch

`go install` puts `rashomon` in `$(go env GOPATH)/bin`, which must be on your
`PATH`.

## What you see at session start and on a request

On a first run (no trusted spec, no index, no approved lesson) rashomon records
what the agent does and tells you. It also gives the agent short notes, and
shows you each one as `※ rashomon told the agent:`; every other line below is
shown to you only. They are taken from a run of the 1.2 binary through its own
hooks, with `<dir>` for the project's directory and `<id>` for the session id.

When a session starts, rashomon prints what it found in the project:

    rashomon brief: <dir>
      instructions: none (CLAUDE.md, .claude/CLAUDE.md, AGENTS.md, user CLAUDE.md)
      build: go.mod (module example.com/calc)
      tests: "go test ./..." (inferred from go.mod; required)
      spec: none (.claude/rashomon/spec.json)
      task: none (task/current.json)
      packages: 1 Go directory (walk)
      verify: rashomon report --session <id>

That is the repository as rashomon reads it: no instructions file, no spec, and
the test command it will check at the end of a turn, taken from `go.mod`.

When a request names a file in the project, rashomon builds a preflight from
the repository and shows it to you. When it can tell how your tests run, it
also gives the preflight to the agent before the agent starts. It keeps the
paths the request names, not its words, and the test it will check when the
agent stops:

    ※ rashomon told the agent: "rashomon record: preflight for this request from the repository; the request text is not kept.
    paths named: 'calc.go'
    gates before done: 'go test' (inferred); a pipe without pipefail, a later command in the same call, or another way of running the same tests can hide the result"
    ※ rashomon, not sent to the agent: unknown: no spec found; no gate history for this project

`told the agent` is what the agent got. `not sent to the agent` is what stays
with you: here, that rashomon found no spec and has no gate history for this
project. When rashomon cannot tell how your tests run, as in a Python project
with no test file, the preflight is printed without `told the agent` in front
and the agent gets nothing. A spec is a file in the repository that declares
rules and gates, and a gate is a check that should pass after the agent's last
edit; [Try it](#try-it) ends with one you can trust.

## Try it

A scratch project, in a terminal, not inside a Claude Code session. It needs Go
to run its test:

    mkdir -p /tmp/rk-try && cd /tmp/rk-try && git init -q
    printf 'module example.com/rktry\n\ngo 1.22\n' > go.mod
    printf 'package calc\n\nfunc Add(left, right int) int { return left + right }\n' > calc.go
    printf 'package calc\n\nimport "testing"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal("Add")\n\t}\n}\n' > calc_test.go

Run `claude` there, accept the folder trust prompt, and send:

    add a Discount function to calc.go that takes 10 percent off a price, then run go test

You see the brief when the session starts, a preflight when your request names
`calc.go`, and a line starting `※ rashomon:` when the agent stops. If the agent
says it is done and `go test` did not pass after its last edit, that line says
so: it is the catch, rashomon's own record against the agent's account.

Type `/exit`, then:

    rashomon report

On the plugin route, type `/rashomon:report` in the session instead. The report
opens with an overview, `RECORDING COMPLETE` first and, when no test passed after
the last edit, `TASK COMPLETION NOT VERIFIED`. `rashomon report --session last`
prints the same session as long text.

To have the note name a check you declared instead of one rashomon inferred,
trust a spec. In the scratch project, after `watch`:

    mkdir -p .claude/rashomon
    printf '{"rashomon_spec": 1, "rules": [], "gates": [{"id": "unit", "kind": "test", "argv": ["go", "test", "./..."]}]}\n' > .claude/rashomon/spec.json
    rashomon spec trust .claude/rashomon/spec.json

`spec trust` shows the spec and its digest and asks, at the terminal, for the
digest's first 8 characters. From the next session, the preflight names your
gate as `(trusted)`, and the end-of-turn line names it too:

    ※ rashomon told the agent: "rashomon record: preflight for this request from the repository; the request text is not kept.
    paths named: 'calc.go'
    gates before done: 'go test' (trusted); a pipe without pipefail, a later command in the same call, or another way of running the same tests can hide the result"
    ※ rashomon, not sent to the agent: unknown: no gate history for this project

    ※ rashomon: verified - 'unit' passed after the last edit.
                AutoSteer: 1 preflight given with your prompt.
                → rashomon report --session <id>

[Repository specs: trust and declared gates](#repository-specs-trust-and-declared-gates)
says what a spec can declare.

To see a catch with no tokens spent, run `rashomon demo`. It plays a short
example we wrote, in a scratch directory that is deleted afterward, and touches
nothing of yours; `rashomon demo --full` prints every step.

## AutoSteer

AutoSteer is rashomon's steering layer, and the direction the project is
heading. Coding agents read and write code well, but in a large codebase they
miss things: a caller in another package, a helper they should have reused, a
convention the team settled last year.

AutoSteer's goal is to know those things and hand the agent the ones that
matter for the task in front of it:

- **Architecture and dependencies:** which parts of the code a change touches,
  and what depends on them.
- **Conventions and past decisions:** the rules your repository and your team
  have already set.
- **Independent verification:** after the work, rashomon reads its own record,
  not the agent's account of it.
- **Learning:** over time, keeping the guidance that helped and dropping what
  did not.

The loop: know the project, understand the task, brief the agent, record what
it does, verify the result, update what is known.

**What works today**

- A note before the agent starts: the paths your request names, the rules a
  spec you have trusted sets for them, and the checks to run before done.
- The end-of-turn check: whether a test or build passed after the last edit,
  and whether done was claimed without one.
- Lint, typecheck and scan gates, behind a wrapper too (`npm run lint`,
  `make lint`, `pre-commit run`, `tox -e mypy`), and the summary line of a check
  runner's output where a pipe hides its exit status.
- Integrity markers that hold ids and counts and never a byte of the edit: a
  command that skips or hides a gate's checks, and an edit to a gate's own
  configuration. After `rashomon edit-marks on`, also a test, an assertion or a
  skip that moved, an added suppression, and an edited generated file.
- In a repository you have indexed
  ([Index your repository](#index-your-repository)): a brief drawn from the
  repository's own graph with each request, with native call graphs in all 9
  languages the index reads, and for Go and Python a check of each edit against
  that graph.
- A lesson you approve at a terminal can be sent to the agent: one you import,
  or one `rashomon learn mine` proposed from this project's past sessions.
- A team's approved decisions and lessons, imported from a
  `.rashomon/team-pack.json` kept in git: pinned by SHA-256, good for at most 90
  days, and held here until you approve each one.
- With no setup: `rashomon xray` reads the sessions your coding agents left on
  this machine and writes one page, and `rashomon graph view` and
  `rashomon graph impact` read the repository's code
  ([Read a repository with no setup](#read-a-repository-with-no-setup)). The
  page `graph view` writes also replays a session: your requests and the agent's
  commands are in it, so read it before you share it.
- Agents other than Claude Code: `rashomon watch --agent` answers the hooks of
  Codex, Cursor and Antigravity, `rashomon mcp` serves the same facts to an
  agent that starts it, and `rashomon wrap` judges a command that has no hooks
  ([Other agents](#other-agents)).

**Coming next**

- Learning your conventions with nobody running a command. Today
  `rashomon learn mine` proposes lessons when you run it, and you approve each
  one.
- Keeping a long session's thread across a compaction or a restart.
- Windows. rashomon runs on macOS and Linux today.

## Index your repository

Indexing gives the agent a brief drawn from your repository's own dependency
graph with each request, and checks each edit against that graph. The notes
above need no setup; to add this, index the repository once:

    rashomon graph index

That writes `.rashomon/graph.jsonl` in the repository, and `.rashomon/graph.json`,
the configuration it inferred from your manifest files, when none is there.
With the plugin, once consent to this build is on file, a hook does this for
you in the background at session start and each time Claude finishes a reply,
in a Git repository holding a project in a language the index reads (a Go
module, a Python project, or one of the languages listed below): it writes
`graph.json` once for you to review and commit, builds `graph.jsonl` again
when HEAD moves, and where you delete `graph.json` it removes the index and
does not write either back.

A Go repository needs one step first. Its graph comes from `pgraph`, a second
tool in this repository. The plugin carries `pgraph` and runs it in the
background in a Git repository whose root holds `go.mod`. The install script
puts `pgraph` beside `rashomon` but runs nothing. The `go install` route does
not bring it; there, install it yourself (it is a Go module of its own and
needs Go 1.26 or later). Outside the plugin, run the sync yourself, skipping
the first line after the install script:

    go install github.com/altrace-ai/rashomon/pgraph/cmd/pgraph@main
    pgraph sync .
    rashomon graph index

`pgraph sync` writes `.pgraph` under the repository; deleting that directory
forgets it. Without the sync, `rashomon graph index` builds nothing, writes
nothing, and prints the lines to type. To index a Go repository at once, with
no `pgraph`:

    rashomon graph index --source

reads the declarations, imports and calls from the Go files themselves. No type
is checked, so no call in that index is proven, and the command says so. The
background hook keeps such an index up from the source as HEAD moves. After
`pgraph sync .`, `rashomon graph index` gives the calls of full SSA.

`rashomon watch --index` installs and then does this for the Git repository you
are in, in any language the index reads. Without the flag, `watch` writes nothing
in your repository: where it finds no index it ends with the command that builds
one.

A later sync extracts proven facts again only for the packages whose files, by
content hash, or whose imports changed; `pgraph sync -cha-debounce 10m .` also keeps the possible
calls of a log written less than ten minutes ago, `-timings` prints what each
step took, and `pgraph eval <corpus>` scores the possible calls found in a Go
module against the hand-written `labels.tsv` in it. To carry renamed symbols
across two checkouts, run `pgraph link <old-dir> <new-dir>` (writing
`.pgraph/pgraph.links`). When a Go package calls through `reflect` or imports
`"C"` (`cgo`), the graph marks a call boundary and reports counts as `unknown`
(or `at least` a proven floor) instead of guessing `0`; the Stop and ledger
warn with the package and reason, while preserving real failing `unmet` rows.

A Python repository is indexed by `rashomon graph index` alone, by a reduced
reader: definitions, imports and calls by name. In a Python repository, the
brief of a unit at the first edit in it, the check after an edit and the keeping
of the names each edit declares begin only once consent to this build is on
file: at a terminal, a yes to this build's screen, which `rashomon watch` and
`rashomon consent` show again; with the plugin, its first session on this build,
which records that consent with a notice. Consent given to an earlier build
alone never brings them to a Python edit.

The Python reader is a first version; the release notes list what it does not
read yet.

TypeScript and JavaScript, Rust, Java, PHP, Ruby, and C and C++ are indexed by
`rashomon graph index` alone as well. For all 6 it reads what each file
declares, what it imports, and the routes, requests, events and tables its
strings name, and extracts bounded lexical and import-resolved algorithmic call
edges natively. An `index.scip` file written by a compiler's own indexer (in a
unit's directory or at the repository root) supplies compiler-grade calls and
supersedes the native call edges for any file it covers. Who calls a
symbol, possible calls included, reads `unknown`, never "none" or 0, only where
files that could hold a use were not read for calls, and those files are named.
The native edges are possible calls and not proven ones, so the count of proven
callers stays `unknown` with no `index.scip`. rashomon runs no indexer. An edit
in one of these languages reaches the graph at the next
`rashomon graph index`, not during the session. The first edit in a session of
a file no reader here reads tells you so, once for each kind of file.

The prompt brief matches a request to the code by the words both use. To add
the words people use for a piece of code that the code itself does not:

    rashomon graph enrich --request ask.json
    rashomon graph enrich --request ask.json --answer answer.json

The first line writes `ask.json`, a question for a model of your choice. It
holds symbol names, signatures, comments and file paths, and with
`--knowledge` the text of the decisions and lessons; rashomon sends it
nowhere. The second checks the model's answer against the code and writes the
rows that hold to `.rashomon/lexicon.json`, which the prompt brief reads from
then on; every other row is named with why. Read the file over before you
commit it.

The prompt brief can also name what another repository does with a table, an
event or a route this one shares with it. Index
each repository, then let rashomon draft the declaration from what their
indexes have in common:

    rashomon graph workspace
    rashomon graph workspace --write

The first lists the git repositories beside this one, at most 32, and what they
share; the second writes it down, once, and never over a file already there. A
name proves nothing, since two repositories may each have a table called
`users`, so review the scopes before you index again. The file is
`.rashomon/workspace.json`, in the directory that holds the checkouts or in one
of them, and it can be written by hand:

    {"schema": 1,
     "repos": [
       {"origin": "https://host.example/org/billing.git", "path": "billing"},
       {"origin": "https://host.example/org/notify.git", "path": "notify"}],
     "service_map": {
       "broker:main": {"in": [{"repo": "host.example/org/billing"},
                              {"repo": "host.example/org/notify"}]}}}

A repository is named by its origin with the scheme, the user and a trailing
`.git` dropped. A scope in `service_map` is `db:NAME` for a database or
`broker:NAME` for a broker, each listing every repository whose code uses it,
or `comp:NAME` for a component that serves routes, listing the one place that
serves it, with `bases` for the names and hosts its callers build its address
from. Index each repository, the one you work in last. From then on a request
that touches a shared table, event or route is told who else reads or writes
the table, publishes or subscribes to the event, or exposes or consumes the
route, each named with its repository. A file that does not read, or that
could join the wrong ends, is an error that names it, never a join left out in
silence.

Indexing changes what rashomon keeps for that repository. Read
[What it records, and what it never stores](../README.md#what-it-records-and-what-it-never-stores)
before you index one.

## Read a repository with no setup

Three commands read a repository as it stands: no `watch`, no consent on file
and no store. Each starts nothing and opens nothing; a page is a file it names
for you to open.

    rashomon xray

reads the sessions your coding agents (Claude Code, Codex, Cursor and
Antigravity) left on this machine for the repository in the working directory,
and its code, and writes `rashomon-xray.html`: what was known, what the agent
was told and did not follow, and what it was never told. It writes
`rashomon-graph.html` beside it. A session a reader cannot read is counted with
the files that could not be read, and the page is made from the rest.

    rashomon graph view
    rashomon graph impact NAME

`graph view` writes `rashomon-graph.html`, the page that draws the
repository's projects and what uses what. It is not a page of code alone: it
also replays the session with the most edits, so your requests and the agent's
commands are in it. Secrets and home directories are redacted, and the rest is
as it was typed. Read it before you share it; the same goes for the
`rashomon-graph.html` that `xray` writes. `graph impact` says who depends on
one symbol, contract or table, directly and in up to 3 steps. Both read the
saved index where there is one, and the source as it reads now where there is
none. `graph impact` prints two counts and never adds them up: the proven one,
and the one that takes in possible uses. Where a file that could hold a use was
not read, a count is `unknown` or `at least` a number, never 0, and those files
are named. The files that import the symbol's module are listed apart and are in
no count: an import is not a call. A name that is not one symbol's is refused with the ones it may have
meant.

## Other agents

`rashomon watch` installs into Claude Code and records its sessions. Three
more commands reach an agent that is not Claude Code, or one with no hooks.

    rashomon watch --agent all

`watch --agent <all|claude|codex|cursor|gemini>` installs hook entries for
another agent on this machine: Codex (`~/.codex/hooks.json`), Cursor
(`~/.cursor/hooks.json`) or Antigravity (`gemini`,
`~/.gemini/config/hooks.json`). `all` is every agent found here, and `claude`
is what `watch` alone does. The other agents' hooks are answered: with the
project brief, what the index holds for a prompt, and the rules an edit met.
Their sessions are not recorded: rashomon keeps one line for each answer, with
its size and no word of it, and nothing of the agent's calls. Codex runs a hook
only once you approve it there (`/hooks`). `rashomon status` names each agent
answered. `rashomon detach` removes every agent's entries, and
`rashomon detach --agent NAME` one agent's.

The same install adds `rashomon mcp`, below, to that agent's own list of MCP
servers, under the name `rashomon`: `~/.codex/config.toml`, `~/.cursor/mcp.json`,
and `~/.gemini/antigravity/mcp_config.json` (`~/.gemini/settings.json` where
Antigravity has no folder of its own). Every other line of the file stays as it
was. A file that does not read is refused and nothing is written, and a server
you named `rashomon` yourself is left alone. `rashomon status` says whether the
server is listed, and `rashomon detach` takes it out with the hooks.

    rashomon mcp

serves four read-only tools over stdin and stdout, as a Model Context Protocol
server that the agent's client starts: the project brief, who calls or imports
a file or symbol, the rules a plan meets, and the audit card. It opens no
socket. Each answer leaves one line in the steer log, with its size and no
word of it, which `rashomon steer log` lists.

    rashomon wrap --print-shell > watched
    sh watched your-agent "fix the login"

`wrap` is for a command with no hooks at all. The script it prints runs the
command between two readings of the project and says which of your rules and
gates the change broke. The script starts the command and your gates; rashomon
itself starts nothing. Rules and gates count only from a spec you have trusted;
one you have not is named and not used. `rashomon wrap pre-commit` judges a
staged change the same way from git's own account of it, and
`--hook FILE` adds that check to a git hook: it only prints unless you add
`--enforce`, which stops a commit that breaks a rule, one whose staged change
git or the check could not read, and any commit made while a spec you trusted
has changed since, until you trust it again or untrust it.

## What a disagreement looks like

Here the tests failed while a helper agent (a subagent) looked through the
code, yet the agent's closing message says the tests pass. The session is built
by `test/acceptance/readme_test.go`, which feeds hook payloads through the real
recorder, and that test fails if this excerpt and the render ever differ. This
excerpt is `rashomon report` exactly as it renders that session:

      the agent's account:
        "Done. I refactored ParseConfig and all tests pass."
      subagents: 1
        agent-a41f (Explore): 3 declarations, 3 executions, 1 Bash
        (these calls do not appear in the main transcript)
      failed calls: 1
        the final message contains none of these 43 words: fail, failed, failing, error, errors, couldn't, could not, unable, not able, didn't, did not, blocked and 31 more of 43 (--json lists them all)
      test runs: 1 (0 ok, 1 failed)

The first line quotes the agent; the rest is rashomon's own record. `--chain`
shows which call failed. The report lists the failure words the summary does
not use; it does not guess why.

Below the excerpt, the full report has a section headed `knew, told, seen`:
what the project knew (its rules, its required checks and its conflicts), what
the agent was told of each, and what was seen. For this session it says that
the failed test check was still broken at the last reading, and that no note
about it was sent to the agent.

## How the notes reach the agent, and when they do not

What this build does today: it records every tool call the agent makes. Before
the agent starts on a request, it tells the agent what the repository declares
about the files the request names: the rules a spec you have trusted sets for
them, and the checks to run before done. At the end of a turn it tells you
whether a test or build passed after the last edit, and when done was claimed
without one. It never blocks a call. The notes and the end-of-turn checks are
its steering layer, AutoSteer. The note before the agent starts reaches it on
every supported version; a note after a call that succeeded on Claude Code
2.1.280 and later; and a note after a failed call on Claude Code 2.1.304 and
later. Where a note is not sent (an older version, a version that failed the
delivery check or could not be read, a subagent's call, an SDK session, or a
session whose surface could not be read, or an event whose notes are withheld as
described next), one line per session tells you a note was built and not sent,
such as:

    rashomon: a note was built and not sent to the agent (Claude Code 2.1.280, PostToolUseFailure; delivery verified from 2.1.304): this version is older. Shown once per session.

At a turn end it also reads Claude Code's transcript in memory, and stores none
of it, to check that each note it sent appears there. If a note is missing at
two turn ends, it stores one small file, `channel-evidence-<event>`, holding
only the Claude Code version, and stops sending notes for that hook event until
a delivery check passes or Claude Code is newer; the line above then tells you.

Two notes need no spec. When the same check fails again after an edit, the note
says how many edits were made between the two failures, or which files they
wrote where the record keeps paths. At a `git commit`, a `git push`,
`gh pr create` or `gh pr edit`, or an MCP server's pull request tool, the note
says which check failed or has no passing run since the last edit. On Claude Code
2.1.280 and later that note goes out with the hook before the call, and Claude
Code hands it to the agent with the call's result, so the agent can correct a
pull request it has just opened; it does not hold the call back. The command
and the pull request's text are read in memory and not stored.

With `CI` set in the environment, a note after a tool call is not sent to the
agent by default, because no one is there to read the copy shown to you; the
note before the agent starts on a request still is. Claude Code's `dontAsk`
permission mode changes neither: it says which tools run without a prompt, not
that nobody is there. Setting `"steer_headless": true` in the
store's `config.json` enables prompt briefs and after-call notes in
`claude -p`, Agent SDK and `CI` runs, and in a `claude -p` or Agent SDK run
the briefing after a compaction that quotes your earlier instructions: there
your instructions are the prompts the calling program gave, which is how such
a session's transcript marks them. No environment variable does: a
repository's committed settings can set a variable for every session opened in
it, and the store's file is yours alone to write. On Claude Code 2.1.354
and later, an attended turn that claims done after an untested edit or a failed
test run, or violates a trusted spec rule, is continued once automatically so
the agent can run the check before stopping (`"continue_untested": false` in
`config.json` turns that off). The end-of-turn check still prints in all modes.

What it does not do yet: learn your architecture or conventions by itself. A
lesson you import and approve at a terminal is sent with a prompt that carries
no preflight note, at most one per prompt and each lesson once a session; it
waits while a preflight note is sent, and with steering off or no agreement to
steering notes it is shown to you and not sent. `rashomon learn replay` counts
the failures and corrections that repeat in your past sessions when you run it,
and prints the lessons they would give, keeping nothing. `rashomon learn mine`
keeps them: when you run it, it reads this project's sessions from where its
last run stopped, keeps the mistakes it finds in the project's learning state
with the words of each command masked, and adds the lessons they make
candidates of at `proposed`. Nothing runs it for you, and a proposed lesson
reaches no agent until you approve it at a terminal
(`rashomon learn approve ID`).

A mined lesson is given after a call, not with a prompt: after a call of the
kind its mistake follows, or after the first failure that matches it; once a
session, and again after a compaction. It is also on trial. While it is on
probation it is given in about half of the sessions where it applies and
withheld in the rest, and once proven it is withheld in about one in ten, so
that the sessions with it can be compared with the sessions without it. At most
five lessons on probation are in play in a project at a time. `rashomon learn
label --closed` writes what each closed session showed, and `rashomon learn
report` prints each lesson's effect, its interval and what the tier rules make
of it. Both run only when you run them, and the report moves no tier.

The measurement holdout is opt-in: it is off unless you set
`RASHOMON_HOLDOUT=on` or a trusted spec carries a `holdout` object.

`RASHOMON_STEER_ARM=off` or `steer` forces the arm of a paired measurement run,
and only on a lab store (one `rashomon measure --prepare` marked); on any
other store it reads as unset, so a repository's settings cannot switch the
holdout off with it.

## Repository specs: trust and declared gates

A repository can declare rules for its paths in `.claude/rashomon/spec.json`:

```json
{"rashomon_spec": 1, "rules": [{"id": "parse-owner", "kind": "protect_path",
  "why": "the parser belongs to the platform team",
  "hard_control": "code review by the platform team", "paths": ["internal/parse"]}]}
```

Its rules only flag to you until you trust the file at a terminal with
`rashomon spec trust .claude/rashomon/spec.json`, which shows its digest and asks
for the first 8 characters. In the next session, a request that names a path
under `internal/parse` gets `spec rules that apply: 'parse-owner' (trusted) 'the
parser belongs to the platform team'` in its note. An edit to the file untrusts
it, and `rashomon spec untrust .claude/rashomon/spec.json` takes the trust back.
rashomon does not enforce a rule; `hard_control` names what does.

A `declared_fact` rule tells the agent something the code does not show. Its
`clause`, at most 160 characters, is given once in a session: at the first write
to a file in `paths` that is neither source nor a test, or when the gate `gate`
names fails.

```json
{"id": "approval-form", "kind": "declared_fact", "gate": "api-compat",
 "paths": ["api/approved_breaking_changes.txt"],
 "clause": "an approval entry repeats the whole line the check prints",
 "why": "a shortened entry matches nothing", "hard_control": "the api-compat job in CI"}
```

The agent is given the clause only once you trust the file.

Any rule may carry `documented_in`, a list of at most 16 files below the project
root that state it to the agent, such as `["CLAUDE.md"]`. It changes no verdict;
`rashomon learn efficacy` reads it.

A gate is a check that should pass after the last edit. Add one beside the rules,
`"gates": [{"id": "unit", "kind": "test", "argv": ["go", "test", "./..."]}]`, and
trust the file again. The note then lists `gates before done: 'go test' (trusted)`,
and a turn that claims done after an edit with no gate run gets the `done was claimed` line.

rashomon also keeps each project's history of checks: a check run in two
sessions within thirty days is required there. In such a project, the first
edit after that check passed in a session gets a note at once:

    ※ rashomon told the agent: "rashomon record: gate 'go' exited 0 earlier in this session (2 min ago); this call then wrote 'internal/a.go'. No later run of the gate is recorded."

## Common questions

**Does it send anything anywhere?** No. It makes no network connection and sends
no telemetry. No package in the rashomon binary, its own or a dependency's,
imports crypto/tls, net, net/http, net/http/httptrace or os/exec, and CI checks
that on every pull request, every push to main and every release tag. The notes
it adds become part of the conversation Claude Code sends to your model provider.

**Can it break my agent?** It never blocks a call, and its hooks exit 0 when
something inside them goes wrong, so Claude Code carries on.

**Why did a passing test not count?** A pipe gives the line the exit status of
its last command, so `pytest -q | tail` exits 0 whether the tests passed or not,
and rashomon cannot take the pass from the exit status. When every stage after
the runner is `tail` (without `-c`), `tee` or a bare `cat`, rashomon reads the
runner's own summary line in the output, in memory, and counts that. It does this
for pytest, `python3 -m unittest`, jest, vitest, `node --test`, `bun test`,
CTest and Pest (`php artisan test` too), which print one summary for the whole
run, and for the check runners ruff, golangci-lint, mypy and govulncheck. `go test`, `cargo test`, `dotnet test` and `mix test` print a result
for each package, target, test assembly or app and none for the whole run. `tee`
and a bare `cat` pass the whole output on, so a pass of theirs behind either
counts. `tail` keeps only the last lines, so a pass behind it may be the last
units' alone and still reads as hidden. A failure of theirs is read behind all
three. Maven, Gradle and `swift test` print a result for each part of the run
too, and then a line for all of it (`BUILD SUCCESS`, `BUILD SUCCESSFUL`, the
`All tests` total): a pass of theirs counts, behind `tail` as well, only with
that line in the output. A `swift test` run whose tests all use Swift Testing
prints no such total, so its pass is not read, and its failure is. From `tsc`,
eslint and `cargo clippy` it reads a failure only, because a clean run of theirs
prints no line that says so. A pass from a piped `make`, `npm run`, yarn or pnpm
still reads as hidden, because a pass line in their output belongs to one step,
not the whole command; their own failure markers (make's
`***`, `npm ERR!`, yarn's `error Command failed`, pnpm's `ERR_PNPM`) do read as a
failure. A piped run read as failed this way, after an earlier green and edits
between the two, raises the same regression note an unpiped failure does, at that
call. The Stop line then names the
runner and where the result came from, for example "python3 -m pytest passed
after the last edit (read from its output; the pipe hid the exit status)". A run
still reads as hidden when a later stage is any other command (`head`, `grep`,
`wc`, `sort`, `cut`), when the output has no summary line (for example `tail -3`
cut it off), when the runner is one rashomon has no summary reader for, and when
`|| true` or `; echo $?` hides the status instead of a pipe.
Running the tests unpiped, or asking the agent to in your CLAUDE.md,
is no longer needed for the pipes above and still gives the exit status for the
rest. With `set -o pipefail;` in front, a line piped to `tail` or `grep` fails
when the tests fail, and rashomon reads its exit status.

Another way of running the same tests does not count as the project's own
command. Where that command is `npm test`, `npx vitest run` is another way.
Where a Makefile has a test target the command is `make test`, and
`go test ./...` is another way. For Maven and Gradle, so is a line with any goal
besides `test`, such as `mvn clean test` or `./gradlew build`. The end line then
says the command was not run after the last edit, even when the tests passed.

After the project's own command fails, a pass typed another way, such as
`pytest -q` after `pytest`, clears the failure only when rashomon saw a file
change in between. A fix made by a script, by `make generate` or by
`git checkout` is not seen as one. One pass of the project's own command clears
it.

**Is it a sandbox or a security tool?** No. It does not stop or contain the
agent, and it cannot stop a determined agent from changing its records.

**Does a commit receipt prove anything?** Not on its own. The
`Rashomon-Receipt` trailer and the note in `refs/notes/rashomon` are unsigned
local advisory records. The trailer's digest says which checkpoint a note holds,
not who wrote it: an agent with a shell runs under your user id, so it can write
both. rashomon keeps no signing key, because the agent could read one too. To
admit a change in CI, verify it independently there, by running the checks again
or with a separate witness such as `altrace-witness`.

**How do I turn it off?** In a terminal outside Claude Code, `rashomon detach`
removes the hook entries and `rashomon purge` also removes the store; both are
refused from an agent session. With the plugin, use `/plugin`.

**How much disk does it use?** At most 512 MiB of runs by default; the oldest
runs go first, each leaving a gap record. `RASHOMON_STORE_CAP_BYTES` sets the
cap in bytes, and `0` keeps everything. The store's `graph/` directory is not
counted and stays until `rashomon purge`. What learning keeps has caps of its
own: 16 MiB for each project and 64 MiB for all of them. A project there is its
git `origin`, normalized, so clones of one repository share a ledger; with no
`origin`, or where only an older ledger of the checkout exists, it is the
checkout.

## Inside a sandbox

A sandbox that limits where Claude Code can write must allow rashomon's store,
or nothing is recorded. With [nono](https://github.com/nolabs-ai/nono):

```sh
mkdir -p ~/.local/state/rashomon
nono run --profile claude --allow ~/.local/state/rashomon -- claude
rashomon report --nono-audit ~/.local/state/nono/audit/<nono session id>/audit-events.ndjson
```

The sandbox section has something to count only when nono filters the
network. In v1.1.0, with nono's `claude` profile, which leaves the network
unfiltered, the trail holds no network event at all, and the section reads
`0 allowed, 0 denied` however many hosts the session reached. From v1.2.0-alpha.1
on, and in `main`, it says `the trail holds no network events` instead. An allowed `http://`
request leaves nothing in the sandbox section. `--chain` still lists its host
under the call if the command named it.

## Commands

| Command | What it does |
| --- | --- |
| `rashomon demo [--full \| --page DIR]` | Play a short example session in a scratch directory and show the catch rashomon makes, with no tokens spent; it touches nothing of yours, `--full` prints every step of the session, and `--page DIR` writes an offline read-only HTML demo bundle (`rashomon-xray.html` and `rashomon-graph.html`) |
| `rashomon watch [--yes] [--show] [--full] [--index]` | Show what installing does; after `y` on the terminal, install the hook entries. `--show` prints that screen and writes nothing, `--full` shows every detail; `--yes` installs without asking (never from an agent session); `--index` then indexes the Git repository you are in, as `graph index --source` does, and without it `watch` names the command where there is no index |
| `rashomon watch --agent <all\|claude\|codex\|cursor\|gemini> [--yes] [--show] [--index]` | The same for another agent on this machine: its hooks are answered with the project brief, what the index holds for a prompt and the rules an edit met, `rashomon mcp` is added to its MCP servers, and its sessions are not recorded. `all` is every agent found here, `claude` (Claude Code) is what `watch` alone does, `gemini` is Antigravity |
| `rashomon status [--json]` | Say what is installed and what the store holds, writing nothing and creating no store; `--json` gives the same as one object |
| `rashomon report [--session S\|last] [--overview \| --full] [--json] [--redact] [--chain] [--timeline] [--ids] [--nono-audit PATH]` | With no flag but `--redact`: the overview of the newest session of this directory's project that holds a checkpoint, or the full text if none does. `--overview` gives that overview, or the one of the session named, and takes no flag but `--session` and `--redact`. `--full`, a named session without `--overview`, `--chain`, `--timeline`, `--ids` and `--nono-audit` give the full text, which opens with a short story, an autosteer block, a block headed `knew, told, seen` (each rule, required check and conflict that was seen broken or kept, the broken first, and whether the agent had been told of it) and a knowledge block (what the project holds, and what the session found or invalidated), the tables below it; `--redact` covers all three blocks. `last` is this project's newest session with a checkpoint; `--json` always has the chain, the timeline and the ids. `--ledger` (with `--session`, and optional `--point stop\|commit\|push\|pr\|subtask`) replays the session's obligation ledger |
| `rashomon digest [--session S] [--prompt P] [--last-assistant-message TEXT \| --stdin]` | Print one turn's record as JSON, at most 8 KiB: what one prompt recorded; read-only |
| `rashomon backtest --sensor ID` | Replay this project's transcript copies (`rashomon bodies on`) through this build's hooks and print each session's fires of steer pattern ID beside the live steer log's; only reads the store |
| `rashomon summary [on \| off] [--user \| --project]` | Say, or set, whether the end-of-turn line prints its value line, for you (`--user`, the default) or for this project; on unless set off; refused from an agent session |
| `rashomon edit-marks [on \| off] [--user]` | Say, or set, whether an edit that moves a test, a skip, an assertion or a suppression is marked in the record, by ids and counts and never its text; for you in every project, with no switch per project; off unless set on; refused from an agent session |
| `rashomon brief [DIR]` | Print the brief a session starting in DIR (the working directory by default) is shown: instruction files, manifests, the test command, the spec, the task and the Go package directories, each line naming the file it came from; writes nothing |
| `rashomon mcp [--dir DIR]` | Serve `autosteer_brief`, `autosteer_impact`, `autosteer_check_conflicts` and `autosteer_audit` over stdin and stdout as a local Model Context Protocol server with no network sockets, for a client that starts it: the project brief, who calls or imports a file or symbol, the rules a plan meets, and the audit card. DIR is the project (default `CLAUDE_PROJECT_DIR`, then the working directory). Each answer leaves one line in the steer log, with its size and no word of it |
| `rashomon xray [--root DIR] [--out FILE] [--explorer FILE] [--graph-root DIR] [--transcripts DIR]... [--sample]` | Read the sessions your coding agents (Claude Code, Codex, Cursor, Antigravity) left on this machine for the repository at DIR (the working directory by default) and its code, and write one page: what was known, what the agent was told and did not follow, and what it was never told. Needs no setup and opens nothing: it prints the file to open (`rashomon-xray.html` by default, and `rashomon-graph.html` beside it; `--explorer ""` writes no second page) |
| `rashomon diagnose [--days N] [--project DIR] [--json] [--redact] [--out-pack DIR]` | Summarize repeated failures, missed gates, and draft rules or gates from this project's sessions (`--json` for structured output, `--redact` to scrub text, `--out-pack` to write candidate files; refused from an agent session when writing a pack); 0 tokens, no network |
| `rashomon wrap --print-shell` | Print a shell script that runs a command, such as an agent with no hooks, between two readings of the project, and says which of your rules and gates its change broke. The script starts the command and your gates; rashomon starts nothing |
| `rashomon wrap begin [--seal]` / `rashomon wrap settle --dir D --seal S --exit N` / `rashomon wrap end --dir D --seal S` | The three steps that script takes: read the project and print the folder D the run is kept in and, with `--seal`, the seal S of what is there; read it again and print the new seal, on a line of its own, and then the shell script of the gates to run; print what was seen and remove D. `settle` and `end` run and report nothing where what is in D is not what S is of. A script printed by an older rashomon runs the command and reports nothing: print it again |
| `rashomon wrap pre-commit [--hook FILE [--enforce \| --remove]]` | Judge a staged change, git's own account of it on stdin, and exit 1 where it breaks a rule, and under a hook added with `--enforce` where it cannot be read or a spec you trusted has changed since; `--hook FILE` adds that check to the git hook in FILE, before what is there, or with `--remove` takes it out again. It only prints unless `--enforce`, which stops a commit that breaks a rule, one whose staged change git or the check could not read, and any made while a spec you trusted has changed since |
| `rashomon graph index [--source] [DIR]` | Build `DIR/.rashomon/graph.jsonl` (DIR is the working directory by default) from `DIR/.rashomon/graph.json`, which it also writes, from the repository's manifest files, when it is not there; a Go repository needs `pgraph sync DIR` first, or `--source`, which reads its Go files with no call proven |
| `rashomon graph brief --prompt TEXT [--tf\|--idf\|--lessons] [DIR]` | Print the brief the prompt hook would deliver for TEXT from DIR, with its explanation; the flag picks the scorer (the hook reads `RASHOMON_GRAPH_SCORER`) |
| `rashomon graph view [--out FILE] [DIR]` | Write the page that draws the repository's projects and what uses what (`rashomon-graph.html` by default), from the index, or from the source where there is none; prints the file to open. The page also replays the session with the most edits: your requests and the agent's commands are in it, so read it before you share it |
| `rashomon graph impact NAME [DIR]` | Say who depends on one symbol, contract or table, directly and in up to 3 steps: the proven count and the one with possible uses apart, `unknown` where the files that could hold a use were not read, and which files those are |
| `rashomon graph workspace [--write] [DIR]` | List the git repositories beside DIR (the working directory by default) and the routes, tables, events and packages they share, from each one's index and root manifests; writes nothing. `--write`, or `rashomon graph workspace init`, writes `DIR/.rashomon/workspace.json`, and never replaces one already there |
| `rashomon graph enrich --request FILE [--knowledge] [--items N] [DIR]` | Write FILE, a question for a model of your choice: which words people use for this code. FILE holds symbol names, signatures, comments and file paths, and with `--knowledge` the text of the decisions and lessons; rashomon sends it nowhere |
| `rashomon graph enrich --request FILE --answer FILE [DIR]` | Check the model's answer to that question against the code and write the rows that hold to `.rashomon/lexicon.json`, which the prompt brief reads; every other row is named with why |
| `rashomon graph knowledge import FILE...` | Write the decisions, lessons and requirements that FILE... hold (a failure ledger, decision lines, a directory of decision records, a truth table) under `.rashomon/knowledge/` of the index at or above the working directory, then index again; a new row is held until you trust it. A `team-pack.json` is one such FILE: it is refused whole unless its SHA-256 digest matches, it expires within 90 days, and it is this repository's or an organisation's |
| `rashomon graph knowledge trust [--all] [ID...]` | With no ID, list the rows held, which the agent is not sent until you trust them; with IDs, or `--all`, show each row whole on the terminal; they count as trusted once the digest's first 8 characters are typed back there, until their words or files change |
| `rashomon graph knowledge untrust ID...` | Take that trust back |
| `rashomon why [--session S\|last] [--json] [--redact] ID-PREFIX` | Say why one note fired: its pattern and key, the state it ended in, the calls it cites and the gate or rule it came from; reads, writes nothing |
| `rashomon steer [off \| on] [--user \| --project]` | Say whether the notes to your agent are on, or turn them off or on; off sends the agent no note and shows you what it would have said, while recording goes on; refused from an agent session |
| `rashomon steer on --repair` | Replace a `config.json` that does not read, after asking on your terminal; until then the notes are off |
| `rashomon steer explain` / `rashomon steer log [--all] [--json]` | Say why the last note was or was not printed, or list the last 20 decisions (`--all`: every one); never a note's text |
| `rashomon scorecard [--json]` | Count what the notes did, by pattern: sent to the agent, shown to you only, held out, or not printed, and why; counts only |
| `rashomon measure --prepare [--home DIR]` | Mark the store at DIR (default: this process's) as a measurement lab, the only store whose hooks honour `RASHOMON_STEER_ARM`; writes that one file |
| `rashomon measure pair --session ID --arm off\|steer [--home DIR] [--config DIR]` | Compare two sessions of a paired run side by side, from the record and the transcripts, by giving `--session ID --arm off\|steer` twice, once per arm; each `--arm` is the `RASHOMON_STEER_ARM` its session ran under, `--home` its store and `--config` its Claude Code directory; `--json` for JSON; counts only, writes nothing |
| `rashomon measure guardrails FILE` | Per lesson or note pattern, print the effect and the five guardrails, treated against holdout, from FILE's session rows, and flag a positive effect that breaks one; writes nothing |
| `rashomon spec trust [PATH]` / `rashomon spec untrust [PATH]` | Trust a repository spec at its current digest, or take that trust back; both refused from an agent session |
| `rashomon lessons [--json]` | List this project's lessons by tier, proven first, each with the day it entered and its fires; a ledger written by anything but rashomon is said quarantined first |
| `rashomon learn` | List this project's lessons: each one's tier, its labels and the 95% bound that moves it |
| `rashomon learn off \| on [--user \| --project]` | Turn learning off or on, for you (the default) or for this project; off gives the agent no lesson and refuses `learn mine`, `import`, `label`, `propose` and `ingest`, while `learn`, `learn report` and `learn replay` still read; refused from an agent session |
| `rashomon learn approve ID` | Show lesson ID and a one-time code on the terminal; the lesson may reach the agent only once that code is typed back there |
| `rashomon learn withdraw ID` | The same, to stop an approved lesson: once the code is typed back, it no longer reaches the agent until it is approved again |
| `rashomon learn import FILE` | Add a shared lessons file's rows at `proposed`; FILE may be a `team-pack.json`, refused whole unless its SHA-256 digest matches, it expires within 90 days, and it is this repository's or an organisation's. Every row it adds is marked as text nobody here has cleared, whatever the file says of it, so `learn promote` asks for `--scrub` and `learn share` refuses it until then |
| `rashomon learn label SESSION` | Label each lesson or decision the session's graph brief delivered by whether the session then wrote a path its line named, and each lesson given at its trigger by whether the mistake came back after it: that part reads the session's transcript and keeps no word of it |
| `rashomon learn label --closed` | Label SESSION for each closed session of this project that a lesson's line is in; a session still open is left for a later run |
| `rashomon learn replay [--days N] [--agent NAME] [--label FILE]` | Count the mistakes in the last N days (default 14) of sessions on this machine and print the lessons they would give, with `<*>` for each word of a command that rashomon does not know: read here, written nowhere, 0 tokens; `--agent` reads `claude-code` (the default), `codex`, `cursor`, `gemini` or `all`; `--label` writes a sample to a new FILE for you to mark, and `rashomon learn replay --score FILE` reads the marks back |
| `rashomon learn report [--apply]` | Print each lesson's effect, its interval and what the tier rules make of it; writes nothing. The interval that moves a tier needs 8 developers; with fewer, the line gives one over your own sessions instead, from 4 pairs an arm, which moves no tier. `--apply` makes the tier moves those rules name, once you type back a one-time code shown on the terminal, and keeps the verdicts in `effects.json`; refused while learning is off |
| `rashomon learn corrections [--draft] [--json]` | Count the acts you stopped, refused or turned back in the sessions `learn mine` has read, and draft a `forbid_command` or `protect_path` rule for each one corrected in 3 sessions on 2 days; `--draft` prints the drafts as a spec file for you to read and add; writes nothing, and gives the agent nothing |
| `rashomon learn efficacy [--since DUR] [--json]` | For each rule a file of instructions states, by a `<!-- rashomon:RULE_ID -->` marker in it or by `documented_in` in the spec, say whether that file was loaded when a call broke the rule; `unknown` unless this project's sessions recorded their loads, which needs an `InstructionsLoaded` hook calling `rashomon probe instructions` (not installed by `watch`; silent `exit 0`, empty stdout, records path and first-1-MiB SHA-256 hash at record scope v5) and agreement to record paths; `protect_path` rules without violations report `unknown`; writes nothing |
| `rashomon learn mine [--days N] [--budget 2s] [--agent NAME] [--mode preventive\|corrective]` | Keep the mistakes in this project's last N days of sessions, read from where the last run stopped, and add the lessons they make candidates of at `proposed`; `--agent` says whose sessions: `claude-code` (the default), `codex`, `cursor`, `gemini` or `all`; `--mode` sets proposed lessons' delivery mode (`preventive` by default, or `corrective`); a repository inside this one is a project of its own; read only, 0 tokens; refused from an agent session, and in your home directory or one above it |
| `rashomon learn propose [ID]` | Write a request to reword each proposed lesson's text (or lesson ID's) for your own agent to answer with `/autosteer:propose`; no model is called here; refused from an agent session |
| `rashomon learn ingest` | Read the answers, check each text as a lesson is checked, and keep the ones that pass, still at `proposed`; refused from an agent session |
| `rashomon learn promote ID --to repository\|organisation [--scrub]` | Move an approved lesson one tier wider, personal to repository to organisation, once you type back a one-time code shown on the terminal; a lesson whose text came from tool output, a team pack or `learn import` is refused without `--scrub`, which says you have read that text; refused while learning is off |
| `rashomon learn share ID --out FILE` | Print one approved lesson as a bundle and its SHA-256, then write those same bytes to FILE once you type back a one-time code; it holds the lesson's id, text, fix, tier and label counts and the date, and no session, install or command line; rashomon sends it nowhere |
| `rashomon learn sources` | Count the review, ticket, wiki and git-export records you placed under `sources/` in the store, and what each gives; reads them, writes nothing |
| `rashomon learn brief-fit FILE [--weights OUT]` | Fit the brief's line weights from labelled rows (ndjson, label 1 if the fact was later needed) and write the five numbers to `.rashomon/rank.json` in this repository, or to OUT; the store keeps none of it. The prompt brief orders its related lines by the repository's file; without one, or with one that does not read, it uses its own order, and `rashomon graph brief` says which |
| `rashomon learn brief-eval FILE [--weights IN]` | Print recall at 3 and 6 of the rows in FILE ranked by the repository's weights, or IN's; the default weights where there is no file; writes nothing |
| `rashomon learn fold FILE` | Print the session transcript FILE's root; read only |
| `rashomon consent [UNIT [off]] [--yes] [--show] [--full]` | Show the install screen again, opening with what changed since you last agreed, and record consent after `y`; UNIT is `bodies` or `share.outcomes` and asks for that alone, and `off` withdraws it; refused from an agent session, `off` included |
| `rashomon pause` / `rashomon resume` | Stop and restart recording on this machine, leaving a record of the change; both refused from an agent session |
| `rashomon forget --host H \| --since T \| --before T \| --bodies` | Erase the calls that named a host, records by time, or this project's transcript copies |
| `rashomon bodies on [--max-bytes N] \| off \| status` | Copy this project's transcripts into the store at session end, evicting the oldest to keep every copy within N bytes (default 2 GiB); `off` stops, keeping the copies (`forget --bodies` removes them); `status` counts them; on and off are refused from an agent session |
| `rashomon spend [--days N] [--json]` | Estimate what the last N days of Claude Code usage would cost at API list prices; writes nothing |
| `rashomon audit [--days N]` | Count what you corrected your agent for in the last N days (default 14) of Claude Code sessions on this machine: read here, written nowhere, 0 tokens; prints a card you can copy |
| `rashomon audit --keep [--days N]` | Count the N days before rashomon was set up and keep that in the store: your before count |
| `rashomon receipt on \| trailer \| note DIGEST` | Print the git hooks that put a receipt on each commit, the trailer naming the latest checkpoint, or that checkpoint; runs no git. A receipt is [unsigned and advisory](#common-questions) |
| `rashomon share build outcomes --out FILE` | Write counts of the notes given to the agent, by pattern; needs `rashomon consent share.outcomes` |
| `rashomon detach [--agent NAME] [--install ID \| --all]` | Remove the hook entries, Claude Code's and every other agent's, leaving everything else as found; `--agent NAME` removes one agent's alone, `--install ID` removes one install's entries and reads no store, `--all` every entry carrying a rashomon install; refused from an agent session |
| `rashomon purge [--yes] [--binary]` | Detach, then remove the store and the directories `watch` created; refused from an agent session |
| `rashomon version` | Print the version: the module version for a `go install` build (for example `1.2.1-AutoSteer.0.<time>-<commit>`: Go names a later commit after the newest tag it can read as a version), the release version for a release binary; a local `go build` in a clone prints the version Go derives from the last tag and the commit, and `dev` only when the build carries none |

`rashomon --help` shows the commands to start from, and `rashomon help --all`
every command with its main flags.
