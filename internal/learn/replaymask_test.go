package learn

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// The replay's mask (replaymask.go) against a password a person typed. A
// row is a failing act as the detector holds it: the program and the verb
// as commandSig reads the command, the template as the fingerprint's mask
// writes the error line (the punctuation at a word's ends cut, a word's
// inner ':' and '=' kept), the command's words as commandWords splits them
// (segments, then fields), and the words the passing run added.

// maskPW is a password of plain lower-case letters that no list holds: the
// secret screen passes it (one case and no digit make no entropy run, and no
// secret's name stands before it unless a row puts one there), so only the
// mask keeps it from printing. maskPWWide is one of letters outside ASCII.
const (
	maskPW     = "marigoldvessel"
	maskPWWide = "s\u00e4kerhetsord"
)

type maskRow struct {
	name          string
	program, verb string
	scope         episode.Scope
	template      string
	words, added  []string
}

func (r maskRow) key(fp string) episode.Key {
	return episode.Key{V: episode.KeyVersion, Kind: episode.ActFailure, Scope: r.scope, FP: fp,
		FPV: episode.FingerprintVersion, Act: episode.ActSig{Class: trace.ActExec, Program: r.program, Verb: r.verb}}
}

func (r maskRow) res() *episode.Resolution {
	if r.added == nil {
		return nil
	}
	return &episode.Resolution{Added: r.added}
}

// maskLeak is the first password s holds, in any case, or "".
func maskLeak(s string) string {
	low := strings.ToLower(s)
	for _, pw := range []string{maskPW, maskPWWide} {
		if strings.Contains(low, pw) {
			return pw
		}
	}
	return ""
}

// hiddenRows put the password in every place its route reaches; none of
// them may print it.
var hiddenRows = []maskRow{
	{name: "-p WORD", program: "mysql", verb: "root", template: "access denied for user root",
		words: []string{"mysql", "-u", "root", "-p", maskPW, "app"}, added: []string{"-p", maskPW}},
	{name: "-pWORD, repeated as pWORD and (WORD)", program: "mysql", verb: "root",
		template: "unknown database p" + maskPW + " " + maskPW,
		words:    []string{"mysql", "-u", "root", "-p" + maskPW}, added: []string{"-p" + maskPW}},
	{name: "--secret WORD", program: "gh", verb: "secret set", template: "invalid value " + maskPW,
		words: []string{"gh", "secret", "set", "--secret", maskPW}, added: []string{"--secret", maskPW}},
	{name: "--password WORD", program: "docker", verb: "login", template: "login failed for " + maskPW,
		words: []string{"docker", "login", "-u", "admin", "--password", maskPW}, added: []string{"--password", maskPW}},
	{name: "--password=WORD, repeated as pass=WORD", program: "docker", verb: "login",
		template: "rejected pass=" + maskPW + " password=" + maskPW,
		words:    []string{"docker", "login", "--password=" + maskPW}, added: []string{"--password=" + maskPW}},
	{name: "-u USER:WORD, repeated as USER:WORD", program: "curl", verb: "admin:" + maskPW,
		template: "user admin:" + maskPW + " not allowed",
		words:    []string{"curl", "-u", "admin:" + maskPW, "https://h.example.test/v1"}, added: []string{"-u", "admin:" + maskPW}},
	{name: "PASSWORD WORD in the error alone", program: "make", verb: "login",
		template: "PASSWORD " + maskPW + " rejected", words: []string{"make", "login"}},
	{name: "echo WORD | sudo -S", program: "echo", verb: maskPW, template: "Sorry try again",
		words: []string{"echo", maskPW, "sudo", "-S", "apt", "install"}},
	{name: "TOKEN=$(echo WORD | base64) docker push", program: maskPW, template: "unauthorized authentication required",
		words: []string{"TOKEN=$(echo", maskPW, "base64)", "docker", "push", "registry.example.test/app"},
		added: []string{"--all-tags"}},
	{name: "AUTH=$(curl -s -u name:WORD URL) tool start", program: "-s", verb: "name:" + maskPW, template: "login required",
		words: []string{"AUTH=$(curl", "-s", "-u", "name:" + maskPW, "https://h.example.test)", "tool", "start"}},
	{name: "sshpass -p WORD ssh", program: "sshpass", verb: maskPW + " ssh", template: "Permission denied please try again",
		words: []string{"sshpass", "-p", maskPW, "ssh", "deploy@h.example.test", "uptime"}},
	{name: "redis-cli -a WORD ping", program: "redis-cli", verb: maskPW + " ping",
		template: "WRONGPASS invalid username-password pair", words: []string{"redis-cli", "-a", maskPW, "ping"}},
	{name: "wrong password: WORD in the error alone", program: "make", verb: "deploy",
		template: "deploy error wrong password " + maskPW, words: []string{"make", "deploy"}},
	{name: "invalid api-key WORD in the error alone", program: "make", verb: "deploy",
		template: "deploy error invalid api-key " + maskPW, words: []string{"make", "deploy"}},
	{name: "unrecognized arguments: --pass WORD", program: "python", verb: "deploy",
		template: "deploy error unrecognized arguments pass " + maskPW,
		words:    []string{"python", "-m", "deploy", "--pass", maskPW}, added: []string{"--password"}},
	{name: "-p abc&WORD: command not found", program: "x", verb: "abc", template: "command not found " + maskPW,
		words: []string{"x", "-p", "abc", maskPW}},
	{name: "a password of letters outside ASCII", program: "mysql", verb: "root", template: "bad value " + maskPWWide,
		words: []string{"mysql", "-u", "root", "-p", maskPWWide}, added: []string{"-p", maskPWWide}},
}

