package main

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// TestSpec_TheTrustScreenShowsWhatIsTrusted: a rule's why and clause reach the
// agent as the project's word once the spec is trusted, and a fact's value is
// checked against, so the person reads each before typing the digest, quoted.
// Break: print the ids alone, and a rule named "style" carries any words.
func TestSpec_TheTrustScreenShowsWhatIsTrusted(t *testing.T) {
	doc := `{"rashomon_spec": 1,
		"rules": [{"id": "style", "kind": "protect_path", "paths": ["gen/*.go", "api/**"], "why": "the why words", "clause": "the clause words", "hard_control": "h"}],
		"facts": [{"id": "login", "kind": "aws_profile", "programs": ["aws"], "classes": ["cred.sso_missing"], "value": "staging-ro", "mechanism": "profile"}]}`
	p := newSpecProject(t, doc)
	who := &person{answer: typedPrefix(t, doc)}
	atSpecTerminal(t, who, nil)
	if code, out, errOut := specRun(t, "", "trust"); code != 0 {
		t.Fatalf("trust: exit %d, %q, %q", code, out, errOut)
	}
	screen := who.shown.String()
	for _, want := range []string{`"style"  "protect_path"`, `["gen/*.go" "api/**"]`, `"the why words"`, `"the clause words"`,
		`"login"  "aws_profile"  value "staging-ro"`, p.path} {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen does not show %s:\n%s", want, screen)
		}
	}
}

// TestSpec_TheTrustScreenShowsWhatARuleLeavesOut (Wave X-C L2): a rule that
// excludes every path it names, or matches no code anyone writes, protects
// nothing, and the person who trusts it has to be able to see that. Break: show
// the paths alone.
func TestSpec_TheTrustScreenShowsWhatARuleLeavesOut(t *testing.T) {
	doc := `{"rashomon_spec": 1, "rules": [
		{"id": "db", "kind": "protect_path", "paths": ["db/**"], "exclude_paths": ["**"], "modes": ["delete"], "why": "w", "hard_control": "h"},
		{"id": "code", "kind": "forbid_code", "pattern": "print\\(", "languages": ["go"], "why": "w", "hard_control": "h"},
		{"id": "run", "kind": "forbid_command", "command": {"argv": ["tool", "drop"], "require_flags": ["--force"]}, "why": "w", "hard_control": "h"}]}`
	p := newSpecProject(t, doc)
	who := &person{answer: typedPrefix(t, doc)}
	atSpecTerminal(t, who, nil)
	if code, out, errOut := specRun(t, "", "trust"); code != 0 {
		t.Fatalf("trust of %s: exit %d, %q, %q", p.path, code, out, errOut)
	}
	screen := who.shown.String()
	for _, want := range []string{`exclude_paths  ["**"]`, `modes   ["delete"]`, `pattern  "print\\("`, `languages  ["go"]`,
		`command  ["tool" "drop"]`, `require_flags  ["--force"]`} {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen does not show %s:\n%s", want, screen)
		}
	}
}

// TestSpec_AControlCharacterInAPathIsPastedNotObeyed: the undo line is one
// line whatever the directory is called, and a shell reads it as that name.
func TestSpec_AControlCharacterInAPathIsPastedNotObeyed(t *testing.T) {
	for _, in := range []string{"/a\nb/s.json", "/a\x1b[2Jb/it's", "/a\u202eb\\c"} {
		got := shellWord(in)
		if shown(got) != got || !strings.HasPrefix(got, "$'") {
			t.Errorf("shellWord(%q) = %q, want it in printable characters", in, got)
		}
		bash, err := exec.LookPath("bash")
		if err != nil || runtime.GOOS == "windows" {
			continue
		}
		out, err := exec.CommandContext(t.Context(), bash, "--norc", "-c", "printf %s "+got).Output()
		if err != nil || string(out) != in {
			t.Errorf("bash reads %s as %q (%v), want %q", got, out, err, in)
		}
	}
}
