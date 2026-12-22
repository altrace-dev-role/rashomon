package disclose

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/seed"
)

// learnKept is each item of LEARNING.md section 10 that a learn command keeps:
// the words the full screen names it by, its cap in the screen's words, and the
// inventory row that describes it, by Base and Pattern. A row with no pattern
// is kept in the session's record and has no file of its own.
var learnKept = []struct {
	item, name, cap, base, pattern string
}{
	{"episodes", "episodes.ndjson", "up to 16 MiB", learn.DirLearn, "*/" + learn.FileEpisodes},
	{"lessons", "lessons.json and active.json", "", learn.DirLearn, "*/" + learn.FileLessons},
	{"labels and the leakage flag", "labels.ndjson", "up to 16 MiB", learn.DirLearn, "*/" + learn.FileLabels},
	{"effects", "effects.json", "up to 1 MiB", learn.DirLearn, "*/" + learn.FileEffects},
	{"mining marks", "marks.json", "up to 256 KiB", learn.DirLearn, "*/" + learn.FileMarks},
	{"requests", "requests and responses", "up to 4 MiB each", learn.DirLearn, "*/" + learn.DirRequests + "/*.json"},
	{"responses", "requests and responses", "up to 4 MiB each", learn.DirLearn, "*/" + learn.DirResponses + "/*.json"},
	{"sources", "<root>/sources/<project>", "up to 64 MiB", learn.DirSources, "*/*"},
	{"the other hooks' covariate", "the count of hooks other than rashomon's", "", "", ""},
}

// TestLearn21_EveryKeptItemIsNamedOnTheScreenAndInTheInventory: each item the
// learning release keeps is named on the full screen with its cap, in the one
// paragraph that says where it is kept, that nothing is sent anywhere by
// rashomon, that each value is checked for a secret first and that purge
// removes it; and the inventory describes it, removed by purge, all but the
// text a person puts under sources/, which purge leaves (the 1.2 review of
// 12-21, finding F2).
func TestLearn21_EveryKeptItemIsNamedOnTheScreenAndInTheInventory(t *testing.T) {
	inv, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	var text string
	for _, p := range inv.Paragraphs {
		if p.Owner == OwnerLearn && p.Cite == CiteSection4 && strings.HasPrefix(p.Text, "WHAT `rashomon learn` KEEPS.") {
			text = p.Text
		}
	}
	if text == "" {
		t.Fatal("the lessons section has no paragraph on what `rashomon learn` keeps")
	}
	for _, say := range []string{"Only a `rashomon learn` command that you type does this", "checked for the shape of a secret", "rashomon sends none of it anywhere",
		"`rashomon purge` removes it", "<root>/learn/<project>", "yes or no", "never the words", "never its text", "cut at 8 KiB"} {
		if !strings.Contains(text, say) {
			t.Errorf("the paragraph does not say %q", say)
		}
	}
	for _, k := range learnKept {
		if !strings.Contains(text, k.name) || !strings.Contains(text, k.cap) {
			t.Errorf("%s: the paragraph does not name %q with %q", k.item, k.name, k.cap)
		}
		if k.pattern == "" {
			continue
		}
		found := false
		for _, r := range inv.Files {
			if r.Base != k.base || r.Pattern != k.pattern {
				continue
			}
			found = true
			want := "purge"
			wrong := !strings.Contains(r.RemovedBy, want) || strings.Contains(r.RemovedBy, "purge leaves")
			if k.base == learn.DirSources {
				want = "purge leaves it"
				wrong = !strings.Contains(r.RemovedBy, want)
			}
			if wrong || r.Owner != "learn" {
				t.Errorf("%s: its row is removed by %q, owner %q; want %q, learn", k.item, r.RemovedBy, r.Owner, want)
			}
			if k.cap != "" && !strings.Contains(r.Purpose, "at most "+strings.TrimPrefix(strings.TrimSuffix(k.cap, " each"), "up to ")) {
				t.Errorf("%s: its purpose %q does not say its cap %q", k.item, r.Purpose, k.cap)
			}
		}
		if !found {
			t.Errorf("%s: no inventory row for %s/%s", k.item, k.base, k.pattern)
		}
	}
	if !strings.Contains(text, "the count of hooks other than rashomon's for each event") || !strings.Contains(text, "a keyed digest of each one's command") {
		t.Error("the paragraph does not name the other hooks' count and the keyed digest of each command")
	}
}

// TestLearn21_TheNeverStoredLinesNameTheException: the one exception to what
// is never stored is said where each never-stored line says it: the full
// screen's and the short screen's.
func TestLearn21_TheNeverStoredLinesNameTheException(t *testing.T) {
	inv, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	var never, shortNever string
	for _, p := range inv.Paragraphs {
		switch {
		case strings.HasPrefix(p.Text, "Never stored:"):
			never = p.Text
		case p.Cite == CiteShort && strings.HasPrefix(p.Text, "NEVER STORED:"):
			shortNever = p.Text
		}
	}
	if !strings.Contains(never, "The one exception is what a `rashomon learn` command that you type keeps, named below, under LESSONS.") {
		t.Errorf("the full screen's never-stored paragraph does not name the exception: %q", never)
	}
	if !strings.Contains(shortNever, "Only `rashomon learn`, typed by you, keeps masked failures and fixes.") {
		t.Errorf("the short screen's never-stored line does not name the exception: %q", shortNever)
	}
}

