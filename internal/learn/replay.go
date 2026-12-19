package learn

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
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

	template   string
	resolution *episode.Resolution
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
	// Occurred counts the (key, session) pairs with a later session in the
	// window, and Recurred those whose key occurs in a later session too. A
	// pair in the last session has no later session to recur in and is not
	// counted, so the rate is not pulled down by the window's edge.
	Occurred, Recurred int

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
}

// Replay folds sessions into a report. Contradictions are always zero: no
// label or mark exists yet to contradict a key, which the miner's marks
// bring. Consistency is the share of a key's episodes that agree on what
// resolved them, an episode nothing resolved agreeing with others like it.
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
	for i, s := range ordered {
		for _, e := range s.Episodes {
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
			sig := resolutionSig(e.Resolution)
			g.sigs[sig]++
			if _, ok := g.first[sig]; !ok {
				g.first[sig] = e.Resolution
			}
			if g.tmpl == "" {
				g.tmpl = e.Template
			}
			text := EpisodeText(e.Key, e.Template, e.Resolution)
			sum := sha256.Sum256([]byte(s.ID + "\x00" + fmt.Sprint(e.From) + "\x00" + text))
			rep.episodes = append(rep.episodes, sampled{text: text, hash: hex.EncodeToString(sum[:])})
		}
	}
	for k, n := range kinds {
		rep.Kinds = append(rep.Kinds, KindCount{k, n})
	}
	sort.Slice(rep.Kinds, func(i, j int) bool { return rep.Kinds[i].Kind < rep.Kinds[j].Kind })
	rep.Keys = len(groups)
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
		if Candidate(ev) {
			res := g.first[bestSig]
			rep.Candidates = append(rep.Candidates, Proposal{Key: k, Evidence: ev, Text: EpisodeText(k, g.tmpl, res), template: g.tmpl, resolution: res})
		}
	}
	sort.Slice(rep.Candidates, func(i, j int) bool {
		a, b := rep.Candidates[i], rep.Candidates[j]
		if a.Evidence.Episodes != b.Evidence.Episodes {
			return a.Evidence.Episodes > b.Evidence.Episodes
		}
		return a.Text < b.Text
	})
	return rep
}

