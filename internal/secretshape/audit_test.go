package secretshape

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

// The W7-Audit-3 findings in this package, one test each: H2 (a token beside
// punctuation), M5 (the key rule's names with dashes, an Authorization
// header that is not a bearer's, user-info with no user, a bare value with
// blanks in it), M6 (a line of many matches) and L5 (the newer prefixes and a
// private key's block).

// wrappers are the ways a value stands in a line of code or of a payload,
// with punctuation touching it on one side or both.
var wrappers = []func(string) string{
	func(v string) string { return `"` + v + `"` },
	func(v string) string { return `"` + v + `",` },
	func(v string) string { return `'` + v + `';` },
	func(v string) string { return "`" + v + "`" },
	func(v string) string { return `(` + v + `)` },
	func(v string) string { return `[` + v + `],` },
	func(v string) string { return `{` + v + `}` },
	func(v string) string { return `<` + v + `>` },
	func(v string) string { return `["` + v + `"]` },
	func(v string) string { return `\"` + v + `\"` },
	func(v string) string { return `a,` + v + `;b` },
}

// TestW7H2_ATokenBesidePunctuationIsScreened (W7-Audit-3 H2): a hex or
// base36 token that a quote, a comma, a bracket, a backtick or a semicolon
// touches is redacted as it is bare. The entropy test reads its alphabet
// from every character of a run, so one such character put a hex token in
// the 64 column and `"<40 hex>",` was kept, the 40- and 64-hex rule with it.
// The random shapes are REC-7's canaries, at their bare shares; what is kept
// bare is kept wrapped, a digest under its algorithm's directory included.
func TestW7H2_ATokenBesidePunctuationIsScreened(t *testing.T) {
	hex40 := "da39a3ee5e6b4b0d3255bfef95601890afd80709"
	hex64 := strings.Repeat("0123456789abcdef", 4)
	base36 := "q8zr4lmp0xt7vk2nw9yb3chdj5sf1gre"
	for _, v := range []string{hex40, hex64, base36, strings.ToUpper(hex40), "q8Zr4LmP0xT7vK2nW9yB3cHdJ5sF1gRe"} {
		for i, wrap := range wrappers {
			if out, n := Redact(wrap(v)); out != Redacted || n != 1 {
				t.Errorf("wrapper %d: Redact(%q) = (%q, %d), want it redacted whole", i, wrap(v), out, n)
			}
		}
	}
	for _, tc := range []struct{ in, want string }{
		{`ids = ["` + hex40 + `", "` + hex40 + `"]`, "ids = " + Redacted + " " + Redacted},
		{`{"sha": "` + hex40 + `", "name": "x"}`, `{"sha": ` + Redacted + ` "name": "x"}`},
		{"run(`" + base36 + "`) // done", "" + Redacted + " // done"},
		{`body: "line one\n` + hex40 + `\nline three"`, `body: "line ` + Redacted + ` three"`},
	} {
		if out, _ := Redact(tc.in); out != tc.want {
			t.Errorf("Redact(%q) = %q, want %q", tc.in, out, tc.want)
		}
	}

	r := rand.New(rand.NewPCG(59, 61))
	for _, c := range canaries {
		hit, n := 0, 0
		for i := 0; i < factSamples; i++ {
			n++
			if Secretish(wrappers[i%len(wrappers)](randomString(r, c.alphabet, c.length))) {
				hit++
			}
		}
		if share := float64(hit) / float64(n); share < c.minShare {
			t.Errorf("random %d-character values over %d symbols, wrapped: %.4f redacted, want at least %.2f", c.length, len(c.alphabet), share, c.minShare)
		}
	}

	// A value kept bare adds nothing wrapped: the pieces of its token are the
	// value and what is too short to ask about, so the answer is the whole
	// token's own, the one question there was before H2 (secretRun). That
	// question already takes a short name the punctuation brings to 20
	// characters (`"kubectl-oidc-login"`), which is not this finding's; most
	// stay kept, and none is newly taken.
	bare := slices.Concat(ordinaryPaths, identifierPaths, legitimateIdentifiers, []string{
		"blobs/sha256/" + hex64, "store/sha1/" + hex40, "3f2504e0-4f89-11d3-9a0c-0305e82c3301",
	})
	wrapped, keptWrapped := 0, 0
	for _, v := range bare {
		if strings.Contains(v, " ") {
			continue
		}
		for i, wrap := range wrappers {
			w := wrap(v)
			wrapped++
			out, n := Redact(w)
			if (n > 0) != secretRun(w) {
				t.Errorf("wrapper %d: Redact(%q) = (%q, %d); the whole token alone says %v, and %q is kept bare", i, w, out, n, secretRun(w), v)
			}
			if n == 0 {
				keptWrapped++
			}
		}
	}
	if 10*keptWrapped < 9*wrapped {
		t.Errorf("%d of %d wrapped values kept; want nine in ten", keptWrapped, wrapped)
	}
	for _, line := range []string{
		`fmt.Println("hello, world");`,
		`for (int i = 0; i < n; i++) { total += values[i]; }`,
		`result := handler.ServeHTTP(responseWriter, request)`,
		`const defaultTimeoutMilliseconds = 30000;`,
		`import {useEffect, useState} from "react";`,
		`<div className="navigation-bar-dropdown-menu">`,
		`C:\Users\alice\AppData\Local\Programs\Python311\python.exe`,
		`digest = "blobs/sha256/` + hex64 + `";`,
	} {
		if out, n := Redact(line); out != line || n != 0 {
			t.Errorf("Redact(%q) = (%q, %d), want it kept", line, out, n)
		}
	}
}

