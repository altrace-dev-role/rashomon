package directive

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// rootAsk is what the person first asks for in the ROOT1 tests: no standing
// phrase in it, so the clause pass finds no directive.
const rootAsk = "fix the login test"

// rootQueued is a prompt typed while the agent works.
func rootQueued(uuid, parent, text string) string {
	return `{"type":"attachment","uuid":"` + uuid + `","parentUuid":` + cutParent(parent) +
		`,"attachment":{"type":"queued_command","prompt":"` + text + `","origin":{"kind":"human"}}}`
}

// rootFrom is a user record with the origin kind given, or with no origin
// key when kind is "".
func rootFrom(uuid, parent, kind, text string) string {
	origin := ""
	if kind != "" {
		origin = `"origin":{"kind":"` + kind + `"},`
	}
	return `{"type":"user","uuid":"` + uuid + `","parentUuid":` + cutParent(parent) + `,` + origin +
		`"message":{"role":"user","content":"` + text + `"}}`
}

// TestROOT1_TheIntentIsTheOpeningOfTheFirstTypedLine: a Reading's Intent is
// the first typed line of the person's on the live chain, a queued prompt
// included, and stays that line across compactions. A summary, a line with
// no mark, a peer's line and a command are never it. Its words are the
// opening of that line's own text: the first sentence and the whole sentences
// after it on the same line for as long as the quote keeps the line law,
// never a cut sentence; a first sentence that breaks the law is returned
// whole for the briefing to count. A paste alone is no intent, and a chain
// that ends before a root names none, since its first typed line is not
// known to be the session's first. Break: take a later line, a line by role,
// cut a sentence, join the next line, read a paste, or name an intent on a
// chain cut short, and this fails.
func TestROOT1_TheIntentIsTheOpeningOfTheFirstTypedLine(t *testing.T) {
	long := "fix the login test on the build host, the one that fails only when the cache is cold and the clock is behind, and keep every fixture as it is, and say in the commit which of the three hosts it was seen on, and which of the two runners, and at what hour of the night it began to fail"
	for _, row := range []struct {
		name  string
		lines []string
		want  Directive
	}{
		{"the first typed line and no later one", []string{
			cutUser("u1", "", rootAsk), cutAsst("a1", "u1"), cutUser("u2", "a1", "now add one for logout"),
		}, Directive{Kind: KindIntent, Said: rootAsk, Line: 1}},
		{"a queued prompt typed first", []string{
			cutAsst("a0", ""), rootQueued("q1", "a0", "sweep the porch"), cutAsst("a1", "q1"), cutUser("u2", "a1", "rake the leaves"),
		}, Directive{Kind: KindIntent, Said: "sweep the porch", Line: 2}},
		{"a summary and a line with no mark are passed over", []string{
			cutSummary("s1", ""), rootFrom("u0", "s1", "", "words with no mark"), cutUser("u1", "u0", "rake the leaves"),
		}, Directive{Kind: KindIntent, Said: "rake the leaves", Line: 3}},
		{"a peer's line is passed over", []string{
			rootFrom("u0", "", "peer", "words of another session"), cutUser("u1", "u0", "rake the leaves"),
		}, Directive{Kind: KindIntent, Said: "rake the leaves", Line: 2}},
		{"a command is passed over", []string{
			cutUser("u0", "", "<command-name>/status</command-name>"), cutUser("u1", "u0", "rake the leaves"),
		}, Directive{Kind: KindIntent, Said: "rake the leaves", Line: 2}},
		{"two compactions later it is still the first", []string{
			cutUser("u1", "", rootAsk), cutAsst("a1", "u1"), cutRow("b1"), cutSummary("s1", "b1"),
			cutUser("u2", "s1", "now add one for logout"), cutAsst("a2", "u2"), cutRow("b2"), cutUser("u3", "b2", "and write it up"),
		}, Directive{Kind: KindIntent, Said: rootAsk, Line: 1}},
		{"whole sentences while they fit", []string{
			cutUser("u1", "", "Fix the login test. It fails on the build host only. "+long),
		}, Directive{Kind: KindIntent, Said: "Fix the login test. It fails on the build host only.", Line: 1}},
		{"the next line is not joined", []string{
			cutUser("u1", "", rootAsk+`\nthen the one for logout`),
		}, Directive{Kind: KindIntent, Said: rootAsk, Line: 1}},
		{"a sentence the line law refuses ends the run", []string{
			cutUser("u1", "", "Fix the login test. See `auth.go` for it. Then stop."),
		}, Directive{Kind: KindIntent, Said: "Fix the login test.", Line: 1}},
		{"a first sentence over the cap is returned whole", []string{
			cutUser("u1", "", long),
		}, Directive{Kind: KindIntent, Said: long, Line: 1}},
		{"a paste alone is no intent", []string{
			cutUser("u1", "", "<paste>fix the login test</paste>"), cutAsst("a1", "u1"), cutUser("u2", "a1", "rake the leaves"),
		}, Directive{}},
		{"no typed line is no intent", []string{
			cutAsst("a1", ""), cutAttach("h1", "a1"),
		}, Directive{}},
		{"a chain that does not reach its start names none", []string{
			cutUser("u1", "gone", rootAsk), cutAsst("a1", "u1"),
		}, Directive{}},
	} {
		rd, err := ReadAt(writeTranscript(t, row.lines...), ctx1Cap)
		if err != nil || rd.Intent != row.want {
			t.Errorf("%s: Intent = %+v, %v; want %+v", row.name, rd.Intent, err, row.want)
		}
	}
	if len(long) <= slot.MaxSaidBytes {
		t.Fatalf("the long sentence is %d bytes; the rows need one over %d", len(long), slot.MaxSaidBytes)
	}
	bare := writeTranscript(t, rootFrom("u1", "", "", rootAsk))
	if rd, err := ReadAt(bare, ctx1Cap); !errors.Is(err, ErrNoMark) || rd.Intent != (Directive{}) {
		t.Errorf("a transcript with no mark: Intent = %+v, %v; want none and ErrNoMark", rd.Intent, err)
	}
}

