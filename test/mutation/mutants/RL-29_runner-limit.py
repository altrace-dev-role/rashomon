# RULES-29 A: a line that hides its runner's status behind a pipe and puts a
# time limit on the run (`timeout 60 go test ./... | tail`) reads as a pass of
# the units that finished, not of the run. Where the call lasted until the
# limit, or its length is not known, the pass of a per-unit runner is kept as
# no_summary under the runner's word (shape.RunnerLimit, the hook's limitFired).
# One break per rule of the refusal, per rule of the limit's reading and per
# digit of a DURATION word; each is killed by a row of the tests named.
#
# Page 1's ninth break here (counts not cleared) has no row: go and cargo carry
# no counts (gateout's summaries.of is pytest's), so the break reads the same.

P = "internal/hook/post.go"
L = "internal/shape/masked_limit.go"
V = "internal/shape/verb.go"
ST = "internal/gateout/stated.go"
HOOK = "TestTL29_ALimitThatMayHaveFiredIsNotAPass"
LIMIT = "TestRunnerLimit"
DUR = "TestDurationMS"

# The hook: when the refusal fires.
m("RL29 a pass of a runner that is not per-unit is refused", P,
  '\t\tif hiddenOK && out.Kind == "summary_pass" && (delegate || gateout.PerUnit(out.Parser)) {\n',
  '\t\tif hiddenOK && out.Kind == "summary_pass" {\n',
  "TestTL29_APytestRunIsNotPerUnit")
m("RL29 a call the margin under its limit is kept", P,
  "\treturn took == nil || limitMS-gateout.StatedMarginMS <= *took\n",
  "\treturn took == nil || limitMS-gateout.StatedMarginMS < *took\n", HOOK)
m("RL29 the margin is not applied", P,
  "\treturn took == nil || limitMS-gateout.StatedMarginMS <= *took\n",
  "\treturn took == nil || limitMS <= *took\n", HOOK)
m("RL29 the margin runs toward keeping", P,
  "\treturn took == nil || limitMS-gateout.StatedMarginMS <= *took\n",
  "\treturn took == nil || limitMS+gateout.StatedMarginMS <= *took\n", HOOK)
m("RL29 a call with no length reads as short", P,
  "\treturn took == nil || limitMS-gateout.StatedMarginMS <= *took\n",
  "\treturn took != nil && limitMS-gateout.StatedMarginMS <= *took\n", HOOK)
m("RL29 a refusal keeps the pass's kind", ST,
  '\treturn Output{GateOutput: store.GateOutput{Kind: "no_summary", Parser: parser}}\n',
  '\treturn Output{GateOutput: store.GateOutput{Kind: "summary_fail", Parser: parser}}\n',
  "TestTL29_TheRefusedReadIsStillAHiddenRun")

# shape.RunnerLimit: which limit the line puts on the hidden runner.
m("RL29 the larger limit of two runs decides", L,
  "limited && (!found || ms < limitMS) {\n", "limited && (!found || ms > limitMS) {\n", LIMIT)
m("RL29 the first run's limit decides", L,
  "limited && (!found || ms < limitMS) {\n", "limited && !found {\n", LIMIT)
m("RL29 only the group's first run is read", L,
  "\tfor _, s := range p.runners[hidden[0]].starts {\n",
  "\tfor _, s := range p.runners[hidden[0]].starts[:1] {\n", LIMIT)
m("RL29 two hidden runners name a limit", L,
  "\tif !ok || len(hidden) != 1 {\n", "\tif !ok || len(hidden) == 0 {\n", LIMIT)

# durationMS: what a DURATION word says.
m("RL29 a zero duration is a limit", L,
  '\tif strings.Trim(whole, "0") == "" && strings.Trim(frac, "0") == "" {\n\t\treturn 0, false\n\t}\n',
  "", DUR)
m("RL29 a minute is a second", L,
  "\t\tcase 'm':\n\t\t\tunit = 60 * 1000\n", "\t\tcase 'm':\n\t\t\tunit = 1000\n", DUR)
m("RL29 an hour is a minute", L,
  "\t\tcase 'h':\n\t\t\tunit = 60 * 60 * 1000\n", "\t\tcase 'h':\n\t\t\tunit = 60 * 1000\n", DUR)
m("RL29 a day is an hour", L,
  "\t\tcase 'd':\n\t\t\tunit = 24 * 60 * 60 * 1000\n", "\t\tcase 'd':\n\t\t\tunit = 60 * 60 * 1000\n", DUR)
m("RL29 a fraction rounds down", L,
  "\tpart := (billionths*unit + 999999999) / 1000000000\n",
  "\tpart := billionths * unit / 1000000000\n", DUR)
m("RL29 a limit under a millisecond is none", L,
  "\tif ms += part; ms < 1 {\n", "\tif ms += part; ms < 0 {\n", DUR)
m("RL29 a limit past int64 wraps", L,
  "\tif n > math.MaxInt64/unit {\n", "\tif n < 0 {\n", DUR)
m("RL29 the duration reader takes an empty word", V,
  '\treturn whole != "" && digits(whole) && digits(frac) && (!dot || frac != "")\n',
  "\treturn digits(whole) && digits(frac) && (!dot || frac != \"\")\n", DUR)
