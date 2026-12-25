# W9 (audit 1), internal/verify: which join wins, what a write vouches for, the
# store's own paths, and the rules that ask what came before a command.
C, T, G = "internal/verify/classify.go", "internal/verify/tree.go", "internal/verify/gates.go"
P, I, R = "internal/verify/pathclass.go", "internal/verify/integrity.go", "internal/verify/rules.go"
OR, RR, IN = "internal/verify/rules_order.go", "internal/verify/rules_raise.go", "internal/verify/rules_indirect.go"
JOIN, SHA = "TestW8_AJoinWithAnExitCodeWinsOverOneWithNone", "TestW7A2L1_AWriteThatNeverRanKeepsTheEarlierSha"
VOUCH, REL = "TestW7A2H1_AnUnnamedWriteAfterTheRunRefusesTheVouch", "TestW7A2H2_ARelativeStoreWriteIsReadFromItsDirectory"
CLAIM, NORUN = "TestW7A2M1_RequireEvidenceReadsAGateAsAClaimDoes", "TestW8_AnAfterThatIsNoRunnerHidesItsStatusTheSame"
HIDE, COND = "TestW8_AnAfterThatHidesItsStatusIsNotAGreenAfter", "TestSR1l_ForbidCommandConditions"

m("W9 a passed join outlives a failed one", C, "case cur == nil, cur.Outcome == store.ExecOK && j.Outcome != store.ExecOK,", "case cur == nil, false && cur.Outcome == store.ExecOK && j.Outcome != store.ExecOK,", "TestBGO_AFailedJoinWinsOverAPassedJoin")
m("W9 a join's exit code is not preferred", C, "cur.ExitCode == nil && j.ExitCode != nil:", "cur.ExitCode == nil && j.ExitCode != nil && false:", JOIN)
m("W9 a passed join's code replaces a failure", C, "cur.Outcome != store.ExecOK && j.Outcome != store.ExecOK && cur.ExitCode == nil", "cur.Outcome != store.ExecOK && cur.ExitCode == nil", JOIN)
m("W9 a write that never ran is not marked", C, "} else if hashed(d) {", "} else if false && hashed(d) {", SHA)
m("W9 a write that never ran takes the tree's sha", T, "if _, ok := run[w.key()]; ok {", "if _, ok := run[w.key()]; ok && false {", SHA)
m("W9 a write after the run keeps the vouch", T, "case now == nil || !vc.same || vc.after || !vc.listed[k]:", "case now == nil || !vc.same || !vc.listed[k]:", VOUCH)
m("W9 a write before the run refuses the vouch", G, "if s > *r.ExecSeq && s <= at {", "if s <= at {", VOUCH)
m("W9 a command's relative store path has no directory", I, "underStore(slashed(p), d.CWD, storeRoot)", "underStore(slashed(p), nil, storeRoot)", REL)
m("W9 a climbing path from above is not a store write", P, "!reaches(dir, path.Clean(slashed(root))) && !climbs(path.Clean(p)) {", "!reaches(dir, path.Clean(slashed(root))) {", REL)
m("W9 the store segment is matched by case", P, "strings.ToLower(path.Clean(p))", "path.Clean(p)", "TestW7A2M5_TheStoreSegmentIsMatchedWithoutCase")
m("W9 an optional gate is required evidence", R, "if gates[i].Kind == k && gates[i].Required {", "if gates[i].Kind == k {", CLAIM)
m("W9 require-evidence reads the raw gate state", R, "max(t, gateTri(claimState(&gates[i])))", "max(t, gateTri(gates[i].State))", CLAIM)
m("W9 a hidden after still matches", OR, "if c.Hidden || c.Guarded {", "if c.Guarded {", NORUN)
m("W9 a line that hides its after is not asked", OR, "hidden = hidden || lineHides(after, lines, seq)", "hidden = hidden || false && lineHides(after, lines, seq)", NORUN)
m("W9 the pre-tool raise ignores a hidden after", RR, "afterMatch(dr.Rule.After, &ordLine)", "lineMatch(dr.Rule.After, &ordLine)", NORUN)
m("W9 a run's masked status is a green after", OR, "return d.Seq, shape.StatusHidden(masked)", "return d.Seq, false && shape.StatusHidden(masked)", HIDE)
m("W9 a landing with no declaration is not hidden", OR, "return landed, true", "return landed, false", HIDE)
m("W9 an after that lands past the then is green", OR, "if h.landed > l.seq {", "if false && h.landed > l.seq {", "TestW8_AnAfterThatLandedPastTheThenIsNoGreenAfter")
m("W9 a failed maybe-after is undecided", OR, "case h.exit != nil && *h.exit != 0:", "case !h.maybe && h.exit != nil && *h.exit != 0:", "TestW8_AKnownFailedAfterIsNoEvenAsAMaybeHit")
m("W9 an MCP call between leaves the order decided", OR, "\t\tcase w.Path == nil:\n", '\t\tcase w.Path == nil && strings.HasPrefix(w.Tool, "mcp__"):\n\t\tcase w.Path == nil:\n', "TestW7A2L5_AnMCPCallBetweenLeavesTheOrderUndecided")
m("W9 an option before the verb is a plain no", R, "return optionBefore(m, c, k)", "return triNo", COND)
m("W9 a wrapped command's conditions are not asked", IN, "return min(triMaybe, conditions(m, c.Words[k:], c.Expands[k:]))", "return triMaybe", COND)
m("W9 watch and flock run nothing", IN, '"timeout", "stdbuf",\n\t\t"watch", "setsid", "flock", "script", "busybox":', '"timeout", "stdbuf":', "TestSR1e_UndecidedNeverFires")
