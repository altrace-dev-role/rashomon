# The sweep job's shard count is written in four places beside the comment
# that gives the arithmetic for it: the job's name, the matrix, the --shard
# argument of its step, and the comment's own "(sweep.py --shard K/N)". A
# count that differs in one of them runs a shard that is not part of the
# sweep, or leaves one never run while the sweep still passes, or puts a
# check on the list that does not exist, or leaves a comment that argues for
# a count the job no longer has.
m("the sweep job's name says one shard fewer than the matrix", ".github/workflows/ci.yaml",
  "    name: Mutation sweep (shard ${{ matrix.shard }}/48)\n",
  "    name: Mutation sweep (shard ${{ matrix.shard }}/47)\n",
  "TestSweepJobRunsEveryShard")
m("the sweep matrix is one shard short", ".github/workflows/ci.yaml",
  "45, 46, 47, 48]\n",
  "45, 46, 47]\n",
  "TestSweepJobRunsEveryShard")
m("the sweep matrix skips a shard", ".github/workflows/ci.yaml",
  "22, 23, 24, 25,",
  "22, 24, 25,",
  "TestSweepJobRunsEveryShard")
m("the sweep step passes one shard fewer than the matrix", ".github/workflows/ci.yaml",
  "sweep.py --strict --shard ${{ matrix.shard }}/48\n",
  "sweep.py --strict --shard ${{ matrix.shard }}/47\n",
  "TestSweepJobRunsEveryShard")
m("the comment over the sweep job argues for a different count", ".github/workflows/ci.yaml",
  "(sweep.py --shard K/48)",
  "(sweep.py --shard K/8)",
  "TestSweepJobRunsEveryShard")
