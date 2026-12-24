package lang

import "testing"

// TestGenericProgram: every interpreter of the switch, by its name or a path
// to it, and none of the tools that name their own work.
func TestGenericProgram(t *testing.T) {
	for _, p := range []string{"python", "python3", "node", "bash", "sh", "zsh", "ruby", "perl", "php", "deno", "bun",
		"Rscript", "pwsh", "/usr/bin/python3"} {
		if !GenericProgram(p) {
			t.Errorf("GenericProgram(%q) = false, want an interpreter", p)
		}
	}
	for _, p := range []string{"go", "npm", "pytest", "make", "", "bash.txt"} {
		if GenericProgram(p) {
			t.Errorf("GenericProgram(%q) = true, want none", p)
		}
	}
}
