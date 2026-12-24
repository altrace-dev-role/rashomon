package secretshape

import (
	"strings"
	"testing"
	"time"
)

// The W7C-Diff-1 findings in this package, one test each: #1 (a line of many
// keys with many blanks at its end), #2 (a private key's block that a diff
// adds), #3 (a block cut off before its END line) and #5 (a member's name
// with dashes).

// TestW7C1_ALineOfManyKeysAndBlanksAtItsEndIsNotQuadratic (W7C-Diff-1 #1):
// fifty thousand keys whose values a blank parts from their sign, so each
// runs to the end of the line, and half a million blanks after the last. The
// end of the line was found again for every key, by a walk back over all of
// the blanks (some 2.5 x 10^10 byte steps). It is found once, and the line
// comes out as one replacement with its blanks after it.
func TestW7C1_ALineOfManyKeysAndBlanksAtItsEndIsNotQuadratic(t *testing.T) {
	const keys, blanks = 50_000, 500_000
	line := strings.Repeat("a_key= b ", keys) + strings.Repeat(" ", blanks)
	if n := len(denySpans(line)); n != keys {
		t.Fatalf("premise: %d spans in the line, want %d", n, keys)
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
		t.Logf("Redact of %d bytes, %d keys: %v", len(line), keys, time.Since(start))
		if want := Redacted + strings.Repeat(" ", blanks+1); got.out != want || got.n != 1 {
			t.Errorf("Redact = (%.40q and %d bytes more, %d), want one replacement and the %d blanks after it",
				got.out, max(0, len(got.out)-40), got.n, blanks+1)
		}
	case <-time.After(budget):
		t.Fatalf("Redact of %d bytes with %d keys had not returned after %v", len(line), keys, budget)
	}
	// Each value still ends where the line does, less its blanks.
	for in, want := range map[string]string{
		"password = correct horse  \t":         Redacted + "  \t",
		"a_key= b c_key= d   ":                 Redacted + "   ",
		"x  password = one two\r":              "x  " + Redacted + "\r",
		"NAME_TOKEN=abc tool  a_key = b c \f ": Redacted + " tool  " + Redacted + " \f ",
	} {
		if out, _ := Redact(in); out != want {
			t.Errorf("Redact(%q) = %q, want %q", in, out, want)
		}
	}
}

// TestW7C2_APrivateKeyADiffAddsGoesWhole (W7C-Diff-1 #2): a diff that adds a
// key puts a "+" before each of its lines. A header line read so named no
// header, which ended the block at the first of them, and the short last line
// after it was kept.
func TestW7C2_APrivateKeyADiffAddsGoesWhole(t *testing.T) {
	const (
		begin = "-----BEGIN RSA PRIVATE" + " KEY-----"
		end   = "-----END RSA PRIVATE" + " KEY-----"
		R     = Redacted
	)
	in := strings.Join([]string{"+++ b/id_rsa", "+" + begin, "+Proc-Type: 4,ENCRYPTED", "+DEK-Info: AES-256-CBC,00", "+", "+MIIE", "+ab==", "+" + end, " unchanged line"}, "\n")
	want := strings.Join([]string{"+++ b/id_rsa", R, R, R, R, R, R, R, " unchanged line"}, "\n")
	out, n := Redact(in)
	if out != want || n != 7 {
		t.Errorf("Redact = (%q, %d), want (%q, 7)", out, n, want)
	}
	if twice, k := Redact(out); twice != out || k != 0 {
		t.Errorf("a second Redact changed it: %q (%d)", twice, k)
	}
	for line, want := range map[string]keyLine{
		"+Proc-Type: 4,ENCRYPTED": keyHeader, "+abcd": keyBase, "+": keyBlank, "+ ab+/": keyBase, "+" + end: keyLast,
		"+two words": keyNone, "++": keyBase, "+-abcd": keyNone,
	} {
		if got := keyBody(line); got != want {
			t.Errorf("keyBody(%q) = %v, want %v", line, got, want)
		}
	}
}