// keptRows hold nothing a person typed, and print as 1.2 printed them.
var keptRows = []maskRow{
	{name: "go test, with a path, a file and flags added", program: "go", verb: "test",
		scope: episode.Scope{Dir: "internal/episode", Ext: ".go"}, template: "FAIL <*> build failed",
		words: []string{"go", "test", "./internal/episode/..."},
		added: []string{"-race", "./...", "tests/unit/test_x.py", "--no-verify"}},
	{name: "npm run build", program: "npm", verb: "run build", template: "npm error Missing script build",
		words: []string{"npm", "run", "build"}},
	{name: "python -m pytest", program: "python", verb: "pytest", template: "No such file or directory",
		words: []string{"python", "pytest", "tests"}, added: []string{"-m"}},
	{name: "terraform plan -out=FILE", program: "terraform", verb: "plan", template: "Error Missing required argument",
		words: []string{"terraform", "plan", "-out=plan.tfplan"}},
	{name: "a commit message that shares the error's words", program: "git", verb: "commit",
		template: "error failed to push some refs", words: []string{"git", "commit", "-m", "fix error failed build"}},
}

// TestEpisodeText_HidesEveryTypedRoute: no row's password prints, in any
// case, from the program, the verb, the template or the added words.
func TestEpisodeText_HidesEveryTypedRoute(t *testing.T) {
	for i, r := range hiddenRows {
		text := EpisodeText(r.key(fmt.Sprint(i)), r.template, r.words, r.res())
		if pw := maskLeak(text); pw != "" {
			t.Errorf("%s: prints %q:\n%s", r.name, pw, text)
		}
	}
}

// TestEpisodeText_KeepsWhatNoOneTyped: a row with nothing typed in it prints
// word for word as 1.2 printed it.
func TestEpisodeText_KeepsWhatNoOneTyped(t *testing.T) {
	for i, r := range keptRows {
		k := r.key(fmt.Sprint(i))
		if got, want := EpisodeText(k, r.template, r.words, r.res()), statement(k, r.template, r.res()); got != want {
			t.Errorf("%s:\n got %s\nwant %s", r.name, got, want)
		}
	}
}

