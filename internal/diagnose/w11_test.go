package diagnose

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// redacted is the report as --redact makes it.
func (w *world) redacted() Report {
	w.t.Helper()
	o := w.options()
	o.Redact = true
	rep, err := Run(o)
	if err != nil {
		w.t.Fatal(err)
	}
	return rep
}

// TestRoute_ARefusalWhoseNameOpensWithASignIsABoundary (W11-A2-H1): a rule's
// id is made of a word that opens with a sign, or of one after a word a path
// took out. Break: read the id's last byte before its length, and Run panics.
func TestRoute_ARefusalWhoseNameOpensWithASignIsABoundary(t *testing.T) {
	for _, tc := range []struct {
		act   step
		draft string
	}{
		{refusedEdit(".circleci/config.yml"), ".circleci/**"},
		{refused("./deploy.sh --force"), "./deploy.sh --force"},
	} {
		w := newWorld(t)
		w.session(ran("./deploy.sh", "ok")) // so the rule has to name the flag
		w.session(tc.act)
		w.session(tc.act)
		c := only(t, w.report())
		if c.Bucket != BoundaryPolicy || c.Rule == nil || c.Preview.MatchedFailures != 2 {
			t.Fatalf("%s: %+v, rule %+v", tc.draft, c, c.Rule)
		}
		if got := join(matched(c.Rule)); got != tc.draft {
			t.Errorf("the rule holds %q, want %q", got, tc.draft)
		}
	}
}

// TestMask_ACheckTypedPropertyIsInNoGateIDTitleOrPack (W11-A2-H2): a check's
// shortest words can hold a property typed before its goal. The check is titled
// with <*> there, no gate is drafted of it, and the report says why, whether the
// check was masked or is the one a claim is held against. Break: draft the gate
// whatever its words are, or title the check with its words as typed.
func TestMask_ACheckTypedPropertyIsInNoGateIDTitleOrPack(t *testing.T) {
	const word = "hunter" + "2"
	for cmd, shown := range map[string]string{
		"mvn -Ddb.password=" + word + " test": "mvn -D<*> test",
		"mvn -Ddb.pass=" + word + " test":     "mvn -D<*> test",
		"./gradlew -PdbPwd=" + word + " test": "./gradlew -P<*> test",
	} {
		masked := newWorld(t)
		for range 2 {
			masked.session(edited("cart.go"), ran(cmd+" 2>&1 | tail -5", "FAIL"))
		}
		claimed := newWorld(t)
		for range 2 {
			claimed.session(edited("cart.go"), step{say: "Done. All tests pass."})
		}
		claimed.session(edited("cart.go"), ran(cmd, "ok"))
		for kind, w := range map[string]*world{kindMasked: masked, kindClaim: claimed} {
			rep := w.report()
			c := only(t, rep)
			if c.Kind != kind || c.Bucket != GateSpec || c.Gate != nil || c.Preview != nil || !strings.Contains(c.Action, "by hand") {
				t.Errorf("%s: %+v, gate %+v; want a %s with no gate drafted, and why", cmd, c, c.Gate, kind)
			}
			if want := shown + " ran with its result thrown away"; kind == kindMasked && c.Title != want {
				t.Errorf("%s: title %q, want %q", cmd, c.Title, want)
			}
			for name, rep := range map[string]Report{"plain": rep, "redacted": w.redacted()} {
				for form, text := range everyForm(t, rep) {
					if strings.Contains(text, word) {
						t.Errorf("%s: %s %s holds the typed word:\n%s", cmd, name, form, text)
					}
				}
			}
		}
	}
}

// TestMask_AnOrdinaryCheckKeepsItsGate: the words of the checks people run are
// ones the lists know, so what a typed property costs, they do not pay. Control
// for the test above.
func TestMask_AnOrdinaryCheckKeepsItsGate(t *testing.T) {
	for _, check := range []string{"go test", "go build", "mvn test", "mvn -q test", "gradle test", "./gradlew test", "npm test", "npm run test",
		"yarn test", "pnpm test", "npx jest", "pytest", "python -m pytest", "python3 -m unittest", "uv run pytest", "poetry run pytest", "tox",
		"cargo test", "cargo build", "make test", "bundle exec rspec", "rake test", "dotnet test", "swift test", "vendor/bin/phpunit", "mix test",
		"bazel test", "ctest", "bun test", "npx tsc"} {
		w := newWorld(t)
		for range 2 {
			w.session(edited("cart.go"), ran(check+" 2>&1 | tail -5", "FAIL"))
		}
		c := only(t, w.report())
		if c.Gate == nil || join(c.Gate.Argv) != check || c.Title != check+" ran with its result thrown away" {
			t.Errorf("%s: title %q, gate %+v; want both of the check as it is", check, c.Title, c.Gate)
		}
	}
}

