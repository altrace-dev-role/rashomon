package diagnose

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// everyForm is the report in every form that leaves the package: the --json,
// the text, and each file of a pack.
func everyForm(t *testing.T, rep Report) map[string]string {
	t.Helper()
	out := map[string]string{}
	b, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	out["--json"] = string(b)
	var text bytes.Buffer
	if err := Text(&text, rep); err != nil {
		t.Fatal(err)
	}
	out["text"] = text.String()
	dir := filepath.Join(t.TempDir(), "pack")
	if err := WritePack(dir, rep); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{PackSpec, PackKnowledge, PackReport} {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		out[name] = string(b)
	}
	return out
}

// TestMask_AWordTypedAfterAFlagIsInNoKeyLessonOrPack: `mysql -p WORD db` is
// read with WORD as the act's verb, a leading flag's value. The cluster is
// keyed, titled and taught by the verb as it may print, mysql <*>, so two
// passwords are one mistake and neither is in the --json, the text, the lesson
// draft or knowledge.candidates.json. Break: key and name the act by the verb
// as typed (readEpisodes), and each password is a cluster of its own, named.
func TestMask_AWordTypedAfterAFlagIsInNoKeyLessonOrPack(t *testing.T) {
	w := newWorld(t)
	typed := []string{"hunter2pass", "hunter2pass", "tr0ub4dor9x", "tr0ub4dor9x"}
	for _, word := range typed {
		cmd := "mysql -p " + word + " db"
		w.session(failed(cmd, "Exit code 1\nthe schema of the orders table is not loaded yet"), ran(cmd+" --init", "ok"))
	}
	rep := w.report()
	c := only(t, rep)
	if c.Episodes != 4 || c.Sessions != 4 || c.Bucket != BehavioralLesson {
		t.Fatalf("two passwords are one mistake, taught: %+v", c)
	}
	if c.Title != "mysql <*> failed the same way" || !strings.HasPrefix(c.Lesson, "Before mysql <*>, expect: ") {
		t.Errorf("title %q, lesson %q; want the act as mysql <*>", c.Title, c.Lesson)
	}
	if len(rep.Findings) != 1 || rep.Findings[0].Check.Name != "mysql <*>" || rep.Findings[0].Clause != c.Lesson {
		t.Errorf("findings %+v", rep.Findings)
	}
	rows := candidates(rep).Rows
	if len(rows) != 1 || rows[0].Clause != c.Lesson || rows[0].Title != c.Title {
		t.Errorf("candidate rows %+v", rows)
	}
	for form, text := range everyForm(t, rep) {
		for _, word := range typed {
			if strings.Contains(text, word) {
				t.Errorf("%s holds the typed word %q:\n%s", form, word, text)
			}
		}
	}
	if forms := everyForm(t, rep); !strings.Contains(forms[PackKnowledge], "mysql \\u003c*\\u003e") || !strings.Contains(forms["text"], "mysql <*>") {
		t.Errorf("the act is named in neither the candidates nor the text:\n%s\n%s", forms[PackKnowledge], forms["text"])
	}
}

// TestMask_AnErrorThatRepeatsATypedWordShowsNoneOfIt: a typed word with no
// digit in it is one the detector's own mask keeps in the failure's line. The
// line a cluster shows, teaches and files has <*> where the command's word
// stood, and after a secret's name. The program's own name stays: a report
// that cannot name the program names nothing to fix. Break: keep the template
// as the detector gave it (readEpisodes), and the evidence prints the word.
func TestMask_AnErrorThatRepeatsATypedWordShowsNoneOfIt(t *testing.T) {
	w := newWorld(t)
	const word, named = "correcthorse", "batterystaple"
	for range 4 {
		w.session(failed("mysql -p "+word+" db", "Exit code 1\nmysql: the login of "+word+" was refused, wrong password "+named+" given"),
			ran("mysql -p "+word+" db --init", "ok"))
	}
	rep := w.report()
	c := only(t, rep)
	if c.Bucket != BehavioralLesson || !strings.Contains(c.Evidence, "the login of <*> was refused") || !strings.Contains(c.Evidence, "wrong password <*>") {
		t.Fatalf("evidence %q in %s; want <*> for the typed word and after the secret's name", c.Evidence, c.Bucket)
	}
	if !strings.Contains(c.Evidence, "mysql") || !strings.Contains(c.Lesson, "the login of <*> was refused") {
		t.Errorf("evidence %q, lesson %q; want the program named and the line masked", c.Evidence, c.Lesson)
	}
	if len(rep.Findings) != 1 || !strings.Contains(rep.Findings[0].Check.Log, "the login of <*> was refused") {
		t.Errorf("findings %+v", rep.Findings)
	}
	for form, text := range everyForm(t, rep) {
		for _, secret := range []string{word, named} {
			if strings.Contains(text, secret) {
				t.Errorf("%s holds %q:\n%s", form, secret, text)
			}
		}
	}
}

// TestMask_AKnownVerbAndAProgramPrintAsTheyWere: the allow list takes nothing
// from an act it knows. Control for the two tests above.
func TestMask_AKnownVerbAndAProgramPrintAsTheyWere(t *testing.T) {
	for _, c := range []struct{ program, verb, want string }{
		{"report", "build", "report build"}, {"npm", "run build", "npm run build"}, {"lintall", "", "lintall"},
		{"mysql", "<*>", "mysql <*>"},
	} {
		if got := (&incident{program: c.program, verb: c.verb}).act(); got != c.want {
			t.Errorf("act of %q %q = %q, want %q", c.program, c.verb, got, c.want)
		}
	}
	if got := shownTemplate("command not found lintall", []string{"lintall", "src"}, "lintall"); got != "command not found lintall" {
		t.Errorf("the program's name is masked in its own error: %q", got)
	}
	if got := shownTemplate("no rule to make target deploykey", []string{"make", "deploykey"}, "make"); got != "no rule to make target <*>" {
		t.Errorf("a typed word in the error: %q", got)
	}
}
