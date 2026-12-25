package learn

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// The replay benchmark (docs/autosteer/LEARNING.md, section 9): what the
// detectors and the candidate gate make of sessions already on the disk,
// before anything reaches an agent. Everything here is a pure function of the
// episodes it is given; reading transcripts is the command's work.

// ReplaySession is one session's episodes. Start orders the sessions: a key
// recurs when a session later in (Start, ID) order has it too.
type ReplaySession struct {
	ID       string
	Start    time.Time
	Episodes []episode.Episode
	// External are the failures of external tools the detectors kept apart
	// (episode.Split). An episode in Episodes whose key is one (a row kept
	// before the rule) is counted with them.
	External []episode.Episode
}

// KindCount is how many episodes of one kind the sessions held.
type KindCount struct {
	Kind     episode.Kind
	Episodes int
}

// Proposal is a key that passes the candidate gate, with the statement of
// fact its lesson would carry.
type Proposal struct {
	Key      episode.Key
	Evidence Evidence
	Text     string
	// Delta is what resolved the key's episodes, typed; nil where nothing did
	// or it was not typed.
	Delta *episode.Delta
}

// ReplayReport is what a replay found.
type ReplayReport struct {
	Sessions int
	Kinds    []KindCount
	// Keys is the number of distinct keys; Seen counts them by the number of
	// sessions they occur in: one, two, and three or more.
	Keys int
	Seen [3]int
	// Candidates pass the gate (Candidate), most episodes first.
	Candidates []Proposal
	// Refused counts the keys that pass the gate and are no candidate: what
	// resolved most of their episodes is a delta no lesson may carry (LRN-4).
	Refused []RefusalCount
	// Occurred counts the (key, session) pairs with a later session in the
	// window, and Recurred those whose key occurs in a later session too. A
	// pair in the last session has no later session to recur in and is not
	// counted, so the rate is not pulled down by the window's edge.
	Occurred, Recurred int
	// External is what was counted apart from all of the above.
	External ExternalCount

	episodes []sampled
}

// sampled is an episode with its statement of fact, kept for Sample.
type sampled struct {
	text string
	hash string
}

// RecurrenceRate is the base rate at which a key recurs in a later session,
// given that it occurred; ok is false when no pair had a later session.
func (r ReplayReport) RecurrenceRate() (rate float64, ok bool) {
	if r.Occurred == 0 {
		return 0, false
	}
	return float64(r.Recurred) / float64(r.Occurred), true
}

// group is the episodes of one key.
type group struct {
	n        int
	sessions map[int]struct{}
	days     map[string]struct{}
	// sigs counts the episodes by what resolved them (resolutionSig), and
	// first holds one resolution per signature.
	sigs  map[string]int
	first map[string]*episode.Resolution
	tmpl  string
	// barred holds, per signature, the first delta that is not learnable.
	barred map[string]*episode.Delta
}

// contradictions is how many pairs of a key's resolutions, one for each
// signature, invert each other: a word one of them added, the other removed.
func contradictions(first map[string]*episode.Resolution) int {
	var rs []*episode.Resolution
	for _, r := range first {
		if r != nil {
			rs = append(rs, r)
		}
	}
	meet := func(added, removed []string) bool {
		return slices.ContainsFunc(added, func(w string) bool { return slices.Contains(removed, w) })
	}
	n := 0
	for i, a := range rs {
		for _, b := range rs[i+1:] {
			if meet(a.Added, b.Removed) || meet(b.Added, a.Removed) {
				n++
			}
		}
	}
	return n
}

