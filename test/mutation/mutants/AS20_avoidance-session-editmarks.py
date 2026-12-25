# AS20 (AutoSteer 2.0 readiness): avoidance check propagation (LabelV2 +
# Observations), single-developer SessionBootstrap + DecideFor park guard,
# degenerate constant-arm guard in learn_report, and edit-marks CLI switch.
L = "internal/learn/labelv3.go"
E = "internal/learn/effects.go"
H = "internal/learn/holdout.go"
S = "internal/learn/session_effects.go"
R = "cmd/rashomon/learn_report.go"
M = "cmd/rashomon/editmarks.go"

m("AS20 LabelV2 never sets CheckKnown", L,
  "\t\tif v.CheckKnown = hasCheck(p.Key); v.CheckKnown {",
  "\t\tif v.CheckKnown = false; v.CheckKnown {",
  "TestLearnedFact2_ReadsWhetherTheCheckFollowedTheEdit")
m("AS20 LabelV2 counts a check before the opportunity", L,
  "slices.ContainsFunc(views[first+1:],",
  "slices.ContainsFunc(views,",
  "TestLearnedFact2_ReadsWhetherTheCheckFollowedTheEdit")
m("AS20 Observations drops CheckKnown and Checked", E,
  "\t\t\tCheckKnown: r.CheckKnown, Checked: r.Checked})",
  "\t\t\tCheckKnown: false, Checked: false})",
  "TestEffectsAvoidanceFiresOnTheLedgersOwnRows")
m("AS20 SessionBootstrap skips minimum pair guard", S,
  "\tif len(h) < MinSessionPairs || len(t) < MinSessionPairs {",
  "\tif len(h) == 0 || len(t) == 0 {",
  "TestSessionBootstrap_IsAnIntervalOverOneDevelopersPairs")
m("AS20 SessionBootstrap inverts arm difference", S,
  "\t\tvals[i] = held - rate(t)",
  "\t\tvals[i] = rate(t) - held",
  "TestSessionBootstrap_IsAnIntervalOverOneDevelopersPairs")
m("AS20 DecideFor parks a strong single-dev lesson", S,
  "\tif d == DecisionPark && !iv.OK && devs < MinDevelopers && s.Effect >= ParkBand {",
  "\tif false && d == DecisionPark && !iv.OK && devs < MinDevelopers && s.Effect >= ParkBand {",
  "TestDecideFor_ParksNoStrongLessonForWantOfDevelopers")
m("AS20 EvaluateEffects calls Decide instead of DecideFor", H,
  "\t\td, why := DecideFor(ls.Tier, s, iv, ArmDevelopers(in))",
  "\t\td, why := Decide(ls.Tier, s, iv)",
  "TestEvaluateEffects_LeavesOneDevelopersStrongLessonOnProbation")
m("AS20 learn_report prints degenerate constant-arm interval", R,
  "\tif siv.Lo == siv.Hi {",
  "\tif false && siv.Lo == siv.Hi {",
  "TestLearnReport_OneDeveloperReadsTheirOwnSessions")
m("AS20 edit-marks allows --project", M,
  "\tif project {\n\t\treturn errNoProjectMarks\n\t}",
  "\tif false && project {\n\t\treturn errNoProjectMarks\n\t}",
  "TestEditMarks_RefusesWhatItDoesNotKnow")
m("AS20 edit-marks lets an agent session flip the switch", M,
  "\tif s := selfguard.AgentSignal(os.Getenv); s != \"\" {",
  "\tif s := selfguard.AgentSignal(os.Getenv); false && s != \"\" {",
  "TestEditMarks_AnAgentSessionCannotSetTheSwitch")
