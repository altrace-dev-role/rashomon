package gateinfer

import "testing"

// TestGI1_AMakefileVariableIsNoTarget: `test := ...` and `test ?= ...` set a
// variable named test, as POSIX's `test ::= x` and GNU's `test :::= x` do;
// only a rule line declares the target, a double-colon rule among them, and a
// recipe line (tab-led) is no rule. The decoys fall to go.mod. Break: read any
// "test" before a colon as the target.
func TestGI1_AMakefileVariableIsNoTarget(t *testing.T) {
	for _, mk := range []string{"test := go test ./...\n", "test ?= x\n", "all:\n\ttest: x\n", "test ::= x\n", "test::= x\n", "test :::= x\n"} {
		got, ok := Infer(project(t, map[string]string{"Makefile": mk, "go.mod": goMod}))
		if !ok || got.From != "go.mod" {
			t.Errorf("Makefile %q: Infer = %+v, %v; want go.mod's command", mk, got, ok)
		}
	}
	for _, mk := range []string{"test: build\n\tgo test ./...\n", "test:: build\n\tgo test ./...\n", "test::\n\tgo test ./...\n"} {
		if got, ok := Infer(project(t, map[string]string{"Makefile": mk})); !ok || got.From != "Makefile" {
			t.Errorf("control, a test rule %q: Infer = %+v, %v; want make test", mk, got, ok)
		}
	}
}
