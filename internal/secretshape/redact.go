// Package secretshape is the one definition of a secret-shaped value: the
// secret deny list and the entropy test of the steer branch's slot layer
// (STR-13), lifted function by function, under a span walk that redacts
// rather than refuses. Redact replaces what fails them and keeps the rest;
// Secretish asks whether it would replace anything.
//
// It comes from the memory prototype's screen (internal/memory/screen on the
// experimental/memory-prototype branch) without the memory store around it,
// as the shared leaf the #84 split planned: one deny list and one entropy
// table, so that a fixture scan and any later reader that must not print a
// secret cannot disagree about what one looks like. Nothing in the shipped
// binary imports it yet.
//
// It imports nothing of ours and opens nothing, so every hook path can reach
// it. Every regular expression compiles on first use inside a sync.Once,
// never at package scope.
package secretshape

import (
	"cmp"
	"slices"
	"strings"
	"sync"
)

// Redacted replaces every span the deny list or the entropy test refuses. A
// reader of the output sees where something was, and never what.
const Redacted = "[redacted]"

// Redact returns s with every secret-shaped span replaced by Redacted and
// how many replacements it made.
//
// Line by line, two passes per line. First every deny-list match is widened
// to the whitespace-delimited token it sits in and replaced: the deny list's
// last rule matches a secret-named key up to its `=` or `:`, and replacing
// the match span alone would blank the name of DB_PASSWORD=hunter2 and keep
// the value, the half that matters; widening to the token takes both. Then
// every remaining token the 40-character key test or the entropy test
// flags (secretToken), the two checks the slot layer ran after its deny
// list, is replaced whole. A token already replaced is Redacted itself,
// which neither check flags, so the two passes never double-count and a
// second Redact of the output changes nothing.
//
// Per line, and per rule, for a hook's budget: Go's regexp runs the whole
// twenty-rule alternation as one automaton and costs 1.4 microseconds a
// byte (measured: 11 ms for 8,000 bytes, where the spec allows 5), so each
// rule runs on its own, only on a line that holds one of the literals every
// match of that rule must contain (denyRules). A line of prose pays the
// literal searches and nothing else. What a match can span is one line: the
// two rules whose whitespace class could cross a newline (a bearer token on
// the line after its scheme word, a key with its `=` on the next line) are
// cut there, and the entropy pass still sees the token.
//
// One thing is read across lines: a private key's block. After the line that
// opens one, each line the block may hold is replaced whole, through the line
// that closes it (keyBlock), so its short last line and its header lines go
// with the rest (W7-Audit-3 L5).
func Redact(s string) (out string, n int) {
	if !strings.Contains(s, "\n") {
		return redactLine(s)
	}
	lines := strings.Split(s, "\n")
	changed := false
	var key keyBlock // the private key's block the line before opened, or was in
	for i, line := range lines {
		if key.holds(line) {
			if strings.TrimSpace(line) != "" {
				lines[i] = Redacted
				n++
				changed = true
			}
			continue
		}
		key = keyBlock{open: opensKey(line)}
		l, k := redactLine(line)
		if k > 0 {
			lines[i] = l
			n += k
			changed = true
		}
	}
	if !changed {
		return s, 0
	}
	return strings.Join(lines, "\n"), n
}

// Secretish reports whether Redact would change s.
func Secretish(s string) bool {
	_, n := Redact(s)
	return n > 0
}

// SecretNamed reports whether key is a name the deny list's last rule calls
// secret (DB_PASSWORD, api_key, client_secret), with no value after it.
//
// The rule matches a name followed by its `=` or `:`, so in text a name and
// its value go together, and Redact takes a quoted member's value too
// (memberSpans). A reader that walks a decoded payload's members sees the
// name and the value apart, as two strings, and asks this of the name.
//
// A "-" in the name is read as "_", as Redact reads the line (denySpans), so
// the two say the same of x-api-key and of client-secret.
func SecretNamed(key string) bool {
	return len(keySpans(strings.ReplaceAll(asciiLower(key), "-", "_")+"=")) > 0
}

