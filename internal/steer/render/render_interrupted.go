package render

// The interrupted form of regression-location: the gate's last run was a call
// that was interrupted, and its output kept a failing summary beside a line
// only the run itself prints (T88, ruling 157). The call's exit status says
// the stop and not the run, so the row names none, and it says the call was
// interrupted. Its bindings and rows live here so render.go stays inside Law
// 10; templates copies this table in beside templatesWrapped.

import (
	"reflect"

	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// RegressionLocationInterruptedBinding is regression-location's slots for a
// red read from the output of a call that was interrupted: the output form's
// slots, in a row that says the call was interrupted, and no exit slot.
type RegressionLocationInterruptedBinding struct {
	Gate    slot.Gate     `slot:"gate"`
	Minutes slot.Minutes  `slot:"minutes"`
	Paths   slot.PathList `slot:"paths"`
}

// RegressionLocationInterruptedDegradedBinding is the interrupted form's
// no-paths row.
type RegressionLocationInterruptedDegradedBinding struct {
	Gate    slot.Gate    `slot:"gate"`
	Minutes slot.Minutes `slot:"minutes"`
	Count   slot.Count   `slot:"count"`
}

// templatesInterrupted is the interrupted rows of the table templates returns.
func templatesInterrupted() map[templateKey]template {
	return map[templateKey]template{
		{pattern.RegressionLocation, reflect.TypeOf(RegressionLocationInterruptedBinding{})}: {
			id: "regression-location-interrupted/v2",
			format: "rashomon record: the check {gate} passed earlier in this session ({minutes} min ago) and its output reports a failure on this run, which was interrupted. " +
				"Files written between the two runs: {paths}.",
		},
		{pattern.RegressionLocation, reflect.TypeOf(RegressionLocationInterruptedDegradedBinding{})}: {
			id: "regression-location-interrupted-degraded/v2",
			format: "rashomon record: the check {gate} passed earlier in this session ({minutes} min ago) and its output reports a failure on this run, which was interrupted. " +
				"{count} file writes were recorded between the two runs.",
		},
	}
}
