package recap

import "github.com/altrace-dev-role/rashomon/internal/verify"

// trustRun is the step that trusts a spec, said after lead on a line of its
// own under the Stop's state line: "run rashomon spec trust." where the verb
// is on PATH, and where this process runs as the plugin, whose binary is not,
// "run:" with the command by that binary's path on the line under it, whole
// (v.TrustCmd), so it is never cut or wrapped to the line's width.
func trustRun(v verify.StopView, lead string) string {
	if v.TrustCmd == "" || v.TrustCmd == "rashomon" {
		return continuation() + lead + " run rashomon spec trust.\n"
	}
	return continuation() + lead + " run:\n" + continuation() + v.TrustCmd + " spec trust\n"
}
