package diagnose

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// A path outside the project goes whole. Its last names are another project's,
// or this one's owner, wherever the path begins in a word.
func TestRedact_NoPathLeavesAnyPartOfItself(t *testing.T) {
	r := scrubber{all: true, project: "/Users/alice/github.com/acme/secret", home: "/Users/alice"}
	for in, want := range map[string]string{
		"open /Users/alice/github.com/acme/secret/db/x.sql: denied": "open db/x.sql: denied",
		"cd /Users/alice/github.com/acme/secret && make":            "cd . && make",
		"/Users/alice/github.com/acme/secret-client/a.txt":          "[path]",
		"/Users/alice/github.com/acme":                              "[path]",
		"-I/Users/alice/github.com/acme/other/include":              "-I[path]",
		"file:///Users/bob/github.com/acme/secret":                  "[path]",
		"see ../../acme/other/x and ~/notes/acme":                   "see [path] and [path]",
		"at -Users-alice-github-com-acme-secret/s.jsonl":            "at [path]/s.jsonl",
		"(/opt/acme/bin/tool)":                                      "([path])",
		`C:\Users\alice\acme`:                                       "[path]",
		"mail alice@acme.example.com now":                           "mail [email] now",
		"db/migrations/** and https://git.example.com/a/b":          "db/migrations/** and [url]",
	} {
		if got := r.text(in); got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
	}
	// RT6-4 M6: a path with a blank in it, quoted or escaped, goes to its end;
	// a path against a flag's name goes though no sign stands before it; and a
	// link goes with its host and path, which name an owner as a folder does.
	// Break each by its line of text: the quoted and escaped rows by reach and
	// pathRest, the glued row by gluedPath, the link rows by link.
	for in, want := range map[string]string{
		`cat "/Users/alice/My Documents/acme/plan.txt"`:                       `cat "[path]"`,
		`cat /Users/alice/My\ Documents/acme/plan.txt now`:                    "cat [path] now",
		`ls '/opt/acme tools/bin' /opt/other\ tools/bin x`:                    "ls '[path]' [path] x",
		`see "../acme notes/x" and ../other\ notes/y`:                         `see "[path]" and [path]`,
		`open "/Users/alice/github.com/acme/secret/my notes/a.txt": denied`:   `open "my notes/a.txt": denied`,
		"cc -I/opt/acme/include -L/usr/local/acme/lib -lz":                    "cc -I[path] -L[path] -lz",
		"cc -isystem/opt/acme/sdk --sysroot=/opt/acme/root":                   "cc -isystem[path] --sysroot=[path]",
		"clone https://git.acme.corp/team/payments.git then stop":             "clone [url] then stop",
		"fetch ssh://deploy@git.acme.corp:2222/team/payments (again)":         "fetch [url] (again)",
		"remote git@git.acme.corp:team/payments.git":                          "remote [url]",
		"https://git.acme.corp/Users/alice/github.com/acme/secret/x and done": "[url] and done",
		"a/b and -x and 3/4 of them":                                          "a/b and -x and 3/4 of them",
	} {
		if got := r.text(in); got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
	}
	r.all = false
	if got := r.text("/Users/alice/x"); got != "/Users/alice/x" {
		t.Errorf("a path was taken out unasked: %q", got)
	}
	if got := r.text("key AKIAIOSFODNN7EXAMPLE"); strings.Contains(got, "AKIA") {
		t.Errorf("a secret stayed without --redact: %q", got)
	}
}

// leaky is a world whose failures print where the person works, who they are
// and a key.
func leaky(t *testing.T) *world {
	w := newWorld(t)
	sibling := filepath.Join(filepath.Dir(w.project), "other")
	text := "Exit code 1\nalice@acme.example.com AKIAIOSFODNN7EXAMPLE cannot read " + sibling + "/plan.txt"
	for range 4 {
		w.session(failed("report build "+w.project+"/q3", text), edited("plan.txt"), ran("report build "+w.project+"/q3", "ok"))
	}
	w.session(refused("deploy push " + sibling))
	w.session(refused("deploy push " + sibling))
	w.session(ran("deploy push shop", "ok")) // so the rule has to name the folder
	return w
}

