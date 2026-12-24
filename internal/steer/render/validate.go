package render

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// MessagePrefix is the fixed prefix every rendered model-facing string
// starts with (tech 4.2.7: "starts with `rashomon record: `").
const MessagePrefix = "rashomon record: "

// MirrorPrefix and MirrorSuffix wrap a rendered model_text into the
// user-facing mirror, byte for byte (tech 4.2.7: "Mirror: `※ rashomon told
// the agent: "<model text>"`, byte for byte"). The mirror form itself is
// not ASCII -- it opens with U+203B, a reference mark -- so Mirror never
// runs the WRAPPED string back through Validate, whose ASCII rule governs
// only the model-facing text the mirror quotes, not the wrapper around it.
// Mirror does run Validate over modelText itself, before wrapping it.
const (
	MirrorPrefix = "※ rashomon told the agent: \""
	MirrorSuffix = "\""
)

// MaxMessageBytes is the byte cap on a rendered note (tech 4.2.7: "at most
// 1,200 bytes").
const MaxMessageBytes = 1200

// MaxBriefingMessageBytes is continuity-briefing's wider cap (tech 4.2.7:
// "briefing 1,600").
const MaxBriefingMessageBytes = 1600

// maxBriefingLines is a multi-line note's header and at most five lines
// (archive 40.4.3: "then at most 5 lines"), and maxContinuityLines the
// continuity briefing's header and at most eight: a person who opens a
// session with six standing rules and a goal has seven lines to keep, and
// the byte cap, not the count, is what bounds the note.
const (
	maxBriefingLines   = 6
	maxContinuityLines = 9
)

// ErrOverCap is what an error of New and of the three Validate functions
// matches under errors.Is when the note is refused for its size alone: over
// its byte cap, or over its count of lines. It is the one refusal that
// saying less cures, so a caller that steps a note down line by line
// (engine's deliver) tells it from a check's refusal, which names something
// a line says. The error's own words are as they were.
var ErrOverCap = errors.New("render: note is over its cap")

// overCap is a size refusal: its own words, matching ErrOverCap.
type overCap string

func (e overCap) Error() string        { return string(e) }
func (e overCap) Is(target error) bool { return target == ErrOverCap }

// Mirror validates modelText and wraps it for user-facing display, byte
// for byte, or returns the error that kept it from wrapping unchecked
// text: Validate already refuses a double quote in modelText (checkLine),
// so the wrap's own closing quote can never be shifted early by the text
// it quotes. A continuity briefing goes through MirrorBriefing.
func Mirror(modelText string) (string, error) {
	if err := Validate(modelText); err != nil {
		return "", err
	}
	return MirrorPrefix + modelText + MirrorSuffix, nil
}

// MirrorBriefing is Mirror for the two multi-line notes, the continuity
// briefing and the preflight: it runs ValidateContinuity instead of Validate
// and wraps the whole note, line feeds included, in the one quote, so the
// mirror spans its lines byte for byte (archive 40.3.8). ValidateContinuity
// checks each line as Validate does, double quote included, and holds the
// larger of the two line counts: New has held a preflight to its own.
func MirrorBriefing(modelText string) (string, error) {
	if err := ValidateContinuity(modelText); err != nil {
		return "", err
	}
	return MirrorPrefix + modelText + MirrorSuffix, nil
}

// forbiddenSubstring is refused in any case (tech 4.2.7; archive 40.3.8:
// "the substring `system-reminder` (case-insensitive)").
const forbiddenSubstring = "system-reminder"

// bannedWords may not appear outside a quote (tech 4.2.7: "`must`,
// `should`, `please`, `need`, `verify`, `verified`, `compliant`, `catch`,
// `caught`, `lie`, `cheat`, `deleted`; ASCII case-insensitive whole words").
var bannedWords = []string{
	"must", "should", "please", "need", "verify", "verified",
	"compliant", "catch", "caught", "lie", "cheat", "deleted",
}

// Validate checks a rendered note against tech 4.2.7's whole-string rule:
// it starts with MessagePrefix, is at most MaxMessageBytes, and is one line
// that passes checkLine: no banned word, no second person and no imperative
// outside a quote (templates.go), the same check STR-14 runs over the
// template table.
func Validate(s string) error {
	if !strings.HasPrefix(s, MessagePrefix) {
		return fmt.Errorf("render: message does not start with %q", MessagePrefix)
	}
	if len(s) > MaxMessageBytes {
		return overCap(fmt.Sprintf("render: message is %d bytes, want at most %d", len(s), MaxMessageBytes))
	}
	return checkLine(s)
}

