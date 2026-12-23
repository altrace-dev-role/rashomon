package slot

import (
	"strings"
	"testing"
)

// TestSelf_IsTheCommandAPersonCanPaste: rashomon by name prints bare, a
// binary by its path prints inside single quotes, which a shell reads as one
// word whatever spaces the path has; a value a shell would not read as that
// one word is refused.
func TestSelf_IsTheCommandAPersonCanPaste(t *testing.T) {
	for v, want := range map[Self]string{
		SelfName:                               "rashomon",
		"/Users/jo/.claude/plugins/rashomon":   "'/Users/jo/.claude/plugins/rashomon'",
		"/Users/Jo Doe/.claude/bin/rashomon":   "'/Users/Jo Doe/.claude/bin/rashomon'",
		"/home/jos\u00e9/.claude/bin/rashomon": "'/home/jos\u00e9/.claude/bin/rashomon'",
	} {
		if err := v.Validate(); err != nil || v.Text() != want {
			t.Errorf("%q: text %q, error %v; want %q", string(v), v.Text(), err, want)
		}
	}
	for _, bad := range []Self{"", "bin/rashomon", "other", "/a/o'brien/rashomon", "/a/b\nc", "/a/../b", "/a/\x1b[31m/b", Self("/" + strings.Repeat("a", maxSelfBytes))} {
		if bad.Validate() == nil {
			t.Errorf("%q passed, want it refused", string(bad))
		}
	}
	if SelfName.ByPath() || !Self("/a/rashomon").ByPath() {
		t.Error("ByPath does not tell the name from a path")
	}
}
