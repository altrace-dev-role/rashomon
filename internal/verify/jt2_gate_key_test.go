package verify

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The gate key of a Maven or Gradle line whose test row is read whole
// (shape.ReadWhole; the gate-key ruling of 5:13 AM 12-22 on PR 454): such an
// argv or alias binds a run by its own words only, as 1.2 bound mvn verify,
// and names no runner and no reader; one found at its front binds by its
// runner's row, as before. Each argv and alias is judged on its own line.

// jtGate is the one gate a trusted spec declaring argv, with aliases, by
// match, makes at the project root /repo.
func jtGate(t *testing.T, match string, argv []string, aliases ...[]string) declaredGate {
	t.Helper()
	d := dgGate("unit", argv...)
	d.Gate.Match, d.Gate.Aliases = match, aliases
	gs := declaredGates(dgSpec(spec.Trusted, d), dgKey, "/repo")
	if len(gs) != 1 {
		t.Fatalf("declaredGates: %d gates, want 1", len(gs))
	}
	return gs[0]
}

// jtRun is a run of line at g's location as the hook records it: its
// runner's row as runner_name, its runner digest, and its line's digest.
func jtRun(g *declaredGate, line string) *lineRun {
	s := lineShape(strings.Fields(line), dgKey)
	return &lineRun{gateRun: gateRun{Location: g.location, RunnerID: shape.RunnerNameID(nameOf(s.RunnerName)), Runner: s.RunnerDigest},
		digest: s.Digest}
}

// jtBinds fails t unless a run of each of lines binds g, the gate named
// gate, as want says.
func jtBinds(t *testing.T, gate string, g *declaredGate, want bool, lines ...string) {
	t.Helper()
	for _, l := range lines {
		if got := g.matches(jtRun(g, l)); got != want {
			t.Errorf("gate %s: a run of %q binds = %v, want %v", gate, l, got, want)
		}
	}
}

// TestJT2a_DeclaredVerifyIsNotMetByTest: a declared mvn verify keys no
// runner and names no reader, so a run of mvn test, whose row its own line's
// is, does not bind it.
func TestJT2a_DeclaredVerifyIsNotMetByTest(t *testing.T) {
	g := jtGate(t, "prefix", []string{"mvn", "verify"})
	if len(g.runners) != 0 || len(g.words) != 1 || g.program != "" {
		t.Errorf("mvn verify: runners %d, words %d, program %q; want 0, 1 and none", len(g.runners), len(g.words), g.program)
	}
	jtBinds(t, "mvn verify", &g, false, "mvn test", "mvn clean test", "mvn -B test -q")
}

// TestJT2b_DeclaredVerifyIsMetByItsWords: a run of the gate's exact words
// binds it through its words; other words, though they run as much, do not
// (as in 1.2).
func TestJT2b_DeclaredVerifyIsMetByItsWords(t *testing.T) {
	g := jtGate(t, "prefix", []string{"mvn", "verify"})
	jtBinds(t, "mvn verify", &g, true, "mvn verify")
	jtBinds(t, "mvn verify", &g, false, "mvn verify -q", "mvn clean verify")
}

// TestJT2c_DeclaredGradleBuildIsNotMetByTest: a declared gradle build is read
// whole too, so ./gradlew test does not bind it, and its own words do.
func TestJT2c_DeclaredGradleBuildIsNotMetByTest(t *testing.T) {
	g := jtGate(t, "prefix", []string{"gradle", "build"})
	jtBinds(t, "gradle build", &g, false, "./gradlew test", "gradle test")
	jtBinds(t, "gradle build", &g, true, "gradle build")
}

// TestJT2d_InferredTestIsMetByCleanInstall: the inferred gate keeps its test
// row's key, so mvn clean install, read whole as that row, binds it.
func TestJT2d_InferredTestIsMetByCleanInstall(t *testing.T) {
	g, name, ok := inferredGate(&InferredGate{Argv: []string{"mvn", "test"}}, dgKey, "/repo")
	if !ok || name != "mvn test" {
		t.Fatalf("inferredGate(mvn test) = %q, %v; want mvn test, true", name, ok)
	}
	jtBinds(t, "inferred mvn test", &g, true, "mvn clean install", "mvn verify", "mvn test")
}

// TestJT2e_DeclaredTestIsMetByCleanVerify: a declared mvn test, found at its
// front, keys its runner's row, so mvn clean verify binds it.
func TestJT2e_DeclaredTestIsMetByCleanVerify(t *testing.T) {
	g := jtGate(t, "prefix", []string{"mvn", "test"})
	if len(g.runners) != 1 {
		t.Errorf("mvn test: runners %d, want 1", len(g.runners))
	}
	jtBinds(t, "mvn test", &g, true, "mvn clean verify", "mvn test -q", "mvn verify")
}