// TestW7M5_TheKeyRuleReadsADashAsItsUnderscore (W7-Audit-3 M5): a header and
// a flag write with "-" the names the key rule lists with "_", so X-Api-Key
// and --api-key named nothing and their values were kept. The value goes with
// the name however it is joined; a name the rule does not list stays text.
func TestW7M5_TheKeyRuleReadsADashAsItsUnderscore(t *testing.T) {
	for _, line := range []string{
		"X-Api-Key: hunter2", "x-api-key:hunter2", "curl --api-key=hunter2 https://example.com",
		"client-secret = hunter2", "AWS-SECRET-ACCESS-KEY=hunter2", `{"x-api-key": "hunter2"}`,
		`"client-secret" = "hunter2"`, "--db-pass=hunter2", "Sec-WebSocket-Key: hunter2",
	} {
		out, n := Redact(line)
		if strings.Contains(out, "hunter2") || n == 0 {
			t.Errorf("Redact(%q) = (%q, %d): the value is kept", line, out, n)
		}
		if !Secretish(line) {
			t.Errorf("Secretish(%q) = false", line)
		}
	}
	for _, line := range []string{
		"Content-Type: application/json", "Co-authored-by: A Person", "pre-commit: run", "--password-stdin",
		"x-request-id: 42", "feature-dev:code-architect", "us-east-1: primary",
	} {
		if out, n := Redact(line); out != line || n != 0 {
			t.Errorf("Redact(%q) = (%q, %d), want it kept", line, out, n)
		}
	}
	// The spans are the line's own: the copy the rule reads is as long as it.
	if out, _ := Redact("see X-Api-Key: hunter2"); out != "see "+Redacted {
		t.Errorf("Redact = %q, want the name and its value replaced and the word before kept", out)
	}
}

