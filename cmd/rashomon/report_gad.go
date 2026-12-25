package main

import (
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/gad/join"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/recap"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/readers"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// gadRev is the revision of every row of the report's G: the spec, the
// knowledge rows and the lessons are read as they stand when it is made.
const gadRev = "the report's time"

// gadOf reads one session's G, A and D and judges them: the rules, gates and
// rows the project holds now (G), the session's steer lines (A), and each
// rule's verdict, gate's state and conflict at r's Stop (D), the replay the
// autosteer block reads, so the two cannot disagree on a gate. The claims are
// the checkpoint's, since the replay reads no message; final is what the report
// holds of the session's last one, which gives a claim its words back. nil when
// the records did not read. It writes nothing.
func gadOf(st *store.Store, sessionID, final string, r stopReplay) *gad.Report {
	run := r.Run
	root := r.View.Snap.ProjectRoot
	stop := r.View.Snap.Point.Seq
	repo := ""
	if at := graph.FindIndex(root); root != "" && at != "" {
		repo, _ = baseline.RepoID(at)
	}
	g := join.NewGraph(repo, gadRev)
	g.AddSpec(r.Spec)
	trust := func() *hook.KnowBindings { b, _ := hook.ReadKnowBindings(st.Root()); return b }
	if n, _, ok := planIndex(root, trust); ok {
		g.AddRows(n.Rows)
	}
	cuts, read := cutsOf(run)
	s := g.Record(run, root, r.View.Snap.SpecVerdicts, cuts)
	l, err := learn.OpenReadOnly(st.Root(), learn.ProjectDir(st.Root(), root))
	if err == nil {
		g.AddLessons(l.Lessons(), s.SeqAt)
	}
	saw := g.Rules(r.View.Snap.SpecVerdicts, stop)
	saw = append(saw, g.Gates(r.View.Snap.Gates, stop)...)
	saw = append(saw, g.Conflicts(conflictsSeen(run, stop), stop)...)
	var claims []verify.ClaimVerdict
	if r.Checkpoint != nil {
		claims = r.Checkpoint.Claims
	}
	saw = append(saw, g.Claims(claims, stop)...)
	lines, _, _ := st.ReadSteer(sessionID)
	told := g.Told(lines, st.Key(), nil)
	known := g.Known() // after Gates, Conflicts and Claims, which add the rows only they name
	said := saidOf(claims, final, st.Key())
	for i := range known {
		known[i].Source = strings.Replace(known[i].Source, root+string(filepath.Separator), "", 1)
		if known[i].Kind == "claim" {
			known[i].Claim = said[known[i].ID]
		}
	}
	// A file that did not read shows no cut, which is not that there was none
	// (cutsOf): the losses are then not known, and Judge holds no break against
	// a line a cut may have taken.
	rep := gad.Judge([]gad.Session{{ID: sessionID, Repo: repo, Rev: gadRev, Known: known, Told: told.Told,
		Losses: s.Losses, LossesUnknown: !read, Acts: s.Acts, ActsCut: s.Short, Saw: saw}}, gad.Options{})
	rep.LedgerUnchecked = err != nil || l.Quarantined
	return &rep
}

// saidOf is the sentence of final each unbacked claim's quote is of, by the
// claim's row. The record keeps the quote's digest alone, so a sentence is
// found by digesting final's again; one past the report's cut has none.
func saidOf(claims []verify.ClaimVerdict, final string, key []byte) map[string]string {
	said := map[string]string{}
	for _, c := range claims {
		row := join.ClaimRow(c.Class)
		if _, ok := said[row]; ok || !recap.ClaimUnbacked(c) {
			continue
		}
		if s, ok := verify.MatchQuote(final, key, c.QuoteHMAC); ok {
			said[row] = s
		}
	}
	return said
}

// cutsOf is the compactions the session's own file shows, and whether that
// file read. The file is the main agent's: the first a call outside a
// subagent named. read is false where it names one that does not open (it
// was deleted or moved, or is no regular file) or does not read to its end:
// no cut is then known, which is not that the context was never cut, and the
// caller says so (gad.Session.LossesUnknown). It is true with no cut where
// the file read and its agent marks none, and where no call named a file,
// which leaves nothing that failed to read.
func cutsOf(run *store.Run) (cuts []trace.Compaction, read bool) {
	for _, d := range run.Declarations {
		if d.AgentID != nil || d.TranscriptPath == "" {
			continue
		}
		f, err := regfile.Open(d.TranscriptPath)
		if err != nil {
			return nil, false
		}
		cuts, err = readers.Compactions(f)
		_ = f.Close()
		if err != nil {
			return nil, false
		}
		for _, c := range cuts {
			if c.At.IsZero() {
				return cuts, false
			}
		}
		return cuts, true
	}
	return nil, true
}
