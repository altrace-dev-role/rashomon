#!/bin/bash
# REANCHOR RUNNER JOB r1, lane D (karthik-dd). The hosted-runner variant of the Mac job reanchor-job.sh
# (sha16 3baec2e8f20a0ef1, run on the Mac under golock). Same CI run (48998848585), same tree (e15edc50, the head
# of that run), same ten steps, same nine GO predicates, same predicted.json, same row lists, same check_diff.py.
# It runs the repo's own tool, scripts/reanchor.sh, twice per platform (a report, then the write), then checks the
# written file against predicted.json field by field. It never pushes, never commits and never runs git checkout:
# the result is a patch in the output directory, and karthik-43 turns that patch into the job commit.
#   live   : OUT_DIR=NEWDIR TREE_DIR=TREE bash reanchor-runner.sh <sha16 of this file> live
#   dry    : OUT_DIR=NEWDIR bash reanchor-runner.sh <sha16> dry     (pins, tools, run artifacts; no tree, no Go)
#   wdtest : OUT_DIR=NEWDIR bash reanchor-runner.sh <sha16> wdtest  (step_runner.py, run_step, the predicates, the
#            artifact files and the patch round trip, on stand-ins and a scratch git repo; no Go)
# Never edit this file after it is queued: arg 1 is its own sha16, and it pins every other file of its directory.
# STEPS (live), each under step_runner.py (a timeout only) with GOPROXY=off GOTOOLCHAIN=local GOFLAGS empty:
#    1 go-version     go version                      (want go1.27.5; the only step whose failure stops the job)
#    2 report-linux   scripts/reanchor.sh 48998848585 --platform linux/amd64 --report --rows ROWS-LINUX   (writes nothing)
#    3 report-macos   the same for darwin/arm64 and ROWS-MACOS
#    4 write-linux    scripts/reanchor.sh 48998848585 --platform linux/amd64 --rows ROWS-LINUX   (tool, reviewsync, go generate)
#    5 write-macos    the same for darwin/arm64
#    6 check-diff     python3 -I -B check_diff.py TREE BASE predicted.json r1
#    7 gofmt          gofmt -l internal/budget          (want no output)
#    8 test-budget    go test -count=1 ./internal/budget
#    9 test-perf-file go test -count=1 -run '^TestRES36' ./test/perf     (file tests only)
#   10 test-hygiene   go test -count=1 -run '^(TestH113_NoCommittedFixtureCarriesASecretOrAnAccountShape|TestH113_AReviewedEntryExcusesOneValueInOneFile)$' ./test/acceptance
# Every step but go-version runs to its end whatever its rc, so one run gathers every result.
# OUTPUT (OUT_DIR, uploaded whole as one artifact): summary.txt, steps.tsv, NN-label.log per step, reanchor.patch
#   (git diff --full-index --binary of the three files against the base), files/ (the three written files at their
#   repo paths), sha256.txt (sha256 of each file and of the patch, relative to OUT_DIR), blobs.txt (git blob ids of
#   the three files), git-status.txt (git status --porcelain), go-version.txt.
# EXIT CODES: 2 usage; 4 a pin differs or a precondition failed; 1 a step failed or a predicate is no (HOLD); 0 GO.
set -o noclobber
export GOPROXY=off GOTOOLCHAIN=local GOFLAGS=
here=$(cd "$(dirname "$0")" && pwd)
h256() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi; }
h16() { h256 "$1" | cut -c1-16; }
selfh=$(h16 "$0")
mode=${2:-}
tree=${TREE_DIR:-}
rd=${OUT_DIR:-}
runid=48998848585
want_head=e15edc50f082e8bb1ac16870d19f9be32ae4d4a4
want_blob=3a68566546a2ea92aab7980f8c6433fd72b5ec71
want_gv=go1.27.5
repo=altrace-dev-role/rashomon
f1=internal/budget/budgets_gen.go
f2=test/perf/budgets.json
f3=test/tools/hygiene/reviewed.txt
case $mode in live|dry|wdtest) ;; *) mode= ;; esac
if [ "${1:-}" != "$selfh" ] || [ -z "$mode" ] || [ -z "$rd" ]; then
  echo "usage: OUT_DIR=NEWDIR [TREE_DIR=TREE] reanchor-runner.sh <sha16 of this file = $selfh> live|dry|wdtest"
  exit 2
