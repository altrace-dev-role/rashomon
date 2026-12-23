package render

import (
	"reflect"

	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// subtask-gate's rows for the two commands that hand work on: opening a pull
// request and pushing. Each states what the record holds just before the
// command runs: a command that failed with no passing run since, named by its
// script or its program, or a required gate that is not green. None refuses the
// command.

// SubtaskGatePRScriptBinding is a failed script before a pull request command.
type SubtaskGatePRScriptBinding struct {
	Script slot.Path  `slot:"script"`
	Count  slot.Count `slot:"count"`
}

// SubtaskGatePRProgramBinding is a failed program before a pull request
// command.
type SubtaskGatePRProgramBinding struct {
	Program slot.Program `slot:"program"`
	Count   slot.Count   `slot:"count"`
}

// SubtaskGatePRGateBinding is a required gate that is not green before a pull
// request command.
type SubtaskGatePRGateBinding struct {
	Gate slot.Gate `slot:"gate"`
}

// SubtaskGatePushScriptBinding is a failed script before a push.
type SubtaskGatePushScriptBinding struct {
	Script slot.Path  `slot:"script"`
	Count  slot.Count `slot:"count"`
}

// SubtaskGatePushProgramBinding is a failed program before a push.
type SubtaskGatePushProgramBinding struct {
	Program slot.Program `slot:"program"`
	Count   slot.Count   `slot:"count"`
}

// SubtaskGatePushGateBinding is a required gate that is not green before a
// push.
type SubtaskGatePushGateBinding struct {
	Gate slot.Gate `slot:"gate"`
}

// templatesSubtask is subtask-gate's rows of the table templates returns.
func templatesSubtask() map[templateKey]template {
	const (
		pr     = "rashomon record: before this pull request command, "
		push   = "rashomon record: before this push command, "
		failed = " failed {count} times in this session with no passing run recorded."
		gate   = "gate {gate} is failing or unverified after the last edit."
	)
	return map[templateKey]template{
		{pattern.SubtaskGate, reflect.TypeOf(SubtaskGatePRScriptBinding{})}: {
			id: "subtask-gate-pr-script/v1", format: pr + "{script}" + failed,
		},
		{pattern.SubtaskGate, reflect.TypeOf(SubtaskGatePRProgramBinding{})}: {
			id: "subtask-gate-pr-program/v1", format: pr + "{program}" + failed,
		},
		{pattern.SubtaskGate, reflect.TypeOf(SubtaskGatePRGateBinding{})}: {
			id: "subtask-gate-pr-gate/v1", format: pr + gate,
		},
		{pattern.SubtaskGate, reflect.TypeOf(SubtaskGatePushScriptBinding{})}: {
			id: "subtask-gate-push-script/v1", format: push + "{script}" + failed,
		},
		{pattern.SubtaskGate, reflect.TypeOf(SubtaskGatePushProgramBinding{})}: {
			id: "subtask-gate-push-program/v1", format: push + "{program}" + failed,
		},
		{pattern.SubtaskGate, reflect.TypeOf(SubtaskGatePushGateBinding{})}: {
			id: "subtask-gate-push-gate/v1", format: push + gate,
		},
	}
}