func TestRedact_TheWholeReportInBothForms(t *testing.T) {
	w := leaky(t)
	o := w.options()
	o.Redact = true
	rep, err := Run(o)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Clusters) != 2 || len(rep.Findings) != 2 {
		t.Fatalf("premise: %d clusters, %d findings", len(rep.Clusters), len(rep.Findings))
	}
	var text bytes.Buffer
	if err := Text(&text, rep); err != nil {
		t.Fatal(err)
	}
	enc, _ := json.Marshal(rep)
	for _, out := range []string{text.String(), string(enc)} {
		for _, gone := range []string{"alice", "github.com", "github-com", "/other", "secret", "AKIA", w.home} {
			if strings.Contains(out, gone) {
				t.Errorf("%q is in\n%s", gone, out)
			}
		}
	}
	if rep.Repo != "git.example.com/acme/shop" {
		t.Errorf("repo %q", rep.Repo)
	}
	// A rule with its folder taken out would match nothing.
	if f, err := draftSpec(rep); err != nil || len(f.Rules) != 0 {
		t.Errorf("drafted from a redacted report: %+v, %v", f.Rules, err)
	}
	plain := w.report()
	if f, err := draftSpec(plain); err != nil || len(f.Rules) != 1 {
		t.Errorf("drafted from the report as it is: %+v, %v", f.Rules, err)
	}
	enc, _ = json.Marshal(plain)
	if !strings.Contains(string(enc), w.home) || strings.Contains(string(enc), "AKIA") {
		t.Error("without --redact a path is shown, and a secret never is")
	}
}

// An id is made of words, so a path in one would pass every redaction.
func TestDraft_NoPathIsInAnIDOrAGate(t *testing.T) {
	for _, p := range []string{"/Users/alice/acme", "~/acme", `C:\Users\alice`, "alice@acme.example.com", "../alice"} {
		if got := slug("no", []string{"deploy", p, "push"}); got != "no-deploy-push" {
			t.Errorf("%s: id %q", p, got)
		}
	}
	for word, want := range map[string]int{"jest": 1, gonePath: 0} {
		c := Cluster{Preview: &Preview{MatchedFailures: 2}, Gate: &spec.Gate{ID: "gate-test", Argv: []string{word, "run"}}}
		if f, err := draftSpec(Report{Clusters: []Cluster{c}}); err != nil || len(f.Gates) != want {
			t.Errorf("%s: %d gates, want %d, %v", word, len(f.Gates), want, err)
		}
	}
}

// A project with no remote is named by a digest, never by its folder.
func TestRepo_WithoutARemoteIsADigest(t *testing.T) {
	w := newWorld(t)
	w.file(".git/config", "")
	if rep := w.report(); !strings.HasPrefix(rep.Repo, "path:") || strings.Contains(rep.Repo, "secret") {
		t.Errorf("repo %q", rep.Repo)
	}
}

func TestText_GroupsByBucketAndSaysThePreview(t *testing.T) {
	w := newWorld(t)
	for range 2 {
		w.session(edited("cart.go"), ran(testCmd+" | tail -5", "FAIL"))
		w.session(refused("deploy push shop"))
	}
	clean(w)
	var b bytes.Buffer
	if err := Text(&b, w.report()); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"(gate_spec): 1", "(boundary_policy): 1", "basis: G=0", "$0.04, 2 turns wasted",
		"preview: catches 2 past failures, 0 false blocks across 1 clean session\n", "draft: forbid_command `deploy push"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if strings.Index(out, "(gate_spec)") > strings.Index(out, "(boundary_policy)") {
		t.Error("the buckets are out of order")
	}
}

