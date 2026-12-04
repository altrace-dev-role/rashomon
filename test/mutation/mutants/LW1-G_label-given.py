# LW1-G: what `rashomon learn label` counts as given and as written after it
# (card LABEL-WRITER1). A label judges what the agent was told, so only a
# task-preflight line whose delivery is delivered gives its records: a line
# the holdout arm withheld (state delivered, delivery holdout) and one that
# reached the user alone (flag_only) give nothing. A record is given at its
# earliest line's after_seq, and only a write with a greater seq confirms or
# refutes it. One break per rule; the kill row is the named test's.
G = "internal/learn/given.go"
L = "cmd/rashomon/learn_label.go"

# Given: the line the agent saw.
m("LW1-G a held-out line gives its records", G,
  "spanText(b, sp[dkDelivery]) != string(steer.DeliveryDelivered) {",
  "false && spanText(b, sp[dkDelivery]) != string(steer.DeliveryDelivered) {", "TestLW1_AHeldOutLineGivesNothing")
m("LW1-G only a holdout line withheld (flag_only and no delivery given)", G,
  "spanText(b, sp[dkDelivery]) != string(steer.DeliveryDelivered) {",
  "spanText(b, sp[dkDelivery]) == string(steer.DeliveryHoldout) {", "TestLW1_AHeldOutLineGivesNothing")

# Given at: the earliest line's after_seq, and none without one.
m("LW1-G a line with no after_seq gives its records", G,
  "\t\tseq, ok := afterSeq(b, sp[dkAfterSeq])\n\t\tif !ok {\n",
  "\t\tseq, ok := afterSeq(b, sp[dkAfterSeq])\n\t\tif false && !ok {\n", "TestLW1_AWriteBeforeTheLineConfirmsNothing")
m("LW1-G a negative after_seq read", G,
  "\treturn n, err == nil && n >= 0\n", "\treturn n, err == nil\n", "TestLW1_AWriteBeforeTheLineConfirmsNothing")
m("LW1-G a record given at its latest line", G,
  "\t\tout[i].AfterSeq = min(out[i].AfterSeq, seq)\n", "\t\tout[i].AfterSeq = max(out[i].AfterSeq, seq)\n",
  "TestLW1_AWriteBeforeTheLineConfirmsNothing")

# Judged on the writes after it.
m("LW1-G a write before the record was given confirms it", G,
  "\t\tif w.Keys[d] > g.AfterSeq {\n", "\t\tif w.Keys[d] > 0 {\n", "TestLW1_AWriteBeforeTheLineConfirmsNothing")
m("LW1-G a write before the record was given counts toward a refutation", G,
  "\t\tif at > seq {\n", "\t\tif at > 0 {\n", "TestLW1_AWriteBeforeTheLineConfirmsNothing")
m("LW1-G the caller drops a key's write seq", L,
  "\t\t\tw.Keys[k] = max(w.Keys[k], d.Seq)\n", "\t\t\tw.Keys[k] = 1 << 62\n", "TestLW1_WrittenPathsKeepsEachPathsLastWriteSeq")
m("LW1-G the caller drops a path's write seq", L,
  "\t\tw.Paths[rel] = max(w.Paths[rel], d.Seq)\n", "\t\tw.Paths[rel] = 1 << 62\n", "TestLW1_WrittenPathsKeepsEachPathsLastWriteSeq")