// widen is the first pass's spans: each deny span, ascending by start,
// widened to the token holding its first byte and the token holding its last
// byte, and the widened spans merged where they overlap or touch.
//
// A span that ends inside the last widened one adds nothing to it, and is not
// walked to its token's ends again: a line that is one long token of many
// matches cost the square of its length (W7-Audit-3 M6). Skipping it changes
// no span, since the token it ends in ends no later than the widened span
// does.
func widen(s string, spans [][]int) [][2]int {
	var widened [][2]int
	for _, sp := range spans {
		if k := len(widened) - 1; k >= 0 && sp[1] <= widened[k][1] {
			continue
		}
		lo := tokenStart(s, sp[0])
		hi := tokenEnd(s, sp[1])
		if k := len(widened) - 1; k >= 0 && lo <= widened[k][1] {
			if hi > widened[k][1] {
				widened[k][1] = hi
			}
			continue
		}
		widened = append(widened, [2]int{lo, hi})
	}
	return widened
}

// redactLine is Redact over one line.
func redactLine(s string) (string, int) {
	spans := denySpans(s)
	if len(spans) == 0 && !anySecretToken(s) {
		return s, 0
	}
	n := 0
	var b strings.Builder
	b.Grow(len(s))
	last := 0
	for _, sp := range widen(s, spans) {
		b.WriteString(s[last:sp[0]])
		b.WriteString(Redacted)
		n++
		last = sp[1]
	}
	b.WriteString(s[last:])
	first := b.String()

	// Second pass, token by token over the first pass's output.
	b.Reset()
	b.Grow(len(first))
	i := 0
	for i < len(first) {
		j := i
		for j < len(first) && isSpace(first[j]) {
			j++
		}
		b.WriteString(first[i:j])
		i = j
		for j < len(first) && !isSpace(first[j]) {
			j++
		}
		tok := first[i:j]
		if secretToken(tok) {
			b.WriteString(Redacted)
			n++
		} else {
			b.WriteString(tok)
		}
		i = j
	}
	return b.String(), n
}

// secretToken is the second pass's question for one token: hasKeyRun over
// the whole token and highEntropy over each of its path segments of 20
// characters or more, a digest under the directory that names its
// algorithm excepted (isDigest) -- the way the branch's Path ran the two
// checks (slot/path.go checkSecret), so that an OCI blob path or a
// content-addressed store path is kept, a path whose words the slash would
// otherwise join into one high-entropy run is kept, and the same hex run
// anywhere else is redacted. A standard base64 value holds slashes of its own
// and can have no segment that long, so the token is asked about whole too,
// by a question a path does not answer (slashedKey).
//
// A token is asked about whole and then piece by piece, cut at the
// punctuation that stands around a value and is no part of one
// (W7-Audit-3 H2): the entropy test picks its alphabet from every character
// of a run, so a quote, a comma or a bracket beside a hex or base36 token put
// it in the 64 column, whose threshold it cannot reach, and `"<40 hex>",` or
// `(<64 hex>)` was kept. A piece is read as a token of its own, a digest
// under its algorithm's directory still excepted; the whole token is still
// asked first, so nothing that was redacted is kept.
func secretToken(tok string) bool {
	if secretRun(tok) {
		return true
	}
	if !strings.ContainsAny(tok, punctuation) {
		return false
	}
	for piece := range strings.FieldsFuncSeq(tok, func(r rune) bool { return strings.ContainsRune(punctuation, r) }) {
		if secretRun(piece) {
			return true
		}
	}
	return false
}

// punctuation is what secretToken cuts a token at: quotes of the three
// kinds, a comma, a semicolon, the brackets of the four kinds and the
// backslash of an escape. None is in a key's alphabet.
const punctuation = "\"'`,;()[]{}<>\\"

// secretRun is secretToken's question for a token or one piece of it.
func secretRun(tok string) bool {
	if tok == "" {
		return false
	}
	if hasKeyRun(tok) {
		return true
	}
	if !strings.Contains(tok, "/") {
		return highEntropy(tok)
	}
	parent := ""
	for _, seg := range strings.Split(tok, "/") {
		if len(seg) >= entropyMinRun && !isDigest(parent, seg) && highEntropy(seg) {
			return true
		}
		parent = seg
	}
	return slashedKey(tok)
}

