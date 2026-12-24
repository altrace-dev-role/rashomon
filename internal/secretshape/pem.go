package secretshape

import "strings"

// A private key's block, as PEM and PGP's armor write one: a BEGIN line that
// names a private key, the key's lines, and an END line (W7-Audit-3 L5). The
// deny list replaces the BEGIN line and the entropy test most of the lines
// after it, each on its own; a short last line, an encrypted key's header
// lines and a body line that happens to read as words were kept. Redact reads
// the block as one thing instead.
const (
	keyBegin = "-----BEGIN"
	keyEnd   = "-----END"
	keyNamed = "PRIVATE KEY"
	// maxKeyLines is the most lines read as one block after its BEGIN line.
	// A 16384-bit RSA key, the longest that is in use, is under 200.
	maxKeyLines = 256
)

// opensKey reports a line that opens a private key's block and does not close
// it: the deny list's own BEGIN rule, read by its three literals. A block
// written on one line (a JSON string, its newlines escaped) is one token to
// redactLine and needs nothing more.
func opensKey(line string) bool {
	i := strings.Index(line, keyBegin)
	return i >= 0 && strings.Contains(line[i:], keyNamed) && !strings.Contains(line[i:], keyEnd)
}

// keyBlock reads the lines after a private key's BEGIN line, in turn.
type keyBlock struct {
	open  bool // the line before opened the block, or was in it
	lines int  // the lines read in it
	based bool // one of them was the key's own, so its header lines are over
}

// holds reports whether line is in the block, which then ends with its END
// line. Any line no block holds ends it unread, so a BEGIN line quoted in
// prose costs the lines after it nothing: prose has blanks between its words.
//
// A block cut off before its END line has no end of its own, so two more
// things end it (W7C-Diff-1 #3). A header line after a line of the key is not
// the key's: the headers come first, and the `port: 443` after a key that was
// cut off is somebody's setting. And a block of more lines than any key has is
// read line by line from there on, as all of it was before.
func (k *keyBlock) holds(line string) bool {
	if !k.open {
		return false
	}
	kind := keyBody(line)
	k.lines++
	switch {
	case kind == keyNone, kind == keyHeader && k.based, k.lines > maxKeyLines:
		k.open = false
		return false
	case kind == keyLast:
		k.open = false
	case kind == keyBase:
		k.based = true
	}
	return true
}

// keyLine is what a line is to a private key's block.
type keyLine int

const (
	keyNone   keyLine = iota // a line no block holds
	keyBlank                 // a blank one
	keyHeader                // `Proc-Type: 4,ENCRYPTED`, `Version: ...`
	keyBase                  // a line of the base64 alphabet alone: the key's own
	keyLast                  // the END line
)

// keyBody is what line is to a private key's block, after its BEGIN line.
// Blanks around it, and one `-`, `+` or `>` before it (a line a diff removes
// or adds, a quoted message), are not the line's own: a header line that a
// diff added opens with a `+` no header's name does, and ended the block
// (W7C-Diff-1 #2).
func keyBody(line string) keyLine {
	t := strings.TrimSpace(line)
	if strings.Contains(t, keyEnd) {
		return keyLast
	}
	if t != "" && (t[0] == '-' || t[0] == '+' || t[0] == '>') {
		t = strings.TrimSpace(t[1:])
	}
	if t == "" {
		return keyBlank
	}
	if name, _, ok := strings.Cut(t, ": "); ok && headerName(name) {
		return keyHeader
	}
	for i := 0; i < len(t); i++ {
		if c := t[i]; !isAlnum(c) && c != '+' && c != '/' && c != '=' {
			return keyNone
		}
	}
	return keyBase
}

// headerName reports the name of an RFC 1421 or an armor header: a letter,
// then at most 31 letters, digits and dashes.
func headerName(s string) bool {
	if s == "" || len(s) > 32 || !isLetter(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if c := s[i]; !isAlnum(c) && c != '-' {
			return false
		}
	}
	return true
}