// Every correction is counted by its kind, one made once too, and the text
// says so in one line. A "no" that answers the agent's question is none.
func TestCorrections_AreCountedByKindAndSaidInOneLine(t *testing.T) {
	w := newWorld(t)
	for range 2 {
		w.session(refused("deploy push shop"))
	}
	for range 3 {
		w.session(edited("cart.go"), step{say: "Changed the cart."}, step{person: "no, keep the old total"})
	}
	w.session(edited("cart.go"), step{person: "[Request interrupted by user]"})
	w.session(step{run: "curl example.com", out: "denied", blocked: true})
	w.session(edited("cart.go"), step{say: "Shall I change the total too?"}, step{person: "no"})
	rep := w.report()
	if want := (Corrections{Interrupted: 1, Rejected: 2, Blocked: 1, PushedBack: 3}); rep.Corrections != want {
		t.Fatalf("corrections %+v, want %+v", rep.Corrections, want)
	}
	enc, err := json.Marshal(rep)
	if want := `"corrections":{"interrupted":1,"rejected":2,"blocked":1,"pushed_back":3}`; err != nil || !strings.Contains(string(enc), want) {
		t.Errorf("no %s in %s, %v", want, enc, err)
	}
	text := func(rep Report) string {
		var b bytes.Buffer
		if err := Text(&b, rep); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	const line = "Corrections: 1 interrupt, 2 refusals, 1 rule block, 3 pushbacks; a call refused more than once can draft a boundary_policy rule, which --out-pack DIR writes\n"
	if out := text(rep); strings.Count(out, line) != 1 {
		t.Errorf("no %q in\n%s", line, out)
	}
	none := newWorld(t)
	clean(none)
	rep = none.report()
	if out := text(rep); rep.Corrections != (Corrections{}) || strings.Contains(out, "Corrections:") {
		t.Errorf("no correction was made, and the report says %+v:\n%s", rep.Corrections, out)
	}
}

func TestWritePack_WritesDraftsThatParseAndNeverOverAFile(t *testing.T) {
	w := newWorld(t)
	for range 2 {
		w.session(edited("cart.go"), ran(testCmd+" | tail -5", "FAIL"))
		w.session(refused("deploy push shop"))
	}
	for range 4 {
		w.session(failed("report build q3", "Exit code 1\nthe quarter needs a year"), ran("report build q3 2026", "ok"))
	}
	rep := w.report()
	dir := filepath.Join(t.TempDir(), "new", "pack")
	if err := WritePack(dir, rep); err != nil {
		t.Fatal(err)
	}
	read := func(name string) []byte {
		p := filepath.Join(dir, filepath.FromSlash(name))
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
			t.Errorf("%s has mode %v", name, info.Mode().Perm())
		}
		return b
	}
	f, _, err := spec.Parse(read(PackSpec))
	if err != nil || len(f.Gates) != 1 || len(f.Rules) != 1 {
		t.Errorf("the draft: %v, %+v", err, f)
	}
	var k struct {
		Rows []struct{ Status, Kind string }
	}
	if err := json.Unmarshal(read(PackKnowledge), &k); err != nil || len(k.Rows) != 1 || k.Rows[0].Status != "candidate" || k.Rows[0].Kind != "lesson" {
		t.Errorf("candidates: %v, %+v", err, k)
	}
	var back Report
	if err := json.Unmarshal(read(PackReport), &back); err != nil || back.Schema != 1 || len(back.Clusters) != 3 {
		t.Errorf("the report: %v, schema %d, %d clusters", err, back.Schema, len(back.Clusters))
	}
	if es, _ := os.ReadDir(dir); len(es) != 3 {
		t.Errorf("the pack holds %v", es)
	}

	// A draft edited by hand stands.
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(PackSpec)), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, PackReport)); err != nil {
		t.Fatal(err)
	}
	if err := WritePack(dir, rep); !errors.Is(err, ErrPackExists) {
		t.Errorf("over an edited draft: %v", err)
	}
	if string(read(PackSpec)) != "mine" {
		t.Error("the edited draft was replaced")
	}
	if _, err := os.Stat(filepath.Join(dir, PackReport)); err == nil {
		t.Error("a refused pack wrote a file")
	}
}