// TestW7M5_AnAuthorizationHeaderThatIsNotABearers (W7-Audit-3 M5): basic
// credentials are a user and a password in base64, short and of no key's
// shape, and nothing read them. The scheme and its credentials go, under the
// header's name in either case, quoted or not; the name stays, as it does
// before a bearer token. "basic" with no header before it is a word.
func TestW7M5_AnAuthorizationHeaderThatIsNotABearers(t *testing.T) {
	for in, want := range map[string]string{
		"Authorization: Basic dXNlcjpwYXNz":                      "Authorization: " + Redacted,
		"authorization: basic dXNlcjpwYXNz":                      "authorization: " + Redacted,
		"AUTHORIZATION:  BASIC   dXNlcjpwYXNz":                   "AUTHORIZATION:  " + Redacted,
		`curl -H "Authorization: Basic dXNlcjpwYXNz" https://x`:  `curl -H "Authorization: ` + Redacted + ` https://x`,
		"Proxy-Authorization: Basic YTpi":                        "Proxy-Authorization: " + Redacted,
		"Authorization: NTLM TlRMTVNTUAABAAAA":                   "Authorization: " + Redacted,
		"Authorization: Negotiate YIIBhg==":                      "Authorization: " + Redacted,
		`"Authorization": "Basic dXNlcjpwYXNz"`:                  `"Authorization": ` + Redacted,
		`headers = {"authorization": "Basic dXNlcjpwYXNz"} # ok`: `headers = {"authorization": ` + Redacted + ` # ok`,
	} {
		if out, n := Redact(in); out != want || n != 1 {
			t.Errorf("Redact(%q) = (%q, %d), want (%q, 1)", in, out, n, want)
		}
		if !denyListed(in) {
			t.Errorf("denyListed(%q) = false: only the entropy test reads it", in)
		}
	}
	for _, line := range []string{
		"basic authentication is enough here", "the Authorization header carries the scheme",
		"Authorization: none", "a basic example of the Authorization flow", "BASIC interpreter listing",
	} {
		if out, n := Redact(line); out != line || n != 0 {
			t.Errorf("Redact(%q) = (%q, %d), want it kept", line, out, n)
		}
	}
}

// TestW7M5_UserInfoWithNoUser (W7-Audit-3 M5): a URL whose user-info is a
// password alone, `scheme://:password@host`, as a Redis URL and a token-only
// remote write it. The rule wanted a user before the colon. A port after a
// host with no user-info is not one.
func TestW7M5_UserInfoWithNoUser(t *testing.T) {
	for in, want := range map[string]string{
		"redis://:hunter2@cache.internal:6379/0":     Redacted,
		"REDIS_URL is redis://:hunter2@cache:6379":   "REDIS_URL is " + Redacted,
		"git clone https://:hunter2@example.com/a/b": "git clone " + Redacted,
	} {
		if out, n := Redact(in); out != want || n != 1 {
			t.Errorf("Redact(%q) = (%q, %d), want (%q, 1)", in, out, n, want)
		}
		if !denyListed(in) {
			t.Errorf("denyListed(%q) = false", in)
		}
	}
	for _, line := range []string{"http://localhost:8080/path", "listen on //:8080 for now", "see https://example.com/a@b"} {
		if out, n := Redact(line); out != line || n != 0 {
			t.Errorf("Redact(%q) = (%q, %d), want it kept", line, out, n)
		}
	}
}

