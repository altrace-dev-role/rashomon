#!/bin/sh
# rkrepo.sh source SOURCE PINS | make DIR PINS SOURCE | check REPO PINS: each run's own repository.
#
# Why. run.sh adds an arm's tree with git worktree add, and a linked worktree shares its repository's refs and objects.
# An arm holds Bash (T1_ALLOWED_TOOLS), so every commit its repository holds is one command away from it. A repository
# that holds main lets an arm read the code it is asked to write, and a repository shared by several arms lets a later arm
# read an earlier arm's commits. Whether an arm writes into its repository is unmeasured, so nothing here rests on it: run.sh
# makes one repository per run, at RUN/repo, from RK_REPO_SOURCE (no default), and no run shares it with another.
#
# source SOURCE PINS: the cheap check, run before any side effect (run.sh before its run directory, smoke.sh, j1live.sh and
# batch.sh before their meter gate, mkdir and gocache clone), so a launch that will be refused costs nothing first. Exit 2
# when SOURCE is not a directory in a git repository; exit 1, naming the commit, when it does not hold a pinned commit.
# A URL (anything with ://) is not read here: it is said, not checked, and make is the proof. A fetch by sha from a hosted
# remote is not measured; only file:// from a local clone is.
# make DIR PINS SOURCE: SOURCE is required. DIR is made here (an existing path is refused), git init, then one git fetch from
# SOURCE (a path or a URL) of each commit sha the slice's PINS file names, by sha, onto a branch of its own. Nothing else is
# fetched: no tag, no other branch, no later commit. The fetch writes no reflog and its FETCH_HEAD is removed, so no file in
# DIR names SOURCE. The check below then runs on the result. One make is about one second and 9 MiB for T1c's pins.
# check REPO PINS: exit 1, naming this script, unless both hold:
#   (a) the sorted git rev-list --all of REPO (every ref and HEAD) equals the sorted git rev-list of the pinned commits;
#   (b) the count of every object REPO stores (git cat-file --batch-all-objects, which counts an alternates store as well)
#       equals the count git rev-list --objects reaches from the pinned commits.
# (a) says what an arm would read from a ref; (b) catches what no ref names, an unreferenced object or a shared store.
# run.sh calls check once, after make and before its worktree add. Nothing after that: cleanup.sh and j3.sh read the
# repository with no guard, because an arm may have written an object into it and they must still work.
# The pinned commits are the 40-hex values of the variables in PINVARS that PINS sets; a value that is not one (TBD) is
# left out and said. This file holds no sha: the shas come from the PINS file, which H-113 excuses by its path.
set -u
HERE=$(cd "$(dirname "$0")" && pwd)
PINVARS="T1_TREE_SHA T1_R_BIN_SHA T1_G_BIN_SHA T1_G_PGRAPH_SHA T1_PGRAPH_SHA T1_MAIN_M_SHA"

usage() { echo "usage: rkrepo.sh source SOURCE PINS | make DIR PINS SOURCE | check REPO PINS" >&2; exit 2; }

# pinshas PINS: the pinned commit shas, one per line, sorted and unique. PINS is sourced in a subshell.
pinshas() {
  pinsfile=$(cd "$(dirname "$1")" 2> /dev/null && pwd)/$(basename "$1")
  [ -f "$pinsfile" ] || { echo "rkrepo.sh: no pins file $1" >&2; return 1; }
  (
    . "$pinsfile"
    for name in $PINVARS; do
      eval "value=\${$name:-}"
      case "$value" in
        '') ;;
        *[!0-9a-f]*) echo "rkrepo.sh: $name is [$value], not a commit sha; left out of the pin set" >&2 ;;
        *) if [ ${#value} = 40 ]; then echo "$value"; else echo "rkrepo.sh: $name is [$value], not 40 hex digits; left out of the pin set" >&2; fi ;;
      esac
    done
  ) | LC_ALL=C sort -u
}

refuse() {
  echo "rkrepo.sh: $repo is refused as a run repository: $*" >&2
  echo "rkrepo.sh: an arm's worktree shares its repository's refs and objects, so a run's repository must hold the pinned history and nothing else; run.sh makes one from RK_REPO_SOURCE, or by hand: sh $HERE/rkrepo.sh make DIR $pins SOURCE" >&2
  exit 1
}

