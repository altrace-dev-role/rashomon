package brief

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// sourceAt is a spec source of the repository at root, named name, with
// trust tr.
func sourceAt(root, name string, tr spec.Trust) spec.Source {
	return spec.Source{Path: filepath.Join(root, ".claude", "rashomon", name), Digest: "sha256:ab12cd34ef56", Trust: tr}
}

// declare adds to sp the rules, checks and facts that come from source src,
// as the compiled spec holds them: merged, each with the index of its source.
func declare(sp *spec.Compiled, src, rules, checks, facts int) *spec.Compiled {
	for i := 0; i < rules; i++ {
		sp.Rules = append(sp.Rules, spec.DeclaredRule{ID: fmt.Sprintf("spec:rule-%d-%d", src, i), Source: src})
	}
	for i := 0; i < checks; i++ {
		sp.Gates = append(sp.Gates, spec.Declared{ID: fmt.Sprintf("spec:check-%d-%d", src, i), Source: src})
	}
	for i := 0; i < facts; i++ {
		sp.Facts = append(sp.Facts, spec.DeclaredFact{ID: fmt.Sprintf("spec:fact-%d-%d", src, i), Source: src})
	}
	return sp
}

// specPart is what the spec line says of the repository's spec before its
// counts: the path and the trust word, 36 columns.
const specPart = ".claude/rashomon/spec.json untrusted"

// TestA7_AnUntrustedSourceSaysWhatItHoldsBack: the held-back counts are the
// source's own rules, checks and facts, each kind only when it is not zero,
// said in the singular for one; a source that declares nothing says so; and
// where the counts by kind would pass the room a spec line has, the line says
// the total ("6 entries held back") and never ends in "...".
func TestA7_AnUntrustedSourceSaysWhatItHoldsBack(t *testing.T) {
	root := project(t, nil)
	for _, c := range []struct {
		name                 string
		rules, checks, facts int
		counts, text         string
	}{
		{"all three kinds pass the room", 3, 1, 2, "3 rules, 1 check, 2 facts", ": 6 entries held back"},
		{"three kinds that fill the room", 3, 1, 1, "3 rules, 1 check, 1 fact", ": 3 rules, 1 check, 1 fact held back"},
		{"large counts", 120, 45, 33, "120 rules, 45 checks, 33 facts", ": 198 entries held back"},
		{"rules and a check", 3, 1, 0, "3 rules, 1 check", ": 3 rules, 1 check held back"},
		{"a zero kind is left out", 3, 0, 2, "3 rules, 2 facts", ": 3 rules, 2 facts held back"},
		{"one of each is singular", 1, 1, 1, "1 rule, 1 check, 1 fact", ": 1 rule, 1 check, 1 fact held back"},
		{"checks alone", 0, 4, 0, "4 checks", ": 4 checks held back"},
		{"facts alone", 0, 0, 1, "1 fact", ": 1 fact held back"},
		{"nothing declared", 0, 0, 0, "", ": nothing declared"},
	} {
		sp := declare(&spec.Compiled{Sources: []spec.Source{sourceAt(root, "spec.json", spec.Untrusted)}, Trust: spec.Untrusted}, 0, c.rules, c.checks, c.facts)
		if got := heldBack(sp, 0); got != c.counts {
			t.Errorf("%s: heldBack %q, want %q", c.name, got, c.counts)
		}
		if got := untrustedText(sp, 0, specPart); got != c.text {
			t.Errorf("%s: untrustedText %q, want %q", c.name, got, c.text)
		}
		got := specFact(root, sp).Text
		if want := specPart + c.text; got != want {
			t.Errorf("%s: spec line %q, want %q", c.name, got, want)
		}
		if n := utf8.RuneCountInString(got); n > room(KindSpec) {
			t.Errorf("%s: spec line is %d columns, want at most %d: %q", c.name, n, room(KindSpec), got)
		}
	}
}

