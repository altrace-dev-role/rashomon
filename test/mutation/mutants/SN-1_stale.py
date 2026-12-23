# SN-1 stale evidence at the write (card STALE-NUDGE1, with INDEX-POST1 folded
# in by D164; the trigger by D166). Each break removes one rule: the key that
# tells a gate once per prompt, the required gate, the call's own files, the
# first write after the green, the project index the post reads, no raise
# before a family is established, the arm the write must take, and the one
# key walk the spec and the index share; and names the test that holds it.
V = "internal/verify/steer.go"
H = "internal/hook/steerstep.go"
m("SN-1 the key is per call, not per gate", "internal/verify/tosteer_card.go",
  "\tcase pattern.StaleEvidence:\n\t\treturn string(f.Gate.GateID), \"\"\n",
  "\tcase pattern.StaleEvidence:\n\t\treturn string(f.Gate.GateID) + \"|\" + strconv.FormatInt(at.Seq, 10), \"\"\n",
  "TestSN1i_OncePerGatePerPrompt")
m("SN-1 an advisory gate raises", V,
  "if !g.Required || g.State != Stale", "if g.State != Stale", "TestSN1c_AdvisoryGatesStaySilent")
m("SN-1 a write beside the call is named as its own", V,
  "i < len(writes) && writes[i].Seq == decl; i++ {", "i < len(writes); i++ {", "TestSN1d_ForeignMoveIsNamedNotBlamed")
m("SN-1 every write after the green raises", V,
  "\t\t\treturn w.Seq == decl\n", "\t\t\treturn g.LastWrite != nil && g.LastWrite.Seq == decl\n",
  "TestSN1_TheWriteAfterGreenRaisesOnce")
m("SN-1 the post judges with no index", H,
  "idx, _ = verify.ReadIndex(verify.IndexPath(p.st.Root(), key))",
  "_, _ = verify.ReadIndex(verify.IndexPath(p.st.Root(), key))", "TestIP1_PostJudgesUnderTheProjectIndex")
# D164 whole: the post arms and judges a learned row before any family is
# established. DG-2's first row holds the learned filter alone, where a
# declared gate also arms the call; this row takes the arm and the filter
# together, and TestSN1c_ is the test that states the rule.
m("SN-1 a gate raises before a family is established", V,
  "\tif (c.learned || hasDeclaredRequired(snap)) && event == string(steer.EventPostToolUse) {\n"
  "\t\tdecl = declSeqAt(run, toolUseID, pt.Seq)\n"
  "\t}\n"
  "\tfacts = append(facts, staleEvidence(snap, c.runs, c.writes, decl, !c.learned, pt, event)...)\n",
  "\tif event == string(steer.EventPostToolUse) {\n"
  "\t\tdecl = declSeqAt(run, toolUseID, pt.Seq)\n"
  "\t}\n"
  "\tfacts = append(facts, staleEvidence(snap, c.runs, c.writes, decl, false, pt, event)...)\n",
  "TestSN1c_AdvisoryGatesStaySilent")
m("SN-1 a write is judged without taking the arm", H,
  "return key, p.st.TakeStaleArm(p.sessionID), false", "return key, true, false", "TestSN1g_OnlyAnArmedRelevantWriteIsJudged")
m("SN-1 the spec walks from a key that is not the project's", H,
  "p.sp = p.discoverFor(env, key,", "p.sp = p.discoverFor(env, p.cwd,", "TestSP15_HookDiscoversTheNearestSpec")

# STALE-NOINDEX1: an index-less armed write reads the run only where a spec
# file is (specFileAt, an Lstat per discovery candidate).
m("SN-1 an index-less arm reads the run with no spec file", H,
  "readRun := stepped || p.failedBash() || tookIndexless && specFileAt(p.cwd, key, env.ProjectDir, env.ManagedDir)\n",
  "readRun := stepped || p.failedBash() || tookIndexless\n", "TestSN1j_AnArmedWriteWithNoIndexAndNoSpecReadsNoRun")
m("SN-1 a spec file is never seen", "internal/hook/specdiscover.go",
  "\t\treturn err == nil || !errors.Is(err, fs.ErrNotExist)\n", "\t\treturn (err == nil || !errors.Is(err, fs.ErrNotExist)) && false\n",
  "TestSN1j2_|TestDG2d_")
m("SN-1 every location reads as present", "internal/hook/specdiscover.go",
  "\t\treturn err == nil || !errors.Is(err, fs.ErrNotExist)\n", "\t\treturn err == nil || !errors.Is(err, fs.ErrNotExist) || true\n",
  "TestSN1j2_|TestSN1j_")
m("SN-1 the managed spec file is not looked for", "internal/hook/specdiscover.go",
  "\treturn managedDir != \"\" && present(filepath.Join(managedDir, \"rashomon\", \"spec.json\"))\n",
  "\treturn false\n", "TestSN1j2_")
