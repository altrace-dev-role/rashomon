package acceptance

import (
	"encoding/json"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// TestTRW2_TheStopNamesThePluginsBinaryWhereItOffersTheTrustStep: a plugin
// puts no rashomon on PATH, so a Stop that runs as the plugin's own binary
// says "run:" and puts the command, by that binary's path, on the line under
// it. Both lines that offer the step are run: a spec never trusted, and a
// spec the session edited after a trust. The control is the same Stop run by
// a binary that sits anywhere else: the one line, "run rashomon spec trust."
// TestTRW1 pins the words for a word it is given; this one runs the Stop, so
// it pins that the Stop reads the word where it runs (recap_stop.go fills
// StopView.TrustCmd from trustCommandWord, which asks where the process is).
// Break: drop the TrustCmd fill in recap_stop.go, or fill it for only one of
// the two arms (Unbound, Untrusted), and the plugin rows print the one line,
// as the controls do.
func TestTRW2_TheStopNamesThePluginsBinaryWhereItOffersTheTrustStep(t *testing.T) {
	const edited = `{"rashomon_spec": 1, "gates": [{"id": "unit", "kind": "test", "argv": ["go", "test", "./internal/..."]}]}`
	ind := strings.Repeat(" ", 12) // the Stop's continuation lines: as wide as its lead
	for _, c := range []struct {
		name    string
		trusted bool   // the person trusted the spec before the session
		edit    bool   // the session edits the spec after that trust
		lead    string // the sentence before the step, as the line prints it
	}{
		{"never_trusted", false, false, "The spec is not trusted; review it, then"},
		{"edited_after_a_trust", true, true, "no longer counts; review the edit, then"},
	} {
		for _, plugin := range []bool{false, true} {
			route := "binary_on_path"
			if plugin {
				route = "plugin_binary"
			}
			t.Run(c.name+"/"+route, func(t *testing.T) {
				e := newSteerEnv(t)
				dir, path := dghProject(t, dghSpec)
				if c.trusted {
					e.trust(path)
				}
				e.sufStart(dir)
				e.prompt(dir, "fix internal/a.go", "prompt-1")
				if c.edit {
					e.specEditAt(dir, path, "toolu_s", edited)
				}
				e.dghCall(dir, "toolu_e", "Edit", dghEdit(dir))

				one := ind + c.lead + " run rashomon spec trust.\n"
				var got string
				if !plugin {
					got = e.dghStop(dir)
					if !strings.Contains(got, one) || strings.Contains(got, " run:\n") {
						t.Errorf("a Stop run by a binary that is not the plugin's printed %q, want the step on one line: %q", got, one)
					}
					return
				}
				fx := newPluginFixture(t, "rashomon@test")
				got = e.trwStopAs(fx.bin, dir)
				// The path is the binary's own, and a path is not a sentence: it
				// is printed whole under "run:", quoted only when a shell would
				// need it.
				two := regexp.MustCompile("(?m)^" + regexp.QuoteMeta(ind+c.lead+" run:") + "\n" +
					regexp.QuoteMeta(ind) + `'?[^ \n']+/bin/rashomon'? spec trust$`)
				if !two.MatchString(got) {
					t.Errorf("a Stop run as the plugin's binary printed %q, want %q and, on the next line, the plugin binary's path and \"spec trust\"", got, ind+c.lead+" run:")
				}
				if strings.Contains(got, one) {
					t.Errorf("a Stop run as the plugin's binary printed the step as the bare word %q: %q", "rashomon spec trust", got)
				}
			})
		}
	}
}

// trwStopAs is the Stop line for the session, cwd dir, with the Stop run by
// bin: a copy of this build that sits where a plugin's binary does, so the
// process finds itself running as the plugin.
func (e *env) trwStopAs(bin, dir string) string {
	e.t.Helper()
	cmd := exec.Command(bin, append([]string{"recap"}, e.installArgs()...)...)
	cmd.Stdin = strings.NewReader(stopEvent("Stop", "Done.", dir))
	cmd.Env = e.environ(stAgent, "CI=")
	cmd.Dir = e.cwd
	res := e.wait(cmd)
	if res.exitCode != 0 {
		e.t.Fatalf("recap run as the plugin's binary: exit %d, stderr %q", res.exitCode, res.stderr)
	}
	var out recapOutput
	if err := json.Unmarshal([]byte(res.stdout), &out); err != nil {
		e.t.Fatalf("recap run as the plugin's binary printed %q, want the JSON envelope: %v", res.stdout, err)
	}
	return out.SystemMessage
}