// slashedKey reports a run of the base64 alphabet in tok that its slashes cut
// into segments each too short to be tested alone. The run is high-entropy
// whole, and half of it or more is in segments no path's word looks like:
// upper case, lower case and a digit together, and not camelCase words
// (identifierShaped). The second half is what keeps a path: joined, the words
// of src/main/java/OAuth2Client read as random as a key does.
func slashedKey(tok string) bool {
	start := 0
	for i := 0; i <= len(tok); i++ {
		if i < len(tok) && (isAlnum(tok[i]) || tok[i] == '/' || tok[i] == '+') {
			continue
		}
		if run := tok[start:i]; len(run) >= entropyMinRun && 2*unwordly(run) >= len(run) && runHighEntropy(run) {
			return true
		}
		start = i + 1
	}
	return false
}

// unwordly is how many bytes of run are in segments that read as no word.
func unwordly(run string) int {
	n := 0
	for seg := range strings.SplitSeq(run, "/") {
		if mixedClasses(seg) && !identifierShaped(seg) {
			n += len(seg)
		}
	}
	return n
}

// anySecretToken reports a whitespace-delimited token of s that secretToken
// flags: the fast path's second question, asked the same way the second
// pass asks it, so the fast path cannot say "unchanged" about a line the
// slow path would change.
func anySecretToken(s string) bool {
	i := 0
	for i < len(s) {
		for i < len(s) && isSpace(s[i]) {
			i++
		}
		j := i
		for j < len(s) && !isSpace(s[j]) {
			j++
		}
		if secretToken(s[i:j]) {
			return true
		}
		i = j
	}
	return false
}

