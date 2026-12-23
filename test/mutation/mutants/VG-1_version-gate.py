# VG-1: the version gate (card VERSION-GATE1). The channel's table is a floor
# per event (ST-2.1 holds the predicate and the comparison); a shadowed or
# held-out note prints nothing of itself and the session's first prints one
# user-only notice, recorded on its line; every line carries its event's
# basis; the field holdout is off with nothing configured and turned on by
# "on" or a spec's holdout object. Each break removes one rule and names the
# test that holds it.
R = "internal/steer/route.go"
N = "internal/steer/notice.go"
D = "internal/steer/decide.go"
ST = "internal/store/notice.go"
H = "internal/hook/steerstep.go"
C = "cmd/rashomon/steerenv.go"

# The notice: once per session, only on a call that prints nothing else.
m("VG-1 the notice replaces a call's own print", R,
  "\t\tif o == (Output{}) {\n\t\t\to, marker = notice(ctx, c, lines)\n",
  "\t\tif true {\n\t\t\to, marker = notice(ctx, c, lines)\n", "TestVG1i_")
m("VG-1 the notice never prints", N,
  "\tif !ctx.Store.TakeNotice(ctx.SessionID, m) {\n", "\tif true {\n", "TestVG1g_")
m("VG-1 the notice prints on every shadowed call", ST,
  "os.O_CREATE|os.O_EXCL|os.O_WRONLY", "os.O_CREATE|os.O_WRONLY", "TestVG1g_")
m("VG-1 a failed append keeps the marker", R,
  "\t\t\tctx.Store.ReturnNotice(ctx.SessionID, marker)\n", "", "TestVG1k_")
m("VG-1 ReturnNotice removes nothing", ST,
  "\t\t_ = os.Remove(filepath.Join(s.RunDir(sessionID), name))\n", "", "TestVG1k_")
m("VG-1 the notice is not recorded on its line", N, "\tl.Notice = &n\n", "", "TestVG1g_")
m("VG-1 a held-out note gets the channel notice", N,
  "\t\t\treturn l, NoticeHoldout\n", "\t\t\treturn l, NoticeChannel\n", "TestMS5b_HeldOutNoteReachesNeitherSide")
m("VG-1 every surface without the mirror reads as claude -p", N,
  "\t\tif surface == surfaceSDK {\n", "\t\tif true {\n", "TestVG1h_")
m("VG-1 a malformed version is printed", N,
  "\tif !digitRuns(c.Version, '.') {\n\t\tversion = \"Claude Code, version unreadable\"\n",
  "\tif c.Version == \"\" {\n\t\tversion = \"Claude Code, version unreadable\"\n", "TestVG1h_")

# The basis on every line.
m("VG-1 the line carries no basis", D,
  "\t\tClientVersion: version, VerifiedFloor: basis.floor, Excluded: slices.Clip(basis.excluded),\n", "", "TestVG1g_")
m("VG-1 the line carries another event's row", D,
  "\tbasis := mirrorVerifiedOn()[keyOf(string(ctx.Event), c)]\n",
  "\tbasis := mirrorVerifiedOn()[channelKey{event: string(EventPostToolUse)}]\n",
  "TestVG1l_")

# The holdout: opt-in for the alpha.
m("VG-1 the holdout is on by default again", H, "\tbp := 0\n", "\tbp := holdoutBP\n", "TestVG1e_NoSessionIsHeldOutByDefault")
m("VG-1 the on switch is ignored", H,
  "\tif env.HoldoutOn {\n\t\tbp = holdoutBP\n\t}\n", "", "TestVG1e_NoSessionIsHeldOutByDefault")
m("VG-1 a spec with no holdout object turns it on", H,
  "\tif p.sp != nil && p.sp.Holdout.RateBP != 0 {\n", "\tif p.sp != nil {\n", "TestVG1f_TheSpecsHoldoutObjectTurnsItOn")
m("VG-1 the on switch reads any case", H, "\treturn v == \"on\"\n", "\treturn strings.EqualFold(v, \"on\")\n",
  "TestVG1e_NoSessionIsHeldOutByDefault")
m("VG-1 cmd ignores the on switch", C,
  "\t\tHoldoutOn:    hook.HoldoutOn(os.Getenv(hook.EnvHoldout)),\n", "", "TestVG1m_")

