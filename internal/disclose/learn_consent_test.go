package disclose

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/learn"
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
	{"brief ranking weights", "rank.json", "up to 64 KiB", learn.DirLearn, "*/" + learn.FileRank},
	{"requests", "requests and responses", "up to 4 MiB each", learn.DirLearn, "*/" + learn.DirRequests + "/*.json"},
	{"responses", "requests and responses", "up to 4 MiB each", learn.DirLearn, "*/" + learn.DirResponses + "/*.json"},
	{"sources", "<root>/sources/<project>", "up to 64 MiB", learn.DirSources, "*/*"},
	{"the other hooks' covariate", "the count of hooks other than rashomon's", "", "", ""},
}

// TestLearn21_EveryKeptItemIsNamedOnTheScreenAndInTheInventory: each item the
// learning release keeps is named on the full screen with its cap, in the one
// paragraph that says where it is kept, that nothing is sent anywhere by
// rashomon, that each value is checked for a secret first and that purge
// removes it; and the inventory describes it, removed by purge.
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
			if !strings.Contains(r.RemovedBy, "purge") || r.Owner != "learn" {
				t.Errorf("%s: its row is removed by %q, owner %q; want purge, learn", k.item, r.RemovedBy, r.Owner)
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
// learning release, each within 80 columns and each once; one at 21 is shown
// none. The plugin's notice is a notice, not a yes: the version a yes was
// given at is below this build's, so consent asks again (ScopeCoveredBy).
func TestLearn21_ARecordOfScope20SeesTheLearningLines(t *testing.T) {
	got := UpdateLines(20)
	want := []string{UpdateHeader, lineLearnReads, lineLearnKeeps, lineLearnModelStep, lineLearnSources, lineLearnHooks}
	if !slices.Equal(got, want) {
		t.Errorf("a store on screen 20 is shown\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, l := range got {
		if n := utf8.RuneCountInString(l); n > 80 {
			t.Errorf("%d columns: %q", n, l)
		}
	}
	if UpdateLines(21) != nil {
		t.Error("a store on screen 21 is shown a block")
	}
}