// isDigest reports seg as the digest its parent directory names: exactly
// 40 lowercase hex characters under "sha1", or 64 under "sha256", the
// layout content-addressed stores use (an OCI image's blobs/sha256/). A
// bare 40- or 64-hex segment anywhere else is tested like any other: a
// legacy GitHub token and a Datadog application key are 40 lowercase hex,
// a Linode token and a hex-encoded 32-byte key 64, and only the location
// tells a digest from them.
func isDigest(parent, seg string) bool {
	n := 0
	switch parent {
	case "sha1":
		n = 40
	case "sha256":
		n = 64
	}
	if n == 0 || len(seg) != n {
		return false
	}
	for i := 0; i < len(seg); i++ {
		if c := seg[i]; !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// tokenStart returns the index of the first byte of the whitespace-delimited
// token holding s[i], or of the token after i when s[i] is whitespace: a
// deny match that begins on the blank before a word (the rules anchored on
// `(?:^|[^A-Za-z0-9])`) widens forward into the word, not backward into the
// one before it, and the blank itself is kept so the line's spacing reads
// as it was.
func tokenStart(s string, i int) int {
	for i < len(s) && isSpace(s[i]) {
		i++
	}
	for i > 0 && !isSpace(s[i-1]) {
		i--
	}
	return i
}

// tokenEnd returns the index just past the whitespace-delimited token holding
// s[end-1], or end itself when the match ended on whitespace.
func tokenEnd(s string, end int) int {
	if end <= 0 || isSpace(s[end-1]) {
		return end
	}
	for end < len(s) && !isSpace(s[end]) {
		end++
	}
	return end
}

// isSpace is the token separator of both passes: the ASCII blanks a shell, a
// diff or a prose line is split on. Other bytes, punctuation included, stay
// inside a token so that a key and its value are one token.
func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v'
}

// ---- the deny list, one rule at a time ------------------------------------

// denyRule is one alternative of denyRE with the literals every match of it
// must contain: a line holding none of them cannot match the rule, so the
// rule's automaton does not run on it. Folded literals are searched in a
// lower-cased copy of the line, for the two rules written under (?i).
type denyRule struct {
	re     *lazyRegexp
	any    []string // case-sensitive: one of these must occur
	folded []string // case-insensitive: one of these must occur in the lower-cased line
}

// denyTriggers are the literals of each rule of denyRE, in the alternation's
// order. Each entry is derived from its rule's text: a required prefix, or
// for the last rule every word of its key list reduced to a part that each
// alternative holds (password, passwd, _pass, passphrase and pgpassword all
// hold "pass"; api_key, access_key, secret_key, private_key, session_key
// and _key hold "_key"). TestDenyRulesSplitAsWritten pins the count and
// that each rule's own example reaches it.
var denyTriggers = [][2][]string{
	{{"AKIA", "ASIA", "ABIA", "ACCA"}, nil},
	{{"ghp_", "gho_", "ghu_", "ghs_", "ghr_"}, nil},
	{{"github_pat_"}, nil},
	{{"glpat-", "gldt-", "glrt-", "glptt-"}, nil},
	{{"xoxa-", "xoxb-", "xoxc-", "xoxd-", "xoxe-", "xoxp-", "xoxo-", "xoxs-", "xoxr-"}, nil},
	{{"sk-ant-"}, nil},
	{{"sk-"}, nil},
	{{"sk_live_", "sk_test_", "rk_live_", "rk_test_"}, nil},
	{{"AIza"}, nil},
	{{"eyJ"}, nil},
	{{"npm_"}, nil},
	{{"pypi-AgEIcHlwaS5vcmc"}, nil},
	{{"hvs.", "hvb.", "hvr."}, nil},
	{{"dop_v1_", "shpat_", "shpca_", "shppa_", "shpss_", "ATATT", "xapp-", "dp.st."}, nil},
	{{"hf_", "SG.", "dapi"}, nil},
	{{"key-", "SK", "PMAK-"}, nil},
	{{"whsec_", "GOCSPX-", "ya29.", "tskey-", "AGE-SECRET-KEY-1"}, nil},
	{{"-----BEGIN"}, nil},
	{{"@"}, nil},
	{nil, {"bearer"}},
	{nil, {"authorization"}},
	{nil, {"pass", "_pwd", "secret", "token", "_key", "apikey", "accountkey", "credential", "_auth", "cookie", "_pat", "_dsn", "database_url", "connection_string"}},
}

var (
	denyRulesOnce sync.Once
	denyRulesList []denyRule
)

// denyRules splits denyRE's pattern at its top-level `|` into one lazily
// compiled regexp per rule, paired with denyTriggers, so the lifted
// alternation stays the one copy of the rules. It panics when the split
// does not give one rule per trigger entry, which TestDenyRulesSplitAsWritten
// turns into a failure before any hook runs it.
func denyRules() []denyRule {
	denyRulesOnce.Do(func() {
		parts := splitAlternation(denyRE.source())
		if len(parts) != len(denyTriggers) {
			panic("secretshape: denyRE has a different number of rules than denyTriggers")
		}
		denyRulesList = make([]denyRule, len(parts))
		for i, p := range parts {
			denyRulesList[i] = denyRule{re: &lazyRegexp{pattern: p}, any: denyTriggers[i][0], folded: denyTriggers[i][1]}
		}
	})
	return denyRulesList
}

// splitAlternation cuts a RE2 pattern at every `|` outside a group and
// outside a character class, honouring backslash escapes.
func splitAlternation(pattern string) []string {
	var parts []string
	depth, inClass, start := 0, false, 0
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; {
		case c == '\\':
			i++
		case inClass:
			if c == ']' {
				inClass = false
			}
		case c == '[':
			inClass = true
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == '|' && depth == 0:
			parts = append(parts, pattern[start:i])
			start = i + 1
		}
	}
	return append(parts, pattern[start:])
}

// denySpans returns the deny list's match spans in line, ascending by
// start, from every rule whose triggers the line holds. The last rule, the
// secret-named key, is matched by keySpans rather than by its regexp: it is
// the one rule with an unbounded prefix under (?i), and it cost 30
// microseconds a line (470 under the race detector) where the other
// nineteen together cost under three. It reads the line with each "-" as
// "_", the way a header and a flag write the names the rule lists with "_"
// (X-Api-Key, --api-key, client-secret; W7-Audit-3 M5): the copy is as long
// as the line, so a span found in it is the line's. A rule with a capture
// group gives the group's span and not the match's (the Authorization rule).
func denySpans(line string) [][]int {
	var spans [][]int
	lower := ""
	rules := denyRules()
	last := len(rules) - 1
	eol := -1 // valueEnd's: where the line ends, once it has been asked
	for i, r := range rules {
		if len(r.folded) > 0 && lower == "" {
			lower = asciiLower(line)
		}
		if i == last {
			lower = strings.ReplaceAll(lower, "-", "_")
		}
		if !r.triggered(line, lower) {
			continue
		}
		if i == last {
			for _, sp := range keySpans(lower) {
				sp[1] = valueEnd(line, sp[1], &eol)
				spans = append(spans, sp)
			}
			spans = append(spans, memberSpans(lower, line)...)
			continue
		}
		re := r.re.get()
		if re.NumSubexp() == 0 {
			spans = append(spans, re.FindAllStringIndex(line, -1)...)
			continue
		}
		for _, m := range re.FindAllStringSubmatchIndex(line, -1) {
			spans = append(spans, []int{m[2], m[3]})
		}
	}
	if len(spans) > 1 {
		sortSpans(spans)
	}
	return spans
}

