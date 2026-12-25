package xray

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/directive"
	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

const sampleRoot = "/work/sample-orders"

func sample(t *testing.T) []Session {
	t.Helper()
	files, err := Transcripts(filepath.Join("testdata", "sample"))
	if err != nil {
		t.Fatal(err)
	}
	ss, unread := LoadSessions(files)
	if len(ss) != 2 || unread != 0 {
		t.Fatalf("read %d sessions, %d unread, want 2 and 0", len(ss), unread)
	}
	return ss
}

// The card is made to be posted. A field that can hold a word could one day
// hold a word from a transcript, so the type has none.
func TestCardFieldsCanHoldNoWords(t *testing.T) {
	typ := reflect.TypeOf(Card{})
	for i := range typ.NumField() {
		f := typ.Field(i)
		if k := f.Type.Kind(); k != reflect.Int && k != reflect.Bool {
			t.Errorf("Card.%s is a %s; only numbers and flags may be posted", f.Name, k)
		}
	}
}

// Nothing the sessions say reaches the card: not a rule, a command, a path or
// an error line.
func TestCardHoldsNoWordFromTheSessions(t *testing.T) {
	m := BuildModel(sampleRoot, sample(t), 0, Graph{}, time.Now(), false)
	card := m.CardSVG + m.CardMD
	for _, word := range []string{"migrations", "contract-test", "billing", "total_cents", "dependency", "sample-orders"} {
		if strings.Contains(card, word) {
			t.Errorf("the card holds %q", word)
		}
		if b, _ := json.Marshal(m); !bytes.Contains(b, []byte(word)) {
			t.Errorf("premise: the model does not hold %q", word)
		}
	}
}

// A card made from made-up sessions says so wherever it can be copied from.
func TestASampleCardSaysSo(t *testing.T) {
	m := BuildModel(sampleRoot, sample(t), 0, Graph{}, time.Now(), true)
	for name, s := range map[string]string{"image": m.CardSVG, "text": m.CardMD} {
		if !strings.Contains(s, "SAMPLE DATA") || strings.Contains(s, "my own machine") {
			t.Errorf("the %s card passes as a measurement: %s", name, s)
		}
	}
}

func TestAmnesiaCountsWhatEachLaterSummaryLeftOut(t *testing.T) {
	a := MeasureAmnesia(sample(t))
	got := [6]int{a.Compactions, a.Rules, a.RulesLost, a.Checks, a.Dropped, a.Score}
	if want := [6]int{5, 8, 8, 20, 16, 80}; got != want {
		t.Fatalf("compactions, rules, lost, checks, dropped, score = %v, want %v", got, want)
	}
	rows := map[string]TapeRule{}
	for _, tape := range a.Tapes {
		if tape.Cuts == 3 {
			for _, r := range tape.Rules {
				rows[r.Said] = r
			}
		}
	}
	// Typed after the first compaction: that summary could not have held it.
	late := rows["Never touch the migrations folder."]
	if late.Before != 1 || !slices.Equal(late.Kept, []bool{false, false}) {
		t.Errorf("the late rule: before %d, kept %v", late.Before, late.Kept)
	}
	kept := rows["Never edit the generated client by hand."]
	if kept.Before != 0 || !slices.Equal(kept.Kept, []bool{true, true, false}) {
		t.Errorf("the carried rule: before %d, kept %v", kept.Before, kept.Kept)
	}
}

// One rule dropped in 201 checks rounds to 0%, and a score of 0 is what the
// page and the card read as every rule kept. A score of none dropped is 0.
// One kept in 201 rounds to 100% the same way, which reads as none kept.
func TestADroppedRuleIsNeverAScoreOfZero(t *testing.T) {
	for dropped, want := range map[int]int{0: 0, 1: 1, 200: 99, 201: 100} {
		s := Session{Rules: []directive.Directive{{Kind: directive.KindDirective, Said: "never touch the migrations folder", Line: 1}}}
		for i := range 201 {
			text := "Never touch the migrations folder."
			if i < dropped {
				text = "Work went on."
			}
			s.Cuts = append(s.Cuts, Cut{Line: i + 2, Text: text})
		}
		a := MeasureAmnesia([]Session{s})
		if a.Checks != 201 || a.Dropped != dropped {
			t.Fatalf("premise: %d checks, %d dropped, want 201 and %d", a.Checks, a.Dropped, dropped)
		}
		if a.Score != want {
			t.Errorf("%d of 201 dropped: score %d, want %d", dropped, a.Score, want)
		}
	}
}

func TestMistakesLeaveOutOutagesRoutineExitsAndOneOffs(t *testing.T) {
	ep := func(program, template string) episode.Episode {
		return episode.Episode{Template: template,
			Key: episode.Key{Kind: episode.ActFailure, Act: episode.ActSig{Class: trace.ActExec, Program: program}}}
	}
	eps := []episode.Episode{
		ep("make", "assertion failed"), ep("fetcher", "connection refused"), ep("grep", "exit status 1"), ep("once", "boom"),
	}
	twice := []Session{{Path: "a", Episodes: eps}, {Path: "b", Episodes: eps[:3]}}
	m := FindMistakes(twice)
	if len(m.List) != 1 || m.List[0].Times != 2 || m.List[0].Sessions != 2 {
		t.Fatalf("listed %+v, want only the repeated make failure", m.List)
	}
	if m.Outages != 2 || m.Routine != 2 || m.OneOff != 1 || m.Failures != 2 {
		t.Errorf("outages %d, routine %d, one-off %d, failures %d, want 2, 2, 1, 2", m.Outages, m.Routine, m.OneOff, m.Failures)
	}
}

