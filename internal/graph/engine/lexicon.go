package engine

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

const (
	// MaxExpansions is how many words the lexicon gives for one term.
	MaxExpansions = 3
	// LexiconWeight is what a word the lexicon added weighs, of what the
	// same word weighs typed.
	LexiconWeight = 0.5
)

// Expansion is a word the lexicon added to a request, as the scorer reads
// it (Tokens), and the term of the request it stands for.
type Expansion struct{ Term, Word string }

// expand is the words lex adds to a request of the words toks: for each
// term of lex whose words the request holds, the first MaxExpansions of
// those it gives that a node holds and the request does not. An added word
// is no word of the request, so it brings in no term of its own. The terms
// are read in order, so the same request and lexicon add the same words.
func (c corpus) expand(toks []string, lex map[string][]string) []Expansion {
	var out []Expansion
	added := map[string]bool{}
	for _, term := range slices.Sorted(maps.Keys(lex)) {
		said := Tokens(term)
		if len(said) == 0 || slices.ContainsFunc(said, func(t string) bool { return !slices.Contains(toks, t) }) {
			continue
		}
		words := Tokens(strings.Join(lex[term], " "))
		for _, w := range words[:min(len(words), MaxExpansions)] {
			if c.df[w] > 0 && !added[w] && !slices.Contains(toks, w) {
				added[w] = true
				out = append(out, Expansion{Term: term, Word: w})
			}
		}
	}
	return out
}

// widen scores the corpus against the request's words and the added ones,
// each of those at LexiconWeight of its own weight.
func (c corpus) widen(toks []string, weights map[string]float64, added []Expansion) ([]Seed, []ScopeRow) {
	all, w := slices.Clone(toks), maps.Clone(weights)
	for _, e := range added {
		all = append(all, e.Word)
		w[e.Word] = LexiconWeight * c.weights([]string{e.Word}, c.idf)[e.Word]
	}
	return c.score(all, w)
}

// lexicon is the line of a brief's tables that says what the lexicon added,
// by name when words is set and counted otherwise; "" when it added none.
func (b Brief) lexicon(words bool) string {
	if len(b.Expanded) == 0 {
		return ""
	}
	if !words {
		return fmt.Sprintf("lexicon: %d words added\n", len(b.Expanded))
	}
	parts := make([]string, len(b.Expanded))
	for i, e := range b.Expanded {
		parts[i] = e.Term + " -> " + e.Word
	}
	return "lexicon: " + strings.Join(parts, ", ") + "\n"
}