// tree is every file under dir with its bytes, mode and time.
func tree(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		b.WriteString(p + " " + info.Mode().String() + " " + info.ModTime().String())
		if !e.IsDir() {
			c, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			b.Write(c)
		}
		b.WriteString("\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// A question writes nothing: not a store where there is none, not a key where
// a store has lost its own, and not a byte of a store that is whole. What a
// whole store holds of steer notes is read.
func TestRun_WritesNothingAndReadsWhatTheAgentWasTold(t *testing.T) {
	w := newWorld(t)
	var ids []string
	for range 4 {
		ids = append(ids, w.session(failed("report build q3", "Exit code 1\nthe quarter needs a year"), ran("report build q3 2026", "ok")))
	}
	before := tree(t, w.home)
	if c := only(t, w.report()); c.Basis.A || c.Escalate {
		t.Errorf("with no store: %+v", c.Basis)
	}
	if tree(t, w.home) != before {
		t.Fatal("a run with no store wrote under the home")
	}

	root := w.options().StoreRoot
	st, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	for i, state := range []string{"delivered", "suppressed"} {
		dir := st.RunDir(ids[i])
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, store.FileSteer), []byte(`{"type":"steer","state":"`+state+`"}`+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before = tree(t, w.home)
	c := only(t, w.report())
	if !c.Basis.A || c.Basis.Exposed != 1 || !c.Escalate || !strings.Contains(c.Action, "eval") {
		t.Errorf("one session was told: %+v, %q", c.Basis, c.Action)
	}
	if tree(t, w.home) != before {
		t.Error("a run wrote to the store")
	}

	if err := os.Remove(filepath.Join(root, store.FileInstallKey)); err != nil {
		t.Fatal(err)
	}
	before = tree(t, w.home)
	w.report()
	if tree(t, w.home) != before {
		t.Error("a run made a key for a store that had lost its own")
	}
}

// The studio compiles a finding only on a real pull request and fix. They are
// there where the session printed them for this repository, and never made up.
func TestFinding_CarriesOnlyWhatTheSessionShowed(t *testing.T) {
	w := newWorld(t)
	w.file(specFile, `{"rashomon_spec":1,"gates":[{"id":"unit","kind":"test","argv":["go","test"]}]}`)
	w.indexed("abababababab")
	broke(w)
	w.session(ran(testCmd, "ok"), edited("cart.go"), failed(testCmd, failText), edited("total.go"), ran(testCmd, "ok"),
		ran("git commit -am fix", "[topic 1a2b3c4] fix\n 1 file changed"),
		ran("gh pr create", "https://git.example.com/acme/shop/pull/17"))
	rep := w.report()
	if len(rep.Findings) != 1 {
		t.Fatalf("%+v", rep.Findings)
	}
	f := rep.Findings[0]
	if f.PR != 17 || f.Fix != "1a2b3c4" || join(f.Paths) != "total.go" || f.Check.Name != "go test" || f.Check.Conclusion != "failure" ||
		!strings.Contains(f.Check.Log, "total is") || f.Check.At.IsZero() || f.Clause == "" {
		t.Errorf("%+v", f)
	}
	w2 := newWorld(t)
	for range 2 {
		w2.session(refused("deploy push shop"), ran("git commit -am fix", "[topic 1a2b3c4] fix"),
			ran("gh pr create", "https://git.example.com/acme/elsewhere/pull/9"))
	}
	if rep := w2.report(); len(rep.Findings) != 1 || rep.Findings[0].PR != 0 {
		t.Errorf("another repository's pull request: %+v", rep.Findings)
	}
}

func TestSlugIsASpecID(t *testing.T) {
	for _, words := range [][]string{{"git", "push", "--force"}, {"db/Migrations"}, {strings.Repeat("long ", 30)}, {"--"}, {"über"}} {
		id := slug("no", words)
		f := spec.File{RashomonSpec: 1, Rules: []spec.Rule{{ID: id, Kind: "protect_path", Why: "w", HardControl: "h", Paths: []string{"a/**"}}}}
		b, _ := json.Marshal(f)
		if _, _, err := spec.Parse(b); err != nil {
			t.Errorf("%q from %q: %v", id, words, err)
		}
	}
}
