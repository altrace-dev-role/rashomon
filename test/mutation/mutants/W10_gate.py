# W10 (Wave IX-B and IX-C), the bounds of the CI reader, of a counted line and
# of a record's uuid. A tally's nine digits have a row already (MO-1).
GI, CI = "internal/gateinfer/gateinfer.go", "internal/gateinfer/ci.go"
CO, Y, K = "internal/gateout/counts.go", "internal/gateout/tally.go", "internal/gateout/skiplist.go"
DB, DT = "internal/directive/boundary.go", "internal/directive/typed.go"
CHAIN, HELD = "TestW9_AChainOfDirectoryChangesIsBounded", "TestW9_AStepsDirectoryIsHeldOnce"
NINE, CLOCK, UU = "TestW9_ACountPastNineDigitsIsNoCount", "TestW9_ALookAheadAsksTheClock", "TestW9_AUUIDPastItsBoundIsNone"

m("W10 a line's directory changes have no bound", GI, "n > maxMoves || path.IsAbs(to)", "false && n > maxMoves || path.IsAbs(to)", CHAIN)
m("W10 a line of as many changes as are read is unknown", GI, "n > maxMoves || path.IsAbs(to)", "n >= maxMoves || path.IsAbs(to)", CHAIN)
m("W10 an absolute cd after another stays in the checkout", GI, "n > maxMoves || path.IsAbs(to)", "n > maxMoves || false && path.IsAbs(to)", CHAIN)
m("W10 a chain's directory has no bound", GI, "!known || len(dir) > maxDir || ", "!known || ", CHAIN)
m("W10 a step's directory has no bound", CI, "len(dir) <= maxDir && ", "", HELD)
m("W10 a step's second directory is taken", CI, "r.dirKnown = !again && v", "r.dirKnown = (true || !again) && v", HELD)
m("W10 every command holds its step's directory", CI, "if len(*into) == 0 {", "if true || len(*into) == 0 {", HELD)
m("W10 two counts of one word pass nine digits", CO, "*field += n; *field > maxCount", "*field += n; false && *field > maxCount", NINE)
m("W10 a count of ten digits is kept", CO, "const maxCount = 999_999_999", "const maxCount = 1 << 40", NINE)
m("W10 the skipped list is read past the deadline", K, "if b.over(len(line) + 1) {", "if false && b.over(len(line) + 1) {", CLOCK)
m("W10 the verdict is looked for past the deadline", Y, "if b.over(len(line) + 1) {", "if false && b.over(len(line) + 1) {", CLOCK)
m("W10 a boundary's uuid has no bound", DB, 'if id == "" || len(id) > maxTypedShort {', 'if id == "" {', UU)
m("W10 a cut uuid is another record's", DT, "if f.uuid = append(f.uuid[:0], v...); truncated {", "if f.uuid = append(f.uuid[:0], v...); false && truncated {", UU)
m("W10 a cut parent names a kept record", DT, "if f.parent = append(f.parent[:0], v...); truncated {", "if f.parent = append(f.parent[:0], v...); false && truncated {", UU)
m("W10 a cut parent is no parent", DT, "f.parent = append(f.parent, make([]byte, maxTypedShort)...)", "f.parent = f.parent[:0]", UU)

# No rows:
#  - counts.go `err != nil || n > maxCount` to `err != nil`: NINE's "1 passed,
#    1000000000 warnings in 0.1s" fails it; no field keeps warnings, so the
#    sum's guard does not.
#  - NEW_TEST needed: `const maxMoves = 64` to 65: CHAIN counts by the constant.
#    Write 64 out there, as maxDir's 4096 is.
