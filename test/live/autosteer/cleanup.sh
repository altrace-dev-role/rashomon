#!/bin/sh
# cleanup.sh NAME: remove a judged run's scratch worktree and its own repository, each by exact path. The run directory's
# other files stay. Run it after the judges: j3.sh diffs the arm's tree and adds the stop root through RUN/repo, so both are
# needed until judging ends. judge/stop, a worktree of RUN/repo, is left as plain files with a gitdir pointer to a repository
# that is gone; nothing reads it as a worktree after this.
set -u
NAME=${1:?NAME}
case "$NAME" in ''|.*|*[!A-Za-z0-9._-]*) echo "cleanup.sh: NAME [$NAME] is not a plain run name" >&2; exit 2 ;; esac
RK_RUNS=${RK_RUNS:-/tmp/rk-autosteer/runs}
D=$RK_RUNS/$NAME
[ -d "$D/tree" ] || { echo "cleanup.sh: no tree under $D" >&2; exit 2; }
# No guard on the repository's content: a run may have written an object into it, and cleanup must still be able to remove it.
# It must be the real directory run.sh made, holding a .git directory, and not a link.
{ [ -d "$D/repo/.git" ] && [ ! -L "$D/repo" ]; } || { echo "cleanup.sh: $D/repo is not a repository run.sh made; nothing removed" >&2; exit 2; }
git -C "$D/repo" worktree remove --force "$D/tree" || exit 1
rm -rf "$D/repo"
[ ! -e "$D/repo" ] || { echo "cleanup.sh: $D/repo is still present after its removal" >&2; exit 1; }
echo "removed $D/tree and $D/repo"
