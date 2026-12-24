package main

import (
	"errors"
	"fmt"

	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// checkReportPoint validates --point for `rashomon report --ledger` and maps
// the CLI spelling to verify's point kind. An empty point defaults to Stop so
// existing `report --ledger` calls stay byte-identical.
func checkReportPoint(ledger bool, point string) (string, error) {
	if point == "" {
		return verify.PointStop, nil
	}
	if !ledger {
		return "", errors.New("--point needs --ledger")
	}
	switch point {
	case "stop":
		return verify.PointStop, nil
	case "commit":
		return verify.PointCommit, nil
	case "push":
		return verify.PointPush, nil
	case "pr":
		return verify.PointPR, nil
	case "subtask":
		return verify.PointSubtask, nil
	default:
		return "", fmt.Errorf("--point takes stop, commit, push, pr or subtask, got %q", point)
	}
}

// windowForPoint returns the window over which pt's scoped rows were read;
// root is the project the rows were judged under (the snapshot's), so the
// boundary before a commit, a push or a pull request is the one the rows read
// (verify.LastBoundarySeqIn).
func windowForPoint(run *store.Run, promptID string, pt verify.Point, root string) verify.Window {
	switch pt.Kind {
	case verify.PointSubtask:
		return verify.SubtaskWindow(run, "", pt.Seq)
	case verify.PointCommit, verify.PointPush, verify.PointPR:
		return verify.CommitWindow(run, verify.LastBoundarySeqIn(run, pt.Kind, pt.Seq, root), pt.Seq)
	default:
		return verify.TurnWindow(run, promptID, pt.Seq)
	}
}