// TestW7M5_ABareValueWithBlanksGoesWhole (W7-Audit-3 M5): a bare value that a
// blank parts from its `=` or `:` is the rest of the line, as a configuration
// file and a header write one, where one token of it was taken and the rest
// kept. A bare value straight after its sign still ends at its token, so a
// shell's `NAME=value command` keeps the command; a quoted value ends at its
// quote; and a quoted name's bare value, a payload's number, leaves the
// members after it.
func TestW7M5_ABareValueWithBlanksGoesWhole(t *testing.T) {
	for in, want := range map[string]string{
		"password = correct horse battery staple":    Redacted,
		"password: correct horse battery staple":     Redacted,
		"  db_password =\tcorrect horse  ":           "  " + Redacted + "  ",
		"Cookie: session=abc; theme=dark; id=7":      Redacted,
		"passphrase := correct horse battery staple": Redacted,
		"set api_key = abc def # rotate monthly":     "set " + Redacted,
		"DB_PASSWORD=hunter2 ./run --once":           Redacted + " ./run --once",
		"export API_TOKEN=abc && go test ./...":      "export " + Redacted + " && go test ./...",
		`password = "correct horse" # the old one`:   Redacted + " # the old one",
		`{"password": 12345, "user": "x"}`:           Redacted + ` "user": "x"}`,
		`{"token": null, "user": "x"}`:               Redacted + ` "user": "x"}`,
		"level=info token=abc msg=started":           "level=info " + Redacted + " msg=started",
	} {
		if out, n := Redact(in); out != want || n != 1 {
			t.Errorf("Redact(%q) = (%q, %d), want (%q, 1)", in, out, n, want)
		}
	}
	for _, in := range []string{"password = correct horse battery staple", "Cookie: session=abc; theme=dark; id=7"} {
		once, _ := Redact(in)
		if twice, n := Redact(once); twice != once || n != 0 {
			t.Errorf("Redact is not idempotent on %q: %q -> %q (%d)", in, once, twice, n)
		}
	}
}

// widenEach is widen as it stood before W7-Audit-3 M6: every span walked to
// its token's two ends, whatever the last one covered.
func widenEach(s string, spans [][]int) [][2]int {
	var widened [][2]int
	for _, sp := range spans {
		lo, hi := tokenStart(s, sp[0]), tokenEnd(s, sp[1])
		if k := len(widened) - 1; k >= 0 && lo <= widened[k][1] {
			widened[k][1] = max(widened[k][1], hi)
			continue
		}
		widened = append(widened, [2]int{lo, hi})
	}
	return widened
}

// TestW7M6_SkippingACoveredSpanChangesNoSpan (W7-Audit-3 M6): over random
// lines of secrets, words, blanks and punctuation, the spans come out of
// denySpans in order, and widen, which no longer walks a span the last
// widened one covers, gives the spans the walk of every one gave.
func TestW7M6_SkippingACoveredSpanChangesNoSpan(t *testing.T) {
	pieces := []string{
		"AKIAIOSFODNN7EXAMPLE", "u:p@host", "password=", "password = ", "token:", "Bearer abcdefghijklmnopqrstuvwxyz012345",
		"ghp_" + "abcdefghijklmnopqrstuvwxyz0123456789", "key-" + "0123456789abcdef" + "0123456789abcdef", "//:pw@h",
		"Authorization: Basic dXNlcjpwYXNz", `"secret": "x y"`, "x-api-key: v", " ", "  ", "\t", ",", ";", "\"", "word", "a=b", "@", ":", "=",
	}
	r := rand.New(rand.NewPCG(67, 71))
	merged := 0
	for i := 0; i < 20000; i++ {
		var b strings.Builder
		for k, n := 0, 1+r.IntN(10); k < n; k++ {
			b.WriteString(pieces[r.IntN(len(pieces))])
		}
		line := b.String()
		spans := denySpans(line)
		if !slices.IsSortedFunc(spans, func(a, b []int) int { return a[0] - b[0] }) {
			t.Fatalf("denySpans(%q) = %v, not ascending by start", line, spans)
		}
		got, want := widen(line, spans), widenEach(line, spans)
		if !slices.Equal(got, want) {
			t.Fatalf("widen(%q, %v) = %v, the walk of every span gives %v", line, spans, got, want)
		}
		if len(got) < len(spans) {
			merged++
		}
	}
	if merged < 1000 {
		t.Errorf("premise: only %d of 20000 lines had a span merged into another", merged)
	}
}