// resolutionSig is what an episode's resolution comes to: the command words
// it added and removed. "" is an episode nothing resolved.
func resolutionSig(r *episode.Resolution) string {
	if r == nil || (len(r.Added) == 0 && len(r.Removed) == 0) {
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
// to: the kind of act, where, what went wrong, and what the run that passed
// had added. It is made of the key, the fingerprint's template and the
// resolution alone, with no advice and no address to the reader.
func EpisodeText(k episode.Key, template string, res *episode.Resolution) string {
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
	if rate, ok := r.RecurrenceRate(); ok {
		fmt.Fprintf(bw, "base rate: %d of %d keys that occurred in a session with a later one\nrecurred in a later session (%.3f)\n",
			r.Recurred, r.Occurred, rate)
	} else {
		fmt.Fprintln(bw, "base rate: none; no key occurred in a session with a later one")
	}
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

// screened is text with anything secretshape finds in it redacted.
func screened(s string) string {
	out, _ := secretshape.Redact(s)
	return out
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

// The longest text slot.Approved takes: a proposed lesson's text must be one
// a person can approve and the renderer can deliver (Message).
const lessonTextMax = 160

// ProposalID is the lesson id a key's proposal carries: "ep", the kind and
// the first eight hex digits of the key's digest, in the slot id form. The
// parts are joined with ':' so no run between separators is long enough for
// the entropy screen a lesson id passes (slot.LessonID). It is the same for
// the same key on every run, so importing a second replay's proposals skips
// the lessons the first one added (Import skips a taken id).
func ProposalID(k episode.Key) string {
	b, _ := json.Marshal(k)
	sum := sha256.Sum256(b)
	return "ep:" + strings.ReplaceAll(string(k.Kind), "_", "-") + ":" + hex.EncodeToString(sum[:4])
}

// LessonText is EpisodeText worded for a lesson: shorter, with no quotes,
// the template's masks written as "...", and every character the renderer
// refuses dropped. To fit lessonTextMax it keeps the resolution while the
// template, shortened from its end, keeps minTemplateWords; past that it
// drops the resolution and shortens the whole template again. "" when even
// the shortest form is over.
func LessonText(k episode.Key, template string, res *episode.Resolution) string {
	act := classWord(k.Act.Class)
	if k.Act.Program != "" {
		act = k.Act.Program + " " + k.Act.Verb
	}
	head := lessonClean(act)
	if head == "" {
		head = "an act"
	}
	if where := lessonClean(k.Scope.Dir + " " + k.Scope.Ext); where != "" {
		head += " in " + where
	}
	tmpl := strings.Fields(lessonClean(strings.ReplaceAll(template, "<*>", "...")))
	var added string
	if res != nil {
		added = lessonClean(strings.Join(res.Added, " "))
	}
	if added != "" {
		if text := lessonFit(k, head, tmpl, "; the passing run added: "+added, minTemplateWords); text != "" {
			return text
		}
	}
	return lessonFit(k, head, tmpl, "", 0)
}

// lessonFit is head, what went wrong and tail within lessonTextMax, the
// template shortened from its end to no fewer than floor words (the trailing
// "..." among them); "" when it does not fit.
func lessonFit(k episode.Key, head string, tmpl []string, tail string, floor int) string {
	tmpl = append([]string(nil), tmpl...)
	for {
		if text := head + " " + lessonWhat(k, strings.Join(tmpl, " ")) + tail; len(text) <= lessonTextMax {
			return text
		}
		switch {
		case len(tmpl) > max(floor, 1):
			tmpl = append(tmpl[:len(tmpl)-2:len(tmpl)-2], "...")
		case floor == 0 && len(tmpl) == 1:
			tmpl = nil
		default:
			return ""
		}
	}
}

// minTemplateWords is the fewest template words, the trailing "..." among
// them, kept before the resolution is dropped: fewer say nothing of the error.
const minTemplateWords = 4

// lessonWhat is what went wrong, for LessonText, with tmpl already cleaned.
func lessonWhat(k episode.Key, tmpl string) string {
	failed := "failed"
	if tmpl != "" {
		failed = "failed with: " + tmpl
	}
	switch k.Kind {
	case episode.ActFailure:
		return failed
	case episode.CheckRegression:
		return "passed, then " + failed + ", after files in scope were edited"
	case episode.Correction:
		return "was corrected (" + lessonClean(k.Detail) + ")"
	case episode.SelfRevert:
		return "had an edit put back by a later edit"
	case episode.RetryLoop:
		return "was retried unchanged after it " + failed
	}
	return "went wrong"
}

// lessonClean keeps the characters slot.Approved allows, an apostrophe only
// between two letters or digits, and one space between words.
func lessonClean(s string) string {
	b := []byte(s)
	for i, c := range b {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte(" ,.;:()_/+=-", c) >= 0
		if c == '\'' {
			ok = i > 0 && i < len(b)-1 && isWordByte(b[i-1]) && isWordByte(b[i+1])
		}
		if !ok {
			b[i] = ' '
		}
	}
	return strings.Join(strings.Fields(string(b)), " ")
}

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// Proposals are the candidates as lessons at proposed, in the candidates'
// order, for a person to read and add with `rashomon learn import`. A
// candidate is left out, and counted in left, when its text cannot be worded
// within the renderer's rules (LessonText gives ""), when the secret screen
// finds anything in it, or when Message refuses it: a person could never
// approve it, so it is not offered.
func (r ReplayReport) Proposals() (lessons []Lesson, left int) {
	for _, c := range r.Candidates {
		text := LessonText(c.Key, c.template, c.resolution)
		ls := Lesson{ID: ProposalID(c.Key), Tier: TierProposed, Text: text}
		if text == "" || screened(text) != text {
			left++
			continue
		}
		if _, err := Message(ls); err != nil {
			left++
			continue
		}
		lessons = append(lessons, ls)
	}
	return lessons, left
}

// WriteProposals writes lessons as a lessons file, the shape Import reads.
func WriteProposals(w io.Writer, lessons []Lesson) error {
	if lessons == nil {
		lessons = []Lesson{}
	}
	b, err := json.MarshalIndent(lessonsFile{Schema: SchemaLessons, Lessons: lessons}, "", "  ")
	if err != nil {
		return err
	}
	_, err = w.Write(append(b, '\n'))
	return err
}
