package learn

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// Wording (docs/autosteer/LEARNING.md, section 5.3): the default text of a
// mined lesson is a statement of fact filled from its key. A person's own
// agent may reword it, outside this binary, which makes no connection:
//
//  1. Propose writes requests/<lesson>.json, the episodes and the template
//     text of a proposed lesson.
//  2. A skill has the person's agent write responses/<lesson>.json.
//  3. Ingest reads each response and puts its text through Message's checks.
//     The lesson stays at proposed: a person still approves it at a terminal.

// textSourceModel marks a lesson whose text a response reworded.
const textSourceModel = "model"

const (
	requestSchema = "rashomon.learn.request/1"
	// requestEpisodes is the most episodes one request carries.
	requestEpisodes = 5
)

// requestRules is what a request tells the writer of the response.
const requestRules = "Write one sentence of fact about what was observed. " +
	"No commands, no second person, no secrets, no hosts or addresses."

type requestEpisode struct {
	Template string   `json:"template,omitempty"`
	Added    []string `json:"added,omitempty"`
	Removed  []string `json:"removed,omitempty"`
}

type requestFile struct {
	Schema      string           `json:"schema"`
	Lesson      string           `json:"lesson"`
	Template    string           `json:"template"`
	Rules       string           `json:"rules"`
	MaxBytes    int              `json:"max_bytes"`
	ResponseTo  string           `json:"respond_with"`
	Episodes    []requestEpisode `json:"episodes"`
	EpisodeKept int              `json:"episodes_kept"`
}

type responseFile struct {
	Lesson string `json:"lesson"`
	Text   string `json:"text"`
}

// ProposeResult is what a run of Propose did.
type ProposeResult struct {
	// Written names the lessons a request was written for; NoEpisodes counts
	// proposed lessons that kept none (imported ones); Barred names those
	// whose request was secret-shaped and was not written.
	Written    []string
	NoEpisodes int
	Barred     []string
	// Requests and Responses are the folders the requests were written to
	// and the answers are read from.
	Requests, Responses string
}

// Propose writes a request for each proposed lesson that has episodes kept
// (episodes.ndjson), or for the one named by id, which must be proposed and
// have some. Only ReplaceKept writes, so each request passed the secret check
// and the folder's cap. That check reads a secret by its shape or by the name
// before it, and a plain word typed on a command line has neither, so what a
// request says of an episode is masked first (replaymask.go).
func Propose(l *Ledger, id string) (ProposeResult, error) {
	res := ProposeResult{Requests: filepath.Join(l.dir, DirRequests), Responses: filepath.Join(l.dir, DirResponses)}
	if l.readOnly {
		return res, ErrReadOnly
	}
	var want []Lesson
	for _, ls := range l.file.Lessons {
		if ls.Tier != TierProposed || id != "" && ls.ID != id {
			continue
		}
		want = append(want, ls)
	}
	if id != "" && len(want) == 0 {
		if l.index(id) < 0 {
			return res, fmt.Errorf("learn: no lesson %q", id)
		}
		return res, fmt.Errorf("learn: lesson %q is not at proposed, so its wording is not asked for", id)
	}
	rows, err := readEpisodeRows(filepath.Join(l.dir, FileEpisodes))
	if err != nil {
		return res, err
	}
	// A lesson's episodes are the rows of its key. Found by the id a key comes
	// to, they were also given to any row that carried that id, and a shared
	// file's row can carry any id.
	byKey := map[episode.Key][]episodeRow{}
	shared := sharedTemplates(rows)
	for _, r := range rows {
		byKey[r.Key] = append(byKey[r.Key], r)
	}
	stated := map[episode.Key]string{}
	for _, c := range rowCandidates(rows, shared) {
		stated[c.Key] = c.Text
	}
	for _, ls := range want {
		var eps []episodeRow
		if ls.Key != nil {
			eps = byKey[*ls.Key]
		}
		if len(eps) == 0 {
			if id != "" {
				return res, fmt.Errorf("learn: lesson %q has no episodes kept, so there is nothing to ask about", id)
			}
			res.NoEpisodes++
			continue
		}
		req := requestFile{
			Schema: requestSchema, Lesson: ls.ID, Template: requestTemplate(ls, stated, shared),
			Rules: requestRules, MaxBytes: store.MaxSteerTextBytes,
			ResponseTo: DirResponses + "/" + ls.ID + ".json", EpisodeKept: len(eps),
		}
		// A model reads the request, so an episode is given as the replay
		// would print it: the template every row of its key prints, and the
		// words a run added or removed as the lists let them through.
		for _, r := range eps[:min(len(eps), requestEpisodes)] {
			req.Episodes = append(req.Episodes, requestEpisode{Template: shared[r.Key], Added: maskAdded(r.Added), Removed: maskAdded(r.Removed)})
		}
		b, err := json.MarshalIndent(req, "", " ")
		if err != nil {
			return res, err
		}
		b = append(b, '\n')
		err = ReplaceKept(l.root, l.project, DirRequests+"/"+ls.ID+".json", b)
		switch {
		case errors.Is(err, slot.ErrSecretShaped):
			res.Barred = append(res.Barred, ls.ID)
		case err != nil:
			return res, err
		default:
			res.Written = append(res.Written, ls.ID)
		}
	}
	return res, nil
}