// TestROOT1_QuotableIsTheIntentThenTheDirectives: what a briefing may say of
// a reading is its intent, when it has one, then its directives in their
// order, and the directives alone are unchanged by it. Break: leave the
// intent out, put it last, or add a zero one, and this fails.
func TestROOT1_QuotableIsTheIntentThenTheDirectives(t *testing.T) {
	path := writeTranscript(t,
		cutUser("u1", "", rootAsk), cutAsst("a1", "u1"), cutUser("u2", "a1", "always run vet before merges"),
	)
	rd, err := ReadAt(path, ctx1Cap)
	stands := []Directive{{KindDirective, "always run vet before merges", 3, 0, 0, 0}}
	want := []Directive{{Kind: KindIntent, Said: rootAsk, Line: 1}, stands[0]}
	if err != nil || !slices.Equal(rd.Directives, stands) || !slices.Equal(rd.Quotable(), want) {
		t.Errorf("Directives = %+v, Quotable = %+v, %v; want %+v and %+v", rd.Directives, rd.Quotable(), err, stands, want)
	}
	none := Reading{Directives: stands}
	if !slices.Equal(none.Quotable(), stands) {
		t.Errorf("with no intent Quotable = %+v; want the directives alone", none.Quotable())
	}
}

// TestROOT1_TheBriefingSaysTheIntentLastAndNeverDropsIt: the intent stated
// before the compaction is the briefing's last line, under the newest
// directives, since it is the oldest words; the lines dropped to fit the eight
// and the byte cap are never it; alone it is a briefing. One stated after the
// compaction is not said. One the line law refuses is counted withheld. A
// directive typed in the intent's own words has no line of its own, and a
// correction of it stands alone. The record holds the intent as its keyed
// digest and length. Break: drop the intent as the oldest line, say it first,
// say a directive twice, or record its words, and this fails.
func TestROOT1_TheBriefingSaysTheIntentLastAndNeverDropsIt(t *testing.T) {
	intent := Directive{Kind: KindIntent, Said: rootAsk, Line: 1}
	b := Boundary{UUID: "b", Line: 100}
	ten := []Directive{intent}
	for i, n := range []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"} {
		ten = append(ten, Directive{Kind: KindDirective, Said: "standing directive " + n, Line: i + 2})
	}
	f, ok := Briefing(ten, b, testDigest, 1)
	want := head(3, 0) + "\n'standing directive ten'\n'standing directive nine'\n'standing directive eight'\n" +
		"'standing directive seven'\n'standing directive six'\n'standing directive five'\n" +
		"'standing directive four'\n'" + rootAsk + "'"
	if !ok || f.Message.Text() != want {
		t.Errorf("an intent under ten directives reads\n%s\nwant\n%s", f.Message.Text(), want)
	}
	rec := head(3, 0) + "\na quote of 22 bytes\na quote of 23 bytes\na quote of 24 bytes\na quote of 24 bytes" +
		"\na quote of 22 bytes\na quote of 23 bytes\na quote of 23 bytes" +
		fmt.Sprintf("\na quote of %d bytes", len(rootAsk))
	if ok && f.Record.Text() != rec {
		t.Errorf("its record reads\n%s\nwant\n%s", f.Record.Text(), rec)
	}
	for _, s := range f.Record.Slots() {
		if v, isSaid := s.Value.(slot.Said); isSaid && s.Name == "said8" && (!v.Keyed() || v.Digest() != testDigest(rootAsk)) {
			t.Errorf("record slot said8 holds %+v; want the intent's keyed digest", v)
		}
	}

	var long []Directive
	for i := 1; i <= 5; i++ {
		words := func(kind string) string {
			s := fmt.Sprintf("%s %d ", kind, i) + strings.Repeat("keep the split across the compaction ", 7)
			return s[:slot.MaxSaidBytes]
		}
		long = append(long, Directive{Kind: KindDirective, Said: words("directive"), Line: 10 + i},
			Directive{Kind: KindCorrection, Said: words("correction"), Line: 20 + i, Restates: 10 + i})
	}
	f, ok = Briefing(append([]Directive{intent}, long...), b, testDigest, 1)
	lines := strings.Split(f.Message.Text(), "\n")
	if !ok || len(lines) != 4 || lines[0] != head(3, 0) || lines[1] != "'"+long[9].Said+"', restating '"+long[8].Said+"'" ||
		lines[3] != "'"+rootAsk+"'" {
		t.Errorf("an intent under five long corrections reads\n%s\nwant the newest two whole, 3 earlier, and the intent last", f.Message.Text())
	}

	for name, tc := range map[string]struct {
		ds   []Directive
		want string
	}{
		"alone": {[]Directive{intent}, head(0, 0) + "\n'" + rootAsk + "'"},
		"stated after the compaction": {[]Directive{
			{Kind: KindIntent, Said: rootAsk, Line: 150}, {Kind: KindDirective, Said: "keep the split", Line: 4},
		}, head(0, 0) + "\n'keep the split'"},
		"refused by the line law": {[]Directive{
			{Kind: KindIntent, Said: "fix `login` first", Line: 1}, {Kind: KindDirective, Said: "keep the split", Line: 4},
		}, head(0, 1) + "\n'keep the split'"},
		"a directive typed in its words": {[]Directive{
			{Kind: KindIntent, Said: "always run vet before merges. Fix the login test.", Line: 1},
			{Kind: KindDirective, Said: "always run vet before merges", Line: 1},
			{Kind: KindCorrection, Said: "i told you, run vet before merges", Line: 9, Restates: 1},
		}, head(0, 0) + "\n'i told you, run vet before merges'\n'always run vet before merges. Fix the login test.'"},
		"a refused intent holding a directive is counted once": {[]Directive{
			{Kind: KindIntent, Said: "always run `vet` before merges", Line: 1},
			{Kind: KindDirective, Said: "always run `vet` before merges", Line: 1},
			{Kind: KindDirective, Said: "keep the split", Line: 4},
		}, head(0, 1) + "\n'keep the split'"},
	} {
		if f, ok := Briefing(tc.ds, b, testDigest, 1); !ok || f.Message.Text() != tc.want {
			t.Errorf("%s reads\n%s\nwant\n%s", name, f.Message.Text(), tc.want)
		}
	}
	for name, ds := range map[string][]Directive{
		"an intent after the compaction alone": {{Kind: KindIntent, Said: rootAsk, Line: 150}},
		"a refused intent alone":               {{Kind: KindIntent, Said: "fix `login` first", Line: 1}},
	} {
		if f, ok := Briefing(ds, b, testDigest, 1); ok {
			t.Errorf("%s: a briefing %q", name, f.Message.Text())
		}
	}

	// intentBefore itself: what it hands on holds no intent, the one stated
	// after the compaction included, and a directive is held back as the
	// intent's own words only on the intent's line.
	keep := Directive{Kind: KindDirective, Said: "keep the split", Line: 4}
	in, rest := intentBefore([]Directive{{Kind: KindIntent, Said: rootAsk, Line: 150}, keep}, b.Line)
	if in.Said != "" || !slices.Equal(rest, []Directive{keep}) {
		t.Errorf("an intent after the compaction: intent %+v, rest %+v; want none and %+v alone", in, rest, keep)
	}
	later := Directive{Kind: KindDirective, Said: "always run vet before merges", Line: 7}
	in, rest = intentBefore([]Directive{
		{Kind: KindIntent, Said: "always run vet before merges. Fix the login test.", Line: 1}, later,
	}, b.Line)
	if in.Line != 1 || !slices.Equal(rest, []Directive{later}) {
		t.Errorf("the intent's words typed again on a later line: intent %+v, rest %+v; want line 1 and %+v kept", in, rest, later)
	}
}