// TestEpisodeText_FiveRoutes is the five routes by which a typed password
// reached a statement in 1.2, one row each: was is what 1.2 printed (the
// statement under the secret screen, as its Write and Sample screened it),
// now is what prints.
func TestEpisodeText_FiveRoutes(t *testing.T) {
	const tail = " and the same kind of act was run again"
	for _, c := range []struct {
		row      maskRow
		was, now string
	}{
		{maskRow{name: "1, the added words", program: "redis-cli", verb: "ping",
			template: "error NOAUTH Authentication required",
			words:    []string{"redis-cli", "ping"}, added: []string{"-a", maskPW}},
			`redis-cli ping in the whole repository failed with "error NOAUTH Authentication required"` + tail +
				`; the run that passed added "-a marigoldvessel"`,
			`redis-cli <*> in the whole repository failed with "error NOAUTH Authentication required"` + tail +
				`; the run that passed added "-a <*>"`},
		{maskRow{name: "2, the verb", program: "curl", verb: "admin:" + maskPW,
			template: "curl <*> The requested URL returned error <*>",
			words:    []string{"curl", "-u", "admin:" + maskPW, "https://api.example.test/v1/items"}, added: []string{"-L"}},
			`curl admin:marigoldvessel in the whole repository failed with "curl <*> The requested URL returned error <*>"` +
				tail + `; the run that passed added "-L"`,
			`curl <*> in the whole repository failed with "curl <*> The requested URL returned error <*>"` +
				tail + `; the run that passed added "-L"`},
		{maskRow{name: "3, the program", program: maskPW, template: "unauthorized authentication required",
			words: []string{"TOKEN=$(echo", maskPW, "base64)", "docker", "push", "registry.example.test/app"},
			added: []string{"--all-tags"}},
			`marigoldvessel in the whole repository failed with "unauthorized authentication required"` + tail +
				`; the run that passed added "--all-tags"`,
			`<*> in the whole repository failed with "unauthorized authentication required"` + tail +
				`; the run that passed added "--all-tags"`},
		{maskRow{name: "4, an error line that names the secret", program: "make", verb: "deploy",
			template: "deploy error wrong password " + maskPW, words: []string{"make", "deploy"}},
			`make deploy in the whole repository failed with "deploy error wrong password marigoldvessel"` + tail,
			`make deploy in the whole repository failed with "deploy error wrong password <*>"` + tail},
		{maskRow{name: "5, an error line that repeats the command", program: "python", verb: "deploy",
			template: "deploy error unrecognized arguments pass " + maskPW,
			words:    []string{"python", "-m", "deploy", "--pass", maskPW}, added: []string{"--password"}},
			`python deploy in the whole repository failed with "deploy error unrecognized arguments pass marigoldvessel"` +
				tail + `; the run that passed added "--password"`,
			`python deploy in the whole repository failed with "deploy error unrecognized arguments pass <*>"` +
				tail + `; the run that passed added "--password"`},
	} {
		k := c.row.key("r")
		was, _ := secretshape.Redact(statement(k, c.row.template, c.row.res()))
		if was != c.was || !strings.Contains(was, maskPW) {
			t.Errorf("route %s: 1.2 printed\n %s\nwant one that holds the password:\n %s", c.row.name, was, c.was)
		}
		if now := EpisodeText(k, c.row.template, c.row.words, c.row.res()); now != c.now {
			t.Errorf("route %s: prints\n %s\nwant\n %s", c.row.name, now, c.now)
		}
	}
}

// maskSessions are three sessions on three days, each with one episode of
// every row, so that every row's key is a candidate; words false leaves the
// episodes without their command's words.
func maskSessions(rows []maskRow, words bool) []ReplaySession {
	var ss []ReplaySession
	for day, id := range []string{"m1", "m2", "m3"} {
		var eps []episode.Episode
		for i, r := range rows {
			e := episode.Episode{Key: r.key(fmt.Sprint(i)), At: replayT0.AddDate(0, 0, day),
				Template: r.template, Resolution: r.res()}
			if words {
				e.Words = r.words
			}
			eps = append(eps, e)
		}
		ss = append(ss, replaySess(id, day, eps...))
	}
	return ss
}

