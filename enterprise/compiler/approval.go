package compiler

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// safeLogin is a GitHub user name. It ends up quoted in shell, and nothing
// outside this alphabet is let through.
var safeLogin = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`) })

func (r Rule) checkOwners() error {
	if len(r.Approvers) == 0 {
		return refuse("an owner-approval rule names who may approve")
	}
	for _, a := range r.Approvers {
		if !safeLogin().MatchString(a) {
			return refuse("approver %q", a)
		}
	}
	return checkPath(r.File)
}

const approvalScript = `#!/bin/sh
# %s
# From %s pull request %d, fixed in %s.
#
# usage: %s.sh <added> <approvers>
# <added> holds the lines a pull request adds to %s, <approvers> the logins
# whose approval stands on its head commit. Exit 1: an entry was added and no
# owner approved it. Exit 2: nothing to check by.
set -eu
[ -n "${1-}" ] && [ -n "${2-}" ] || { echo "usage: added approvers" >&2; exit 2; }
added=$1
approvers=$2
[ -r "$added" ] || { echo "cannot read $added" >&2; exit 2; }
[ -r "$approvers" ] || { echo "cannot read $approvers" >&2; exit 2; }
grep -Eqv '^[[:space:]]*(#|$)' -- "$added" || exit 0
grep -Fxqi%s -- "$approvers" && exit 0
echo %s >&2
exit 1
`

func ownerScript(r Rule, p Provenance) string {
	owners := ""
	for _, a := range r.Approvers {
		owners += " -e " + quote(a)
	}
	said := r.File + ": an entry was added and none of its owners approved this commit: " + strings.Join(r.Approvers, ", ")
	return fmt.Sprintf(approvalScript, r.Title, p.Repo, p.PR, p.Commit, r.Slug, r.File, owners, quote(said))
}

const approvalPolicy = `// %[1]s
// Checked for Cedar syntax only: this has not been run by a policy engine, and
// the check script is what enforces. A host that runs it supplies
// resource.adds_entries_to, the files a pull request adds entries to (comments
// and blank lines are not entries), and context.head_approvers, the logins, in
// lower case, whose approval stands on its head commit.

// This grants the merge of such a pull request. Delete it if your own policies
// already permit merges, and keep the forbid.
@id("%[2]s-owner-approved")
permit (
  principal,
  action == Action::"merge",
  resource is PullRequest
)
when {
  resource.adds_entries_to.contains(%[3]s) &&
  context.head_approvers.containsAny([%[4]s])
};

@id("%[2]s-unapproved")
forbid (
  principal,
  action == Action::"merge",
  resource is PullRequest
)
when {
  resource.adds_entries_to.contains(%[3]s)
}
unless {
  context.head_approvers.containsAny([%[4]s])
};
`

// ownerPolicy is the separation of duties: an entry merges only with an
// owner's approval. GitHub logins differ by case only in how they are written,
// and Cedar compares strings exactly, so both sides are lower case.
func ownerPolicy(r Rule) string {
	owners := make([]string, len(r.Approvers))
	for i, a := range r.Approvers {
		owners[i] = strconv.Quote(strings.ToLower(a))
	}
	return fmt.Sprintf(approvalPolicy, r.Title, r.Slug, strconv.Quote(r.File), strings.Join(owners, ", "))
}

// ownerAction is the workflow. Every value from the event reaches the shell as
// a variable, never as text in the script, and each command that can fail
// writes a file first, so a failure stops the job instead of leaving an empty
// list that reads as "nothing added". The guard runs as the base branch has it,
// so a pull request cannot rewrite its own check. It can still edit this
// workflow: require an owner's review of .github/workflows and .altrace.
func ownerAction(r Rule) string {
	script := ".altrace/guards/" + r.Slug + ".sh"
	return "name: " + strconv.Quote("guard: "+r.Slug) + `
on:
  pull_request:
  pull_request_review:
    types: [submitted, dismissed]
permissions:
  contents: read
  pull-requests: read
jobs:
  guard:
    runs-on: ubuntu-latest
    env:
      BASE: ${{ github.event.pull_request.base.ref }}
      HEAD: ${{ github.event.pull_request.head.sha }}
      NUMBER: ${{ github.event.pull_request.number }}
      GH_TOKEN: ${{ github.token }}
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
          ref: ${{ github.event.pull_request.head.sha }}
      - name: List what the pull request adds
        run: |
          git diff --text --no-ext-diff --no-textconv --no-renames --unified=0 "origin/$BASE...$HEAD" -- ` + quote(r.File) + ` > "$RUNNER_TEMP/diff"
          awk '/^diff /{h=0} /^@@/{h=1;next} h && /^\+/{print substr($0,2)}' "$RUNNER_TEMP/diff" > "$RUNNER_TEMP/added.txt"
      - name: List who approved this commit
        run: |
          gh api --paginate "repos/$GITHUB_REPOSITORY/pulls/$NUMBER/reviews" > "$RUNNER_TEMP/reviews.json"
          test -s "$RUNNER_TEMP/reviews.json"
          jq -rs --arg head "$HEAD" 'add | map(select(.state != "COMMENTED" and .state != "PENDING")) | group_by(.user.login) | map(last)
            | map(select(.state == "APPROVED" and .commit_id == $head)) | .[].user.login' "$RUNNER_TEMP/reviews.json" > "$RUNNER_TEMP/approvers.txt"
      - name: Check
        run: |
          git show "origin/$BASE:` + script + `" > "$RUNNER_TEMP/guard.sh" 2>/dev/null || cp ` + script + ` "$RUNNER_TEMP/guard.sh"
          sh "$RUNNER_TEMP/guard.sh" "$RUNNER_TEMP/added.txt" "$RUNNER_TEMP/approvers.txt"
`
}
