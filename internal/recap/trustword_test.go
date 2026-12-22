package recap

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestTRW1_TheTrustStepNamesThePluginsBinary: a plugin puts no rashomon on
// PATH, so where the Stop's caller read the plugin's binary (StopView.TrustCmd)
// the two lines that name the command say "run:" and put the command, whole,
// on the line under it; with no word, or rashomon, each is the one line it was.
// The line under "run:" is not cut to the width: a path is not a sentence.
func TestTRW1_TheTrustStepNamesThePluginsBinary(t *testing.T) {
	const spec = ".claude/rashomon/spec.json"
	const bin = "~/.claude/plugins/cache/rashomon/rashomon/1.2.0/bin/rashomon"
	for _, c := range []struct {
		name, word       string
		unbound, trusted string
	}{
		{"no word", "",
			indent + "no longer counts; review the edit, then run rashomon spec trust.\n",
			indent + "The spec is not trusted; review it, then run rashomon spec trust.\n"},
		{"on PATH", "rashomon",
			indent + "no longer counts; review the edit, then run rashomon spec trust.\n",
			indent + "The spec is not trusted; review it, then run rashomon spec trust.\n"},
		{"the plugin's binary", bin,
			indent + "no longer counts; review the edit, then run:\n" + indent + bin + " spec trust\n",
			indent + "The spec is not trusted; review it, then run:\n" + indent + bin + " spec trust\n"},
	} {
		edited := viewOf(verify.RowNoGate, wrote)
		edited.Unbound, edited.TrustCmd = []string{spec}, c.word
		if got, want := unboundLines(edited), indent+"'"+spec+"' was edited after you trusted it, so it\n"+c.unbound; got != want {
			t.Errorf("%s: unbound lines\n got %q\nwant %q", c.name, got, want)
		}
		untrusted := viewOf(verify.RowNoGate, wrote)
		untrusted.Untrusted, untrusted.TrustCmd = []verify.UntrustedGate{{ID: "spec:unit", Spec: spec}}, c.word
		if got := untrustedLine(untrusted); got != c.trusted {
			t.Errorf("%s: untrusted line\n got %q\nwant %q", c.name, got, c.trusted)
		}
	}
}
