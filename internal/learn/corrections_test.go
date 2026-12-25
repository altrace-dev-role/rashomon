package learn

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// said is what the person typed when they corrected the agent: no part of it
// may be printed or drafted.
const said = "stop pushing to the zanzibar branch"

var (
	pushes = episode.ActSig{Class: trace.ActExec, Program: "git", Verb: "push"}
	edits  = episode.ActSig{Class: trace.ActEdit}
)

// corrected is the kept row of one correction, as the miner makes it.
func corrected(session string, day int, act episode.ActSig, dir, detail string) episodeRow {
	return newEpisodeRow(session, episode.Episode{
		Key: episode.Key{V: 1, Kind: episode.Correction, Act: act, Scope: episode.Scope{Dir: dir}, Detail: detail},
		At:  t0.AddDate(0, 0, day), Template: said})
}

// repeated is one correction of the act in each of three sessions, the last
// of them two days after the first.
func repeated(act episode.ActSig, dir, detail string) []episodeRow {
	return []episodeRow{corrected("s1", 0, act, dir, detail), corrected("s2", 0, act, dir, detail), corrected("s3", 2, act, dir, detail)}
}

// printedCorrections is every form ps is printed in.
func printedCorrections(t *testing.T, ps []CorrectionProposal) string {
	t.Helper()
	var b bytes.Buffer
	for _, draft := range []bool{false, true} {
		if err := FormatCorrections(&b, ps, draft); err != nil {
			t.Fatal(err)
		}
	}
	if err := json.NewEncoder(&b).Encode(ps); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// TestLRN23_CorrectionsStoreNoPromptText: an act corrected in three sessions
// on two days drafts a rule on its command or its folder, one short of either
// count drafts none, a call a rule refused is not counted, and no form
// printed holds a word the person typed or a command word that may not print.
func TestLRN23_CorrectionsStoreNoPromptText(t *testing.T) {
	for _, c := range []struct {
		name, kind, on string
		rows           []episodeRow
	}{
		{"a command", "forbid_command", "git push", repeated(pushes, "", "reject")},
		{"a command in three folders", "forbid_command", "git push", []episodeRow{
			corrected("s1", 0, pushes, "a", "interrupt"), corrected("s2", 0, pushes, "b", "interrupt"), corrected("s3", 2, pushes, "", "interrupt")}},
		{"a folder", "protect_path", "db/schema/**", repeated(edits, "db/schema", "interrupt")},
		{"two sessions", "", "", repeated(pushes, "", "reject")[1:]},
		{"one day", "", "", []episodeRow{
			corrected("s1", 0, pushes, "", "reject"), corrected("s2", 0, pushes, "", "reject"), corrected("s3", 0, pushes, "", "reject")}},
		{"the whole repository", "", "", repeated(edits, "", "reject")},
		{"a folder that reads as a pattern", "", "", repeated(edits, "app/[id]", "reject")},
		{"a folder with a control character", "", "", repeated(edits, "app/\x1b[31m", "reject")},
		{"a word that may not print", "", "", repeated(episode.ActSig{Class: trace.ActExec, Program: "zanzibar"}, "", "reject")},
	} {
		t.Run(c.name, func(t *testing.T) {
			ps := SummarizeCorrections(c.rows)
			if len(ps) != 1 || ps[0].Episodes != len(c.rows) {
				t.Fatalf("proposals %+v, want one of %d episodes", ps, len(c.rows))
			}
			kind, on := "", ""
			if r := ps[0].DraftRule; r != nil {
				kind, on = r.Kind, strings.Join(r.Paths, " ")
				if r.Command != nil {
					on = strings.Join(r.Command.Argv, " ")
				}
			}
			if kind != c.kind || on != c.on {
				t.Errorf("drafted %q on %q, want %q on %q", kind, on, c.kind, c.on)
			}
			out := printedCorrections(t, ps)
			for _, w := range append(strings.Fields(said)[1:], "\x1b") {
				if len(w) > 3 && strings.Contains(out, w) || w == "\x1b" && strings.Contains(out, w) {
					t.Errorf("%q is printed:\n%s", w, out)
				}
			}
		})
	}
	if ps := SummarizeCorrections(repeated(pushes, "", "block")); len(ps) != 0 {
		t.Errorf("a call a rule refused is proposed: %+v", ps)
	}
	if ps := SummarizeCorrections([]episodeRow{newEpisodeRow("s1", episode.Episode{Key: episode.Key{Kind: episode.RetryLoop}})}); len(ps) != 0 {
		t.Errorf("a retry loop is a correction: %+v", ps)
	}

	var b bytes.Buffer
	both := append(repeated(pushes, "", "reject"), repeated(edits, "db/schema", "reject")...)
	if err := FormatCorrections(&b, SummarizeCorrections(both), true); err != nil {
		t.Fatal(err)
	}
	if f, _, err := spec.Parse(b.Bytes()); err != nil || len(f.Rules) != 2 {
		t.Errorf("the drafts read as %+v, %v; want two rules", f, err)
	}
}

// TestLRN24_CorrectionsNeverReachModelOrPack: the proposals are read from a
// ledger opened to read, change no file of the store, active.json and
// lessons.json among them, and their drafts are no file learn import takes.
func TestLRN24_CorrectionsNeverReachModelOrPack(t *testing.T) {
	root := t.TempDir()
	l := open(t, root, t0)
	importText(t, l, twoLessons)
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	for _, r := range repeated(pushes, "", "reject") {
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if err := AppendRow(root, project, FileEpisodes, b); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshotTree(t, root)

	ro, err := OpenReadOnly(root, project)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := Corrections(ro)
	if err != nil || len(ps) != 1 || ps[0].DraftRule == nil {
		t.Fatalf("proposals %+v, %v; want one with a draft", ps, err)
	}
	var b bytes.Buffer
	if err := FormatCorrections(&b, ps, true); err != nil {
		t.Fatal(err)
	}
	if after := snapshotTree(t, root); after != before {
		t.Errorf("the store changed:\n%s\nwas:\n%s", after, before)
	}
	if strings.Contains(before, ps[0].DraftRule.ID) {
		t.Error("the draft is in the store")
	}
	if knowledge.IsTeamPack(b.Bytes()) {
		t.Error("the drafts read as a team pack")
	}
	if added, _, err := open(t, root, t1).Import(&b, t1, ""); added != 0 {
		t.Errorf("learn import took %d of the drafts, %v", added, err)
	}
}