fi
mkdir "$rd" || { echo "output directory exists or cannot be made: $rd"; exit 2; }
sumf=$rd/summary.txt
: > "$sumf"
gop='(GO)'
note() { echo "$(date '+%H:%M:%S') $*" | tee -a "$sumf"; }
gt() { git -C "$tree" --no-optional-locks "$@"; }
stopjob() { note "STOP exit $1: $2"; note "JOB RESULT rc=$1 STOPPED"; exit "$1"; }
rc_of() { awk -F'\t' -v l="$1" '$1==l{r=$2} END{print r}' "$rd/steps.tsv" 2>/dev/null; }
bad=0
pin() { local got; got=$(h16 "$here/$1"); if [ "$got" = "$2" ]; then note "(pin) $1 $got ok"; else note "(pin) $1 is $got, want $2"; bad=1; fi; }

phase0() {
  note "phase 0, mode $mode, this file $selfh"
  pin predicted.json 17f3b1ebf417cfe9
  pin check_diff.py 8d3a08d9cc063786
  pin step_runner.py 7afcad84fc1c01bc
  pin rows-linux.txt 91746fd36b40a3b6
  pin rows-macos.txt 6b876bcb43ce5805
  [ "$bad" = 0 ] || stopjob 4 "a pinned file differs"
  python3 -I -B - "$here" <<'PYEOF' || stopjob 4 "the row lists differ from predicted.json"
import json, sys
h = sys.argv[1]
d = json.load(open(h + '/predicted.json'))
for key, plat in (('linux', 'linux/amd64'), ('macos', 'darwin/arm64')):
    got = open('%s/rows-%s.txt' % (h, key)).read().strip().split(',')
    want = [n for n in d['bench'][plat] if n != d['w_row']] + list(d['rss'][plat]['case_budgets']) + list(d['rss'][plat]['entries'])
    if got != want or d['w_row'] in got:
        sys.exit('rows-%s.txt differs from predicted.json' % key)
print('(pin) row lists equal predicted.json minus the W row')
PYEOF
  local c
  for c in gh python3 go gofmt git awk; do command -v $c >/dev/null || stopjob 4 "no $c on PATH"; done
  command -v sha256sum >/dev/null || command -v shasum >/dev/null || stopjob 4 "no sha256sum or shasum on PATH"
  note "(tools) gh python3 go gofmt git awk and a sha256 tool on PATH; go not run in phase 0"
  note "(runner) ImageOS=${ImageOS:-NA} ImageVersion=${ImageVersion:-NA} RUNNER_OS=${RUNNER_OS:-NA} RUNNER_ARCH=${RUNNER_ARCH:-NA} $(uname -srm)"
  local arts
  arts=$(gh api repos/$repo/actions/runs/$runid/artifacts --jq '[.artifacts[] | select(.expired==false) | .name] | sort | join(",")' 2>&1)
  [ "$arts" = bench-linux,bench-macos ] || stopjob 4 "run $runid artifacts: $arts (want bench-linux,bench-macos, none expired)"
  note "(run) $runid artifacts bench-linux and bench-macos, neither expired"
  if [ "$mode" = live ]; then
    [ -n "$tree" ] || stopjob 2 "TREE_DIR is not set"
    [ -e "$tree/.git" ] || stopjob 4 "no tree at $tree"
    [ "$(gt rev-parse --abbrev-ref HEAD)" = HEAD ] || stopjob 4 "the tree is not detached"
    [ "$(gt status --short | wc -l | tr -d ' ')" = 0 ] || stopjob 4 "the tree is not clean"
    [ "$(gt rev-parse HEAD)" = "$want_head" ] || stopjob 4 "HEAD is not the run head e15edc50"
    [ "$(gt rev-parse HEAD:$f2)" = "$want_blob" ] || stopjob 4 "$f2 at HEAD is not the generator input (blob 3a685665)"
    note "(tree) detached, clean, HEAD = e15edc50 (the run head), budgets.json blob 3a685665 equals the generator input"
    local gv
    gv=$(python3 -I -B -c 'import json,sys; print(json.load(open(sys.argv[1]))["go_version"])' "$tree/$f2")
    [ "$gv" = "$want_gv" ] || stopjob 4 "budgets.json go_version is $gv, want $want_gv (the tool refuses a $want_gv run against any other)"
    note "(tree) budgets.json go_version $gv equals the run toolchain, so CheckToolchain passes"
    [ -f "$tree/scripts/reanchor.sh" ] && [ -f "$tree/scripts/reanchor/main.go" ] || stopjob 4 "no scripts/reanchor.sh"
    base=$(gt rev-parse HEAD)
    note "(tree) base for the check: $base"
  fi
}