# The probe a floor stands on (test/live/p-tru-1.sh): an event passes only on
# both halves, under that event; a hook that never ran is inconclusive.
P = "test/live/p-tru-1.sh"
HS = "test/live/hc_shape.py"
m("VG-1 the probe passes on additionalContext alone", HS, "    ok = to_agent and to_user\n", "    ok = to_agent\n", "TestVG1n_")
m("VG-1 the probe passes on systemMessage alone", HS, "    ok = to_agent and to_user\n", "    ok = to_user\n", "TestVG1n_")
m("VG-1 the probe reads another event's attachment", HS,
  'a.get("type") in ATTACHMENTS and a.get("hookEvent") == event:', 'a.get("type") in ATTACHMENTS:', "TestVG1n_")
m("VG-1 the probe reads a hook that never ran as a failure", HS,
  "    if not os.path.exists(fired):\n", "    if False:\n", "TestVG1n_")
m("VG-1 the probe's exit loses a failure", P, "    1) worst=1 ;;\n", "    1) ;;\n", "TestVG1n_")
m("VG-1 an inconclusive event outranks a failure", P,
  '    3) [ "$worst" = 1 ] || worst=3 ;;\n', "    3) worst=3 ;;\n", "TestVG1n_")
m("VG-1 the probe runs over a settings file", P,
  'if [ -e "$CFG/settings.json" ] && !', 'if false && !', "TestVG1n_")
m("VG-1 the probe refuses a settings file with no hooks", P,
  'sys.exit(0 if isinstance(d, dict) and "hooks" not in d else 1)', 'sys.exit(1)', "TestVG1n_")
m("VG-1 the probe runs in the user's own configuration", P,
  "CFG=${CLAUDE_CONFIG_DIR:-$HOME/.claude-probe}\n", "CFG=${CLAUDE_CONFIG_DIR:-$HOME/.claude}\n", "TestVG1n_")
m("VG-1 PostToolUseFailure's session runs a command that succeeds", P,
  "  if [ \"$ev\" = PostToolUseFailure ]; then cmd=false; fi\n", "", "TestVG1n_")
m("VG-1 the probe keeps the session's transcript", P,
  '        rm -rf "$g" "${g%.jsonl}"; rmdir "$CFG/session-env/$(basename "$g" .jsonl)" 2> /dev/null\n', "        :\n",
  "TestVG1n_")
# SessionStart per source (COMPACT-SLOT1): the clear read on its new session's
# transcript, every session under --setting-sources project, and each log
# naming the configuration whose login answered.
m("VG-1 the clear judged on the first session's transcript", P,
  '    if [ "$src" = clear ]; then tr=$(beside "$S"); fi\n', "", "TestVG1n_")
m("VG-1 a SessionStart source reads the configuration's settings", P,
  '--settings "$D/settings.json" --setting-sources project --model haiku --max-turns 2',
  '--settings "$D/settings.json" --model haiku --max-turns 2', "TestVG1n_")
m("VG-1 a tool event's session reads the configuration's settings", P,
  '--settings "$D/settings.json" --setting-sources project --allowedTools', '--settings "$D/settings.json" --allowedTools',
  "TestVG1n_")
m("VG-1 a SessionStart log names no configuration", P, '      echo "config dir: $SHOWN"\n', "", "TestVG1n_")
m("VG-1 a tool event's log names no configuration", P, '\n    echo "config dir: $SHOWN"\n', "\n", "TestVG1n_")

# Stop on a continued turn, in three arms of one session each: the hook prints
# on its session's first Stop only, an arm passes on both halves and exactly
# two Stops (the tool arm with a command between them), the control on exactly
# one, and what the second Stop's payload read is reported.
m("VG-1 the Stop hook prints at every Stop", P, 'if [ -e "$D/fired" ]; then exit 0; fi\n', "", "TestVG1n_")
m("VG-1 the control's hook prints additionalContext", P,
  '    if [ "$arm" = control ]; then said="{\\"systemMessage\\": \\"$B\\"}"; fi\n', "", "TestVG1n_")
m("VG-1 the tool arm's session allows no command", P, '      allow="--allowedTools Bash(true)"; turns=4\n', "      turns=4\n",
  "TestVG1n_")
