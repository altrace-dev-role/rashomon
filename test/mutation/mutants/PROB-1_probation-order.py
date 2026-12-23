# PROB-1: the order of the lessons on trial (learn.OnTrial; O5 of the lane 1
# review, 2026-12-22). The oldest approvals are the ones on trial, so the
# order is by approval stamp, compared and never subtracted: a difference of
# two int64 stamps wraps, and int() of it cuts it again where int is 32 bits,
# either of which puts a later approval first.
m("PROB-1 the probation order subtracts the stamps", "internal/learn/trigger.go",
  "cmp.Or(cmp.Compare(x.ApprovedUnixMS, y.ApprovedUnixMS), strings.Compare(x.ID, y.ID))",
  "cmp.Or(int(x.ApprovedUnixMS-y.ApprovedUnixMS), strings.Compare(x.ID, y.ID))",
  "TestLRNT_ProbationOrderHoldsWhereASubtractionWraps")
