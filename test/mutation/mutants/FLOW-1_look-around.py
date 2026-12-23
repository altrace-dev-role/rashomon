# The programs an agent looks around with are a slice of constants walked by
# slices.Contains (a map built at every start before, RES-2): the walk is
# what keeps echo and grep out of the order of the work.
F = "internal/ui/graphview/flow.go"

m("FLOW-1 a look-around program is named as the work", F,
  "if n == \"\" || slices.Contains(lookAround, n) {", "if n == \"\" || false && slices.Contains(lookAround, n) {", "TestCommandNameIsTheFirstProgram")
m("FLOW-1 a heredoc's body is read as commands", F,
  "if m := heredoc().FindStringSubmatch(line); m != nil {", "if m := heredoc().FindStringSubmatch(line); false && m != nil {", "TestCommandNameIsTheFirstProgram")