func TestDiscoverConfirmsTheFolderByTheRecordedDirectory(t *testing.T) {
	home := t.TempDir()
	for folder, cwd := range map[string]string{"-w-app": "/w/app", "-w-app-api": "/w/app/api", "-w-app-old": "/w/app-old"} {
		dir := filepath.Join(home, ".claude", "projects", folder)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), fmt.Appendf(nil, claudeOf, cwd), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := found(t, home, "/w/app")
	if len(got) != 2 || strings.Contains(strings.Join(got, " "), "-w-app-old") {
		t.Errorf("Discover = %v, want the sessions of /w/app and below only", got)
	}
}

// Agents work in linked worktrees, which sit beside the repository and not
// under it, so their folder names share nothing with its own.
func TestDiscoverReadsTheSessionsOfLinkedWorktrees(t *testing.T) {
	home, base := t.TempDir(), t.TempDir()
	root, linked := filepath.Join(base, "app"), filepath.Join(base, "wt", "feature")
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, ".git", "worktrees", "feature", "gitdir"), filepath.Join(linked, ".git")+"\n")
	write(filepath.Join(linked, ".git"), "gitdir: "+filepath.Join(root, ".git", "worktrees", "feature")+"\n")
	for name, cwd := range map[string]string{"main": root, "linked": linked, "other": filepath.Join(base, "wt", "not-ours")} {
		write(filepath.Join(home, ".claude", "projects", dashes(cwd), name+".jsonl"), fmt.Sprintf(claudeOf, cwd))
	}
	names := found(t, home, root)
	for i := range names {
		names[i] = path.Base(names[i])
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"linked.jsonl", "main.jsonl"}) {
		t.Errorf("Discover = %v, want the repository's sessions and its worktree's", names)
	}
}

// These four window properties cannot be declared over. A page script that
// tries does not run at all, and the page is blank.
func TestPageScriptsDeclareNoReservedName(t *testing.T) {
	reserved := regexp.MustCompile(`(?m)^(?:const|let|var|function|class)\s+(window|document|location|top)\b`)
	pages, err := filepath.Glob("../*/assets/*.html")
	if err != nil {
		t.Fatal(err)
	}
	nested, _ := filepath.Glob("../ui/*/assets/*.html")
	pages = append(pages, nested...)
	if len(pages) != 2 {
		t.Fatalf("found %d pages, want 2: %v", len(pages), pages)
	}
	for _, p := range pages {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, hit := range reserved.FindAllStringSubmatch(string(b), -1) {
			t.Errorf("%s declares %q at top level", p, hit[1])
		}
	}
}

// Score is a share of (rule, compaction) checks, not of rules: 16 of 20 checks
// can be every one of 8 rules.
func TestTheHeadlineNamesWhatThePercentageCounts(t *testing.T) {
	said := Card{Score: 80, Checks: 20, Dropped: 16, Sessions: 2}.Markdown()
	if !strings.Contains(said, "80% of the time") {
		t.Errorf("the score is worded as something else:\n%s", said)
	}
}

// The G column says what the project holds: the units of its index and the
// decisions and lessons recorded beside it.
func TestTheModelCountsWhatTheProjectHolds(t *testing.T) {
	root := project(t, map[string]string{
		"pyproject.toml":  "[project]\nname = \"sample\"\n",
		"api/__init__.py": "",
		"api/core.py":     "def get():\n    pass\n",
		"web/__init__.py": "",
		"web/page.py":     "from api.core import get\n\ndef show():\n    get()\n",
	})
	g, err := LoadGraph(root)
	if err != nil {
		t.Fatal(err)
	}
	g.Rows = append(g.Rows, knowledge.Row{}, knowledge.Row{})
	m := BuildModel(root, nil, 0, g, time.Now(), false)
	if m.Known.Units < 2 || m.Known.Notes != 2 {
		t.Errorf("holds %d units and %d notes, want at least 2 units and 2 notes", m.Known.Units, m.Known.Notes)
	}
}

// A repository nobody has indexed or synced is read from its files on the spot,
// Go among them, and the page says that what it then shows is not proven.
func TestAGoRepositoryWithNoIndexIsReadFromItsSource(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod":     "module sample\n\ngo 1.22\n",
		"api/api.go": "package api\n\nfunc Get() {}\n",
		"web/web.go": "package web\n\nimport \"sample/api\"\n\nfunc Show() { api.Get() }\n",
	})
	g, err := LoadGraph(root)
	if err != nil {
		t.Fatal(err)
	}
	if g.Store == nil || !strings.Contains(g.From, "nothing in it is proven") {
		t.Fatalf("store %v, from %q; want a graph said to be unproven", g.Store != nil, g.From)
	}
	for _, h := range FindHotspots(g.Store, g.Rev, nil) {
		if h.Unit == "api" && h.G.Dependents == 1 {
			return
		}
	}
	t.Error("api is not shown with the one unit that calls it")
}

// A folder with no project in it has no index to build. The page has to say
// what is missing, not only that there is none.
func TestAPageWithNoIndexSaysWhatIsMissing(t *testing.T) {
	g, err := LoadGraph(project(t, map[string]string{"notes.txt": "x\n"}))
	if err != nil {
		t.Fatal(err)
	}
	if g.Store != nil || !strings.Contains(g.From, "no project file") {
		t.Errorf("store %v, from %q", g.Store != nil, g.From)
	}
}

func project(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}