// TestReplay_PrintsNoTypedRoute: the candidates, the printed report, the
// sampled rows and the label file hold no row's password.
func TestReplay_PrintsNoTypedRoute(t *testing.T) {
	rep := Replay(maskSessions(hiddenRows, true))
	if len(rep.Candidates) != len(hiddenRows) {
		t.Fatalf("%d candidates, want one a row (%d)", len(rep.Candidates), len(hiddenRows))
	}
	for _, c := range rep.Candidates {
		if pw := maskLeak(c.Text); pw != "" {
			t.Errorf("a candidate prints %q: %s", pw, c.Text)
		}
	}
	var out bytes.Buffer
	if err := rep.Write(&out); err != nil {
		t.Fatal(err)
	}
	rows := rep.Sample(3*len(hiddenRows), len(hiddenRows))
	if len(rows) != 4*len(hiddenRows) {
		t.Fatalf("%d sampled rows, want %d", len(rows), 4*len(hiddenRows))
	}
	if err := WriteLabels(&out, rows); err != nil {
		t.Fatal(err)
	}
	if pw := maskLeak(out.String()); pw != "" {
		t.Errorf("the report or the label file prints %q:\n%s", pw, out.String())
	}
}

// TestReplay_MaskingLeavesTheCounts: the command's words change what prints
// and nothing that is counted.
func TestReplay_MaskingLeavesTheCounts(t *testing.T) {
	rows := append(slices.Clone(hiddenRows), keptRows...)
	a, b := Replay(maskSessions(rows, true)), Replay(maskSessions(rows, false))
	if a.Sessions != b.Sessions || a.Keys != b.Keys || a.Seen != b.Seen || a.Occurred != b.Occurred ||
		a.Recurred != b.Recurred || !slices.Equal(a.Kinds, b.Kinds) {
		t.Errorf("counts with words %d %v %d %v %d %d, without %d %v %d %v %d %d",
			a.Sessions, a.Kinds, a.Keys, a.Seen, a.Occurred, a.Recurred,
			b.Sessions, b.Kinds, b.Keys, b.Seen, b.Occurred, b.Recurred)
	}
	evidence := func(r ReplayReport) map[string]Evidence {
		m := map[string]Evidence{}
		for _, c := range r.Candidates {
			m[fmt.Sprint(c.Key)] = c.Evidence
		}
		return m
	}
	if ea, eb := evidence(a), evidence(b); len(ea) != len(rows) || !maps.Equal(ea, eb) {
		t.Errorf("candidates with words %v, without %v", ea, eb)
	}
}

// TestReplay_CandidateHidesALaterEpisodesWord: a key's template is its first
// episode's, and the password only its second episode's command typed is
// hidden in the candidate's text all the same.
func TestReplay_CandidateHidesALaterEpisodesWord(t *testing.T) {
	r := maskRow{program: "docker", verb: "login", template: "login rejected for " + maskPW}
	words := [][]string{{"docker", "login"}, {"docker", "login", "-p", maskPW}, {"docker", "login"}}
	var ss []ReplaySession
	for day, id := range []string{"c1", "c2", "c3"} {
		ss = append(ss, replaySess(id, day, episode.Episode{Key: r.key("c"), At: replayT0.AddDate(0, 0, day),
			Template: r.template, Words: words[day]}))
	}
	cs := Replay(ss).Candidates
	const want = `docker login in the whole repository failed with "login rejected for <*>" and the same kind of act was run again`
	if len(cs) != 1 || cs[0].Text != want {
		t.Errorf("candidates %+v, want one whose text is %s", cs, want)
	}
}

