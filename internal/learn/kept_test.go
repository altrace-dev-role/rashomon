package learn

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// A key shaped like an AWS access key id, which the secret check refuses.
const secretValue = "AKIAIOSFODNN7EXAMPLE"

func keptPath(root, rel string) string {
	return filepath.Join(root, DirLearn, project, filepath.FromSlash(rel))
}

// TestKept_AppendRowWritesOneLineAt0600: a row lands as one line, the file at
// 0600 and its folder at 0700, and rows follow one another.
func TestKept_AppendRowWritesOneLineAt0600(t *testing.T) {
	root := t.TempDir()
	for _, row := range []string{`{"seq":1}`, `{"seq":2}`} {
		if err := AppendRow(root, project, FileEpisodes, []byte(row)); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(keptPath(root, FileEpisodes))
	if err != nil || string(b) != "{\"seq\":1}\n{\"seq\":2}\n" {
		t.Fatalf("episodes.ndjson = %q (%v)", b, err)
	}
	for p, want := range map[string]os.FileMode{keptPath(root, FileEpisodes): 0o600, filepath.Dir(keptPath(root, FileEpisodes)): 0o700} {
		if info, err := os.Stat(p); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s: mode %v (%v), want %v", p, info.Mode().Perm(), err, want)
		}
	}
}

// TestKept_AppendRowRefusesASecretShapedRow: a row holding a secret is not
// written, the file is not made, and the error never holds the value.
func TestKept_AppendRowRefusesASecretShapedRow(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{FileEpisodes, FileLabels} {
		err := AppendRow(root, project, name, []byte(`{"template":"curl -u me `+secretValue+`"}`))
		if !errors.Is(err, slot.ErrSecretShaped) {
			t.Errorf("%s: err %v, want slot.ErrSecretShaped", name, err)
		}
		if err != nil && strings.Contains(err.Error(), secretValue) {
			t.Errorf("%s: the refusal %q holds the value", name, err)
		}
		if _, err := os.Lstat(keptPath(root, name)); err == nil {
			t.Errorf("%s was written", name)
		}
	}
}