// TestJT2f_AnAliasIsJudgedOnItsOwnLine: an alias found at its front keys its
// runner under an argv read whole, and an alias read whole keys none under an
// argv found at its front.
func TestJT2f_AnAliasIsJudgedOnItsOwnLine(t *testing.T) {
	g := jtGate(t, "prefix", []string{"mvn", "verify"}, []string{"mvn", "test"})
	jtBinds(t, "mvn verify, alias mvn test", &g, true, "mvn test -q", "mvn clean install")
	h := jtGate(t, "prefix", []string{"mvn", "test"}, []string{"gradle", "build"})
	jtBinds(t, "mvn test, alias gradle build", &h, false, "./gradlew test", "gradle test")
	jtBinds(t, "mvn test, alias gradle build", &h, true, "gradle build")
}

// TestJT2g_MatchExactIsUnchanged: a gate matched exactly holds its whole
// line's digest and nothing else, read whole or not, and binds only that line.
func TestJT2g_MatchExactIsUnchanged(t *testing.T) {
	g := jtGate(t, "exact", []string{"mvn", "verify"})
	if len(g.runners) != 0 || len(g.words) != 0 || len(g.lines) != 1 {
		t.Errorf("exact mvn verify: runners %d, words %d, lines %d; want 0, 0 and 1", len(g.runners), len(g.words), len(g.lines))
	}
	jtBinds(t, "exact mvn verify", &g, true, "mvn verify")
	jtBinds(t, "exact mvn verify", &g, false, "mvn verify -q", "mvn test")
	h := jtGate(t, "exact", []string{"mvn", "test"})
	jtBinds(t, "exact mvn test", &h, true, "mvn test")
	jtBinds(t, "exact mvn test", &h, false, "mvn test -q", "mvn clean verify")
}

// TestJT2h_AWrapperReadByMavensRowBindsOnlyAGateFoundAtItsFront: Maven's row
// reads a wrapper's output, so a gate's program word decides which gate such
// a read binds (readBy). A declared mvn test, found at its front, names the
// row's word, as does ./mvnw test through the row's alias; a declared mvn
// verify, read whole, names none, so a wrapper whose output Maven's row read
// binds the first two and never the third, as no run of mvn test binds it
// (TestJT2a_). Break: name the program of a line read whole.
func TestJT2h_AWrapperReadByMavensRowBindsOnlyAGateFoundAtItsFront(t *testing.T) {
	read := func(g *declaredGate) *lineRun {
		return &lineRun{gateRun: gateRun{Seq: 4, Location: g.location, Outcome: store.ExecOK,
			Output: &store.GateOutput{Kind: outSummaryPass, Parser: "mvn"}}, wrapper: true}
	}
	front := jtGate(t, "prefix", []string{"mvn", "test"})
	wrapped := jtGate(t, "prefix", []string{"./mvnw", "test"})
	whole := jtGate(t, "prefix", []string{"mvn", "verify"})
	for _, c := range []struct {
		name string
		gate *declaredGate
		want string
	}{
		{"mvn test", &front, "mvn"},
		{"./mvnw test", &wrapped, "mvn"},
		{"mvn verify", &whole, ""},
	} {
		if c.gate.program != c.want {
			t.Errorf("%s: program %q, want %q", c.name, c.gate.program, c.want)
		}
		if got := c.gate.readBy(read(c.gate)); got != (c.want != "") {
			t.Errorf("%s: a wrapper's output Maven's row read binds = %v, want %v", c.name, got, c.want != "")
		}
	}
}

// TestJT2i_AWrapperReadByGradlesRowBindsOnlyAGateFoundAtItsFront: Gradle's row
// reads a wrapper's output as Maven's does (TestJT2h_). A declared gradle test,
// found at its front, names the row's word, as does ./gradlew test through the
// row's alias; a declared gradle build, read whole, names none, so a wrapper
// whose output Gradle's row read binds the first two and never the third.
// Break: name the program of a line read whole.
func TestJT2i_AWrapperReadByGradlesRowBindsOnlyAGateFoundAtItsFront(t *testing.T) {
	read := func(g *declaredGate) *lineRun {
		return &lineRun{gateRun: gateRun{Seq: 4, Location: g.location, Outcome: store.ExecOK,
			Output: &store.GateOutput{Kind: outSummaryPass, Parser: "gradle"}}, wrapper: true}
	}
	front := jtGate(t, "prefix", []string{"gradle", "test"})
	wrapped := jtGate(t, "prefix", []string{"./gradlew", "test"})
	whole := jtGate(t, "prefix", []string{"gradle", "build"})
	for _, c := range []struct {
		name string
		gate *declaredGate
		want string
	}{
		{"gradle test", &front, "gradle"},
		{"./gradlew test", &wrapped, "gradle"},
		{"gradle build", &whole, ""},
	} {
		if c.gate.program != c.want {
			t.Errorf("%s: program %q, want %q", c.name, c.gate.program, c.want)
		}
		if got := c.gate.readBy(read(c.gate)); got != (c.want != "") {
			t.Errorf("%s: a wrapper's output Gradle's row read binds = %v, want %v", c.name, got, c.want != "")
		}
	}
}