m("VG-1 a Stop session reads the configuration's settings", P,
  '--settings "$D/settings.json" --setting-sources project $allow', '--settings "$D/settings.json" $allow', "TestVG1n_")
m("VG-1 a Stop log names no configuration", P, "      printf 'config dir: %s\\n' \"$SHOWN\"\n", "", "TestVG1n_")
m("VG-1 a Stop log does not say it is one observation", P,
  '      echo "n = 1: one session; a verdict here is one observation"\n', "", "TestVG1n_")
m("VG-1 a Stop hook that never ran reads as a failure", HS,
  "    if arm not in STOP_ARMS or not hook_ran or not at:\n", "    if False:\n", "TestVG1n_")
m("VG-1 a Stop arm passes with no second Stop", HS, "    went_on_once = len(stops) == 2\n", "    went_on_once = True\n",
  "TestVG1n_")
m("VG-1 a Stop arm passes on additionalContext alone", HS,
  "    passed = given and shown and went_on_once\n", "    passed = given and went_on_once\n", "TestVG1n_")
m("VG-1 a Stop arm passes on systemMessage alone", HS,
  "    passed = given and shown and went_on_once\n", "    passed = shown and went_on_once\n", "TestVG1n_")
m("VG-1 the Stop verdict reads another event's attachment", HS,
  'if a.get("type") == "hook_additional_context" and a.get("hookEvent") == "Stop":',
  'if a.get("type") == "hook_additional_context":', "TestVG1n_")
m("VG-1 the Stop verdict reads an attachment of any type", HS,
  'if a.get("type") == "hook_additional_context" and a.get("hookEvent") == "Stop":', 'if a.get("hookEvent") == "Stop":',
  "TestVG1n_")
m("VG-1 the control passes after its turn went on", HS, "        once = len(stops) == 1\n", "        once = True\n", "TestVG1n_")
m("VG-1 the tool arm passes with no command run", HS,
  '    if passed and arm == "tool" and not between:\n', "    if False:\n", "TestVG1n_")
m("VG-1 the recorder drops stop_hook_active", HS,
  '"stop_hook_active": p["stop_hook_active"] if isinstance(p.get("stop_hook_active"), bool) else None,',
  '"stop_hook_active": None,', "TestVG1n_")
m("VG-1 the tool arm's session gets the continue arm's turns", P, '      allow="--allowedTools Bash(true)"; turns=4\n',
  '      allow="--allowedTools Bash(true)"; turns=3\n', "TestVG1n_")
m("VG-1 a second Stop reads as a command run", HS,
  "    between = second is not None and at[1] - at[0] > 1\n", "    between = second is not None\n", "TestVG1n_")
m("VG-1 the second Stop always reads as continuing", HS,
  '        active = yn(second.get("stop_hook_active") is True)\n', '        active = "yes"\n', "TestVG1n_")
m("VG-1 the second Stop always reads as under the first's prompt id", HS,
  '            same = yn(first["prompt"] == second["prompt"])\n', '            same = "yes"\n', "TestVG1n_")
m("VG-1 a Stop log reads every payload key as present", HS,
  '(yn("prompt_id" in keys), yn("background_tasks" in keys))', "(yn(True), yn(True))", "TestVG1n_")
m("VG-1 the hook's own output record reads as another attachment", HS,
  '            elif a.get("type") == "hook_success":\n                echoed = True\n', "", "TestVG1n_")
m("VG-1 a Stop log never finds the systemMessage attachment", HS,
  '        if a.get("type") == "hook_system_message" and a.get("hookEvent") == "Stop" and sm in blob:\n', "        if False:\n",
  "TestVG1n_")
m("VG-1 a hook's own event on the stream reads as a system part", HS,
  '            if not str(r.get("subtype")).startswith("hook_") and token in json.dumps(r)}',
  "            if token in json.dumps(r)}", "TestVG1n_")
m("VG-1 a Stop log does not name the bytes that ran", P, '      echo "$SUMS"\n', "", "TestVG1n_")
m("VG-1 a Stop log names the helper by the script's bytes", P,
  'p-tru-1.sh "$0" hc_shape.py "$T/shape.py")', 'p-tru-1.sh "$0" hc_shape.py "$0")', "TestVG1n_")