// TestW7M6_ALineOfManyMatchesIsNotQuadratic (W7-Audit-3 M6): half a megabyte
// with no blank in it, so one token, holding forty thousand matches of two
// rules whose spans interleave. Each match was walked back to the token's
// start and on to its end, 250,000 bytes each way on average (some 2 x 10^10
// byte steps in all), and the spans were put in order by an insertion sort,
// on a line any file a session reads can hold. It is one token and comes out
// as one replacement, in about the time of the two rules' own passes:
// measured 36 ms here, against a bound of three seconds that the walk of
// every span cannot meet.
func TestW7M6_ALineOfManyMatchesIsNotQuadratic(t *testing.T) {
	line := strings.Repeat("u:p@AKIAIOSFODNN7EXAMPLE,", 20000)
	if n := len(denySpans(line)); n != 40000 {
		t.Fatalf("premise: %d spans in the line, want 40000", n)
	}
	budget := 3 * time.Second
	if raceDetector() {
		budget *= raceFactor
	}
	type result struct {
		out string
		n   int
	}
	done := make(chan result, 1)
	start := time.Now()
	go func() {
		out, n := Redact(line)
		done <- result{out, n}
	}()
	select {
	case got := <-done:
		t.Logf("Redact of %d bytes in one token, 40000 matches: %v", len(line), time.Since(start))
		if got.out != Redacted || got.n != 1 {
			t.Errorf("Redact = (%.40q, %d), want the one token replaced once", got.out, got.n)
		}
	case <-time.After(budget):
		t.Fatalf("Redact of %d bytes in one token had not returned after %v", len(line), budget)
	}
}

// TestW7L5_TheNewerPrefixesAreOnTheDenyList (W7-Audit-3 L5): each token
// format added is refused by the deny list alone, with a body the entropy
// test keeps, so a rule dropped from denyRE shows here; and the ones written
// to start at a word's start keep a name that only holds their letters.
func TestW7L5_TheNewerPrefixesAreOnTheDenyList(t *testing.T) {
	for _, s := range []string{
		"xoxe-" + strings.Repeat("a", 12),
		"xoxc-" + strings.Repeat("a", 12),
		"xoxd-" + strings.Repeat("a", 12),
		"gldt-" + strings.Repeat("a", 20),
		"glrt-" + strings.Repeat("a", 20),
		"glptt-" + strings.Repeat("a", 20),
		"hvb." + strings.Repeat("a", 24),
		"hvr." + strings.Repeat("a", 24),
		"whsec_" + strings.Repeat("a", 24),
		"GOCSPX-" + strings.Repeat("a", 20),
		"ya29." + strings.Repeat("a", 20),
		"tskey-" + "auth-" + strings.Repeat("a", 12),
		"AGE-SECRET-KEY-1" + strings.Repeat("A", 58),
	} {
		if !denyListed(s) {
			t.Errorf("denyListed(%q) = false", s)
		}
		if highEntropy(s) {
			t.Errorf("%q is high-entropy, so it does not test the deny rule alone", s)
		}
		if out, n := Redact("x " + s + " y"); out != "x "+Redacted+" y" || n != 1 {
			t.Errorf("Redact(%q) = (%q, %d), want it redacted whole", s, out, n)
		}
		if out, n := Redact(`token = "` + s + `"`); strings.Contains(out, s) || n == 0 {
			t.Errorf("Redact of %q in an assignment = (%q, %d): kept", s, out, n)
		}
	}
	for _, p := range []string{
		"docs/notskey-management-and-rotation-guide.md", "legacy/oldya29.migration-plan-and-status-notes.txt",
		"pkg/newwhsec_handler_registration_and_tests.go", "docs/STAGE-SECRET-KEY-1-rotation.md", "notes/xGOCSPX-plan.md",
	} {
		if out, n := Redact(p); out != p || n != 0 {
			t.Errorf("Redact(%q) = (%q, %d), want it kept", p, out, n)
		}
	}
}