// TestReplayWrite_KeepsTheClosingQuote: the screen redacts a secret at the
// end of the template and keeps the quote after it, in the report and in
// the sampled rows.
func TestReplayWrite_KeepsTheClosingQuote(t *testing.T) {
	const secret = "ghp_" + "abcdefghijklmnopqrstuvwxyz0123456789"
	r := maskRow{program: "git", verb: "push", template: "bad value " + secret}
	var ss []ReplaySession
	for day, id := range []string{"q1", "q2", "q3"} {
		ss = append(ss, replaySess(id, day, episode.Episode{Key: r.key("q"), At: replayT0.AddDate(0, 0, day),
			Template: r.template}))
	}
	rep := Replay(ss)
	var out bytes.Buffer
	if err := rep.Write(&out); err != nil {
		t.Fatal(err)
	}
	const want = `git push in the whole repository failed with "bad value [redacted]" and the same kind of act was run again`
	if !strings.Contains(out.String(), want) {
		t.Errorf("missing %s in\n%s", want, out.String())
	}
	rows := rep.Sample(5, 5)
	if len(rows) != 4 {
		t.Fatalf("%d sampled rows, want 4", len(rows))
	}
	for _, row := range rows {
		if row.Text != want {
			t.Errorf("row %+v, want the text %s", row, want)
		}
	}
}

func TestMaskWord(t *testing.T) {
	for _, c := range []struct {
		w, shown string
		hidden   []string
	}{
		{"go", "go", nil},
		{"-race", "-race", nil},
		{"-p", "-p", nil},
		{"./...", "./...", nil},
		{"tests/unit/test_x.py", "tests/unit/test_x.py", nil},
		{"--no-verify", "--no-verify", nil},
		{"--password", "--password", nil},
		{"--password=" + maskPW, "--password=<*>", []string{maskPW}},
		{"-out=" + maskPW, "-out=<*>", []string{maskPW}},
		{"-p" + maskPW, "-p<*>", []string{maskPW, "-p" + maskPW}},
		{"admin:" + maskPW, "<*>", []string{"admin:" + maskPW}},
		{maskPW, "<*>", []string{maskPW}},
		{"admin:hunter.two", "<*>", []string{"admin:hunter.two"}},
		{"admin@hunter.two", "<*>", []string{"admin@hunter.two"}},
		{"src/main.go:12", "src/main.go:12", nil},
	} {
		if shown, hidden := maskWord(c.w); shown != c.shown || !slices.Equal(hidden, c.hidden) {
			t.Errorf("maskWord(%q) = %q %q, want %q %q", c.w, shown, hidden, c.shown, c.hidden)
		}
	}
}

func TestWordParts(t *testing.T) {
	for w, want := range map[string][]string{
		"-p" + maskPW:         {"p" + maskPW},
		"admin:" + maskPW:     {"admin", maskPW},
		"(" + maskPW + ")":    {maskPW},
		"--Marigold_Vessel--": {"marigold_vessel"},
		"TOKEN=$(echo":        {"token", "echo"},
		maskPWWide + ".":      {maskPWWide},
	} {
		if got := wordParts(w); !slices.Equal(got, want) {
			t.Errorf("wordParts(%q) = %q, want %q", w, got, want)
		}
	}
}

// flagRows hold a password that maskPW's rows do not reach: one with a
// file's shape, on a list or under four letters, after a flag that names a
// secret; one in a user's word shaped like a file; and one whose parts are
// all under four letters. secret is what must not print, in any case.
var flagRows = []struct {
	row    maskRow
	secret string
}{
	{maskRow{name: "--password NAME.EXT, repeated", program: "docker", verb: "login",
		template: "login failed for hunter.two", words: []string{"docker", "login", "--password", "hunter.two"},
		added: []string{"--password", "hunter.two"}}, "hunter"},
	{maskRow{name: "--api-key NAME.EXT, repeated", program: "make", verb: "deploy",
		template: "deploy error invalid value hunter.two", words: []string{"make", "deploy", "--api-key", "hunter.two"},
		added: []string{"--api-key", "hunter.two"}}, "hunter"},
	{maskRow{name: "--password LISTED, repeated", program: "docker", verb: "login",
		template: "login failed for server", words: []string{"docker", "login", "--password", "server"},
		added: []string{"--password", "server"}}, "server"},
	{maskRow{name: "--password SHORT, repeated", program: "docker", verb: "login",
		template: "login failed for abc", words: []string{"docker", "login", "--password", "abc"},
		added: []string{"--password", "abc"}}, "abc"},
	{maskRow{name: "-u USER:NAME.EXT, repeated", program: "curl", verb: "admin:hunter.two",
		template: "user admin:hunter.two not allowed",
		words:    []string{"curl", "-u", "admin:hunter.two", "https://h.example.test/v1"},
		added:    []string{"-u", "admin:hunter.two"}}, "hunter"},
	{maskRow{name: "-p 'ab!cd#ef', repeated", program: "mysql", verb: "root", template: "invalid value ab!cd#ef",
		words: []string{"mysql", "-u", "root", "-p", "ab!cd#ef"}}, "ab!cd#ef"},
}