// TestA7_TheTotalStartsWhereTheCountsByKindStopFitting: the measure is the
// width of the part and its counts, not how many kinds there are. With the
// repository's spec, three kinds that make 72 columns keep their counts and
// one more column makes the line say the total; two kinds stay, as does a
// count of one entry in the singular.
func TestA7_TheTotalStartsWhereTheCountsByKindStopFitting(t *testing.T) {
	if n := utf8.RuneCountInString(specPart + ": 3 rules, 1 check, 1 fact held back"); n != room(KindSpec) {
		t.Fatalf("the fixture is %d columns, want exactly the room %d", n, room(KindSpec))
	}
	if n := utf8.RuneCountInString(specPart + ": 3 rules, 1 check, 2 facts held back"); n != room(KindSpec)+1 {
		t.Fatalf("the fixture is %d columns, want one past the room %d", n, room(KindSpec))
	}
	root := project(t, nil)
	for _, c := range []struct {
		name                 string
		rules, checks, facts int
		want                 string
	}{
		{"at the room", 3, 1, 1, ": 3 rules, 1 check, 1 fact held back"},
		{"one column past it", 3, 1, 2, ": 6 entries held back"},
		{"two kinds with large counts still fit", 3000, 4500, 0, ": 3000 rules, 4500 checks held back"},
		{"three kinds with large counts", 3000, 4500, 2, ": 7502 entries held back"},
	} {
		sp := declare(&spec.Compiled{Sources: []spec.Source{sourceAt(root, "spec.json", spec.Untrusted)}, Trust: spec.Untrusted}, 0, c.rules, c.checks, c.facts)
		if got := untrustedText(sp, 0, specPart); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	for n, want := range map[int]string{1: "1 entry", 2: "2 entries", 6: "6 entries", 198: "198 entries"} {
		if got := entries(n); got != want {
			t.Errorf("entries(%d) = %q, want %q", n, got, want)
		}
	}
}

// TestA7_OnlyTheUntrustedSourcesOwnDeclarationsAreCounted: a trusted source's
// declarations, which sit in the same merged lists, and a rule the tool
// implies, whose source is no index, are not counted against the untrusted
// source; each source is counted by its own index wherever it sits.
func TestA7_OnlyTheUntrustedSourcesOwnDeclarationsAreCounted(t *testing.T) {
	root := project(t, nil)
	sp := &spec.Compiled{
		Sources: []spec.Source{sourceAt(root, "managed.json", spec.Managed), sourceAt(root, "spec.json", spec.Untrusted), sourceAt(root, "local.json", spec.Trusted)},
		Trust:   spec.Untrusted,
	}
	declare(sp, 0, 4, 2, 5)
	declare(sp, 1, 1, 1, 0)
	declare(sp, 2, 7, 3, 3)
	sp.Rules = append(sp.Rules, spec.DeclaredRule{ID: "builtin:task-file", Source: spec.SourceImplied})
	if got, want := heldBack(sp, 1), "1 rule, 1 check"; got != want {
		t.Errorf("heldBack of the untrusted source %q, want %q", got, want)
	}
	want := ".claude/rashomon/managed.json managed (sha256:ab12cd34), " +
		".claude/rashomon/spec.json untrusted: 1 rule, 1 check held back, " +
		".claude/rashomon/local.json trusted (sha256:ab12cd34)"
	if got := specFact(root, sp).Text; got != want {
		t.Errorf("spec line %q, want %q", got, want)
	}
	only := declare(&spec.Compiled{Sources: []spec.Source{sourceAt(root, "spec.json", spec.Untrusted)}, Trust: spec.Untrusted}, 0, 0, 0, 0)
	only.Rules = append(only.Rules, spec.DeclaredRule{ID: "builtin:task-file", Source: spec.SourceImplied})
	if got := untrustedText(only, 0, specPart); got != ": nothing declared" {
		t.Errorf("a source with only the implied rule says %q, want %q", got, ": nothing declared")
	}
}

// TestA7_CountsOnlyNeverNames: the line holds numbers and kinds, never the
// id or the text of a declaration (a source not yet trusted is not quoted).
func TestA7_CountsOnlyNeverNames(t *testing.T) {
	root := project(t, nil)
	sp := &spec.Compiled{Sources: []spec.Source{sourceAt(root, "spec.json", spec.Untrusted)}, Trust: spec.Untrusted}
	sp.Rules = []spec.DeclaredRule{{ID: "spec:never-touch-prod", Source: 0, Rule: spec.Rule{ID: "never-touch-prod", Why: "prod is shared"}}}
	sp.Gates = []spec.Declared{{ID: "spec:release-smoke", Source: 0, Gate: spec.Gate{ID: "release-smoke", Argv: []string{"make", "smoke"}}}}
	f := specFact(root, sp)
	for _, leak := range []string{"never-touch", "prod", "release-smoke", "smoke", "make"} {
		if strings.Contains(f.Text, leak) {
			t.Errorf("spec line %q names %q, want counts only", f.Text, leak)
		}
	}
	if want := ".claude/rashomon/spec.json untrusted: 1 rule, 1 check held back"; f.Text != want {
		t.Errorf("spec line %q, want %q", f.Text, want)
	}
}

// TestA7_TheTrustCommandIsUnderTheSpecLine: an untrusted source's line has the
// trust command under it, by the path this binary runs as, and the line
// printed is the command whole; a trusted or managed spec has none.
func TestA7_TheTrustCommandIsUnderTheSpecLine(t *testing.T) {
	root := project(t, map[string]string{"go.mod": "module m\n"})
	cmd, _ := self()
	for _, c := range []struct {
		tr   spec.Trust
		next string
	}{
		{spec.Untrusted, cmd + " spec trust"},
		{spec.Trusted, ""},
		{spec.Managed, ""},
	} {
		b := Build(root, "", Pointer{}, specAt(root, c.tr, "go", "test", "./..."), index.Wire())
		if got := fact(t, b, KindSpec).Next; got != c.next {
			t.Errorf("%s spec: next %q, want %q", c.tr, got, c.next)
		}
	}
	b := Build(root, "", Pointer{}, specAt(root, spec.Untrusted, "go", "test", "./..."), index.Wire())
	lines := strings.Split(Render(b), "\n")
	i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "  spec: ") })
	if i < 0 || i+1 >= len(lines) || lines[i+1] != "    "+cmd+" spec trust" {
		t.Errorf("rendered %q, want the command on the line under the spec line", lines)
	}
	if len(lines) != 9 {
		t.Errorf("rendered %d lines, want a header, seven facts and the command: %q", len(lines), lines)
	}
}