case "${1:-}" in
source)
  src=${2:-}; pins=${3:-}
  [ -n "$src" ] && [ -n "$pins" ] || usage
  shas=$(pinshas "$pins") || exit 2
  [ -n "$shas" ] || { echo "rkrepo.sh: $pins names no commit sha" >&2; exit 2; }
  case "$src" in
    *://*) echo "rkrepo.sh: SOURCE $src is a URL; its pinned commits are not checked here, and make fetches them by sha" >&2; exit 0 ;;
  esac
  srcdir=$(cd "$src" 2> /dev/null && pwd) || { echo "rkrepo.sh: SOURCE $src is not a directory" >&2; exit 2; }
  git -C "$srcdir" rev-parse --git-dir > /dev/null 2>&1 || { echo "rkrepo.sh: SOURCE $src is not a git repository" >&2; exit 2; }
  for sha in $shas; do
    git -C "$srcdir" cat-file -e "$sha^{commit}" 2> /dev/null || { echo "rkrepo.sh: SOURCE $src does not hold the pinned commit $sha; every run made from it would be refused" >&2; exit 1; }
  done
  echo "rkrepo.sh: SOURCE $src holds each pinned commit ($(printf '%s\n' "$shas" | wc -l | tr -d ' '))"
  ;;
make)
  dir=${2:-}; pins=${3:-}; src=${4:-}
  [ -n "$dir" ] && [ -n "$pins" ] && [ -n "$src" ] || usage
  shas=$(pinshas "$pins") || exit 2
  [ -n "$shas" ] || { echo "rkrepo.sh: $pins names no commit sha" >&2; exit 2; }
  case "$src" in
    *://*) url=$src ;;
    *)
      srcdir=$(cd "$src" 2> /dev/null && pwd) || { echo "rkrepo.sh: SOURCE $src is not a directory" >&2; exit 2; }
      url=file://$srcdir
      ;;
  esac
  mkdir "$dir" || { echo "rkrepo.sh: $dir exists or cannot be made; pick a new DIR" >&2; exit 2; }
  git -c init.defaultBranch=main init -q "$dir" || exit 1
  git -C "$dir" config gc.auto 0
  idx=0
  set --
  for sha in $shas; do idx=$((idx + 1)); set -- "$@" "+$sha:refs/heads/pin-$idx"; done
  git -C "$dir" -c core.logAllRefUpdates=false fetch -q --no-tags "$url" "$@" || { echo "rkrepo.sh: the fetch from $url failed; $dir is left as it is" >&2; exit 1; }
  rm -f "$dir/.git/FETCH_HEAD"
  sh "$0" check "$dir" "$pins" || exit 1
  ;;
check)
  repo=${2:-}; pins=${3:-}
  [ -n "$repo" ] && [ -n "$pins" ] || usage
  shas=$(pinshas "$pins") || exit 2
  [ -n "$shas" ] || refuse "$pins names no commit sha"
  git -C "$repo" rev-parse --git-dir > /dev/null 2>&1 || refuse "it is not a git repository"
  for sha in $shas; do
    git -C "$repo" cat-file -e "$sha^{commit}" 2> /dev/null || refuse "it does not hold the pinned commit $sha"
  done
  tmp=$(mktemp -d "${TMPDIR:-/tmp}/rkrepo.XXXXXX") || exit 2
  trap 'rm -rf "$tmp"' EXIT
  git -C "$repo" rev-list --all > "$tmp/all" || refuse "git rev-list --all failed"
  git -C "$repo" rev-list $shas > "$tmp/want" || refuse "git rev-list over the pinned commits failed"
  LC_ALL=C sort -o "$tmp/all" "$tmp/all"
  LC_ALL=C sort -o "$tmp/want" "$tmp/want"
  commits=$(wc -l < "$tmp/want" | tr -d ' ')
  cmp -s "$tmp/all" "$tmp/want" || refuse "(a) its refs and HEAD reach $(wc -l < "$tmp/all" | tr -d ' ') commits and the pinned history is $commits"
  stored=$(git -C "$repo" cat-file --batch-all-objects --batch-check | wc -l | tr -d ' ')
  reached=$(git -C "$repo" rev-list --objects $shas | wc -l | tr -d ' ')
  { [ "$reached" -gt 0 ] && [ "$stored" = "$reached" ]; } || refuse "(b) it stores $stored objects and the pinned history reaches $reached"
  echo "rkrepo.sh: $repo holds the pinned history and nothing else ($commits commits, $stored objects)"
  ;;
*) usage ;;
esac
