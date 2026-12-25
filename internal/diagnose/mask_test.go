package diagnose

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/spec"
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

// TestMask_ARefusedCommandsTypedWordIsInNoRuleOrID (RT6-4 C1, H4): a command
// refused twice shares every word it has, so the rule drafted from it, and the
// id made of the rule's words, held a password typed into it. The draft ends
// before the first word the allow list hides and before the word after a flag
// a secret or a login follows, and where only the program is left there is no
// draft. Break: leave common as it is in argvs (drop the printable cut), and
// the first row drafts `mysql --password=hunter2pass db` under an id that
// spells the password, in the --json, the text and both files of the pack.
func TestMask_ARefusedCommandsTypedWordIsInNoRuleOrID(t *testing.T) {
	for _, tc := range []struct{ cmd, word, argv string }{
		{"mysql --password=hunter2pass db", "hunter2pass", ""},
		{"mysql -phunter2pass db", "hunter2pass", ""},
		{"mysql -p hunter2pass db", "hunter2pass", "mysql -p"},
		// No clean session ran the program, so the wide form stops none and stands.
		{"deploy push --token tr0ub4dor9x shop", "tr0ub4dor9x", "deploy push"},
		{"deploy push -u correcthorse shop", "correcthorse", "deploy push"},
	} {
		w := newWorld(t)
		w.session(refused(tc.cmd))
		w.session(refused(tc.cmd))
		rep := w.report()
		c := only(t, rep)
		if c.Bucket != BoundaryPolicy {
			t.Fatalf("%s: premise: bucket %s, want a boundary", tc.cmd, c.Bucket)
		}
		got := ""
		if c.Rule != nil && c.Rule.Command != nil {
			got = join(c.Rule.Command.Argv)
		}
		if got != tc.argv {
			t.Errorf("%s: the rule forbids %q, want %q", tc.cmd, got, tc.argv)
		}
		if c.Rule != nil && (strings.Contains(c.Rule.ID, tc.word) || strings.Contains(c.Rule.ID, "<")) {
			t.Errorf("%s: the rule's id %q is made of a word that may not print", tc.cmd, c.Rule.ID)
		}
		if tc.argv == "" && !strings.Contains(c.Action, "name no one command or path") {
			t.Errorf("%s: with no draft the action is %q", tc.cmd, c.Action)
		}
		for form, text := range everyForm(t, rep) {
			if strings.Contains(text, tc.word) {
				t.Errorf("%s: %s holds the typed word %q:\n%s", tc.cmd, form, tc.word, text)
			}
		}
	}
}

// TestRuleID_IsOfTheRulesWordsAndPassesTheSecretScreen: a drafted rule's id is
// made of the words the rule holds, and reads as no secret to the screen every
// string of a report passes. Joined to the cluster's hex digits by a dash, a
// short id (no-4982e45a4adb-deploy-push) measured as random and was replaced
// whole, and then the pack's spec did not parse. Break: join with a dash in
// ruleID, and the first row is refused by the screen.
func TestRuleID_IsOfTheRulesWordsAndPassesTheSecretScreen(t *testing.T) {
	const cluster = "4982e45a4adb"
	for words, want := range map[string]string{
		"deploy push":                        "no-4982e45a4adb.deploy-push",
		"git push --force":                   "no-4982e45a4adb.git-push-force",
		"mysql -p":                           "no-4982e45a4adb.mysql-p",
		"deploy push /srv/acme/other":        "no-4982e45a4adb.deploy-push",
		"/srv/acme":                          "no-4982e45a4adb",
		"terraform destroy -auto-approve x1": "no-4982e45a4adb.terraform-destroy-auto-approve-x", // cut at an id's 48 bytes
		// The first sign kept is no letter or digit (W11-A2-H1).
		".circleci":           "no-4982e45a4adb.circleci",
		"./deploy.sh --force": "no-4982e45a4adb.force",
	} {
		id := ruleID(cluster, strings.Fields(words))
		if id != want {
			t.Errorf("ruleID(%q) = %q, want %q", words, id, want)
		}
		if got := (scrubber{}).text(id); got != id || !spec.ValidID(id) {
			t.Errorf("ruleID(%q) = %q: the screen makes it %q, valid %v", words, id, got, spec.ValidID(id))
		}
	}
	// A word the screen refuses costs the id that word, and never the draft.
	id := ruleID(cluster, []string{"deploy", "AKIAIOSFODNN7EXAMPLE"})
	if id != "no-4982e45a4adb.deploy" || (scrubber{}).text(id) != id {
		t.Errorf("an id with a key in its words: %q", id)
	}
}

// TestPrintable_EndsBeforeTheFirstWordThatMayNotPrint is the cut by itself:
// which words of a refused command a rule may hold. The program stays whatever
// it is called, and a path from a root stays unless a secret's flag stands
// before it.
func TestPrintable_EndsBeforeTheFirstWordThatMayNotPrint(t *testing.T) {
	for in, want := range map[string]string{
		"git push --force origin main":        "git push --force",
		"mysql --password=hunter2pass db":     "mysql",
		"mysql -phunter2pass":                 "mysql",
		"mysql -p server":                     "mysql -p",
		"mysql --user admin --password s3cr3": "mysql --user",
		"curl -u alice:hunter2pass":           "curl -u",
		"deploy push --token release.txt":     "deploy push --token",
		"deploy push --api-key /srv/acme/key": "deploy push --api-key",
		"deploy push /srv/acme/other":         "deploy push /srv/acme/other",
		"deploy push ~/acme ../other ./here":  "deploy push ~/acme ../other ./here",
		"deploy push alice:pw@/srv/acme":      "deploy push",
		"deploy push /srv/alice:hunter2pass":  "deploy push",
		"flyctl deploy":                       "flyctl deploy",
		"flyctl":                              "flyctl",
		"terraform destroy -auto-approve":     "terraform destroy -auto-approve",
	} {
		if got := join(printable(strings.Fields(in))); got != want {
			t.Errorf("printable(%q) = %q, want %q", in, got, want)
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
