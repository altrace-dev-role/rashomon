# The path walk behind status_masked (runsAround): a line on which a guard can
# end it 0 before its runner has run reads as hiding the runner's status. Each
# anchor appears once in its file, and each mutant compiles with every local it
# declares still used.
PATHS = "TestRunsAround_"
# The budget mutants: the tests that count walks and pin the constant, since a
# budget that is not kept would make the allocation test walk a million paths.
PATHS_BUDGET = "TestRunsAround_TheWalkBudget|TestRunsAround_ThePathBudgetIsPinned"

# settle: the choice a pending status stands for.
m("MS paths a pending status always settles as success", "internal/shape/masked_paths.go",
  "\tfail := ev.used < len(ev.vec) && ev.vec[ev.used]\n", "\tfail := false\n", PATHS)
m("MS paths a pending status always settles as failure", "internal/shape/masked_paths.go",
  "\tfail := ev.used < len(ev.vec) && ev.vec[ev.used]\n", "\tfail := true\n", PATHS)
m("MS paths a choice is made and not counted", "internal/shape/masked_paths.go",
  "\tev.used++\n", "", PATHS)
m("MS paths a status stays pending after its choice", "internal/shape/masked_paths.go",
  "\tst.either = false\n\tfail := ev.used < len(ev.vec) && ev.vec[ev.used]\n",
  "\tfail := ev.used < len(ev.vec) && ev.vec[ev.used]\n", PATHS)

# The budget.
m("MS paths the budget is one walk more", "internal/shape/masked_paths.go",
  "const pathBudget = 256\n", "const pathBudget = 257\n", PATHS_BUDGET)
m("MS paths the budget is one walk fewer", "internal/shape/masked_paths.go",
  "const pathBudget = 256\n", "const pathBudget = 255\n", PATHS_BUDGET)
m("MS paths past the budget the line reads as it did", "internal/shape/masked_paths.go",
  "\t\tif *walks >= pathBudget {\n\t\t\treturn true\n", "\t\tif *walks >= pathBudget {\n\t\t\treturn false\n", PATHS)
m("MS paths a walk is not counted against the budget", "internal/shape/masked_paths.go",
  "\t\t*walks++\n", "", PATHS_BUDGET)
m("MS paths each group has a budget of its own", "internal/shape/masked.go",
  "\twalks := 0\n\tfor g := range p.runners {\n", "\tfor g := range p.runners {\n\t\twalks := 0\n", PATHS)
m("MS paths the path walk is not run", "internal/shape/masked.go",
  "\t\tif p.runsAround(body, g, &walks) {\n", "\t\tif g < 0 && p.runsAround(body, g, &walks) {\n", PATHS)

# The answer of a walk.
m("MS paths a walk that ran the runner still hides it", "internal/shape/masked_paths.go",
  "\t\tif !ev.ran && (st.lost || st.status <= 0) {\n", "\t\tif st.lost || st.status <= 0 {\n", PATHS)
m("MS paths an end that is not known is not a 0", "internal/shape/masked_paths.go",
  "\t\tif !ev.ran && (st.lost || st.status <= 0) {\n", "\t\tif !ev.ran && st.status == 0 {\n", PATHS)
m("MS paths the status the line ends on is not settled", "internal/shape/masked_paths.go",
  "\t\tev.list(st, l, false)\n\t\tev.settle(st)\n", "\t\tev.list(st, l, false)\n", PATHS)
m("MS paths the next walk repeats the last", "internal/shape/masked_paths.go",
  "\t\tvec = next\n", "\t\t_ = next\n", PATHS)

# The order of the walks.
m("MS paths the first success becomes the failure", "internal/shape/masked_paths.go",
  "\tfor i := used - 1; i >= 0; i-- {\n", "\tfor i := 0; i < used; i++ {\n", PATHS)
m("MS paths the choices after the flipped one are kept", "internal/shape/masked_paths.go",
  "\t\t\treturn next[:i+1], true\n", "\t\t\treturn next, true\n", PATHS)

# Where a status is a choice, and where it is read.
m("MS paths a cd is not a choice", "internal/shape/masked_eval.go",
  "\t\tst.either = ev.choose && (c.op == opOther || c.op == opCd)\n",
  "\t\tst.either = ev.choose && c.op == opOther\n", PATHS)
m("MS paths a program the line runs is not a choice", "internal/shape/masked_eval.go",
  "\t\tst.either = ev.choose && (c.op == opOther || c.op == opCd)\n",
  "\t\tst.either = ev.choose && c.op == opCd\n", PATHS)
m("MS paths the status before an && or || is not settled", "internal/shape/masked_eval.go",
  "\t\tif k > 0 {\n\t\t\tev.settle(st)\n\t\t\tif st.status < 0 {\n", "\t\tif k > 0 {\n\t\t\tif st.status < 0 {\n", PATHS)
m("MS paths the status errexit reads is not settled", "internal/shape/masked_eval.go",
  "\t\tif st.errexit && !ignored && !ev.zsh {\n\t\t\tev.settle(st)\n\t\t}\n", "", PATHS)
m("MS paths the status a ! inverts is not settled", "internal/shape/masked_eval.go",
  "\tif pl.neg {\n\t\tev.settle(st)\n\t}\n", "", PATHS)
m("MS paths the status an if condition tests is not settled", "internal/shape/masked_eval.go",
  "\t\t\tev.settle(st)\n\t\t\tif st.status < 0 {\n\t\t\t\tst.lost = true\n\t\t\t\treturn\n\t\t\t}\n\t\t\tif st.status == 0 {\n",
  "\t\t\tif st.status < 0 {\n\t\t\t\tst.lost = true\n\t\t\t\treturn\n\t\t\t}\n\t\t\tif st.status == 0 {\n", PATHS)
m("MS paths the status of a pipeline's stage is not settled", "internal/shape/masked_eval.go",
  "\t\t\tif st.pipefail || n == len(pl.stages)-1 {\n\t\t\t\t// Only a stage whose status the pipeline reads is a choice.\n\t\t\t\tev.settle(sub)\n\t\t\t}\n", "", PATHS)
m("MS paths pipefail does not make every stage's status a choice", "internal/shape/masked_eval.go",
  "\t\t\tif st.pipefail || n == len(pl.stages)-1 {\n", "\t\t\tif n == len(pl.stages)-1 {\n", PATHS)
m("MS paths a subshell's last status is not carried out", "internal/shape/masked_eval.go",
  "\t\tst.either = sub.either\n", "", PATHS)
m("MS paths a status read as $? is not settled", "internal/shape/masked_eval.go",
  "\tcase valStatus:\n\t\tev.settle(st)\n\t\treturn st.status\n", "\tcase valStatus:\n\t\treturn st.status\n", PATHS)