// TestLearn21_ARecordOfScope20SeesTheLearningLines: a store whose highest
// screen on file is 20 is shown the block with exactly the lines of the
// learning release, then screen 22's two 1.2 wording gaps and its 1.0 one of
// audit's read and --keep, each within 80 columns and each once; one at 21 is shown the
// three gap lines alone. The
// plugin's notice is a notice, not a yes: the version a yes was given at is
// below this build's, so consent asks again (ScopeCoveredBy).
func TestLearn21_ARecordOfScope20SeesTheLearningLines(t *testing.T) {
	got := UpdateLines(20)
	want := []string{UpdateHeader, lineLearnReads, lineLearnKeeps, lineLearnModelStep, lineLearnSources, lineLearnHooks,
		lineSetupAtPrompt, lineReplayProjects, lineAuditKeep}
	if !slices.Equal(got, want) {
		t.Errorf("a store on screen 20 is shown\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, l := range got {
		if n := utf8.RuneCountInString(l); n > 80 {
			t.Errorf("%d columns: %q", n, l)
		}
	}
	if got, want := UpdateLines(21), []string{UpdateHeader, lineSetupAtPrompt, lineReplayProjects, lineAuditKeep}; !slices.Equal(got, want) {
		t.Errorf("a store on screen 21 is shown\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestGap22_TheLessonsParagraphNamesReplaysWiderRead (screen 22, a 1.2
// wording gap): `rashomon learn replay` (cmd/rashomon/learn_replay.go,
// replayRead) reads Claude Code's transcripts of every project on this
// machine, so the paragraph that says what a learn command reads says so
// beside "transcripts of this project". It also says that purge leaves the
// text a person puts under sources/, which the same paragraph names, and
// which purge lists as not written by rashomon (the 1.2 review, finding F2).
// `rashomon audit` is not a learn command and has its own paragraph
// (TestGap22_AuditHasAParagraphOfItsOwn). Break: the paragraph says only
// "transcripts of this project", or leaves a reader to take "`rashomon purge`
// removes it" for sources/ too.
func TestGap22_TheLessonsParagraphNamesReplaysWiderRead(t *testing.T) {
	inv, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range inv.Paragraphs {
		if p.Owner == OwnerLearn && p.Cite == CiteSection4 && strings.HasPrefix(p.Text, "WHAT `rashomon learn` KEEPS.") {
			for _, want := range []string{"(`rashomon learn replay` reads those of every project on this machine)",
				"wiki text you put there and writes none, and `rashomon purge` leaves that text in place"} {
				if !strings.Contains(p.Text, want) {
					t.Errorf("the lessons paragraph does not say %q:\n%s", want, p.Text)
				}
			}
			return
		}
	}
	t.Fatal("the lessons section has no paragraph on what `rashomon learn` keeps")
}

// TestGap22_AuditHasAParagraphOfItsOwn (screen 22, a 1.0 wording gap):
// `rashomon audit` (cmd/rashomon/audit.go, auditFold) reads, in memory,
// Claude Code's transcripts of every project for the last 14 days (auditDays)
// and prints a card of its own words (internal/seed/card.go); with --keep
// (auditKeep), refused in an agent session, it keeps in <root>/seed.json,
// within seed.KeptMaxBytes, the counts of the days before the install, for
// the machine and up to 100 projects (keptProjects) keyed by baseline.Key, a
// folder's path; the brief reads it back (historyFact), at a session's start
// on the channel only the person reads (printBrief, systemMessage) and when
// `rashomon brief` is typed (cmdBrief); and purge takes it
// (topFiles). Since 1.0 no paragraph said so. Section 4 says it in a
// paragraph of its own, after the paragraph on the approved lesson and
// before the scorecard's. Break: a clause dropped or changed, the cap moved
// in kept.go and not on the screen, or the paragraph moved.
func TestGap22_AuditHasAParagraphOfItsOwn(t *testing.T) {
	inv, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	ps := inv.Paragraphs
	for i, p := range ps {
		if !strings.HasPrefix(p.Text, "WHAT `rashomon audit` READS AND KEEPS.") {
			continue
		}
		if p.Owner != OwnerMeasure || p.Cite != CiteSection4 || i == 0 || i == len(ps)-1 ||
			!strings.HasPrefix(ps[i-1].Text, "An approved lesson is sent with a prompt") ||
			!strings.HasPrefix(ps[i+1].Text, "This build keeps no tally") {
			t.Fatalf("the audit paragraph is %s/%s at %d, not in section 4 between the approved lesson and the scorecard", p.Owner, p.Cite, i)
		}
		for _, want := range []string{
			"it reads, in memory, Claude Code's transcripts of every project on this machine for the last 14 days, or the days you give it,",
			"never a word of a transcript",
			"With --keep, which it refuses in an agent session, it reads as many days before rashomon was set up instead",
			"in <root>/" + seed.KeptFile + ", up to " + strconv.Itoa(seed.KeptMaxBytes>>10) + " KiB: for the machine and for up to 100 projects, each named by its folder's path.",
			"The block shown to you when a session starts, and `rashomon brief`, read that file back; the block is not shown to the agent.",
			"rashomon sends none of it anywhere, and `rashomon purge` removes the file.",
		} {
			if !strings.Contains(p.Text, want) {
				t.Errorf("the audit paragraph does not say %q:\n%s", want, p.Text)
			}
		}
		return
	}
	t.Fatal("section 4 has no paragraph on what `rashomon audit` reads and keeps")
}