// TestKept_AppendRowChecksARowsValuesOneByOne (O1, fix a): an episode row is
// checked value by value, as a label row is (F10), and not as the line of
// JSON it is written as. A line has no space in it, so the line check read
// a word with the punctuation beside it as one run: the miner's own row
// for `tool tigerlily` was refused for "tigerlily"},"scope" and for no
// word of it. Every word a person typed is still checked, by the same
// check, wherever the row holds it, and so is a field's name; a row that
// is no JSON is checked as the line it is.
func TestKept_AppendRowChecksARowsValuesOneByOne(t *testing.T) {
	var steps []trace.Step
	run(&steps, "tool tigerlily", false)
	run(&steps, "tool tigerlily", true)
	es := episode.Detect(steps, episode.Options{})
	if len(es) != 1 {
		t.Fatalf("episodes %+v, want the one of the failed and repeated command", es)
	}
	row := newEpisodeRow("4b1f0c2e-9a7d-4e3b-8c21-5d6f7a8b9c0d", es[0])
	line := func(r episodeRow) []byte {
		t.Helper()
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	clean := line(row)
	if !secretshape.Secretish(string(clean)) {
		t.Fatalf("the row's line does not read as a secret, so its being kept shows nothing:\n%s", clean)
	}
	root := t.TempDir()
	if err := AppendRow(root, project, FileEpisodes, clean); err != nil {
		t.Fatalf("a row no value of which is secret-shaped was refused: %v\n%s", err, clean)
	}
	kept := func() string {
		t.Helper()
		b, err := os.ReadFile(keptPath(root, FileEpisodes))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if kept() != string(clean)+"\n" {
		t.Fatalf("episodes.ndjson holds %q, want the row", kept())
	}

	refused := func(name string, b []byte) {
		t.Helper()
		err := AppendRow(root, project, FileEpisodes, b)
		if !errors.Is(err, slot.ErrSecretShaped) {
			t.Errorf("%s: err %v, want slot.ErrSecretShaped\n%s", name, err, b)
		}
		if err != nil && strings.Contains(err.Error(), secretValue) {
			t.Errorf("%s: the refusal %q holds the value", name, err)
		}
		if kept() != string(clean)+"\n" {
			t.Errorf("%s: the row was written", name)
		}
	}
	for name, with := range map[string]func(r *episodeRow){
		"the template":          func(r *episodeRow) { r.Template = "curl -u me " + secretValue },
		"an added word":         func(r *episodeRow) { r.Added = []string{"--region", secretValue} },
		"a removed word":        func(r *episodeRow) { r.Removed = []string{secretValue, "--dry-run"} },
		"the session":           func(r *episodeRow) { r.Session = secretValue },
		"the scope's directory": func(r *episodeRow) { r.Key.Scope.Dir = "deploy/" + secretValue },
		"the act's verb":        func(r *episodeRow) { r.Key.Act.Verb = secretValue },
		"the fingerprint":       func(r *episodeRow) { r.Key.FP = secretValue },
	} {
		r := row
		with(&r)
		refused(name, line(r))
	}
	refused("a field's name", []byte(`{"id":"a","`+secretValue+`":1}`))
	// The one value not read is the id the row opens with, in the miner's
	// form: 32 lower-case hex digits. An id of another form, a second id,
	// and an id that is not the first field are read as any value is.
	if id := row.ID; len(id) != 32 || !secretshape.Secretish(id) {
		t.Fatalf("the row's id %q is not the digest that reads as a random run, so its being let through shows nothing", id)
	}
	hex40 := strings.Repeat("a1b2c3d4e5", 4)
	if !secretshape.Secretish(hex40) {
		t.Fatalf("%q does not read as a secret", hex40)
	}
	refused("an id longer than the miner's", []byte(`{"id":"`+hex40+`"}`))
	refused("an id with a letter no digest holds", []byte(`{"id":"`+strings.ToUpper(row.ID)+`"}`))
	refused("a second id", []byte(`{"id":"`+row.ID+`","id":"`+secretValue+`"}`))
	refused("an id that is not the first field", []byte(`{"session":"s","id":"`+row.ID+`"}`))
	refused("the miner's id as another field's value", []byte(`{"id":"`+row.ID+`","session":"`+row.ID+`"}`))
	refused("a value three objects down", []byte(`{"a":{"b":[{"c":["x","`+secretValue+`"]}]}}`))
	// What is no JSON has no values to read, and is checked as before.
	refused("a line that is no JSON", append(append([]byte{}, clean...), " and more"...))
	refused("a second value after the first", append(append([]byte{}, clean...), clean...))
	// The row twice over is refused for its second id too. A second value no
	// word of which reads as a secret is refused for being a second value.
	refused("a second value with no word of a secret", append(append([]byte{}, clean...), `{"a":"b"}`...))
	refused("a line cut short", clean[:len(clean)-1])
}

// TestKept_AppendRowHoldsTheCap: a row that would take the file past its cap
// is refused whole, and one that just fits is written.
func TestKept_AppendRowHoldsTheCap(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(keptPath(root, FileEpisodes)), 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(keptPath(root, FileEpisodes))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(CapEpisodes - 10); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := AppendRow(root, project, FileEpisodes, []byte("0123456789")); !errors.Is(err, ErrOverCap) {
		t.Errorf("11 bytes into 10: err %v, want ErrOverCap", err)
	}
	if err := AppendRow(root, project, FileEpisodes, []byte("012345678")); err != nil {
		t.Errorf("10 bytes into 10: %v", err)
	}
	if info, _ := os.Stat(keptPath(root, FileEpisodes)); info.Size() != CapEpisodes {
		t.Errorf("size %d, want exactly the cap %d", info.Size(), CapEpisodes)
	}
}

// TestKept_AppendRowTakesOnlyRowFilesAndOneLine: a name learning does not keep
// by rows, a whole-file name, and a row with a line break are refused.
func TestKept_AppendRowTakesOnlyRowFilesAndOneLine(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{FileEffects, FileMarks, FileLessons, "notes.txt", "../x", "requests/a.json"} {
		if err := AppendRow(root, project, name, []byte("{}")); !errors.Is(err, ErrNotKept) {
			t.Errorf("%q: err %v, want ErrNotKept", name, err)
		}
	}
	for _, row := range []string{"", "a\nb", "a\r"} {
		if err := AppendRow(root, project, FileEpisodes, []byte(row)); err == nil {
			t.Errorf("row %q was taken", row)
		}
	}
	if err := AppendRow(root, "a/b", FileEpisodes, []byte("{}")); err == nil {
		t.Error("a project that is not one path element was taken")
	}
}

// TestKept_ReplaceKeptWritesWholeAndRefusesTheRest: effects.json and
// marks.json are replaced whole at 0600; a secret-shaped body, one over the
// cap and a name not kept are refused and leave the old bytes.
func TestKept_ReplaceKeptWritesWholeAndRefusesTheRest(t *testing.T) {
	root := t.TempDir()
	if err := ReplaceKept(root, project, FileEffects, []byte(`{"n":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceKept(root, project, FileEffects, []byte(`{"n":2}`)); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(keptPath(root, FileEffects))
	if string(b) != `{"n":2}` {
		t.Errorf("effects.json = %q", b)
	}
	if info, _ := os.Stat(keptPath(root, FileEffects)); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode().Perm())
	}
	if err := ReplaceKept(root, project, FileEffects, []byte(`{"k":"`+secretValue+`"}`)); !errors.Is(err, slot.ErrSecretShaped) {
		t.Errorf("secret-shaped: err %v", err)
	}
	if err := ReplaceKept(root, project, FileMarks, bytes.Repeat([]byte("a"), CapMarks+1)); !errors.Is(err, ErrOverCap) {
		t.Errorf("over the cap: err %v", err)
	}
	if err := ReplaceKept(root, project, FileEffects, bytes.Repeat([]byte("1"), CapEffects+1)); !errors.Is(err, ErrOverCap) {
		t.Errorf("effects over 1 MiB: err %v", err)
	}
	for _, rel := range []string{FileEpisodes, FileLabels, FileLessons, "requests/x.txt", "requests/../x.json", "other/x.json", "requests/A B.json"} {
		if err := ReplaceKept(root, project, rel, []byte("{}")); !errors.Is(err, ErrNotKept) {
			t.Errorf("%q: err %v, want ErrNotKept", rel, err)
		}
	}
	if b, _ := os.ReadFile(keptPath(root, FileEffects)); string(b) != `{"n":2}` {
		t.Errorf("a refused write changed effects.json to %q", b)
	}
}

// TestKept_ModelStepFoldersHoldTheirCapInAll: requests/ holds 4 MiB in all, so
// a second file that would pass it is refused, replacing a file counts only
// its new bytes, and responses/ has a cap of its own.
func TestKept_ModelStepFoldersHoldTheirCapInAll(t *testing.T) {
	root := t.TempDir()
	half := bytes.Repeat([]byte("a"), CapModelStep/2)
	if err := ReplaceKept(root, project, "requests/one.json", half); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceKept(root, project, "requests/two.json", half); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceKept(root, project, "requests/three.json", []byte("a")); !errors.Is(err, ErrOverCap) {
		t.Errorf("a byte past 4 MiB: err %v, want ErrOverCap", err)
	}
	if err := ReplaceKept(root, project, "requests/one.json", half); err != nil {
		t.Errorf("replacing a file by one as large: %v", err)
	}
	if err := ReplaceKept(root, project, "responses/one.json", half); err != nil {
		t.Errorf("responses has its own cap: %v", err)
	}
	if err := ReplaceKept(root, project, "requests/one.json", []byte(`{"k":"`+secretValue+`"}`)); !errors.Is(err, slot.ErrSecretShaped) {
		t.Errorf("secret-shaped request: err %v", err)
	}
}

// TestKept_AppendLabelRefusesASecretShapedBasis: labels.ndjson is written
// through AppendRow, so a label whose basis holds a secret is refused and
// leaves no row, and the ledger's tally does not move.
func TestKept_AppendLabelRefusesASecretShapedBasis(t *testing.T) {
	root := t.TempDir()
	l := open(t, root, t0)
	importText(t, l, `{"lessons":[{"id":"go-test-cwd","text":"run go test from the module root"}]}`)
	err := l.AppendLabel(Label{LessonID: "go-test-cwd", SessionID: "s1", Label: steer.LabelConfirmed, Basis: "token " + secretValue})
	if !errors.Is(err, slot.ErrSecretShaped) {
		t.Fatalf("err %v, want slot.ErrSecretShaped", err)
	}
	if _, err := os.Lstat(filepath.Join(root, DirLearn, project, FileLabels)); err == nil {
		t.Error("labels.ndjson was written")
	}
	if tl := l.Tally("go-test-cwd"); tl.Fires != 0 {
		t.Errorf("the tally moved: %+v", tl)
	}
}

// TestKept_OwnsNamesEveryKeptFile: purge's test knows each file learning
// keeps in a project's directory and in requests/ and responses/, and the
// replacements in flight, and no other name.
func TestKept_OwnsNamesEveryKeptFile(t *testing.T) {
	for _, n := range []string{FileEpisodes, FileLabels, FileEffects, FileMarks, "." + FileMarks + ".tmp-123", "." + FileEffects + ".tmp-9"} {
		if !Owns(n, true) {
			t.Errorf("Owns(%q, project) = false", n)
		}
	}
	if Owns(FileEpisodes, false) {
		t.Error("episodes.ndjson is owned directly under learn/")
	}
	for _, n := range []string{DirRequests, DirResponses} {
		if !OwnsDir(n) {
			t.Errorf("OwnsDir(%q) = false", n)
		}
	}
	if OwnsDir("notes") || OwnsDir(DirSources) {
		t.Error("OwnsDir takes a folder that is not a model step's")
	}
	for _, n := range []string{"a.json", "go-test-cwd.json", ".a.json.tmp-1234"} {
		if !OwnsModelStep(n) {
			t.Errorf("OwnsModelStep(%q) = false", n)
		}
	}
	for _, n := range []string{"a.txt", "A.json", ".json", "a b.json", ".a.txt.tmp-1", "notes"} {
		if OwnsModelStep(n) {
			t.Errorf("OwnsModelStep(%q) = true", n)
		}
	}
}

// TestKept_ImportRefusesASecretShapedLessonText: lessons.json holds a lesson's
// text, which passes the same secret check as every kept value: a file with a
// row whose text holds a secret is refused whole, adds nothing, and the error
// names the row and never the text.
func TestKept_ImportRefusesASecretShapedLessonText(t *testing.T) {
	l := open(t, t.TempDir(), t0)
	file := `{"lessons":[{"id":"go-test-cwd","text":"run go test from the module root"},` +
		`{"id":"npm-ci","text":"export key=` + secretValue + ` before npm ci"}]}`
	added, skipped, err := l.Import(strings.NewReader(file), t0, "")
	if !errors.Is(err, slot.ErrSecretShaped) {
		t.Errorf("err %v, want slot.ErrSecretShaped", err)
	}
	if added != 0 || skipped != 0 || len(l.Lessons()) != 0 {
		t.Errorf("added %d, skipped %d, holds %d lessons; want it all refused", added, skipped, len(l.Lessons()))
	}
	if err != nil && (strings.Contains(err.Error(), secretValue) || !strings.Contains(err.Error(), "row 2")) {
		t.Errorf("the refusal %q must name row 2 and not the text", err)
	}
}
