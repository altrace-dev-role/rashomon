package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
)

// wordingHome mines the synthetic sessions, so one lesson is proposed with
// episodes kept, and returns its id and the project's learn directory.
func wordingHome(t *testing.T) (id, dir string) {
	t.Helper()
	mineHome(t)
	var out bytes.Buffer
	if err := cmdLearnMine(nil, &out); err != nil {
		t.Fatal(err)
	}
	l, err := openLedger()
	if err != nil {
		t.Fatal(err)
	}
	ls := l.Lessons()
	if len(ls) != 1 {
		t.Fatalf("want one mined lesson, got %d", len(ls))
	}
	st, err := openStoreForRead()
	if err != nil {
		t.Fatal(err)
	}
	_, proj, err := bodiesProject()
	if err != nil {
		t.Fatal(err)
	}
	return ls[0].ID, filepath.Join(st.Root(), learn.DirLearn, proj)
}

func respond(t *testing.T, dir, id, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, learn.DirResponses), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, learn.DirResponses, id+".json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLearnWording_ProposeWritesARequestForAProposedLesson(t *testing.T) {
	id, dir := wordingHome(t)
	var out bytes.Buffer
	if err := cmdLearnPropose(nil, &out); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, learn.DirRequests, id+".json"))
	if err != nil {
		t.Fatalf("no request: %v\n%s", err, out.String())
	}
	for _, want := range []string{`"lesson": "` + id + `"`, `"template"`, `"episodes"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("request lacks %s:\n%s", want, b)
		}
	}
	if !strings.Contains(out.String(), "1 requests written") {
		t.Errorf("output: %s", out.String())
	}
	if err := cmdLearnPropose([]string{"no-such-lesson"}, &out); err == nil {
		t.Error("an unknown lesson id was accepted")
	}
}

func TestLearnWording_IngestReplacesTextAndStaysProposed(t *testing.T) {
	id, dir := wordingHome(t)
	respond(t, dir, id, `{"lesson":"`+id+`","text":"Widgets fail until the cache is cleared."}`)
	var out bytes.Buffer
	if err := cmdLearnIngest(nil, &out); err != nil {
		t.Fatal(err)
	}
	l, err := openLedger()
	if err != nil {
		t.Fatal(err)
	}
	ls := l.Lessons()[0]
	if ls.Text != "Widgets fail until the cache is cleared." || ls.TextSource != "model" || ls.Tier != learn.TierProposed || ls.ApprovedUnixMS != 0 {
		t.Errorf("lesson after ingest: %+v", ls)
	}
	out.Reset()
	if err := cmdLearnIngest(nil, &out); err != nil || !strings.Contains(out.String(), "0 lessons reworded, 1 already so") {
		t.Errorf("a second ingest: %v\n%s", err, out.String())
	}
}

func TestLearnWording_IngestRefusesBadTextByRowNeverByText(t *testing.T) {
	id, dir := wordingHome(t)
	for name, text := range map[string]string{
		"imperative": "Run the widgets with the flag set",
		"second":     "You should clear the cache first",
		"secret":     "token sk-ant-api03-AbCdEfGhIjKlMnOpQrStUvWxYz0123456789",
		"empty":      "  ",
		"long":       strings.Repeat("a fact ", 600),
	} {
		respond(t, dir, id, `{"lesson":"`+id+`","text":"`+text+`"}`)
		var out bytes.Buffer
		if err := cmdLearnIngest(nil, &out); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(out.String(), "refused "+id) || !strings.Contains(out.String(), "1 answers refused") {
			t.Errorf("%s: not refused by row:\n%s", name, out.String())
		}
		if t2 := strings.TrimSpace(text); t2 != "" && strings.Contains(out.String(), t2) {
			t.Errorf("%s: the refusal quotes the text:\n%s", name, out.String())
		}
		l, err := openLedger()
		if err != nil {
			t.Fatal(err)
		}
		if ls := l.Lessons()[0]; ls.TextSource != "" || strings.Contains(ls.Text, "cache") {
			t.Errorf("%s: the lesson changed: %+v", name, ls)
		}
	}
	respond(t, dir, id, `not json`)
	var out bytes.Buffer
	if err := cmdLearnIngest(nil, &out); err != nil || !strings.Contains(out.String(), "refused "+id) {
		t.Errorf("a malformed response: %v\n%s", err, out.String())
	}
	respond(t, dir, id, `{"lesson":"another-one","text":"Widgets fail."}`)
	out.Reset()
	if err := cmdLearnIngest(nil, &out); err != nil || !strings.Contains(out.String(), "refused "+id) {
		t.Errorf("a response naming another lesson: %v\n%s", err, out.String())
	}
}

func TestLearnWording_BothVerbsRefuseInAnAgentSession(t *testing.T) {
	id, dir := wordingHome(t)
	respond(t, dir, id, `{"lesson":"`+id+`","text":"Widgets fail until the cache is cleared."}`)
	t.Setenv(selfguard.EnvClaudeCode, "1")
	for _, verb := range []string{"propose", "ingest"} {
		code, out, errOut := learnRun(t, verb)
		if code != exitFail || out != "" || !strings.Contains(errOut, "only you can run it") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", verb, code, out, errOut)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, learn.DirRequests)); err == nil {
		t.Error("a request was written in an agent session")
	}
	l, err := openLedger()
	if err != nil {
		t.Fatal(err)
	}
	if l.Lessons()[0].TextSource != "" {
		t.Error("a response was ingested in an agent session")
	}
}