nstep=0
run_step() {  # LABEL TIMEOUT CMD...   cwd is the tree
  local label=$1 tmo=$2 lf
  shift 2
  nstep=$((nstep + 1))
  lf="$rd/$(printf '%02d' "$nstep")-$label.log"
  echo "JOB $(date +%H:%M:%S) (step) $label START: $*"
  ( cd "$tree" && python3 -I -B "$here/step_runner.py" "$label" "$tmo" "$lf" "$rd/steps.tsv" -- "$@" ) | tee -a "$sumf"
  echo "JOB $(date +%H:%M:%S) (step) $label END rc=$(rc_of "$label")"
  if [ -f "$lf" ]; then tail -n 20 "$lf" | sed 's/^/    | /'; fi
}

gofmt_clean() {  # RC LOGFILE: rc 0 and no line naming a .go file
  [ "$1" = 0 ] && [ -f "$2" ] && ! grep -q '\.go' "$2"
}

nno=0
yn() { if [ "$2" = yes ]; then note "$gop $1 = yes"; else note "$gop $1 = no"; nno=$((nno + 1)); fi; }
okrc() { if [ "$(rc_of "$1")" = 0 ]; then echo yes; else echo no; fi; }
okgrep() {  # STEPLABEL LOGFILE: the step rc is 0 and a line begins with "ok "
  if [ "$(rc_of "$1")" = 0 ] && [ -f "$2" ] && grep -q '^ok ' "$2"; then echo yes; else echo no; fi
}
predicates() {
  local nfiles names
  yn "both reports rc 0" "$([ "$(rc_of report-linux)" = 0 ] && [ "$(rc_of report-macos)" = 0 ] && echo yes || echo no)"
  yn "both writes rc 0" "$([ "$(rc_of write-linux)" = 0 ] && [ "$(rc_of write-macos)" = 0 ] && echo yes || echo no)"
  yn "check-diff: written file equals the prediction field by field" "$(okrc check-diff)"
  yn "gofmt -l prints no file name" "$(gofmt_clean "$(rc_of gofmt)" "$rd/07-gofmt.log" && echo yes || echo no)"
  yn "go test ./internal/budget ok" "$(okgrep test-budget "$rd/08-test-budget.log")"
  yn "go test TestRES36 in test/perf ok" "$(okgrep test-perf-file "$rd/09-test-perf-file.log")"
  yn "go test TestH113 hygiene ok" "$(okgrep test-hygiene "$rd/10-test-hygiene.log")"
  nfiles=$(gt status --short | wc -l | tr -d ' ')
  yn "exactly 3 files modified" "$([ "$nfiles" = 3 ] && echo yes || echo no)"
  names=$(gt status --short | awk '{print $2}' | sort | tr '\n' ' ')
  yn "they are budgets.json, budgets_gen.go, reviewed.txt" "$([ "$names" = "$f1 $f2 $f3 " ] && echo yes || echo no)"
}

collect() {  # the artifact files, from the tree; never writes into the tree
  local f
  gt status --porcelain > "$rd/git-status.txt"
  : > "$rd/blobs.txt"
  : > "$rd/sha256.txt"
  for f in $f1 $f2 $f3; do
    if [ -f "$tree/$f" ]; then
      mkdir -p "$rd/files/$(dirname "$f")"
      cp "$tree/$f" "$rd/files/$f"
      echo "$(h256 "$rd/files/$f")  files/$f" >> "$rd/sha256.txt"
      echo "$(gt hash-object -- "$f")  $f" >> "$rd/blobs.txt"
    else
      note "(collect) MISSING $f"
    fi
  done
  gt diff --full-index --binary "$want_head" -- $f1 $f2 $f3 > "$rd/reanchor.patch"
  echo "$(h256 "$rd/reanchor.patch")  reanchor.patch" >> "$rd/sha256.txt"
  if [ -f "$rd/01-go-version.log" ]; then cp "$rd/01-go-version.log" "$rd/go-version.txt"; fi
  note "patch written: reanchor.patch ($(wc -l < "$rd/reanchor.patch" | tr -d ' ') lines), sha16 $(h16 "$rd/reanchor.patch")"
  note "blobs: $(tr '\n' ';' < "$rd/blobs.txt")"
}

