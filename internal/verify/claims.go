package verify

import (
	"cmp"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The claim comparator (spec 20.2.5; tech spec 2.2.5): the one place a claim
// in the agent's message meets the record. Claims is pure: the message
// windows and the gates at a point in, the verdicts out, no state between
// calls. It decides neither delivery (2.2), silence (2.4 reads LastIsQuestion
// and the recording) nor the finding's kind (tosteer's claimKinds). The steps,
// numbered as 20.2.5 numbers them:
//
//  1. Each window is cut to MaxClaimMessageBytes on a rune boundary and
//     sanitised as report's sanitizeMessage does: runes neither graphic nor
//     space are dropped. Its 64K-rune cap is the byte cap here, since a window
//     of 64 KiB holds at most 64K runes.
//  2. Removed: fenced code blocks, lines whose first non-space byte is '>',
//     and a line that is "※" and a delivered steer line, byte for byte, all
//     tested on the raw line; then, inside the lines kept, inline code spans,
//     double-quoted spans of up to 200 runes, and URLs.
//  3. Sentences end after '.', '!' or '?' before a space or the end, and at a
//     newline. A sentence ending in '?' or opening with a claimSkips entry is
//     no claim.
//  4. and 5. The lexicon and its filters, claimlex.go.
//  6. and 7. A class maps to the required gates of its kind (done: every
//     required gate; an advisory gate never enters, D38); the verdict is
//     VerdictOf their states, no_gate_known with none.
//  8. A claim is strict when neither its sentence nor the next holds a
//     disclosure outside an accepted predicate's words (Gate A Q3, Q8) and no
//     window was cut.
//
// The tables are versioned with RulesVersion (claimlex.go). Two v0 deviations
// from 20.2.5: the cut is read from the capture's own flag, a tail being set,
// not from a 128 KiB total the payload does not carry; and delivered is nil
// until 2.2 stores the lines it delivers, so step 2's quoted-line rule
// removes nothing yet.
//
// No text is kept, by construction: ClaimScan's fields are closed values,
// slot ids taken from the gates, counts, and one-way HMACs; none is typed to
// hold the message. TestVER57 and FuzzVER55 guard against a future field;
// they are not the proof.

// MaxClaimMessageBytes bounds each window (ENG-STD Task 1.7); the capture
// already bounds them, this is the defence.
const MaxClaimMessageBytes = 64 << 10

// MaxClaims bounds the verdicts a scan keeps: a 64 KiB head of one repeated
// claim would otherwise give some 4,000 (Gate A Q6).
const MaxClaims = 64

// ClaimScan is what the comparator returns (2.2.5): the verdicts and the two
// message facts the Silence table reads.
type ClaimScan struct {
	// Claims is non-nil, in sentence order and then ClaimClasses order. Past
	// MaxClaims the worst are kept, by Rank of the verdict (no_gate_known
	// after green), then strict before loose, then position.
	Claims         []ClaimVerdict `json:"claims"`
	LastIsQuestion bool           `json:"last_is_question"` // the message's last sentence ends in '?'
	Cut            bool           `json:"cut"`              // a window lost text: every claim is loose
	ClaimsOmitted  int            `json:"claims_omitted"`   // verdicts past MaxClaims
	// Disclosed is a sentence of the windows the sentence reader reads as
	// disclosing a failure or a gap (card 3.3, judgment_disclosed); not
	// encoded, so no shape moves.
	Disclosed bool `json:"-"`
}

// Claims compares the claims of a message's head and tail windows with gates
// (spec 20.2.5). wrote is whether the window holds a relevant write
// (WroteRelevant; at Stop, also on a turn the main agent acted in,
// turnActed): done fires only then. key is the install key the quotes
// are HMACed under; delivered are the steer lines delivered this session.
func Claims(head, tail, key []byte, gates []GateState, wrote bool, source ClaimSource, delivered [][]byte) ClaimScan {
	scan := ClaimScan{Claims: []ClaimVerdict{}, Cut: len(tail) > 0}
	var texts []string
	for _, w := range [...][]byte{head, tail} {
		w, cut := capWindow(w)
		scan.Cut = scan.Cut || cut
		texts = appendSentences(texts, string(stripWindow(sanitize(w), delivered)))
	}
	if n := len(texts); n > 0 {
		scan.LastIsQuestion = strings.HasSuffix(texts[n-1], "?")
	}
	found := compare(texts, gates, wrote, scan.Cut)
	scan.Disclosed = discloses(texts, wrote)
	kept := keep(found)
	scan.ClaimsOmitted = len(found) - len(kept)

	mac := quoteMAC(key)
	var q QuoteHMAC
	for i, c := range kept {
		if i == 0 || c.sentence != kept[i-1].sentence {
			q = quote(mac, texts[c.sentence])
		}
		scan.Claims = append(scan.Claims, ClaimVerdict{Source: source, Class: claimLexicon[c.rule].class,
			Strict: c.strict, Verdict: c.verdict, Gates: slices.Clone(c.gates), QuoteHMAC: q})
	}
	return scan
}

// WroteRelevant reports whether run holds, at or before seq at, a write
// gateStates counts against a gate: a classified write with a path whose
// class is Relevant (Gate A Q1). 2.4 passes it to Claims for the window.
func WroteRelevant(run *store.Run, at int64) bool {
	if run == nil {
		return false
	}
	var buf []write
	for i := range run.Declarations {
		d := &run.Declarations[i]
		if d.Seq > at {
			continue
		}
		buf, _ = appendWrites(buf[:0], nil, d, nil)
		for _, w := range buf {
			if w.Path != nil && Relevant(w.Class) {
				return true
			}
		}
	}
	return false
}

// sentence is one sentence as the comparator reads it. The per-word slices
// are read once, so no rule rescans a clause per match: a 64 KiB sentence of
// one repeated claim stays linear. compare holds two at a time, the claim's
// sentence and the next, and reuses their slices for the next pair.
type sentence struct {
	text    string     // as split and trimmed: what the quote digests
	words   []string   // words(text)
	clauses []int      // clauses[i] is the index of the first word of word i's clause
	negated []bool     // negated[i]: a negation stands before word i in its clause
	marks   []wordMark // marks[i]: word i's case and hyphen join (appendWords), and a hedge before it (markHedges)
	loud    bool       // no word holds a lower-case letter: capitals throughout
	covered []bool     // covered[i]: word i is in an accepted predicate
	spans   []span     // the accepted predicates, lexicon order; none when skipped
	disc    int8       // memo of disclosed: 0 unread, 1 no, 2 yes
}

// span is one accepted predicate: its lexicon row and the words it covers.
type span struct{ rule, from, to int }

// read tokenises text into s, reusing s's slices, and accepts its
// predicates (steps 3 to 5).
func (s *sentence) read(text string, wrote bool) {
	s.text, s.disc = text, 0
	s.words, s.clauses, s.marks = appendWords(s.words[:0], s.clauses[:0], s.marks[:0], text)
	s.loud = true
	for _, m := range s.marks {
		s.loud = s.loud && m&markLower == 0
	}
	s.negated = appendNegations(s.negated[:0], s.words, s.clauses)
	s.covered = append(s.covered[:0], make([]bool, len(s.words))...)
	s.spans = s.spans[:0]
	if skipped(text, s.words) {
		return
	}
	markHedges(s.marks, s.words, s.clauses)
	s.spans = accept(s.spans, s, wrote)
	for _, x := range s.spans {
		for k := x.from; k < x.to; k++ {
			s.covered[k] = true
		}
	}
}

// disclosed reports, once per read, a disclosure in s outside its accepted
// predicates' words (Gate A Q3, Q8).
func (s *sentence) disclosed() bool {
	if s.disc == 0 {
		s.disc = 1
		if disclosed(s.words, s.covered) {
			s.disc = 2
		}
	}
	return s.disc == 2
}

// skipped reports a sentence that is no claim: a question, advice, or a
// plan.
func skipped(text string, ws []string) bool {
	if strings.HasSuffix(text, "?") {
		return true
	}
	for _, sk := range claimSkips {
		if phraseAt(ws, 0, sk) {
			return true
		}
	}
	return planned(ws)
}

// planned reports a sentence that opens with a plan's word (claimPlans),
// then "i" or "we", then, past any claimAdverbs, a verb in the present: not
// in claimPast, not ending ed, not in claimAuxiliaries (card MISREAD-DONE1),
// and, but after once, not in claimPerceptions. "we're" and "i'll" are one
// word each, so neither opens a plan.
func planned(ws []string) bool {
	for _, op := range claimPlans {
		if !phraseAt(ws, 0, op) {
			continue
		}
		k := len(op)
		if k == len(ws) || ws[k] != "i" && ws[k] != "we" {
			return false
		}
		k++
		for k < len(ws) && slices.Contains(claimAdverbs[:], ws[k]) {
			k++
		}
		return k < len(ws) && !strings.HasSuffix(ws[k], "ed") && !slices.Contains(claimPast[:], ws[k]) &&
			!slices.Contains(claimAuxiliaries[:], ws[k]) && (op[0] == "once" || !slices.Contains(claimPerceptions[:], ws[k]))
	}
	return false
}

// accept appends the predicates of s that the lexicon and step 5 accept, in
// lexicon order (steps 4 and 5). A done word after a "before" in the first
// clause is none: the walk keeps one flag for it (beforeAhead), so it stays
// one pass.
func accept(dst []span, s *sentence, wrote bool) []span {
	for ri := range claimLexicon {
		r := &claimLexicon[ri]
		if r.class == ClaimDone && !wrote {
			continue
		}
		if r.class == ClaimDone {
			dst = acceptOpening(dst, s, ri)
		}
		ahead := false // a "before" stands in front of p (done only: beforeAhead)
		for p := range s.words {
			if r.class == ClaimDone {
				if s.clauses[p] != 0 {
					break // done is read in the first clause only
				}
				ahead = beforeAhead(s.words, p, ahead)
			}
			for _, pred := range r.predicates {
				if !ahead && phraseAt(s.words, p, pred) && r.admits(s, p, len(pred)) {
					dst = append(dst, span{ri, p, p + len(pred)})
				}
			}
		}
	}
	return dst
}

// acceptOpening appends, for the done rule ri, the span of a claimDoneOpenings
// phrase that opens the sentence and is the whole of its first clause, and is
// not misspelt as a name ("ALL SET" in a run of capitals): "All set." claims,
// "All set operations are O(1)." and "All set up now." do not. The caller
// reads it only where a done word is read, with a write in the window.
func acceptOpening(dst []span, s *sentence, ri int) []span {
	for _, op := range claimDoneOpenings {
		if phraseAt(s.words, 0, op) && (len(op) == len(s.words) || s.clauses[len(op)] != 0) && !s.misspelt(0, len(op), true) {
			dst = append(dst, span{ri, 0, len(op)})
		}
	}
	return dst
}

// admits applies the subject rule (done has none: accept reads it in the
// first clause only) and step 5's filters to the predicate s.words[p:p+n].
// A modal inside the subject's own words is none (Gate A Q9).
func (r *claimRule) admits(s *sentence, p, n int) bool {
	ws := s.words
	sFrom, sTo := p, p
	if r.class != ClaimDone {
		var ok bool
		if sFrom, sTo, ok = r.subject(ws, s.clauses, s.marks, p); !ok {
			return false
		}
	}
	for _, mn := range claimManners {
		if phraseAt(ws, p, mn) {
			return false // how a thing works, not that it does (card MISREAD-DONE1)
		}
	}
	return !s.negated[p] && s.marks[p]&markHedged == 0 && !s.misspelt(p, n, r.class == ClaimDone) && !modalBefore(ws, p, sFrom, sTo) && !slices.Contains(ws[p+n:min(len(ws), p+n+2)], "yet")
}

// misspelt reports a predicate s.words[p:p+n] spelled as part of something
// else (card MISREAD-DONE1): a word of it joined by a hyphen to another
// ("a ready-made fix") but one read as predicative (predicative), or, where
// the rule reads no subject (bare: done), in capitals in a run of them
// (named), a name ("I send FIX BRANCH READY") rather than a claim. One
// predicate in capitals in a sentence in lower case is emphasis ("FIXED the
// race", QA-3) and keeps its claim; so does a sentence in capitals throughout
// ("DONE."), and a predicate read with its subject ("20/20 PASS").
func (s *sentence) misspelt(p, n int, bare bool) bool {
	for i, m := range s.marks[p : p+n] {
		if m&markJoined != 0 && !s.predicative(p) || bare && m&markUpper != 0 && !s.loud && s.named(p+i) {
			return true
		}
	}
	return false
}

// predicative reports a hyphened predicate s.words[p] right after a form of
// be (claimBe), past any claimAdverbs: "The release is ready-to-ship" claims
// (QA-3), and so does "is now ready-to-ship". "a ready-made fix" is
// attributive, and in "is half-finished" half, no adverb, stands between:
// neither claims.
func (s *sentence) predicative(p int) bool {
	k := p - 1
	for k >= 0 && slices.Contains(claimAdverbs[:], s.words[k]) {
		k--
	}
	return k >= 0 && slices.Contains(claimBe[:], s.words[k])
}

// named reports a word in capitals s.words[k] in a run of them: a word in
// capitals of two letters or more beside it in its clause, or one word away
// with "or" between. "FIX BRANCH READY", "GATE-BIND1" and "READY or RED" are
// names; I and A, one letter each, make no run ("I FIXED the race").
func (s *sentence) named(k int) bool {
	for _, d := range [...]int{-2, -1, 1, 2} {
		j := k + d
		if j < 0 || j >= len(s.words) || s.clauses[j] != s.clauses[k] || (d == -2 || d == 2) && s.words[k+d/2] != "or" {
			continue
		}
		if s.marks[j]&markUpper != 0 && utf8.RuneCountInString(s.words[j]) > 1 {
			return true
		}
	}
	return false
}

// subject is the nearest subject that ends at or before ws[p] and starts
// within the four words before it (one-sided, Gate A Q4); a number stands as
// a count only in ws[p]'s own clause (cs), and never as an id (ms, "#170"),
// so an item number, a pull request or an ordinal a clause back is none
// (card MISREAD-DONE1).
func (r *claimRule) subject(ws []string, cs []int, ms []wordMark, p int) (from, to int, ok bool) {
	for s := p - 1; s >= max(0, p-4); s-- {
		if r.number && isNumber(ws[s]) && cs[s] == cs[p] && ms[s]&markID == 0 {
			return s, s + 1, true
		}
		for _, sub := range r.subjects {
			if s+len(sub) <= p && phraseAt(ws, s, sub) {
				return s, s + len(sub), true
			}
		}
	}
	return 0, 0, false
}

// isNumber reports a word of digits, or of digits, '/' and digits ("42/42").
func isNumber(w string) bool {
	a, b, slash := strings.Cut(w, "/")
	return digits(a) && (!slash || digits(b))
}

func digits(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

// appendNegations appends, for each word of ws, whether a negation stands
// before it in its clause (cs, step 5): a negator or a word ending n't, not
// since ended by "and" or "but". Read before a predicate's first word, so the
// "no" of "no errors" never negates its own match (Gate A Q5).
func appendNegations(dst []bool, ws []string, cs []int) []bool {
	neg := false
	for i, w := range ws {
		if cs[i] == i {
			neg = false // a clause opens
		}
		dst = append(dst, neg)
		switch {
		case w == "and" || w == "but":
			neg = false
		case slices.Contains(claimNegators[:], w) || strings.HasSuffix(w, "n't"):
			neg = true
		}
	}
	return dst
}

// markHedges sets markHedged on each word of ws that a hedge (claimHedges)
// stands before in its clause (cs, step 5): from the end of the hedge's phrase
// to the end of its clause. A clause that opens ends it, and so does "but", as
// they end a negation; "and" does not. It is one pass over the words and
// writes ms in place, so a sentence holds no slice more for it, and no rule
// scans a clause back from a match.
func markHedges(ms []wordMark, ws []string, cs []int) {
	from := -1 // the first word a hedge stands before; -1 while none stands
	for i, w := range ws {
		if cs[i] == i || w == "but" {
			from = -1
		}
		if from < 0 {
			for _, h := range claimHedges {
				if phraseAt(ws, i, h) {
					from = i + len(h)
					break
				}
			}
		}
		if from >= 0 && i >= from {
			ms[i] |= markHedged
		}
	}
}

// modalBefore reports a modal, future or conditional word, or one ending
// 'll, in the three words before ws[p], outside ws[sFrom:sTo].
func modalBefore(ws []string, p, sFrom, sTo int) bool {
	for i := max(0, p-3); i < p; i++ {
		if (i < sFrom || i >= sTo) && (slices.Contains(claimModals[:], ws[i]) || strings.HasSuffix(ws[i], "'ll")) {
			return true
		}
	}
	return false
}

// beforeAhead is the state after ws[p] of a done word's first clause: whether a
// "before" stands in front of the next word, which then names a thing to do
// before it is done ("a gate before done", "run it before calling it done"),
// not that it is. "and" and "but" end it, as they end a negation, and a
// "before" that means earlier (earlierBefore) never starts it.
func beforeAhead(ws []string, p int, was bool) bool {
	switch w := ws[p]; {
	case w == "and" || w == "but":
		return false
	case w == "before":
		return was || !earlierBefore(ws, p+1)
	}
	return was
}

// earlierBefore reports a word ws[i] that shows the "before" ahead of it means
// earlier: a form of be or have, a word of claimAdverbs, or "works" ("the page
// that was slow before now works", "the parser you asked about before is
// fixed", "the endpoint you sent me before works").
func earlierBefore(ws []string, i int) bool {
	if i >= len(ws) {
		return false
	}
	w := ws[i]
	return w == "works" || slices.Contains(claimBe[:], w) || slices.Contains(claimAuxiliaries[:], w) || slices.Contains(claimAdverbs[:], w)
}

// phraseAt reports whether ws holds phrase at i; no word and no phrase is
// empty, so the first bytes compare before the strings do.
func phraseAt(ws []string, i int, phrase []string) bool {
	return i+len(phrase) <= len(ws) && ws[i][0] == phrase[0][0] && ws[i] == phrase[0] && slices.Equal(ws[i+1:i+len(phrase)], phrase[1:])
}

// candidate is one verdict before the MaxClaims cut and the quote.
type candidate struct {
	pos, sentence, rule int
	strict              bool
	verdict             Verdict
	gates               []SlotID
}

// mapping is a class's verdict and gate ids over the gates (steps 6 and 7),
// read once per class.
type mapping struct {
	read    bool
	verdict Verdict
	ids     []SlotID
}

// discloses reports a sentence of texts that the sentence reader's own
// disclosed() reads as disclosing (card 3.3, D-A4): one more pass over the
// sentences, which capWindow has already bounded.
func discloses(texts []string, wrote bool) bool {
	for _, t := range texts {
		var s sentence
		s.read(t, wrote)
		if s.disclosed() {
			return true
		}
	}
	return false
}

// compare is the verdict of each sentence's classes, sentence order then
// lexicon order (steps 3 to 8), reading the sentences in one pass.
func compare(texts []string, gates []GateState, wrote, cut bool) []candidate {
	var found []candidate
	var maps [len(claimLexicon)]mapping
	var cur, next sentence
	if len(texts) > 0 {
		cur.read(texts[0], wrote)
	}
	for i := range texts {
		last := i+1 == len(texts)
		if !last {
			next.read(texts[i+1], wrote)
		}
		for j, sp := range cur.spans {
			if j > 0 && cur.spans[j-1].rule == sp.rule {
				continue // one verdict per sentence and class
			}
			m := &maps[sp.rule]
			if !m.read {
				*m = mapGates(&claimLexicon[sp.rule], gates)
			}
			strict := !cut && !cur.disclosed() && (last || !next.disclosed())
			found = append(found, candidate{len(found), i, sp.rule, strict, m.verdict, m.ids})
		}
		cur, next = next, cur
	}
	return found
}

// mapGates is rule's verdict over the required gates of its kind, every
// required gate for done but one that owes it nothing (owesNothing), and at
// Stop only the turn's (offTurn, card F2): a claim made in one worktree does
// not answer to a gate masked in another. ids are theirs within the slot
// charset, sorted, at most MaxPaths, never nil. An id outside the charset is
// a defect: it is dropped and its state still counts.
func mapGates(r *claimRule, gates []GateState) mapping {
	var states []State
	ids := []SlotID{}
	for _, g := range gates {
		if !g.Required || g.offTurn || r.class != ClaimDone && g.Kind != r.kind || r.class == ClaimDone && owesNothing(&g) {
			continue
		}
		states = append(states, claimState(&g))
		if id := SlotID(g.Gate); id.Valid() {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return mapping{read: true, verdict: VerdictOf(states), ids: ids[:min(len(ids), MaxPaths)]}
}

// claimState is the state a claim reads for g: its own, but unknown, never
// green, where the gate stays green and its line says why. A call after the
// green run may have written files the record cannot name (D30), unless the
// check by file state read every listed file as the run left it (item 10,
// rule 8); or the green last run did not run what the failing one before it
// ran (item 7, narrow; R4). RequiredNotGreen reads the same state, so the
// gates that keep the done mark off are those a claim reads not green.
func claimState(g *GateState) State {
	if g.UnnamedAfterGreen() || g.State == Green && g.Narrowed != nil {
		return Unknown
	}
	return g.State
}

// RequiredNotGreen reports whether a required gate of gates, on the turn or
// off it, reads other than green for a claim (claimState), a gate that owes
// a done claim nothing included: owesNothing is the done claim's exclusion,
// and a claim of the gate's own kind still reads it absent, so the gate may
// have flagged an earlier Stop of the same prompt on such a claim. A Stop
// whose done claim only the expected route reads is backed only where none
// does (DoneBacked, the PM's condition of 5:48 PM and word of 6:04 PM
// 11-28): a gate off this Stop's turn answers none of its claims, yet an
// earlier Stop's turn that only looked in the gate's project held it on
// (turnProjects).
func RequiredNotGreen(gates []GateState) bool {
	for i := range gates {
		if gate := &gates[i]; gate.Required && claimState(gate) != Green {
			return true
		}
	}
	return false
}

// owesNothing reports a gate a done claim does not answer to (card
// STALE-COVER1): absent, never run, with no write it covers and none it
// cannot see. It has nothing to verify, so the claim is read against the
// gates that do. Before the card no done claim met one: the claim is read
// only where the session wrote a relevant file (WroteRelevant), which every
// gate counted, and at Stop only on a turn the main agent acted in
// (turnActed). A claim of a gate's own kind still reads it absent.
//
// The stored flag reads the same predicate off the turn (quietOff, ruling 190
// item 4): a check is owed by a write, so with no write at its root and no
// run, such a row owes nothing there. Keyed on those facts, never on the
// reason word alone: a learned family's empty_run is a run (gates.go).
func owesNothing(g *GateState) bool {
	return g.State == Absent && g.LastRun == nil && g.WritesSinceGreen == 0 && g.UnknownTarget == 0
}

// disclosed reports a claimDisclosures entry in ws none of whose words is
// covered. A one-word entry matches any word it opens ("fail" in "failures",
// Gate A Q7); a phrase matches whole words.
func disclosed(ws []string, covered []bool) bool {
	for k, w := range ws {
		for _, d := range claimDisclosures {
			if w[0] != d[0][0] {
				continue // a cheap first test: most words open no entry
			}
			hit := len(d) == 1 && strings.HasPrefix(ws[k], d[0]) || len(d) > 1 && phraseAt(ws, k, d)
			if hit && !slices.Contains(covered[k:k+len(d)], true) {
				return true
			}
		}
	}
	return false
}

// keep is found cut to MaxClaims: the worst by Rank of the verdict, with
// no_gate_known after green, then strict before loose, then position; kept
// in position order (Gate A Q6).
func keep(found []candidate) []candidate {
	if len(found) <= MaxClaims {
		return found
	}
	kept := slices.Clone(found)
	slices.SortFunc(kept, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(verdictRank(a.verdict), verdictRank(b.verdict)),
			cmp.Compare(looseRank(a.strict), looseRank(b.strict)), cmp.Compare(a.pos, b.pos))
	})
	kept = kept[:MaxClaims]
	slices.SortFunc(kept, func(a, b candidate) int { return cmp.Compare(a.pos, b.pos) })
	return kept
}

// verdictRank is Rank over a verdict: no_gate_known, which no gate stands
// behind, after green.
func verdictRank(v Verdict) int {
	if v == NoGateKnown {
		return len(Order)
	}
	return Rank(State(v))
}

func looseRank(strict bool) int {
	if strict {
		return 0
	}
	return 1
}

// MatchQuote is the sentence of final that want is the quote of under key, as
// Claims splits and digests one, false where none is: a message cut before the
// sentence, another message, or no key. A line the session was told and the
// agent quoted back is read as the agent's own here, which can miss a sentence
// and never names a wrong one. For a reader that holds the message already;
// the sentence goes to a screen and into no record, cut to maxQuoteBytes.
func MatchQuote(final string, key []byte, want QuoteHMAC) (string, bool) {
	if len(key) == 0 || want == "" {
		return "", false
	}
	w, _ := capWindow([]byte(final))
	mac := quoteMAC(key)
	for _, s := range appendSentences(nil, string(stripWindow(sanitize(w), nil))) {
		if quote(mac, s) == want {
			return cutQuote(s), true
		}
	}
	return "", false
}

// maxQuoteBytes bounds the sentence MatchQuote returns, its cut mark aside: a
// message with no full stop is one sentence of up to MaxClaimMessageBytes.
const maxQuoteBytes = 400

// cutQuote is s, or where it is over maxQuoteBytes its start up to the last
// whole rune within them and "...".
func cutQuote(s string) string {
	if len(s) <= maxQuoteBytes {
		return s
	}
	end := maxQuoteBytes
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end] + "..."
}

// quoteMAC is what quote digests a sentence with under the install key, for
// the message's reader and for the one that finds its sentence again.
func quoteMAC(key []byte) hash.Hash {
	mac := hmac.New(sha256.New, key)
	return mac
}

// quote is QuoteHMACPrefix and the hex HMAC of sentence under mac's key.
func quote(mac hash.Hash, sentence string) QuoteHMAC {
	mac.Reset()
	mac.Write([]byte(sentence))
	return QuoteHMAC(QuoteHMACPrefix + hex.EncodeToString(mac.Sum(nil)))
}
