# HD-14 (PF-HD14, PF-HD2; P10): a lesson with a key reaches proven only on a
# holdout comparison whose own numbers back it (internal/learn/holdout.go), a
# lesson approved again after a quarantine starts on probation with none of its
# old labels, and a verdict of harm demotes. The kill row is the named test's.
H = "internal/learn/holdout.go"
D = "internal/learn/ledger.go"
RAISE = "TestP10_TierRaiseRequiresHoldoutComparison"

m("HD-14 a keyed lesson is proven by its labels", H,
  "\tcase ls.Key != nil:\n", "\tcase false && ls.Key != nil:\n", RAISE)
m("HD-14 a lower bound of 0 backs a raise", H,
  "v.IntervalLo > 0 && ", "v.IntervalLo > -1 && ", RAISE)
m("HD-14 a raise is backed over avoidance", H,
  " && !v.Avoidance\n", "\n", RAISE)
m("HD-14 an approval after a quarantine keeps the old labels", D,
  "\tif l.file.QuarantinedAtUnixMS > 0 {\n", "\tif false && l.file.QuarantinedAtUnixMS > 0 {\n",
  "TestP10_QuarantineReapprovalResetsToProbation")
m("HD-14 a verdict of harm does not demote", H,
  "(v.Decision == DecisionDemote || v.Decision == DecisionPark)", "(v.Decision == DecisionPark)",
  "TestHD2_ApplyEffectsMovesTiersByDecide")
m("HD-14 a raise is not checked against its verdict", H,
  "\tif !verdict.AllowsPromote() {\n", "\tif false && !verdict.AllowsPromote() {\n", RAISE)