phase0
if [ "$mode" = dry ]; then note "JOB RESULT rc=0 DRY (phase 0 only; no tree, no Go)"; exit 0; fi

if [ "$mode" = wdtest ]; then
  python3 -I -B "$here/step_runner.py" wd-timeout 3 "$rd/wd1.log" "$rd/steps.tsv" -- /bin/sh -c 'sleep 301 & wait' | tee -a "$sumf"
  python3 -I -B "$here/step_runner.py" wd-ok 20 "$rd/wd2.log" "$rd/steps.tsv" -- /bin/sh -c 'echo hi' | tee -a "$sumf"
  [ "$(rc_of wd-timeout)" = 124 ] && note "(wdtest) timeout trip gives rc 124: ok" || note "(wdtest) FAIL timeout rc"
  [ "$(rc_of wd-ok)" = 0 ] && note "(wdtest) clean exit gives rc 0: ok" || note "(wdtest) FAIL clean rc"
  note "(wdtest) orphans of the killed step (exact match on the command line): $(ps -ax -o command= | grep -c -x 'sleep 301') (want 0)"
  # run_step, the rc capture and the gofmt predicate, on stand-ins in a scratch tree (the run directory itself)
  tree=$rd
  run_step wd-run 20 /bin/sh -c 'exit 3'
  run_step wd-clean 20 /bin/sh -c 'true'
  run_step wd-dirty 20 /bin/sh -c 'echo internal/budget/budgets_gen.go'
  [ "$(rc_of wd-run)" = 3 ] && note "(wdtest) run_step keeps the step rc (3): ok" || note "(wdtest) FAIL run_step rc $(rc_of wd-run)"
  gofmt_clean "$(rc_of wd-clean)" "$rd/02-wd-clean.log" && note "(wdtest) gofmt_clean reads an empty log as clean: ok" || note "(wdtest) FAIL a clean log read dirty"
  gofmt_clean "$(rc_of wd-dirty)" "$rd/03-wd-dirty.log" && note "(wdtest) FAIL a log naming a .go file read clean" || note "(wdtest) gofmt_clean reads a log naming a .go file as dirty: ok"
  gofmt_clean 2 "$rd/02-wd-clean.log" && note "(wdtest) FAIL rc 2 read clean" || note "(wdtest) gofmt_clean reads rc 2 as dirty: ok"
  gofmt_clean 0 "$rd/no-such.log" && note "(wdtest) FAIL a missing log read clean" || note "(wdtest) gofmt_clean reads a missing log as dirty: ok"
  # the artifact path on a scratch git repo: three files (one with a NUL byte, so the patch has a binary part),
  # one commit as the base, three edits, then the predicates, collect, and the apply round trip of the patch
  sc=$rd/scratch
  mkdir "$sc"
  git init -q "$sc"
  for f in $f1 $f2 $f3; do mkdir -p "$sc/$(dirname "$f")"; printf 'base of %s\n' "$f" > "$sc/$f"; done
  printf 'bin\000base\n' >| "$sc/$f1"
  git -C "$sc" add -A
  git -C "$sc" -c user.name=scratch -c user.email=scratch@localhost -c commit.gpgsign=false commit -q -m base
  want_head=$(git -C "$sc" rev-parse HEAD)
  printf 'bin\000changed\n' >| "$sc/$f1"
  printf 'changed\n' >> "$sc/$f2"
  printf 'changed\n' >> "$sc/$f3"
  tree=$sc
  gop='(wdtest-GO)'
  predicates
  [ "$(grep -c 'wdtest-GO) exactly 3 files modified = yes' "$sumf")" = 1 ] && [ "$(grep -c 'wdtest-GO) they are budgets.json, budgets_gen.go, reviewed.txt = yes' "$sumf")" = 1 ] \
    && note "(wdtest) predicates 8 and 9 read yes on three edited files: ok" || note "(wdtest) FAIL predicates 8 and 9"
  [ "$nno" = 7 ] && note "(wdtest) the seven step predicates read no when no step ran: ok" || note "(wdtest) FAIL step predicates with no step run: nno=$nno"
  collect
  [ "$(wc -l < "$rd/sha256.txt" | tr -d ' ')" = 4 ] && [ "$(wc -l < "$rd/blobs.txt" | tr -d ' ')" = 3 ] && [ "$(wc -l < "$rd/git-status.txt" | tr -d ' ')" = 3 ] \
    && note "(wdtest) sha256.txt 4 lines, blobs.txt 3 lines, git-status.txt 3 lines: ok" || note "(wdtest) FAIL artifact file line counts"
  grep -q '^GIT binary patch' "$rd/reanchor.patch" && note "(wdtest) the patch holds a binary part: ok" || note "(wdtest) FAIL no binary part in the patch"
  ( cd "$rd" && if command -v sha256sum >/dev/null 2>&1; then sha256sum -c sha256.txt >/dev/null 2>&1; else shasum -a 256 -c sha256.txt >/dev/null 2>&1; fi ) \
    && note "(wdtest) sha256.txt verifies from the artifact root: ok" || note "(wdtest) FAIL sha256.txt does not verify"
  ix1=$rd/ix1.tmp
  ix2=$rd/ix2.tmp
  GIT_INDEX_FILE=$ix1 git -C "$sc" read-tree "$want_head"
  GIT_INDEX_FILE=$ix1 git -C "$sc" apply --cached "$rd/reanchor.patch"
  t1=$(GIT_INDEX_FILE=$ix1 git -C "$sc" write-tree)
  GIT_INDEX_FILE=$ix2 git -C "$sc" read-tree "$want_head"
  GIT_INDEX_FILE=$ix2 git -C "$sc" add -- $f1 $f2 $f3
  t2=$(GIT_INDEX_FILE=$ix2 git -C "$sc" write-tree)
  [ -n "$t1" ] && [ "$t1" = "$t2" ] && note "(wdtest) patch round trip: apply --cached on a temp index of the base gives the tree of the written files ($t1): ok" || note "(wdtest) FAIL patch round trip ($t1 vs $t2)"
  nf=$(grep -c 'FAIL' "$sumf")
  note "JOB RESULT rc=$(( nf > 0 )) WDTEST ($nf failures; steps.tsv holds every step)"
  exit $(( nf > 0 ))
