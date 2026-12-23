package main

import (
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/learn"
)

// leaveRows is the records of one repository that say to leave paths
// unchanged (knowledge.LeaveUnchanged), each under the id a brief's line
// holds it by (knowledge.NodeID), with the repository's root in each form
// a written path may hold it in: as the index was found, and with its
// links resolved where that differs (a session's cwd is often the resolved
// one, /private/tmp for /tmp).
type leaveRows struct {
	roots []string
	byID  map[string]knowledge.Leave
}

// errNoIndexToLabelBy is readLeaveRows where no index is at or above the
// directory: a graph line was given from an index, so its records' rows
// are that repository's, and this directory is in none.
var errNoIndexToLabelBy = errors.New("no " + graph.GraphFile + " at or above the working directory")

// readLeaveRows reads them for the repository whose index is at or above
// dir: the index's header names the repository its rows' targets are read
// against, as the index itself read them (knowledge.Records), and the rows
// are the ones under its .rashomon/knowledge. An error is a repository
// whose rows cannot say which way a record is followed; the caller then
// labels no graph record, since learn.Judge without the row would read a
// record to leave unchanged as one to change, and an obeyed one as refuted.
func readLeaveRows(dir string) (leaveRows, error) {
	root := graph.FindIndex(dir)
	if root == "" {
		return leaveRows{}, errNoIndexToLabelBy
	}
	_, h, err := graph.LoadFile(root)
	if err != nil {
		return leaveRows{}, err
	}
	rows, err := knowledge.ReadDir(root)
	if err != nil {
		return leaveRows{}, err
	}
	out := leaveRows{roots: []string{root}, byID: map[string]knowledge.Leave{}}
	if real, err := filepath.EvalSymlinks(root); err == nil && real != root {
		out.roots = append(out.roots, real)
	}
	for _, r := range rows {
		if l, ok := knowledge.LeaveUnchanged(r, h.Repo); ok {
			out.byID[string(knowledge.NodeID(r.Kind, r.ID))] = l
		}
	}
	return out, nil
}

// workingLeaveRows is readLeaveRows on the working directory, read at the
// first session that has a graph record to label and once for the command:
// a sweep labels many sessions of one repository.
func workingLeaveRows() func() (leaveRows, error) {
	return sync.OnceValues(func() (leaveRows, error) {
		cwd, err := os.Getwd()
		if err != nil {
			return leaveRows{}, err
		}
		return readLeaveRows(cwd)
	})
}

// mark is g with what its row says to leave unchanged, where the row of
// g's id says so; a record with no such row is g as it is, one to change.
func (lr leaveRows) mark(g learn.Given) learn.Given {
	if l, ok := lr.byID[g.ID]; ok {
		g.Leave, g.Patterns, g.Units = true, l.Patterns, l.Units
	}
	return g
}

// underRoot is the absolute path p relative to the first of roots it is
// under, with forward slashes: the form a row's pattern is matched on.
func underRoot(roots []string, p string) (string, bool) {
	for _, root := range roots {
		if rel, err := filepath.Rel(root, p); err == nil && filepath.IsLocal(rel) {
			return filepath.ToSlash(rel), true
		}
	}
	return "", false
}