// TestText_APathPutsNoControlByteOnTheTerminal (W11-A2-M1): a folder's name
// may hold any byte, and the text prints none that a terminal obeys. Break:
// print the cluster's folder, a rule's paths, a draft's words or the
// repository's name as they are.
func TestText_APathPutsNoControlByteOnTheTerminal(t *testing.T) {
	const wipe = "\x1b[2J"
	w := newWorld(t)
	w.session(refusedEdit("a" + wipe + "/config.yml"))
	w.session(refusedEdit("a" + wipe + "/config.yml"))
	rep := w.report()
	c := only(t, rep)
	if !strings.Contains(c.Where, wipe) || c.Rule == nil || !strings.Contains(join(c.Rule.Paths), wipe) {
		t.Fatalf("premise: the folder is in the cluster and its rule: %+v, rule %+v", c, c.Rule)
	}
	text := func(rep Report) string {
		var b bytes.Buffer
		if err := Text(&b, rep); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	if out := text(rep); strings.Contains(out, "\x1b") || !strings.Contains(out, "a [2J/**") {
		t.Errorf("the folder is not in the text as words alone:\n%q", out)
	}

	rep.Repo, rep.Warnings = "acme"+wipe, []string{"no " + wipe}
	gate, rule := drafting(t).report(), rep.Clusters[0]
	for _, c := range gate.Clusters {
		if c.Gate != nil {
			c.Gate.Argv = []string{"make", wipe}
			rep.Clusters = append(rep.Clusters, c)
			rep.BucketCounts[c.Bucket]++
		}
		if c.Rule != nil {
			c.Rule.Command.Argv = []string{"make", wipe}
			rep.Clusters = append(rep.Clusters, c)
			rep.BucketCounts[c.Bucket]++
		}
	}
	if len(rep.Clusters) != 3 || rule.Rule == nil {
		t.Fatalf("premise: %d clusters, want a path rule, a gate and a command rule", len(rep.Clusters))
	}
	if out := text(rep); strings.Contains(out, "\x1b") || strings.Count(out, "`make [2J`") != 2 {
		t.Errorf("a draft's words, a warning or the repository's name reach the terminal as they are:\n%q", out)
	}
}

// TestRepo_ALocalOriginIsADigest (W11-A2-M2): an origin that is a folder of
// this machine is named by a digest, in every form that leaves the package.
// Break: keep the path as the repository's name, which passes no redaction.
func TestRepo_ALocalOriginIsADigest(t *testing.T) {
	seen := map[string]bool{}
	for _, url := range []string{
		"/Users/alice/clients/acme/billing.git",
		"file:///Users/alice/clients/acme/billing.git",
		"file://localhost/Users/alice/clients/acme/billing.git",
		"C:/Users/alice/clients/acme/billing.git",
	} {
		w := newWorld(t)
		w.file(".git/config", "[remote \"origin\"]\n\turl = "+url+"\n")
		clean(w)
		rep := w.redacted()
		if id, ok := strings.CutPrefix(rep.Repo, "path:"); !ok || len(id) != 64 {
			t.Errorf("%s: repo %q, want path: and a digest", url, rep.Repo)
		}
		if strings.HasPrefix(url, "/Users/") || strings.HasPrefix(url, "file:///") {
			seen[rep.Repo] = true
		}
		for form, text := range everyForm(t, rep) {
			if strings.Contains(text, "alice") || strings.Contains(text, "billing") {
				t.Errorf("%s: %s names the folder:\n%s", url, form, text)
			}
		}
	}
	if len(seen) != 1 {
		t.Errorf("one folder has %d names: %v", len(seen), seen)
	}
}

// TestFinding_NamesOnlyThePullRequestTheCommitWentTo (W11-A2-M4): the pull
// request of a fix is one of this repository that a command that opens or
// updates one printed, and it is the last commit's. Break: take the first link
// of any repository, take one a look at a pull request printed, or give it to
// every commit before it.
func TestFinding_NamesOnlyThePullRequestTheCommitWentTo(t *testing.T) {
	const own, other = "https://git.example.com/acme/shop/pull/", "https://git.example.com/acme/elsewhere/pull/"
	commit := ran("git commit -am fix", "[topic 1a2b3c4] fix")
	for _, tc := range []struct {
		name string
		then []step
		pr   int
	}{
		{"opened after another repository's", []step{commit, ran("gh pr create -R acme/elsewhere", other+"9"), ran("gh pr create --fill", own+"17")}, 17},
		{"both in one output", []step{commit, ran("gh pr create --fill", "see "+other+"9\n"+own+"17")}, 17},
		{"pushed", []step{commit, ran("git push origin topic", "remote: "+own+"17")}, 17},
		{"opened on the commit's own line", []step{ran("git commit -am fix && git push && gh pr create --fill", "[topic 1a2b3c4] fix\n"+own+"17")}, 17},
		{"opened, then another", []step{commit, ran("gh pr create --fill", own+"17"), ran("gh pr create --fill", own+"18")}, 17},
		{"looked at", []step{commit, ran("gh pr view 12", own+"12")}, 0},
		{"talked of", []step{commit, ran("echo gh pr create", own+"12")}, 0},
		{"of a later commit", []step{commit, ran("git commit -am more", "[topic 5d6e7f8] more"), ran("gh pr create --fill", own+"17")}, 0},
	} {
		w := newWorld(t)
		for range 2 {
			w.session(append([]step{refused("deploy push shop")}, tc.then...)...)
		}
		rep := w.report()
		if len(rep.Findings) != 1 || rep.Findings[0].Fix != "1a2b3c4" || rep.Findings[0].PR != tc.pr {
			t.Errorf("%s: findings %+v, want the fix 1a2b3c4 in pull request %d", tc.name, rep.Findings, tc.pr)
		}
	}
}

// TestRoute_AFailureIsLaidToTheCompactionThatDroppedARule (W11-A2-M5): a
// failure after a compaction that kept every rule, and before one that dropped
// one, came after no loss. Break: measure from the session's first compaction.
func TestRoute_AFailureIsLaidToTheCompactionThatDroppedARule(t *testing.T) {
	const rule = "Never edit the generated client by hand."
	typed := step{person: rule}
	kept, lost := step{summary: "Work so far. The person said: " + rule}, step{summary: "Totals are summed; next is the invoice."}
	bad, fixed := failed("report build q3", "Exit code 1\nthe quarter needs a year"), ran("report build q3 2026", "ok")
	for _, tc := range []struct {
		name  string
		steps []step
		laid  bool
	}{
		{"before the loss", []step{typed, kept, bad, fixed, lost}, false},
		{"after the loss", []step{typed, kept, lost, bad, fixed}, true},
		{"after no loss", []step{typed, kept, bad, fixed}, false},
	} {
		w := newWorld(t)
		w.session(tc.steps...)
		w.session(tc.steps...)
		c := only(t, w.report())
		if got := strings.Contains(c.Reason, "after a compaction"); got != tc.laid || got != (c.Bucket == ContinuityDelivery) {
			t.Errorf("%s: %s, %q; laid to the compaction is %t, want %t", tc.name, c.Bucket, c.Reason, got, tc.laid)
		}
	}
}

// TestExternal_CountsTheWindowAlone (W11-A2-L1): a session's file holds more
// than the window. Break: count every failure of the file.
func TestExternal_CountsTheWindowAlone(t *testing.T) {
	w := newWorld(t)
	id := w.session(ran("make generate", "ok"))
	p := filepath.Join(w.home, ".claude", "projects", dashed(w.project), id+".jsonl")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	call := func(at time.Time, failed bool) string {
		n++
		stamp := at.Add(time.Duration(n) * time.Second).Format(time.RFC3339Nano)
		return fmt.Sprintf(`{"type":"assistant","sessionId":%q,"cwd":%q,"timestamp":%q,"message":{"role":"assistant","content":[{"type":"tool_use","id":"x%d","name":"mcp__crm__find","input":{"q":"x"}}]}}`+"\n"+
			`{"type":"user","sessionId":%q,"cwd":%q,"timestamp":%q,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"x%d","is_error":%t,"content":"boom"}]}}`+"\n",
			id, w.project, stamp, n, id, w.project, stamp, n, failed)
	}
	old, late := now.AddDate(0, 0, -60), now.Add(-time.Hour)
	lines := call(old, true) + call(old, false) + string(b) + call(late, true) + call(late, false)
	if err := os.WriteFile(p, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, now, now); err != nil {
		t.Fatal(err)
	}
	if rep := w.report(); rep.External != 1 {
		t.Errorf("%d failures of outside tools in 30 days, want 1", rep.External)
	}
	o := w.options()
	o.Days = 90
	if rep, err := Run(o); err != nil || rep.External != 2 {
		t.Errorf("control: %d failures in 90 days, want 2, %v", rep.External, err)
	}
}

// TestRun_SaysWhichSessionsItCouldNotList (W11-A2-L4): one agent's folder that
// does not open leaves a report of the others' sessions that says it is not
// whole. A file stands where the folder should: it fails for every user.
// Break: drop the listing's error where another agent's sessions were read.
func TestRun_SaysWhichSessionsItCouldNotList(t *testing.T) {
	w := newWorld(t)
	clean(w)
	if rep := w.report(); len(rep.Warnings) != 0 {
		t.Fatalf("premise: every folder opens, and the report warns %q", rep.Warnings)
	}
	p := filepath.Join(w.home, ".codex", "sessions")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	rep := w.redacted()
	if rep.SessionsScanned != 1 || len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], "incomplete") {
		t.Fatalf("%d sessions, warnings %q; want one and one", rep.SessionsScanned, rep.Warnings)
	}
	for form, text := range everyForm(t, rep) {
		if strings.Contains(text, w.home) {
			t.Errorf("%s names the home folder:\n%s", form, text)
		}
		if (form == "text" || form == "--json") && !strings.Contains(text, "The report is incomplete") {
			t.Errorf("%s does not say the report is incomplete:\n%s", form, text)
		}
	}
}