// TestW7C3_ABlockCutOffEndsWhereTheKeyDoes (W7C-Diff-1 #3): a block with no
// END line was open for as long as each line was a header, a blank or one
// word, so the settings after a key that was cut off went with it, and
// Secretish said so of text that held no secret. The header lines of a block
// come before the key's own, and no key is longer than maxKeyLines.
func TestW7C3_ABlockCutOffEndsWhereTheKeyDoes(t *testing.T) {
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
		{"settings after the key's lines",
			lines(begin, "MIIE", "port: 443", "host: example", "ok", ""),
			lines(R, R, "port: 443", "host: example", "ok", ""), 2},
		{"a blank line and then settings",
			lines(begin, "MIIE", "", "port: 443", "ok"),
			lines(R, R, "", "port: 443", "ok"), 2},
		{"header lines before the key's are its own",
			lines(begin, "Proc-Type: 4,ENCRYPTED", "DEK-Info: AES-256-CBC,00", "", "MIIE", "ab==", end, "port: 443"),
			lines(R, R, R, "", R, R, R, "port: 443"), 6},
		{"a second block after one that was cut off",
			lines(begin, "MIIE", "port: 443", begin, "Version: 1", "wxyz", end),
			lines(R, R, "port: 443", R, R, R, R), 6},
	} {
		out, n := Redact(tc.in)
		if out != tc.want || n != tc.n {
			t.Errorf("%s: Redact = (%q, %d), want (%q, %d)", tc.name, out, n, tc.want, tc.n)
		}
		if twice, k := Redact(out); twice != out || k != 0 {
			t.Errorf("%s: a second Redact changed it: %q (%d)", tc.name, twice, k)
		}
	}
	// A block of more lines than a key has is read line by line past the
	// bound: a word there is a word, and a line the deny list knows is still
	// replaced.
	word, body := "abcd", "AKIAIOSFODNN7EXAMPLE"
	long := []string{begin}
	for range maxKeyLines + 40 {
		long = append(long, word)
	}
	long = append(long, body, end, "ok")
	out, n := Redact(lines(long...))
	got := strings.Split(out, "\n")
	if n != 1+maxKeyLines+1 || len(got) != len(long) {
		t.Fatalf("a block of %d lines: %d replaced in %d lines, want %d", len(long)-2, n, len(got), 1+maxKeyLines+1)
	}
	for i, l := range got {
		want := long[i]
		if i <= maxKeyLines || long[i] == body {
			want = R
		}
		if l != want {
			t.Errorf("a block of %d lines: line %d is %q, want %q", len(long)-2, i, l, want)
		}
	}
	// One of exactly the bound's lines goes whole, its END line with it.
	exact := []string{begin}
	for range maxKeyLines - 1 {
		exact = append(exact, word)
	}
	exact = append(exact, end, "ok")
	if out, n := Redact(lines(exact...)); n != maxKeyLines+1 || !strings.HasSuffix(out, "\n"+R+"\nok") {
		t.Errorf("a block of %d lines: %d replaced, ending %q", maxKeyLines, n, out[max(0, len(out)-30):])
	}
}

// TestW7C5_AMembersNameWithDashes (W7C-Diff-1 #5): Redact reads a "-" in a
// key's name as "_", and SecretNamed did not, so a reader that asks it of a
// decoded member's name kept the value under x-api-key that Redact takes from
// the same member as text. The two now say the same of each name.
func TestW7C5_AMembersNameWithDashes(t *testing.T) {
	for name, want := range map[string]bool{
		"x-api-key": true, "X-Api-Key": true, "client-secret": true, "--api-key": true, "aws-secret-access-key": true,
		"db-pass": true, "Sec-WebSocket-Key": true, "x_api_key": true,
		"content-type": false, "x-request-id": false, "pre-commit": false, "co-authored-by": false, "key": false, "-": false,
	} {
		if got := SecretNamed(name); got != want {
			t.Errorf("SecretNamed(%q) = %v, want %v", name, got, want)
		}
		member := `{"` + name + `": "hunter2"}`
		if out, _ := Redact(member); strings.Contains(out, "hunter2") == want {
			t.Errorf("Redact(%q) = %q, and SecretNamed(%q) is %v", member, out, name, want)
		}
	}
}