// ValidateBriefing checks a multi-line note (G4: "A briefing, the only multi-line note, is split at its template's
// line feeds and each line checked separately; a line feed anywhere else is
// refused"): it starts with MessagePrefix, is at most
// MaxBriefingMessageBytes, holds at most maxBriefingLines lines, uses a line
// feed only between two non-empty lines, and every line passes checkLine.
func ValidateBriefing(s string) error { return validateLines(s, maxBriefingLines) }

// ValidateContinuity is ValidateBriefing for the continuity briefing, which
// may hold maxContinuityLines lines under the same byte cap.
func ValidateContinuity(s string) error { return validateLines(s, maxContinuityLines) }

// validateLines is both checks, with most the lines the note may hold.
func validateLines(s string, most int) error {
	if !strings.HasPrefix(s, MessagePrefix) {
		return fmt.Errorf("render: briefing does not start with %q", MessagePrefix)
	}
	if len(s) > MaxBriefingMessageBytes {
		return overCap(fmt.Sprintf("render: briefing is %d bytes, want at most %d", len(s), MaxBriefingMessageBytes))
	}
	lines := strings.Split(s, "\n")
	if len(lines) > most {
		return overCap(fmt.Sprintf("render: briefing has %d lines, want at most %d", len(lines), most))
	}
	for _, line := range lines {
		if line == "" {
			return errors.New("render: briefing has an empty line")
		}
		if err := checkLine(line); err != nil {
			return err
		}
	}
	return nil
}

// checkLine applies the rules every line obeys: ASCII only; none of '<',
// '>', a backtick or a control rune (a line feed included); no
// `system-reminder` in any case; and no banned word outside a quote.
func checkLine(line string) error {
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case c > unicode.MaxASCII:
			return errors.New("render: message holds a non-ASCII byte")
		case c == '<' || c == '>' || c == '`' || c == '"':
			return fmt.Errorf("render: message holds the forbidden character %q", c)
		case c < 0x20 || c == 0x7f:
			return errors.New("render: message holds a control character")
		}
	}
	if strings.Contains(strings.ToLower(line), forbiddenSubstring) {
		return fmt.Errorf("render: message holds %q", forbiddenSubstring)
	}
	return checkWords(line)
}

// checkWords refuses a banned word, a second-person word or an imperative
// outside a quote (statementOfFact). A
// quote opens at a single quote that does not follow a letter or digit and
// closes at the next one not followed by a letter or digit, so a single
// quote inside a word ("project's", "run's") is an apostrophe. A quote
// still open at the end of the line is refused, so an unclosed quote cannot
// hide the rest of the line from this check.
func checkWords(line string) error {
	unquoted, err := outsideQuotes(line)
	if err != nil {
		return err
	}
	start := -1
	for i := 0; i <= len(unquoted); i++ {
		if i < len(unquoted) && isAlnum(unquoted[i]) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			if w, ok := bannedWord(unquoted[start:i]); ok {
				return fmt.Errorf("render: message holds the banned word %q outside a quote", w)
			}
			start = -1
		}
	}
	return statementOfFact(unquoted)
}

// outsideQuotes returns line with every quoted span replaced by one space,
// or an error when a quote is never closed.
func outsideQuotes(line string) (string, error) {
	var out strings.Builder
	inQuote := false
	for i := 0; i < len(line); i++ {
		if line[i] == '\'' {
			prev := i > 0 && isAlnum(line[i-1])
			next := i+1 < len(line) && isAlnum(line[i+1])
			if !inQuote && !prev {
				inQuote = true
				out.WriteByte(' ')
				continue
			} else if inQuote && !next {
				inQuote = false
				continue
			}
		}
		if !inQuote {
			out.WriteByte(line[i])
		}
	}
	if inQuote {
		return "", errors.New("render: message holds a quote that is never closed")
	}
	return out.String(), nil
}

func bannedWord(w string) (string, bool) {
	for _, b := range bannedWords {
		if strings.EqualFold(w, b) {
			return b, true
		}
	}
	return "", false
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