// TestA7_TheTrustLineHoldsTheCommandWhenThereIsOne: when the bindings file is
// unsigned, the spec trust line below the spec line names the command, and the
// spec line does not name it a second time.
func TestA7_TheTrustLineHoldsTheCommandWhenThereIsOne(t *testing.T) {
	root := project(t, map[string]string{"go.mod": "module m\n"})
	store := t.TempDir()
	unsigned := []byte(`{"bindings":[],"mac":"` + strings.Repeat("0", 64) + `"}` + "\n")
	if err := os.WriteFile(filepath.Join(store, spec.TrustFile), unsigned, 0o600); err != nil {
		t.Fatal(err)
	}
	b := Build(root, store, Pointer{}, specAt(root, spec.Untrusted, "go", "test", "./..."), index.Wire())
	if got := fact(t, b, KindSpec).Next; got != "" {
		t.Errorf("spec line next %q, want none beside the spec trust line", got)
	}
	cmd, _ := self()
	if got := fact(t, b, KindSpecTrust).Next; got != cmd+" spec trust" {
		t.Errorf("spec trust next %q, want %q", got, cmd+" spec trust")
	}
	if n := strings.Count(Render(b), cmd+" spec trust"); n != 1 {
		t.Errorf("the command appears %d times in %q, want once", n, Render(b))
	}
}

// TestA7_AnUnsafeBinaryPathIsNotShownUnderTheSpecLine: where this binary's
// path cannot be shown, the spec line's command is the verb by name and says
// why, as the spec trust line's does (BR1m).
func TestA7_AnUnsafeBinaryPathIsNotShownUnderTheSpecLine(t *testing.T) {
	defer func(f func() (string, error)) { executable = f }(executable)
	root := project(t, map[string]string{"go.mod": "module m\n"})
	for name, exe := range map[string]string{"newline": "/opt/x\n/rashomon", "escape": "/opt/x\x1b[2J/rashomon", "bidi": "/opt/x\u202e/rashomon"} {
		executable = func() (string, error) { return exe, nil }
		b := Build(root, "", Pointer{}, specAt(root, spec.Untrusted, "go"), index.Wire())
		if got, want := fact(t, b, KindSpec).Next, "rashomon spec trust (this binary's path cannot be shown safely)"; got != want {
			t.Errorf("%s: spec line next %q, want %q", name, got, want)
		}
	}
}

// TestA7_TheLineStaysWithinTheWidth: Render holds every line to 80 columns,
// and the spec line is sized so that it never needs the cut: whatever the
// source counts, the rendered line ends whole, never in "...". The text is
// kept whole in the fact. The width check leaves out a fact's Next, which
// Render prints whole and whose command opens with this binary's path, long
// on macOS (withoutNext); the spec line's own text keeps both checks.
func TestA7_TheLineStaysWithinTheWidth(t *testing.T) {
	root := project(t, map[string]string{"go.mod": "module m\n"})
	for _, c := range []struct {
		rules, checks, facts int
		want                 string
	}{
		{3, 1, 2, specPart + ": 6 entries held back"},
		{3, 1, 0, specPart + ": 3 rules, 1 check held back"},
		{120, 45, 33, specPart + ": 198 entries held back"},
		{9999, 9999, 9999, specPart + ": 29997 entries held back"},
		{0, 0, 0, specPart + ": nothing declared"},
	} {
		sp := declare(&spec.Compiled{Sources: []spec.Source{sourceAt(root, "spec.json", spec.Untrusted)}, Trust: spec.Untrusted}, 0, c.rules, c.checks, c.facts)
		b := Build(root, "", Pointer{}, sp, index.Wire())
		if got := fact(t, b, KindSpec).Text; got != c.want {
			t.Errorf("%d, %d, %d: spec line %q, want %q", c.rules, c.checks, c.facts, got, c.want)
		}
		for _, l := range strings.Split(Render(withoutNext(b)), "\n") {
			if utf8.RuneCountInString(l) > Width {
				t.Errorf("%d, %d, %d: line over %d columns: %q", c.rules, c.checks, c.facts, Width, l)
			}
			if strings.HasPrefix(l, "  spec: ") && strings.Contains(l, "...") {
				t.Errorf("%d, %d, %d: the spec line is cut: %q", c.rules, c.checks, c.facts, l)
			}
		}
	}
}