// keyWords are the alternatives of denyRE's last rule, the secret-named key
// followed by `:` or `=`: the eight names it lists whole and the twenty-one
// suffixes it allows after `[a-z0-9_]*`, as written there.
var keyWords = []string{
	"pgpassword", "mysql_pwd", "database_url", "connection_string", "client_secret",
	"aws_secret_access_key", "aws_session_token", "_authtoken",
	"password", "passwd", "_pass", "_pwd", "secret", "token", "api_key", "apikey",
	"access_key", "secret_key", "private_key", "credentials", "credential", "_auth",
	"session_key", "cookie", "_pat", "_dsn", "_key", "passphrase", "accountkey",
}

// keySpans is denyRE's last rule by hand, over the lower-cased line: a match
// ends at each `:` or `=` that, past any RE2 blanks (\s is tab, newline,
// form feed, carriage return and space), follows text ending in one of
// keyWords; it begins where the regexp's would, at the start of the run of
// word bytes the key sits in. TestKeyRuleByHandMatchesTheRegexp holds the
// two to the same match ends on the branch's corpus and on random lines;
// the starts can only differ inside one token, which widening erases.
func keySpans(lower string) [][]int {
	var spans [][]int
	for q := 0; q < len(lower); q++ {
		if lower[q] != ':' && lower[q] != '=' {
			continue
		}
		j := q
		for j > 0 && isRE2Space(lower[j-1]) {
			j--
		}
		for _, w := range keyWords {
			if !strings.HasSuffix(lower[:j], w) {
				continue
			}
			start := j - len(w)
			for start > 0 && isWordByte(lower[start-1]) {
				start--
			}
			spans = append(spans, []int{start, q + 1})
			break
		}
	}
	return spans
}

// valueEnd extends a secret-named key's match, which ends at its `:` or `=`,
// over the value after it on the same line: past blanks, to the closing
// quote of a quoted value, or one byte into a bare one, which widening then
// takes to the end of its token. Without it the match widened to the token
// holding the `:` alone, and `password: hunter2` kept hunter2. The second
// byte of a `:=` or a `=>` is the operator's and not the value's first.
//
// A bare value that a blank parts from its sign runs to the end of the line
// (W7-Audit-3 M5): `password = correct horse battery staple` and `Cookie:
// a=1; b=2` are a configuration file's and a header's way to write a value
// with blanks in it, and one token of it kept the rest. A bare value straight
// after its sign ends at its token, as a shell's `NAME=value command` does.
//
// eol is that end of the line, less the blanks after it, and -1 until a value
// asks for it: it is the same for every key of the line, and finding it once
// for each of them cost a line of many keys and many blanks at its end the
// product of the two (W7C-Diff-1 #1).
func valueEnd(line string, end int, eol *int) int {
	stop, phrase := valueStop(line, end)
	if !phrase {
		return stop
	}
	if *eol < 0 {
		*eol = len(strings.TrimRight(line, " \t\r\f"))
	}
	return *eol
}

// valueStop is valueEnd for a value that ends where its quote or its token
// does, and whether it is a bare value with a blank before it, which
// valueEnd reads to the end of the line. A quoted name's value (memberSpans)
// stops here: a structured payload's bare value is a number or a word, and
// the members after it are not its own.
func valueStop(line string, end int) (stop int, phrase bool) {
	i := end
	if op := line[end-1:]; strings.HasPrefix(op, ":=") || strings.HasPrefix(op, "=>") {
		i++
	}
	first := i
	for i < len(line) && isRE2Space(line[i]) {
		i++
	}
	if i == len(line) {
		return end, false
	}
	if q := line[i]; q == '"' || q == '\'' {
		for j := i + 1; j < len(line); j++ {
			if line[j] == '\\' && q == '"' {
				j++
				continue
			}
			if line[j] == q {
				return j + 1, false
			}
		}
		return len(line), false
	}
	if at, depth := escapedQuote(line, i); depth > 0 {
		return escapedEnd(line, at, depth), false
	}
	return i + 1, i > first
}