// requestTemplate is the text a request gives as the lesson's own. A model
// reads the request, so for a lesson whose text no person has cleared
// (IsTainted: a tool printed it, a shared file or a pack brought it, an agent
// reworded it) the text is made again here, of the lesson's key and the rows
// kept under it: the statement the miner makes of them (stated), or, where
// the rows no longer make a candidate, what the key and its template alone
// say. The row's own text is then in no request, whatever was written in it
// somewhere else. ls holds a key: Propose asks only for a lesson with rows.
func requestTemplate(ls Lesson, stated, shared map[episode.Key]string) string {
	if !ls.IsTainted() {
		return ls.Text
	}
	if text, ok := stated[*ls.Key]; ok {
		return text
	}
	return EpisodeText(*ls.Key, shared[*ls.Key], nil, nil)
}

// IngestRefusal is one response that was not taken: the lesson it names (the
// file's own name) and the reason, which never holds the response's text.
type IngestRefusal struct {
	ID, Reason string
}

// IngestResult is what a run of Ingest did.
type IngestResult struct {
	Applied   []string
	Unchanged []string
	Refused   []IngestRefusal
}

// Ingest reads each file of responses/ and, for a proposed lesson of the same
// name, replaces the lesson's text with the response's once the text passes
// Message's checks, the secret check and the steer text cap. The lesson stays
// at proposed. A response that fails is refused by its row, never its text.
// It saves l when it applied any. Applied names what was saved: with an error it
// names none, since nothing was.
func Ingest(l *Ledger) (IngestResult, error) {
	var res IngestResult
	if l.readOnly {
		return res, ErrReadOnly
	}
	dir := filepath.Join(l.dir, DirResponses)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return res, nil
	}
	if err != nil {
		return res, err
	}
	for _, e := range entries {
		base, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !idForm(base) || !e.Type().IsRegular() {
			continue
		}
		reason, err := l.takeResponse(filepath.Join(dir, e.Name()), base, &res)
		if err != nil {
			res.Applied = nil
			return res, err
		}
		if reason != "" {
			res.Refused = append(res.Refused, IngestRefusal{ID: base, Reason: reason})
		}
	}
	sort.Slice(res.Refused, func(i, j int) bool { return res.Refused[i].ID < res.Refused[j].ID })
	if len(res.Applied) == 0 {
		return res, nil
	}
	if err := l.Save(); err != nil {
		res.Applied = nil
		return res, err
	}
	return res, nil
}

// takeResponse applies one response file; a non-empty reason is its refusal.
func (l *Ledger) takeResponse(path, id string, res *IngestResult) (string, error) {
	b, _, over, err := readCapped(path, CapModelStep)
	if err != nil {
		return "", err
	}
	if over {
		return "the file is over its size cap", nil
	}
	var in responseFile
	if decode(b, &in) != nil {
		return "the file is not a response", nil
	}
	if in.Lesson != id {
		return "the file names another lesson than its own name", nil
	}
	i := l.index(id)
	switch {
	case i < 0:
		return "no such lesson here", nil
	case l.file.Lessons[i].Tier != TierProposed:
		return "the lesson is not at proposed", nil
	}
	text := strings.TrimSpace(in.Text)
	switch {
	case text == "":
		return "the text is empty", nil
	case len(text) > store.MaxSteerTextBytes:
		return fmt.Sprintf("the text is over %d bytes", store.MaxSteerTextBytes), nil
	case secretshape.Secretish(text):
		return "the text is secret-shaped", nil
	}
	// The reasons below are fixed sentences: the error of a check can quote
	// the word it refused, and a refusal never holds the text.
	if err := render.CheckTemplate(text); err != nil {
		if errors.Is(err, render.ErrNotAStatement) {
			return "the text is not a statement of fact: it holds an imperative or a second-person word", nil
		}
		return "the text breaks the render rules for a note", nil
	}
	next := l.file.Lessons[i]
	next.Text, next.TextSource = text, textSourceModel
	if _, err := Message(next); err != nil {
		return "the text cannot reach the agent: it fails the checks a lesson's text passes (characters, length, banned words, hosts)", nil
	}
	if l.file.Lessons[i].Text == text && l.file.Lessons[i].TextSource == textSourceModel {
		res.Unchanged = append(res.Unchanged, id)
		return "", nil
	}
	row := &l.file.Lessons[i]
	row.Text, row.TextSource = text, textSourceModel
	// Model-written text came from an agent that read tool output, so it is
	// tainted; what a person cleared, promoted, and measured was the old text (H2/M2/M3).
	row.Tainted = true
	row.TaintScrubbed, row.Scope, row.Holdout = false, "", nil
	l.resetEvidence(i, time.Now())
	res.Applied = append(res.Applied, id)
	return "", nil
}
