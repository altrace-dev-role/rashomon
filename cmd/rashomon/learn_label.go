package main

import (
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/intent"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// labelSession is `rashomon learn label SESSION` (card LABEL-WRITER1, the
// graph lines): for each knowledge record the session's graph brief
// delivered (learn.GivenGraph), one label row judged on the session's
// writes after the record was given (learn.Judge): the declarations' file
// paths, each with its seq and taken relative to its call's cwd, the form
// the brief names a path in, as the path and as its keyed digest
// (intent.PathDigest under the store key), whichever form the line holds.
// A session already labeled for a record is left as it is, so the verb is
// run as often as one likes. It runs at a terminal after the session, as
// approve does; no hook path opens the ledger (RES-5, learn's package
// comment).
//
// Which way a record is followed is its row's to say (leave, the
// repository's rows that say to leave paths unchanged): such a record is
// judged on what the session left, so a session that obeyed it is not
// refuted for writing elsewhere. Where the rows cannot be read no graph
// record is labeled and the line says why; the next run labels them. It
// returns how many rows it wrote, which the sweep counts (labelClosed).
func labelSession(l *learn.Ledger, st *store.Store, leave func() (leaveRows, error), sessionID string, now time.Time, stdout io.Writer) (wrote int, err error) {
	lines, _, err := st.ReadSteer(sessionID)
	if err != nil {
		return 0, err
	}
	run, err := st.ReadRun(sessionID)
	if err != nil {
		return 0, err
	}
	given := learn.GivenGraph(lines)
	if len(given) == 0 {
		_, err = fmt.Fprintf(stdout, "session %s: no graph line delivered a lesson or decision; nothing to label\n", sessionID)
		return 0, err
	}
	lr, err := leave()
	if err != nil {
		_, err = fmt.Fprintf(stdout, "session %s: no graph record labeled: %v; a record's row says whether following it is changing a path or leaving it\n", sessionID, err)
		return 0, err
	}
	written := writtenPaths(st.Key(), lr.roots, run.Declarations)
	for _, g := range given {
		g = lr.mark(g)
		id := learn.FoldID(g.ID)
		if l.Labeled(id, sessionID) {
			fmt.Fprintf(stdout, "%s: labeled by this session already\n", id)
			continue
		}
		label, basis := learn.Judge(g, written)
		row := learn.Label{LessonID: id, SessionID: sessionID, AtUnixMS: now.UnixMilli(), Label: label, Basis: basis}
		if err := l.AppendLabel(row); err != nil {
			fmt.Fprintf(stdout, "%s: not labeled: %v\n", id, err)
			continue
		}
		wrote++
		fmt.Fprintf(stdout, "%s: %s (%s); %d path(s) written after it was given, %d named by its lines\n", id, label, basis, written.After(g.AfterSeq), len(g.Paths))
	}
	return wrote, nil
}

// writtenPaths is the paths the session's file-tool writes name (verify's
// hashed rule: a non-Bash write that names its path), each relative to its
// call's cwd with forward slashes, as the brief names a path from the
// hook's cwd, keyed as the path and as its keyed digest, each with the seq
// of its last write, so learn.Judge counts only the writes after a record
// was given. A relative path as written is taken from that cwd first. A
// path under one of roots, the repository's root in the forms a path may
// hold it in, is also kept relative to it (learn.Written.Root). At record
// scope v4 the declaration withholds the path and nothing is written: no
// label, not a wrong one.
func writtenPaths(key []byte, roots []string, decls []store.Declaration) learn.Written {
	w := learn.Written{Keys: map[string]int64{}, Paths: map[string]int64{}, Root: map[string]int64{}}
	for i := range decls {
		d := &decls[i]
		if d.ToolName == "Bash" || d.Shape.VerbClass != shape.VerbWrite || d.FilePath == nil || d.CWD == nil {
			continue
		}
		p := *d.FilePath
		if !filepath.IsAbs(p) {
			p = filepath.Join(*d.CWD, p)
		}
		rel, err := filepath.Rel(*d.CWD, p)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		for _, k := range [...]string{rel, intent.PathDigest(key, rel)} {
			w.Keys[k] = max(w.Keys[k], d.Seq)
		}
		w.Paths[rel] = max(w.Paths[rel], d.Seq)
		if under, ok := underRoot(roots, p); ok {
			w.Root[under] = max(w.Root[under], d.Seq)
		}
	}
	return w
}
