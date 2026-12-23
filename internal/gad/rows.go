package gad

import "strings"

// RuleRow is the row id of a declared rule, given the rule's own id or the
// form the spec merges it under ("spec:<id>").
func RuleRow(id string) string { return "rule:" + strings.TrimPrefix(id, "spec:") }

// GateRow is the row id of a gate, given either of the same two forms.
func GateRow(id string) string { return "gate:" + strings.TrimPrefix(id, "spec:") }