// escapedQuote is the index of the quote that a run of backslashes from
// line[i] escapes, and how many they are: 1 where JSON or a shell's double
// quotes hold the quoted text, 3 where that text is held so again, then 7 and
// 15. It is 0 for any other run, which quotes nothing: text escaped once more
// has twice the backslashes and one before its quote.
func escapedQuote(line string, i int) (at, depth int) {
	at = i
	for at < len(line) && line[at] == '\\' {
		at++
	}
	if at == len(line) || line[at] != '"' && line[at] != '\'' {
		return 0, 0
	}
	switch at - i {
	case 1, 3, 7, 15:
		return at, at - i
	}
	return 0, 0
}

// escapedEnd is where the value that the quote at line[at] opens ends, the
// quote escaped by depth backslashes: past the next quote of its kind escaped
// as deep, an even number of the value's own backslashes before it, or past
// one escaped less deep, which closes the text around the value too. A quote
// escaped deeper is the value's own, as in `\"a\\\"b\"`. It is the line's end
// where none closes it.
func escapedEnd(line string, at, depth int) int {
	run := 0
	for j := at + 1; j < len(line); j++ {
		switch line[j] {
		case '\\':
			run++
			continue
		case line[at]:
			if run < depth || (run-depth)%(2*(depth+1)) == 0 {
				return j + 1
			}
		}
		run = 0
	}
	return len(line)
}

// memberSpans is the key rule for a quoted name, as a JSON member or a quoted
// assignment writes it: `"password": "hunter2"`. The rule's regexp cannot
// match one, since the closing quote stands between the name and its `:`,
// so a structured payload's secret passed Redact whole. The quote may be
// escaped, as it is where the member stands inside another string:
// `"{\"password\":\"hunter2\"}"`. Each span runs from the name's word to the
// end of its value (valueStop).
func memberSpans(lower, line string) [][]int {
	var spans [][]int
	for q := 0; q < len(lower); q++ {
		if lower[q] != ':' && lower[q] != '=' {
			continue
		}
		j := q
		for j > 0 && isRE2Space(lower[j-1]) {
			j--
		}
		if j == 0 || lower[j-1] != '"' && lower[j-1] != '\'' {
			continue
		}
		k := j - 1
		for k > 0 && lower[k-1] == '\\' {
			k-- // the backslashes that escape the quote
		}
		for _, w := range keyWords {
			if !strings.HasSuffix(lower[:k], w) {
				continue
			}
			start := k - len(w)
			for start > 0 && isWordByte(lower[start-1]) {
				start--
			}
			stop, _ := valueStop(line, q+1)
			spans = append(spans, []int{start, stop})
			break
		}
	}
	return spans
}

// isRE2Space is RE2's \s.
func isRE2Space(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r'
}

// isWordByte is the rule's `[a-z0-9_]` over a lower-cased line.
func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_'
}

// asciiLower lowers A-Z and nothing else, so an index into the result is
// the same index into the line: strings.ToLower can change a byte count
// for a non-ASCII letter, and a span found in one string is applied to the
// other.
func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' {
			b := []byte(s)
			for ; i < len(b); i++ {
				if c := b[i]; c >= 'A' && c <= 'Z' {
					b[i] = c + 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

// triggered reports whether line can match the rule at all: it holds one of
// the rule's literals, or lower (the lower-cased line) holds one of its
// folded literals.
func (r denyRule) triggered(line, lower string) bool {
	for _, t := range r.any {
		if strings.Contains(line, t) {
			return true
		}
	}
	for _, t := range r.folded {
		if strings.Contains(lower, t) {
			return true
		}
	}
	return false
}

// sortSpans orders spans by start. The list is one line's matches, as many
// as whoever wrote the line chose, so it is the library's sort and not the
// insertion sort it was, whose cost was the square of their number
// (W7-Audit-3 M6). Two spans of one start are merged by redactLine in either
// order.
func sortSpans(spans [][]int) {
	slices.SortFunc(spans, func(a, b []int) int { return cmp.Compare(a[0], b[0]) })
}