// Replay folds sessions into a report. Contradictions are the pairs of a key's
// resolutions that invert each other, and one of them keeps the key from being
// a candidate however many of its episodes agree. Consistency is the share of a
// key's episodes that agree on what resolved them, an episode nothing resolved
// agreeing with others like it.
// A failure of an external tool is in no count but External and makes no
// candidate, whichever list of its session holds it.
func Replay(sessions []ReplaySession) ReplayReport {
	ordered := append([]ReplaySession(nil), sessions...)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if !a.Start.Equal(b.Start) {
			return a.Start.Before(b.Start)
		}
		return a.ID < b.ID
	})
	rep := ReplayReport{Sessions: len(ordered)}
	kinds := map[episode.Kind]int{}
	groups := map[episode.Key]*group{}
	var apart externalFold
	for i, s := range ordered {
		for _, e := range s.External {
			apart.add(i, e)
		}
		for _, e := range s.Episodes {
			if e.Key.External() {
				apart.add(i, e)
				continue
			}
			kinds[e.Key.Kind]++
			g := groups[e.Key]
			if g == nil {
				g = &group{sessions: map[int]struct{}{}, days: map[string]struct{}{}, sigs: map[string]int{}, first: map[string]*episode.Resolution{}}
				groups[e.Key] = g
			}
			g.n++
			g.sessions[i] = struct{}{}
			at := e.At
			if at.IsZero() {
				at = s.Start
			}
			if !at.IsZero() {
				g.days[at.UTC().Format("2006-01-02")] = struct{}{}
			}
			sig, res := g.resolved(e)
			g.sigs[sig]++
			if _, ok := g.first[sig]; !ok {
				g.first[sig] = res
			}
			if g.tmpl == "" {
				g.tmpl = e.Template
			}
			// The key's template is the first episode's, and a later
			// episode's command may have typed a word of it: every
			// episode's words are masked in it.
			g.tmpl = hideCommand(g.tmpl, e.Words)
			text := EpisodeText(e.Key, e.Template, e.Words, e.Resolution)
			sum := sha256.Sum256([]byte(s.ID + "\x00" + fmt.Sprint(e.From) + "\x00" + text))
			rep.episodes = append(rep.episodes, sampled{text: text, hash: hex.EncodeToString(sum[:])})
		}
	}
	for k, n := range kinds {
		rep.Kinds = append(rep.Kinds, KindCount{k, n})
	}
	sort.Slice(rep.Kinds, func(i, j int) bool { return rep.Kinds[i].Kind < rep.Kinds[j].Kind })
	rep.Keys, rep.External = len(groups), apart.count()
	for k, g := range groups {
		n := len(g.sessions)
		rep.Seen[min(n, 3)-1]++
		idx := make([]int, 0, n)
		for i := range g.sessions {
			idx = append(idx, i)
		}
		sort.Ints(idx)
		for j, i := range idx {
			if i < len(ordered)-1 {
				rep.Occurred++
			}
			if j < len(idx)-1 {
				rep.Recurred++
			}
		}
		best, bestSig := 0, ""
		for sig, c := range g.sigs {
			if c > best || (c == best && sig < bestSig) {
				best, bestSig = c, sig
			}
		}
		ev := Evidence{Episodes: g.n, Sessions: n, Days: len(g.days), Consistency: float64(best) / float64(g.n)}
		// The counts are asked first: contradictions compares every pair of the
		// key's resolutions, and most keys fall to a count.
		if !Candidate(ev) {
			continue
		}
		if ev.Contradictions = contradictions(g.first); ev.Contradictions > 0 {
			continue
		}
		if d := g.barred[bestSig]; d != nil {
			rep.refuse(d)
		} else {
			// g.tmpl holds every episode's words masked already.
			p := Proposal{Key: k, Evidence: ev, Text: EpisodeText(k, g.tmpl, nil, g.first[bestSig])}
			if r := g.first[bestSig]; r != nil {
				p.Delta = r.Delta
			}
			rep.Candidates = append(rep.Candidates, p)
		}
	}
	sortProposals(rep.Candidates)
	return rep
}

// sortProposals orders candidate proposals by episode count descending, then
// masked text, then raw key text (held in memory and never printed).
func sortProposals(ps []Proposal) {
	sort.Slice(ps, func(i, j int) bool {
		a, b := ps[i], ps[j]
		if a.Evidence.Episodes != b.Evidence.Episodes {
			return a.Evidence.Episodes > b.Evidence.Episodes
		}
		if a.Text != b.Text {
			return a.Text < b.Text
		}
		return fmt.Sprint(a.Key) < fmt.Sprint(b.Key)
	})
}

// resolutionSig is what an episode's resolution comes to: the command words
// it added and removed, or, where the command did not change, its delta. ""
// is an episode nothing resolved.
func resolutionSig(r *episode.Resolution) string {
	if r == nil || (len(r.Added) == 0 && len(r.Removed) == 0) {
		if r != nil && r.Delta != nil {
			return fmt.Sprintf("=%+v", *r.Delta)
		}
		return ""
	}
	return strings.Join(r.Added, " ") + "|" + strings.Join(r.Removed, " ")
}

// classWord names an act class where the key holds no program.
func classWord(c trace.ActClass) string {
	switch c {
	case trace.ActExec:
		return "a command"
	case trace.ActExecControl:
		return "a running command's control"
	case trace.ActEdit:
		return "an edit"
	case trace.ActWrite:
		return "a file write"
	case trace.ActRead:
		return "a file read"
	case trace.ActSearch:
		return "a search"
	case trace.ActFetch:
		return "a web fetch"
	case trace.ActDelegate:
		return "a delegation"
	case trace.ActPlan:
		return "a plan"
	case trace.ActAsk:
		return "a question"
	case trace.ActExternal:
		return "an external tool call"
	}
	return ""
}