fi

run_step go-version 60 go version
{ [ "$(rc_of go-version)" = 0 ] && grep -q "^go version $want_gv " "$rd/01-go-version.log"; } || stopjob 4 "go version is not $want_gv (see 01-go-version.log)"
run_step report-linux 900 scripts/reanchor.sh $runid --platform linux/amd64 --report --rows "$(<"$here/rows-linux.txt")"
run_step report-macos 900 scripts/reanchor.sh $runid --platform darwin/arm64 --report --rows "$(<"$here/rows-macos.txt")"
run_step write-linux 1200 scripts/reanchor.sh $runid --platform linux/amd64 --rows "$(<"$here/rows-linux.txt")"
run_step write-macos 1200 scripts/reanchor.sh $runid --platform darwin/arm64 --rows "$(<"$here/rows-macos.txt")"
run_step check-diff 120 python3 -I -B "$here/check_diff.py" "$tree" "$base" "$here/predicted.json" r1
run_step gofmt 120 gofmt -l internal/budget
run_step test-budget 900 go test -count=1 ./internal/budget
run_step test-perf-file 1200 go test -count=1 -run '^TestRES36' ./test/perf
run_step test-hygiene 1200 go test -count=1 -run '^(TestH113_NoCommittedFixtureCarriesASecretOrAnAccountShape|TestH113_AReviewedEntryExcusesOneValueInOneFile)$' ./test/acceptance

note "--- GO predicates"
predicates
gt diff --stat | tee -a "$sumf"
collect
if [ "$nno" -eq 0 ]; then
  note "JOB RESULT rc=0 GO (the tree holds the change uncommitted; no commit is made on the runner; the result is reanchor.patch)"
  exit 0
fi
note "JOB RESULT rc=1 HOLD ($nno predicates no; the tree keeps whatever the tool wrote: nothing is reverted by this job)"
exit 1