// TestEpisodeText_HidesTheValueAfterASecretFlag: no flagRows password
// prints, from a sampled row's text, a candidate's, the report or the label
// file.
func TestEpisodeText_HidesTheValueAfterASecretFlag(t *testing.T) {
	var rows []maskRow
	for i, c := range flagRows {
		text := EpisodeText(c.row.key(fmt.Sprint(i)), c.row.template, c.row.words, c.row.res())
		if strings.Contains(strings.ToLower(text), c.secret) {
			t.Errorf("%s: prints %q:\n%s", c.row.name, c.secret, text)
		}
		rows = append(rows, c.row)
	}
	rep := Replay(maskSessions(rows, true))
	if len(rep.Candidates) != len(rows) {
		t.Fatalf("%d candidates, want one a row (%d)", len(rep.Candidates), len(rows))
	}
	var out bytes.Buffer
	for _, c := range rep.Candidates {
		out.WriteString(c.Text + "\n")
	}
	if err := rep.Write(&out); err != nil {
		t.Fatal(err)
	}
	if err := WriteLabels(&out, rep.Sample(3*len(rows), len(rows))); err != nil {
		t.Fatal(err)
	}
	for _, c := range flagRows {
		if strings.Contains(strings.ToLower(out.String()), c.secret) {
			t.Errorf("%s: a candidate, the report or the label file prints %q:\n%s", c.row.name, c.secret, out.String())
		}
	}
}

// TestSecretFlag: a flag with no value of its own names a secret as the
// screen's names read with '-' as '_'; a bare word never does.
func TestSecretFlag(t *testing.T) {
	for w, want := range map[string]bool{
		"--password": true, "--api-key": true, "--access-key": true, "--auth": true, "--pass": true,
		"-token": true, "--token=": true,
		"--password=x": false, "-p": false, "-u": false, "secret": false, "password": false,
		"--author": false, "--passive": false, "--verbose": false,
	} {
		if got := secretFlag(w); got != want {
			t.Errorf("secretFlag(%q) = %v, want %v", w, got, want)
		}
	}
}

// TestMaskAdded_ABareWordNamesNoSecret: in gh secret set NAME, secret is no
// flag, so set prints.
func TestMaskAdded_ABareWordNamesNoSecret(t *testing.T) {
	got := maskAdded([]string{"gh", "secret", "set", "NAME"})
	if want := []string{"gh", "<*>", "set", "<*>"}; !slices.Equal(got, want) {
		t.Errorf("maskAdded = %q, want %q", got, want)
	}
}

// TestHideCommand_LooksForAWholeStringOnlyWithASignInside: a hidden main is
// no part of domain and has no sign inside, so domain prints; ab!cd#ef has
// a sign inside and no part of four letters, so it is looked for whole.
func TestHideCommand_LooksForAWholeStringOnlyWithASignInside(t *testing.T) {
	for _, c := range []struct {
		template string
		words    []string
		want     string
	}{
		{"cannot push to domain", []string{"git", "push", "origin", "main"}, "cannot push to domain"},
		{"invalid value ab!cd#ef", []string{"mysql", "-u", "root", "-p", "ab!cd#ef"}, "invalid value <*>"},
		{"user AB!CD#EF.", []string{"x", "-p", "(ab!cd#ef)"}, "user <*>"},
	} {
		if got := hideCommand(c.template, c.words); got != c.want {
			t.Errorf("hideCommand(%q, %q) = %q, want %q", c.template, c.words, got, c.want)
		}
	}
}