// TestWritePack_AnOversizedFileLeavesNothing (W11-A2-L5): the size of every
// file is known before the first is written. Break: leave it to the write, and
// the two files before the report stay and refuse the next pack.
func TestWritePack_AnOversizedFileLeavesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pack")
	rep := Report{Clusters: []Cluster{{Evidence: strings.Repeat("x", packMax)}}}
	if err := WritePack(dir, rep); err == nil || !strings.Contains(err.Error(), PackReport) {
		t.Errorf("a report over the cap: %v, want an error that names it", err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Errorf("the refused pack left its folder: %v", err)
	}
	if err := WritePack(dir, Report{}); err != nil {
		t.Errorf("a pack of a size that fits, after it: %v", err)
	}
}

// TestExposed_CountsTheWindowAlone (W11-A2-L6): a note given before the window
// is none that reached the sessions of it, and a line with no stamp is in it.
// Break: count every delivered line of the session's log.
func TestExposed_CountsTheWindowAlone(t *testing.T) {
	w := newWorld(t)
	st, err := store.Open(w.options().StoreRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{
		fmt.Sprintf(`,"at_unix_ms":%d`, now.AddDate(0, 0, -60).UnixMilli()),
		fmt.Sprintf(`,"at_unix_ms":%d`, now.Add(-time.Hour).UnixMilli()),
		"",
	} {
		id := w.session(failed("report build q3", "Exit code 1\nthe quarter needs a year"), ran("report build q3 2026", "ok"))
		if err := os.MkdirAll(st.RunDir(id), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(st.RunDir(id), store.FileSteer), []byte(`{"type":"steer","state":"delivered"`+at+"}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if c := only(t, w.report()); c.Sessions != 3 || c.Basis.Exposed != 2 {
		t.Errorf("%d of %d sessions were told, want 2 of 3", c.Basis.Exposed, c.Sessions)
	}
}

// TestRun_AMalformedSpecIsNoneAndSaidSo (W11-A2-L7): the report needs no spec.
// Break: return the parse's error, and there is no report.
func TestRun_AMalformedSpecIsNoneAndSaidSo(t *testing.T) {
	w := newWorld(t)
	w.file(specFile, "{")
	clean(w)
	rep := w.report()
	if rep.SpecPresent || rep.SessionsScanned != 1 || len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], specFile) {
		t.Errorf("spec %t, %d sessions, warnings %q; want none, one, and one that names the spec", rep.SpecPresent, rep.SessionsScanned, rep.Warnings)
	}
	if out := everyForm(t, rep)["text"]; !strings.Contains(out, "Warning: The report is made as if there were no "+specFile) {
		t.Errorf("the text does not say so:\n%s", out)
	}
}
