package engine

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/graphtest"
)

// stale is a request in none of the specimen's words, for its purge job.
const stale = "tidy the nightly cleanup of stale logins"

const purgeSym graph.ID = "sym:py:jobs:func:jobs.purge_sessions.purge"

func lexBrief(t *testing.T, prompt string, lex map[string][]string) Brief {
	t.Helper()
	return Build(graphtest.New(t).Store, graph.RevCommit(graphtest.Commit), prompt, Options{IDF: true, Lexicon: lex})
}

func rowOf(b Brief, id graph.ID) ScopeRow {
	for _, r := range b.Rows {
		if r.ID == id {
			return r
		}
	}
	return ScopeRow{}
}

// TestLexicon_ARequestInOtherWordsReachesTheCode (AD16): a request in none
// of the words the code uses is sent nothing, and with a lexicon that has
// two of its words it is sent the lines around the job they mean. The
// explanation names each word added and the word it was added for.
func TestLexicon_ARequestInOtherWordsReachesTheCode(t *testing.T) {
	if b := lexBrief(t, stale, nil); b.Text() != "" || len(b.Seeds) != 0 {
		t.Fatalf("premise: with no lexicon the brief is %q", b.Text())
	}
	b := lexBrief(t, stale, map[string][]string{"cleanup": {"purge"}, "login": {"sessions"}, "invoice": {"settings"}})
	if !slices.ContainsFunc(b.Seeds, func(s Seed) bool { return s.ID == purgeSym }) {
		t.Errorf("seeds = %v; want the purge job among them", b.Seeds)
	}
	if !strings.Contains(b.Text(), "jobs/purge_sessions.py") {
		t.Errorf("the brief names no purge job: %q", b.Text())
	}
	if want := []Expansion{{Term: "cleanup", Word: "purg"}, {Term: "login", Word: "session"}}; !slices.Equal(b.Expanded, want) {
		t.Errorf("added %v; want %v", b.Expanded, want)
	}
	if want := "\nlexicon: cleanup -> purg, login -> session\n"; !strings.Contains(b.Explain(), want) {
		t.Errorf("the explanation lacks %q:\n%s", want, b.Explain())
	}
	if e := b.Evidence(); !strings.Contains(e, "\nlexicon: 2 words added\n") || strings.Contains(e, "cleanup") {
		t.Errorf("the evidence should count the words added and name none:\n%s", e)
	}
}

// TestLexicon_SaysNothingOfWhatTheRequestNames (AD16): what a lexicon adds
// picks the related code and no more. The request's own words, their
// weights and every role read from them, the unit first, are what they are
// with no lexicon, and so is whether the request carries a task at all: the
// bands a role line is stated at were measured with none.
func TestLexicon_SaysNothingOfWhatTheRequestNames(t *testing.T) {
	lex := map[string][]string{"daily": {"purge", "sessions", "connection"}, "expiry": {"purge"}, "cleanup": {"purge"}, "ttl": {"put"}}
	for _, p := range []string{"fan-in of the daily report", "make session expiry respect the org-level timeout override.", "fix purge in jobs/purge_sessions.py, the daily one", "cleanup"} {
		plain, with := lexBrief(t, p, nil), lexBrief(t, p, lex)
		if !reflect.DeepEqual(plain.Roles, with.Roles) || !slices.Equal(plain.Tokens, with.Tokens) || !reflect.DeepEqual(plain.Weights, with.Weights) {
			t.Errorf("%q: the lexicon changed what the request names:\n%s\n--\n%s", p, plain.Explain(), with.Explain())
		}
		if p == "cleanup" && (with.Text() != "" || len(with.Seeds) != 0) {
			t.Errorf("%q carries no task and was sent %q", p, with.Text())
		}
	}
	for _, none := range []map[string][]string{{}, {"invoice": {"purge"}}, {"daily": {"report"}}, {"daily": {"nosuchword"}}, {"the": {"purge"}}} {
		plain, with := lexBrief(t, "fan-in of the daily report", nil), lexBrief(t, "fan-in of the daily report", none)
		if plain.Text() != with.Text() || !reflect.DeepEqual(plain.Rows, with.Rows) || len(with.Expanded) != 0 || strings.Contains(with.Explain(), "lexicon:") {
			t.Errorf("a lexicon with nothing to add, %v, changed the brief:\n%s", none, with.Explain())
		}
	}
}

// TestLexicon_AnAddedWordWeighsHalf (AD16): a word the lexicon adds scores
// half of what it scores typed, so of two places as well described the one
// the request names itself is first; and a word both typed and added is the
// one typed.
func TestLexicon_AnAddedWordWeighsHalf(t *testing.T) {
	typed := rowOf(lexBrief(t, stale+" purge", nil), purgeSym).Score
	added := rowOf(lexBrief(t, stale, map[string][]string{"cleanup": {"purge"}}), purgeSym).Score
	if typed == 0 || math.Abs(added-typed/2) > 1e-9 {
		t.Errorf("purge typed scores %.3f and added %.3f; want half", typed, added)
	}
	both := lexBrief(t, stale+" purge", map[string][]string{"cleanup": {"purge"}})
	if got := rowOf(both, purgeSym).Score; got != typed || len(both.Expanded) != 0 {
		t.Errorf("typed and added scores %.3f with %v added; want the typed %.3f and none", got, both.Expanded, typed)
	}
}

// TestLexicon_IsBounded (AD16): a term gives its first three words, a term
// of two words needs both in the request, a word added is no term of its
// own, and a word two terms give is added once, for the first by letter.
func TestLexicon_IsBounded(t *testing.T) {
	added := func(lex map[string][]string) string {
		var out []string
		for _, e := range lexBrief(t, stale, lex).Expanded {
			out = append(out, fmt.Sprint(e.Term, ">", e.Word))
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct {
		lex  map[string][]string
		want string
	}{
		{map[string][]string{"cleanup": {"purge", "session", "org", "connection"}}, "cleanup>purg cleanup>session cleanup>org"},
		{map[string][]string{"stale login": {"purge"}, "stale invoice": {"org"}}, "stale login>purg"},
		{map[string][]string{"cleanup": {"purge"}, "purge": {"session"}}, "cleanup>purg"},
		{map[string][]string{"login": {"session"}, "cleanup": {"session"}}, "cleanup>session"},
	} {
		if got := added(c.lex); got != c.want {
			t.Errorf("%v added %q; want %q", c.lex, got, c.want)
		}
	}
}
