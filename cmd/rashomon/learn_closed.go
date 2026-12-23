package main

import (
	"bytes"
	"fmt"
	"io"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// closedSweep counts what `rashomon learn label --closed` did with the
// sessions it looked at.
type closedSweep struct {
	labeled, before, none, open, unread int
}

// labelClosed is `rashomon learn label --closed`: label SESSION for every
// closed session of this project that a lesson's line is in, so nobody
// pastes session ids one by one. project is the working directory's key, the
// one a steer line names (steer.Line.Project): the store holds the sessions
// of every project, and a mined lesson has one id in two projects that made
// the same mistake, so a session of another project is passed over.
//
// A session still open is left and counted (learn.SessionClosed, as the
// pair writer reads it): a record's label is written once, and one written
// while the agent works would stand on half a session. A session whose rows
// the ledger holds already is counted and not printed. One that has none
// and gets none is printed with why. It runs at a terminal, as label
// SESSION does; no hook path opens the ledger (RES-5).
func labelClosed(l *learn.Ledger, st *store.Store, project string, now time.Time, stdout io.Writer) error {
	names, err := st.Runs()
	if err != nil {
		return err
	}
	var c closedSweep
	for _, name := range names {
		if err := c.session(l, st, project, name, now, stdout); err != nil {
			return err
		}
	}
	if c.unread > 0 {
		fmt.Fprintf(stdout, "%d session(s) could not be read\n", c.unread)
	}
	_, err = fmt.Fprintf(stdout, "closed sessions of this project: %d labeled, %d labeled before, %d with no row written; %d still open, left for a later run\n",
		c.labeled, c.before, c.none, c.open)
	return err
}

// session is the sweep's step for one run directory.
func (c *closedSweep) session(l *learn.Ledger, st *store.Store, project, name string, now time.Time, stdout io.Writer) error {
	// A run directory's name reads its own steer log: segment keeps a name
	// that is one path element as it is.
	lines, _, err := st.ReadSteer(name)
	if err != nil {
		c.unread++
		_, err = fmt.Fprintf(stdout, "run %s: not read: %v\n", name, err)
		return err
	}
	mine := learn.OfProject(lines, project)
	given := learn.GivenGraph(mine)
	if len(given) == 0 && len(learn.ShownAt(mine)) == 0 {
		return nil
	}
	run, err := st.ReadRunDir(name)
	if err != nil {
		c.unread++
		_, err = fmt.Fprintf(stdout, "run %s: not read: %v\n", name, err)
		return err
	}
	id := run.SessionID()
	// A transcript that is gone leaves the record to say when the session
	// last acted; labelPairs then names the transcript as why it wrote none.
	steps, _ := pairSteps(run) //nolint:errcheck // see above
	if !pairClosed(run, steps, now) {
		c.open++
		return nil
	}
	had := sessionHasRow(l, id, given)
	var out bytes.Buffer
	wrote := 0
	if len(given) > 0 {
		if wrote, err = labelSession(l, st, workingLeaveRows(), id, now, &out); err != nil {
			return err
		}
	}
	pairs, err := labelPairs(l, st, id, now, &out)
	if err != nil {
		return err
	}
	switch {
	case wrote+pairs > 0:
		c.labeled++
	case had:
		c.before++
		return nil
	default:
		c.none++
	}
	_, err = fmt.Fprintf(stdout, "session %s:\n%s", id, out.Bytes())
	return err
}

// sessionHasRow reports whether the ledger holds a row of the session: a
// label of one of its graph records, or a row of one of its pairs.
func sessionHasRow(l *learn.Ledger, session string, given []learn.Given) bool {
	for _, g := range given {
		if l.Labeled(learn.FoldID(g.ID), session) {
			return true
		}
	}
	for _, r := range l.LabelRows() {
		if r.SessionID == session {
			return true
		}
	}
	return false
}