// EpisodeText is the statement of fact an episode, or a key's episodes, comes
// to, as it may print: words are the failing command's (the Words field of
// Episode), whose typed parts are masked in the template (hideCommand), and
// the key, the template and the resolution print only what shown lets
// through (replaymask.go).
func EpisodeText(k episode.Key, template string, words []string, res *episode.Resolution) string {
	return statement(shown(k, hideCommand(template, words), res))
}

// statement is the statement of fact itself: the kind of act, where, what
// went wrong, and what the run that passed had added. It is made of the key,
// the fingerprint's template and the resolution alone, with no advice and no
// address to the reader.
func statement(k episode.Key, template string, res *episode.Resolution) string {
	act := classWord(k.Act.Class)
	if k.Act.Program != "" {
		act = strings.TrimSpace(k.Act.Program + " " + k.Act.Verb)
	}
	if act == "" {
		act = "an act"
	}
	where := "the whole repository"
	if k.Scope.Dir != "" || k.Scope.Ext != "" {
		where = strings.TrimSpace(k.Scope.Dir + " " + k.Scope.Ext)
	}
	var what string
	switch k.Kind {
	case episode.ActFailure:
		what = fmt.Sprintf("failed with %q and the same kind of act was run again", template)
	case episode.CheckRegression:
		what = fmt.Sprintf("passed, then failed with %q after files in scope were edited", template)
	case episode.Correction:
		what = "was corrected (" + k.Detail + ")"
	case episode.SelfRevert:
		what = "had an edit put back by a later edit"
	case episode.RetryLoop:
		what = fmt.Sprintf("was retried unchanged after failing with %q", template)
	default:
		what = "went wrong"
	}
	text := fmt.Sprintf("%s in %s %s", act, where, what)
	if res != nil && len(res.Added) > 0 {
		text += fmt.Sprintf("; the run that passed added %q", strings.Join(res.Added, " "))
	}
	return text
}

// Write prints the report. A candidate's text is screened by secretshape, as
// Sample's rows are: it holds the template and the command words a passing
// run added, and the report goes to a terminal.
func (r ReplayReport) Write(w io.Writer) error {
	bw := bufio.NewWriter(w)
	total := 0
	for _, k := range r.Kinds {
		total += k.Episodes
	}
	fmt.Fprintf(bw, "%d sessions read; %d episodes\n", r.Sessions, total)
	for _, k := range r.Kinds {
		fmt.Fprintf(bw, "  %-18s %d\n", k.Kind, k.Episodes)
	}
	fmt.Fprintf(bw, "%d keys: %d seen in 1 session, %d in 2 sessions, %d in 3 or more\n", r.Keys, r.Seen[0], r.Seen[1], r.Seen[2])
	fmt.Fprintf(bw, "%d candidates pass the gate (%d episodes, %d sessions, %d days,\nconsistency %.2f, no contradiction)\n",
		len(r.Candidates), MinEpisodes, MinSessions, MinDays, Threshold)
	for i, c := range r.Candidates {
		fmt.Fprintf(bw, "  %d. %s\n     %d episodes, %d sessions, %d days, consistency %.2f\n",
			i+1, screened(c.Text), c.Evidence.Episodes, c.Evidence.Sessions, c.Evidence.Days, c.Evidence.Consistency)
	}
	for _, c := range r.Refused {
		fmt.Fprintf(bw, "  %s\n", c)
	}
	if rate, ok := r.RecurrenceRate(); ok {
		fmt.Fprintf(bw, "base rate: %d of %d keys that occurred in a session with a later one\nrecurred in a later session (%.3f)\n",
			r.Recurred, r.Occurred, rate)
	} else {
		fmt.Fprintln(bw, "base rate: none; no key occurred in a session with a later one")
	}
	r.External.write(bw)
	return bw.Flush()
}

// Mark values and row types of a label file.
const (
	LabelEpisode   = "episode"
	LabelCandidate = "candidate"
	MarkYes        = "yes"
	MarkNo         = "no"
)

// LabelRow is one line of a label file: ndjson, one object a line, lines that
// open with # being notes. Mark is what the person fills in: for an episode
// whether it was a real mistake, for a candidate whether its lesson is
// useful, "yes" or "no". A row holds no lesson id and no arm.
type LabelRow struct {
	Type string `json:"type"`
	Text string `json:"text"`
	Mark string `json:"mark"`
}

// LabelHeader is the notes a label file opens with.
const LabelHeader = `# rashomon learn replay --label: one JSON object a line; lines that open with # are notes.
# Fill in "mark" with "yes" or "no" and run: rashomon learn replay --score THIS-FILE
#   type episode:   yes if the text describes a real mistake of the agent
#   type candidate: yes if the lesson would be useful to the agent
# A row left empty is not counted.
`

