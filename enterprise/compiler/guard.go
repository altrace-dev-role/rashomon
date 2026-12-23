package compiler

import (
	"fmt"
	"strconv"
	"strings"
)

const exactScript = `#!/bin/sh
# %s
# From %s pull request %d, fixed in %s.
#
# usage: %s.sh <list> <findings>
# Every line of <list> that is not blank or a comment must be, whole, one line
# of <findings>. Exit 0: it is. Exit 1: it is not. Exit 2: nothing to check by.
set -eu
[ -n "${1-}" ] && [ -n "${2-}" ] || { echo "usage: list findings" >&2; exit 2; }
list=$1
found=$2
[ -f "$list" ] || exit 0
[ -r "$found" ] || { echo "cannot read $found" >&2; exit 2; }
status=0
n=0
while IFS= read -r line || [ -n "$line" ]; do
  n=$((n + 1))
  case $line in
  '' | '#'*) continue ;;
  esac
  if ! grep -Fxq -e "$line" -- "$found"; then
    printf '%%s:%%s: not a whole line of the current findings: %%s\n' "$list" "$n" "$line" >&2
    status=1
  fi
done <"$list"
exit "$status"
`

const protectedScript = `#!/bin/sh
# %s
# From %s pull request %d, fixed in %s.
#
# usage: %s.sh <changed>
# <changed> holds one changed path a line. Exit 1: a protected one is in it
# and nothing that generates it is.
set -eu
[ -n "${1-}" ] || { echo "usage: changed" >&2; exit 2; }
changed=$1
[ -r "$changed" ] || { echo "cannot read $changed" >&2; exit 2; }
%sstatus=0
while IFS= read -r line || [ -n "$line" ]; do
  case $line in
  %s)
    printf '%%s: protected, not to be edited by hand\n' "$line" >&2
    status=1
    ;;
  esac
done <"$changed"
exit "$status"
`

// patterns is the case arm matching each path and what is under it.
func patterns(paths []string) string {
	var out []string
	for _, p := range paths {
		p = strings.TrimSuffix(p, "/")
		out = append(out, quote(p), quote(p+"/")+"*")
	}
	return strings.Join(out, " | ")
}

// regenerated is the lines that pass a change which touches a source.
func regenerated(sources []string) string {
	if len(sources) == 0 {
		return ""
	}
	match := ""
	for _, s := range sources {
		match += " -e " + quote(s)
	}
	return "grep -Fxq" + match + ` -- "$changed" && exit 0` + "\n"
}

// Script is the check itself.
func Script(r Rule, p Provenance) string {
	if r.Shape == OwnerApproval {
		return ownerScript(r, p)
	}
	if r.Shape == Protected {
		return fmt.Sprintf(protectedScript, r.Title, p.Repo, p.PR, p.Commit, r.Slug, regenerated(r.Sources), patterns(r.Paths))
	}
	return fmt.Sprintf(exactScript, r.Title, p.Repo, p.PR, p.Commit, r.Slug)
}

// Action is the workflow that runs the check on every pull request. A command
// that fails and prints nothing fails the job: an empty list of findings must
// not come from a tool that never ran.
func Action(r Rule) string {
	if r.Shape == OwnerApproval {
		return ownerAction(r)
	}
	steps := ""
	script := ".altrace/guards/" + r.Slug + ".sh"
	if r.Shape == Protected {
		steps = `      - name: List what the pull request changes
        run: git diff --name-only "origin/$GITHUB_BASE_REF...HEAD" > "$RUNNER_TEMP/changed.txt"
      - name: Check
        run: |
          sh ` + script + ` "$RUNNER_TEMP/changed.txt"
`
	} else {
		var words []string
		for _, a := range r.Command {
			words = append(words, quote(a))
		}
		steps = fmt.Sprintf(`      # Install %s before this step.
      - name: List the current findings
        run: |
          %s > "$RUNNER_TEMP/findings.txt" || test -s "$RUNNER_TEMP/findings.txt"
      - name: Check
        run: |
          sh %s %s "$RUNNER_TEMP/findings.txt"
`, r.Command[0], strings.Join(words, " "), script, quote(r.File))
	}
	return "name: " + strconv.Quote("guard: "+r.Slug) + `
on: pull_request
permissions:
  contents: read
jobs:
  guard:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
` + steps
}

// Cedar is the rule as a policy, for a host that asks a policy engine. A rule
// about paths denies the write itself; an owner rule decides the merge. A rule
// about a file's contents has none: no request says enough to decide it.
func Cedar(r Rule) string {
	if r.Shape == OwnerApproval {
		return ownerPolicy(r)
	}
	if r.Shape != Protected {
		return ""
	}
	var when []string
	for _, p := range r.Paths {
		p = strings.TrimSuffix(p, "/")
		when = append(when, "resource.path == "+strconv.Quote(p), "resource.path like "+strconv.Quote(p+"/*"))
	}
	return fmt.Sprintf(`// %s
forbid (
  principal is Agent,
  action == Action::"write_file",
  resource is File
)
when {
  %s
};
`, r.Title, strings.Join(when, " ||\n  "))
}
