package episode

import "strings"

// DefaultPushback is whether a line the person typed opens by turning the
// agent back: no, nope, stop, undo or revert as its first word (not "no
// problem" and its kin), or "why did you" or "I asked you/for" in its first
// 200 bytes. English only; the other corrections are language-free. It is the
// lexicon Options.Pushback is given outside a test, and the one audit's card
// counts by (internal/seed).
func DefaultPushback(text string) bool {
	l := strings.ToLower(strings.TrimSpace(text))
	if len(l) > 200 {
		l = l[:200]
	}
	first, rest := leadingWord(l)
	switch first {
	case "no", "nope":
		next, _ := leadingWord(strings.TrimLeft(rest, " ,.!;:-"))
		switch next {
		case "problem", "worries", "rush", "thanks", "need":
			return false
		}
		return true
	case "stop", "undo", "revert":
		return true
	}
	return strings.Contains(l, "why did you") || strings.Contains(l, "i asked you") ||
		strings.Contains(l, "i asked for") || strings.Contains(l, "i already asked")
}

// StartsNo is whether the line opens with no or nope: an answer, not a
// correction, when the agent's last words asked a question.
func StartsNo(text string) bool {
	first, _ := leadingWord(strings.ToLower(strings.TrimSpace(text)))
	return first == "no" || first == "nope"
}

// leadingWord is s's leading run of ASCII letters and what follows it.
func leadingWord(s string) (string, string) {
	i := strings.IndexFunc(s, func(r rune) bool { return r < 'a' || r > 'z' })
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i:]
}