// Sample picks at most episodes episode rows and candidates candidate rows,
// the ones whose content hashes sort first, so the pick is the same for the
// same input in any order, and the rows are in no meaningful order. Each text
// is screened by secretshape.
func (r ReplayReport) Sample(episodes, candidates int) []LabelRow {
	eps := append([]sampled(nil), r.episodes...)
	sort.Slice(eps, func(i, j int) bool { return eps[i].hash < eps[j].hash })
	var rows []LabelRow
	for i := 0; i < len(eps) && i < episodes; i++ {
		rows = append(rows, LabelRow{Type: LabelEpisode, Text: screened(eps[i].text)})
	}
	type hashed struct{ text, hash string }
	var cs []hashed
	for _, c := range r.Candidates {
		sum := sha256.Sum256([]byte(c.Text))
		cs = append(cs, hashed{c.Text, hex.EncodeToString(sum[:])})
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].hash < cs[j].hash })
	for i := 0; i < len(cs) && i < candidates; i++ {
		rows = append(rows, LabelRow{Type: LabelCandidate, Text: screened(cs[i].text)})
	}
	sort.SliceStable(rows, func(i, j int) bool { return hashOf(rows[i]) < hashOf(rows[j]) })
	return rows
}

func hashOf(r LabelRow) string {
	sum := sha256.Sum256([]byte(r.Type + "\x00" + r.Text))
	return string(sum[:])
}

// screened is text with anything secretshape finds in it redacted, cut at
// its quotes first: Redact widens a match to the whitespace-delimited token
// it sits in, which in a statement runs over the closing quote of the
// template or of the added words, and the quote went with it. No quote
// occurs inside either (replaymask.go), so each piece is a whole part.
func screened(s string) string {
	parts := strings.Split(s, `"`)
	for i, p := range parts {
		parts[i], _ = secretshape.Redact(p)
	}
	return strings.Join(parts, `"`)
}

// WriteLabels writes the header and the rows.
func WriteLabels(w io.Writer, rows []LabelRow) error {
	bw := bufio.NewWriter(w)
	bw.WriteString(LabelHeader)
	enc := json.NewEncoder(bw)
	for _, r := range rows {
		if err := enc.Encode(r); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// Precision is the marks of one row type.
type Precision struct{ Yes, No int }

// Interval is the Wilson interval over the marked rows.
func (p Precision) Interval() (lo, hi float64, ok bool) { return Wilson95(p.Yes, p.Yes+p.No) }

// Score is what a marked label file comes to.
type Score struct {
	Episodes, Candidates Precision
	// Unmarked counts rows with an empty mark; Malformed counts lines that
	// are not a row (not JSON, a type or a mark outside the lists above), and
	// FirstMalformed is the number of the first.
	Unmarked, Malformed, FirstMalformed int
}

// ReadScore reads a marked label file. A line that is not a row is counted and
// skipped, never fatal, so one stray edit does not cost the rest of the marks.
func ReadScore(r io.Reader) (Score, error) {
	var s Score
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var row LabelRow
		if err := decode([]byte(line), &row); err != nil || (row.Type != LabelEpisode && row.Type != LabelCandidate) {
			s.bad(n)
			continue
		}
		p := &s.Episodes
		if row.Type == LabelCandidate {
			p = &s.Candidates
		}
		switch strings.ToLower(strings.TrimSpace(row.Mark)) {
		case "":
			s.Unmarked++
		case MarkYes:
			p.Yes++
		case MarkNo:
			p.No++
		default:
			s.bad(n)
		}
	}
	return s, sc.Err()
}

func (s *Score) bad(line int) {
	if s.Malformed == 0 {
		s.FirstMalformed = line
	}
	s.Malformed++
}

// Write prints the score: each row type's precision with its 95% interval.
func (s Score) Write(w io.Writer) error {
	bw := bufio.NewWriter(w)
	line := func(name, yes string, p Precision) {
		n := p.Yes + p.No
		if n == 0 {
			fmt.Fprintf(bw, "%s: no marked rows\n", name)
			return
		}
		lo, hi, _ := p.Interval()
		fmt.Fprintf(bw, "%s: %d of %d marked %s; precision %.3f, 95%% interval [%.3f, %.3f]\n",
			name, p.Yes, n, yes, float64(p.Yes)/float64(n), lo, hi)
	}
	line("episodes", "a real mistake", s.Episodes)
	line("candidates", "a useful lesson", s.Candidates)
	fmt.Fprintf(bw, "%d rows unmarked\n", s.Unmarked)
	if s.Malformed > 0 {
		fmt.Fprintf(bw, "%d lines are not rows and were skipped; the first is line %d\n", s.Malformed, s.FirstMalformed)
	}
	return bw.Flush()
}
