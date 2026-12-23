# HEADLESS-1: a person's opt-in (config.json's steer_headless, or
# RASHOMON_STEER_HEADLESS=1) gives the agent of a session nobody watches the
# notes an attended one gets. It waives ED-9's clamp and the SDK surface's
# unread mirror, and nothing else; each row widens it or drops a half.
S = "internal/store/config.go"
H = "internal/hook/steerstep.go"
D = "internal/steer/decide.go"
C = "cmd/rashomon/steerenv.go"
ENV = "TestHeadless_TheEnvReadsTheOptIn"
SWITCH = "TestHeadless_TheSwitchIsOffUntilAPersonSetsItOn"
SENT = "TestHeadless_AnUnattendedNoteIsSentUnderTheOptIn"

# The switch.
m("HEADLESS-1 an absent steer_headless reads as on", S,
  "return c.SteerHeadless != nil && *c.SteerHeadless }", "return c.SteerHeadless == nil || *c.SteerHeadless }", SWITCH)
m("HEADLESS-1 steer_headless is kept as an unknown key", S, '"continue_untested", "steer_headless"}', '"continue_untested"}', SWITCH)
m("HEADLESS-1 any value of the variable is the opt-in", H, '\treturn v == "1"\n', '\treturn v != ""\n', "TestHeadless_TheVariableIsOneExactly")

# The port.
m("HEADLESS-1 a session at a prompt takes the opt-in", C,
  'if id.Surface != harness.SurfaceSDK && os.Getenv("CI") == "" {', "if false {", ENV)
m("HEADLESS-1 a run under CI cannot opt in", C, 'id.Surface != harness.SurfaceSDK && os.Getenv("CI") == ""', "id.Surface != harness.SurfaceSDK", ENV)
m("HEADLESS-1 claude -p cannot opt in outside CI", C, 'id.Surface != harness.SurfaceSDK && os.Getenv("CI") == ""', 'os.Getenv("CI") == ""', ENV)
m("HEADLESS-1 the variable is not read", C, "if hook.SteerHeadless(os.Getenv(hook.EnvSteerHeadless)) {", "if false {", ENV)
m("HEADLESS-1 the config is not read", C, "return err == nil && c.SteerHeadlessOn()", "return err == nil && c.SteerHeadlessOn() && false", ENV)
m("HEADLESS-1 a config that does not read is an opt-in", C, "return err == nil && c.SteerHeadlessOn()", "return err != nil || c.SteerHeadlessOn()", ENV)
m("HEADLESS-1 the SDK surface's mirror opens with no opt-in", C,
  "return headless && id.Surface == harness.SurfaceSDK", "return id.Surface == harness.SurfaceSDK", ENV)
m("HEADLESS-1 the SDK surface's mirror stays shut", C, "return headless && id.Surface == harness.SurfaceSDK", "return false", ENV)
m("HEADLESS-1 an unread surface's mirror opens", C, "return headless && id.Surface == harness.SurfaceSDK", "return headless", ENV)
m("HEADLESS-1 another harness's mirror opens", C, "\tcase harness.Unverified:\n", "\tcase harness.Unverified, harness.No:\n", ENV)

# The clamp.
m("HEADLESS-1 the context drops the opt-in", H, "\t\tHeadless:         env.Headless,\n", "", "TestST_SteerEnvBecomesTheContext")
m("HEADLESS-1 the clamp ignores the opt-in", D, "attendance == AttendanceUnattended && !ctx.Headless:", "attendance == AttendanceUnattended:", SENT)
# That an unattended note with no opt-in is kept is ST-2.2's row.