// TestW7L5_APrivateKeysBlockGoesWhole (W7-Audit-3 L5): every line of a
// private key's block is replaced, from its BEGIN line through its END line:
// the header lines of an encrypted key, a body line that reads as nothing
// random, and the short last line, each of which the line-by-line passes
// kept. The lines around the block are kept, a blank line in it stays blank,
// and the block ends at its END line or at the first line no block holds, so
// a BEGIN line quoted in prose costs the prose nothing.
func TestW7L5_APrivateKeysBlockGoesWhole(t *testing.T) {
	const (
		begin = "-----BEGIN RSA PRIVATE" + " KEY-----"
		end   = "-----END RSA PRIVATE" + " KEY-----"
		R     = Redacted
	)
	lines := func(l ...string) string { return strings.Join(l, "\n") }
	for _, tc := range []struct {
		name, in, want string
		n              int
	}{
		{"an encrypted key with its headers and a short last line",
			lines("the key follows", begin, "Proc-Type: 4,ENCRYPTED", "DEK-Info: AES-128-CBC,0011223344556677", "",
				"MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQC7VJTUt9Us8cKj", strings.Repeat("a", 64), "AbCd", end, "and the text after is kept"),
			lines("the key follows", R, R, R, "", R, R, R, R, "and the text after is kept"), 7},
		{"indented, as a block scalar holds it",
			lines("  tls:", "    key: |", "      "+begin, "      abcd", "      wxyz", "      "+end, "    port: 443"),
			lines("  tls:", "    key: |", "      "+R, R, R, R, "    port: 443"), 4},
		{"removed by a diff",
			lines("--- a/id_rsa", "-"+begin, "-abcd", "-wxyz==", "-"+end, " unchanged line"),
			lines("--- a/id_rsa", R, R, R, R, " unchanged line"), 4},
		{"cut off before its END line",
			lines(begin, "abcd", "wxyz", "The deploy failed after this line.", "done"),
			lines(R, R, R, "The deploy failed after this line.", "done"), 3},
		{"an armored key",
			lines("-----BEGIN PGP PRIVATE"+" KEY BLOCK-----", "Version: Example 1.0", "", "lQOYabcd", "=AbCd", "-----END PGP PRIVATE"+" KEY BLOCK-----", "ok"),
			lines(R+" BLOCK-----", R, "", R, R, R, "ok"), 5},
		{"two blocks",
			lines(begin, "abcd", end, "between", begin, "wxyz", end),
			lines(R, R, R, "between", R, R, R), 6},
		{"a BEGIN line quoted in prose",
			lines("paste the block that starts with "+begin+" here", "then run the deploy again", "ok"),
			lines("paste the block that starts with "+R+" here", "then run the deploy again", "ok"), 1},
		{"a certificate is no private key",
			lines("-----BEGIN CERTIFICATE-----", "abcd", "-----END CERTIFICATE-----"),
			lines("-----BEGIN CERTIFICATE-----", "abcd", "-----END CERTIFICATE-----"), 0},
	} {
		out, n := Redact(tc.in)
		if out != tc.want || n != tc.n {
			t.Errorf("%s: Redact = (%q, %d), want (%q, %d)", tc.name, out, n, tc.want, tc.n)
		}
		if twice, k := Redact(out); twice != out || k != 0 {
			t.Errorf("%s: a second Redact changed it: %q (%d)", tc.name, twice, k)
		}
		if Secretish(tc.in) != (tc.n > 0) {
			t.Errorf("%s: Secretish = %v, want %v", tc.name, Secretish(tc.in), tc.n > 0)
		}
	}
	for line, want := range map[string]keyLine{
		"abcd+/==": keyBase, "": keyBlank, "  wxyz  ": keyBase, end: keyLast,
		"Proc-Type: 4,ENCRYPTED": keyHeader, "-abcd": keyBase, "> abcd": keyBase,
		"two words": keyNone, "a.b": keyNone, "not a header: at all": keyNone, Redacted: keyNone,
	} {
		if got := keyBody(line); got != want {
			t.Errorf("keyBody(%q) = %v, want %v", line, got, want)
		}
	}
}
