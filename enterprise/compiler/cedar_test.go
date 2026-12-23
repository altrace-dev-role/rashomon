package compiler

import (
	"strings"
	"testing"
)

const scope = `(principal, action, resource)`

func TestValidCedarAcceptsThePoliciesWeWriteAndTheirRelatives(t *testing.T) {
	for name, policy := range map[string]string{
		"the compiler's own": Cedar(protected("gen/client", "api/x.pb.go")),
		"two policies":       "permit" + scope + ";\nforbid" + scope + ";",
		"annotation, unless": `@id("a") permit` + scope + ` unless { context.ok && !(resource has path) };`,
		"full scope": `forbid(principal in Org::Team::"a b", action in [Action::"x", Action::"y"], resource is File in Dir::"/")
			when { resource.size > 10 || ["a", "b"].contains(resource.name) } when { if context.ci then true else -1 < 0 };`,
		"escapes and comments": "// ;{(\nforbid" + scope + " when { resource.path like \"a\\\"b\\\\*\\*\" }; // }",
	} {
		if err := ValidCedar(policy); err != nil {
			t.Errorf("%s: %v\n%s", name, err, policy)
		}
	}
}

func TestValidCedarRefusesWhatDoesNotParse(t *testing.T) {
	for name, policy := range map[string]string{
		"nothing":            "// only a comment",
		"no semicolon":       "forbid" + scope,
		"no such effect":     "deny" + scope + ";",
		"no parentheses":     "forbid principal, action, resource;",
		"scope out of order": "forbid(action, principal, resource);",
		"a scope missing":    "forbid(principal, action);",
		"open brace":         "forbid" + scope + " when { true ;",
		"empty condition":    "forbid" + scope + " when { };",
		"operator, no right": "forbid" + scope + " when { resource.path == || true };",
		"trailing operator":  "forbid" + scope + " when { true && };",
		"two values":         "forbid" + scope + ` when { resource.path "x" };`,
		"open string":        "forbid" + scope + ` when { resource.path == "x };`,
		"stray character":    "forbid" + scope + " when { # };",
		"text after the end": "forbid" + scope + "; and then",
		"unclosed list":      "forbid" + scope + ` when { ["a" };`,
		"is without a type":  "forbid(principal is, action, resource);",
		"deeply nested":      "forbid" + scope + " when { " + strings.Repeat("(", 100000) + " };",
	} {
		if err := ValidCedar(policy); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
