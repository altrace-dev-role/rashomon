package learn

import (
	"bytes"
	"cmp"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The learner's files under the store root: DirLearn/FileKey, one per install,
// and DirLearn/<project>/ holding the three state files and their manifest.
const (
	DirLearn    = "learn"
	FileKey     = "key"
	FileLessons = "lessons.json"
	FileLabels  = "labels.ndjson"
	FileActive  = "active.json"
	FileSum     = "state.sum"
	// ActiveMaxBytes caps active.json, the file delivery reads.
	ActiveMaxBytes = 64 << 10
	// ImportMaxBytes is the most of a shared file Import reads: the verb
	// refuses a larger file by its size before it reads any of it.
	ImportMaxBytes = 1 << 20
	SchemaLessons  = "lessons/1"
	SchemaActive   = "active/1"
)

// stateFiles are the files the manifest covers, in the order it signs them.
var stateFiles = []string{FileLessons, FileLabels, FileActive}

// Owns reports whether a regular file of this name, directly under DirLearn
// (inProject false) or in a project's directory there (inProject true), is
// one this package writes, its replacement in flight included: purge's test.
func Owns(name string, inProject bool) bool {
	files := []string{FileKey}
	if inProject {
		files = append(slices.Clone(stateFiles), FileSum, FileEpisodes, FileEffects, FileMarks)
		files = append(files, FileLock)
	}
	for _, f := range files {
		if name == f || strings.HasPrefix(name, "."+f+".tmp-") {
			return true
		}
	}
	return false
}

// ErrActiveOverCap is Save's refusal: active.json would pass ActiveMaxBytes
// with every demoted row dropped. Nothing is written; the old files stand.
// ErrReadOnly is Save or AppendLabel on a ledger OpenReadOnly returned: it
// never writes.
var ErrReadOnly = errors.New("learn: the ledger was opened read-only; nothing was written")

var ErrActiveOverCap = errors.New("learn: active.json would pass 64 KiB with every demoted row dropped; nothing was written")

// Lesson is one row of lessons.json and of active.json.
type Lesson struct {
	ID          string `json:"id"`
	Tier        Tier   `json:"tier"`
	Text        string `json:"text"`
	SinceUnixMS int64  `json:"since_unix_ms"`
	// ApprovedUnixMS is when a person last approved the lesson at a terminal,
	// 0 for never. A quarantine sends the tier back to proposed and keeps it,
	// so "approved now" reads the tier as well.
	ApprovedUnixMS int64 `json:"approved_unix_ms,omitempty"`
	// Key is the key of the episodes the lesson was mined from, and Mode when
	// the lesson is delivered at it (ModePreventive, or ModeCorrective): the
	// two things Trigger reads (section 5.2). A lesson with no Key, one
	// imported as plain text, is given by the prompt path alone; one with a
	// Key only at its trigger.
	Key  *episode.Key `json:"key,omitempty"`
	Mode string       `json:"mode,omitempty"`
	// TextSource is "model" for text a response reworded (Ingest), absent for
	// the template's own.
	TextSource string `json:"text_source,omitempty"`
	// Delta is what resolved the lesson's episodes, one that may be learned.
	Delta *episode.Delta `json:"delta,omitempty"`
	// ResetAtUnixMS is when the lesson was last approved after a quarantine, 0
	// for never: no label or pair from before it counts (resetEvidence).
	ResetAtUnixMS int64 `json:"reset_at_unix_ms,omitempty"`
	// Holdout is the comparison that last moved the lesson, nil for none.
	Holdout *HoldoutVerdict `json:"holdout,omitempty"`
	// Source is SourcePack for a lesson of a team pack, absent for any other.
	Source string `json:"source,omitempty"`
	// Scope is how far the lesson was promoted, absent for ScopePersonal.
	Scope ScopeTier `json:"scope,omitempty"`
	// Tainted is that the text came from what a tool printed, TaintScrubbed that
	// a person has since read that text and let it cross a tier (Promote).
	Tainted       bool `json:"tainted,omitempty"`
	TaintScrubbed bool `json:"taint_scrubbed,omitempty"`
}

// AwaitsApproval reports whether a person has yet to approve the lesson for
// this build: it is proposed, or it holds an approved tier with no stamp,
// which a build before the stamp wrote and Pick never sends (#156 D2).
func (ls Lesson) AwaitsApproval() bool {
	return ls.Tier == TierProposed || ls.ApprovedUnixMS == 0
}

// Label is one row of labels.ndjson: one fire of a lesson and what it came
// to. Its fields are LABEL-WRITER1's contract, pinned by a test.
type Label struct {
	LessonID  string      `json:"lesson_id"`
	SessionID string      `json:"session_id"`
	AtUnixMS  int64       `json:"at_unix_ms"`
	Label     steer.Label `json:"label"`
	// Basis is the sentence the writer labeled on (Judge), absent on a row
	// written before it existed.
	Basis string `json:"basis,omitempty"`
}

type lessonsFile struct {
	Schema              string   `json:"schema"`
	QuarantinedAtUnixMS int64    `json:"quarantined_at_unix_ms,omitempty"`
	Lessons             []Lesson `json:"lessons"`
}

type activeFile struct {
	Schema      string   `json:"schema"`
	Quarantined bool     `json:"quarantined"`
	Lessons     []Lesson `json:"lessons"`
}

// Ledger is one project's lessons as read, with their tallies.
//
// state.sum is tamper evidence for writes the record never saw, not a
// security boundary: it is an HMAC under DirLearn/FileKey (mode 0600), and an
// agent running with the user's rights can read that key.
type Ledger struct {
	root, dir, project string
	file               lessonsFile
	tallies            map[string]Tally
	labels             labelIndex
	rows               []LabelV3
	// Quarantined is true when this Open found the state written by
	// something other than this package and quarantined it.
	Quarantined bool
	// readOnly is set by OpenReadOnly: Save refuses, so a ledger a report
	// holds cannot be written even by a caller that mutates it.
	readOnly bool
	// Unsigned is how many rows this Open left out of labels.ndjson: a tail
	// that no save had signed, cut from the file by Open and left where it
	// is by OpenReadOnly (lock.go). 0 for a state that checked as read.
	Unsigned int
	// seen is the stamp of the state on disk as this ledger read it or last
	// wrote it, and base the lessons it held then (stale.go).
	seen, base string
}

// Open reads project's ledger under root and checks its manifest. A state
// that does not match it, or has none, is quarantined and written back so
// (fail closed): every lesson returns to proposed, to be approved again,
// and active.json holds none. One mismatch is not a write to the state:
// rows at the end of labels.ndjson that no save signed, which a label
// command stopped before its save leaves. Those are cut and counted
// (Unsigned), and nothing is quarantined (settle). No state at all is an
// empty ledger. A lessons.json that does not parse is an error, whatever its
// manifest says, and so is one that is gone or holds no lesson where active.json
// still holds some; every file is then left as it is (unread).
func Open(root, project string, now time.Time) (*Ledger, error) {
	return openAt(root, project, now, true)
}

// OpenReadOnly is Open that never writes: a state that does not check is
// read as quarantined in memory (Quarantined true, every lesson proposed,
// QuarantinedAt zero, since no quarantine was recorded) and left on disk as
// it is, and one that checks but for rows no save signed is read without
// those rows (signed). A report reads the ledger this way (card REPORT1b):
// a question must not change the learning state, and the next learn verb
// that opens it still finds the mismatch, and cuts the rows or records the
// quarantine itself.
func OpenReadOnly(root, project string) (*Ledger, error) {
	return openAt(root, project, time.Time{}, false)
}

// openAt is Open and OpenReadOnly: write is whether a mismatch is quarantined
// on disk.
func openAt(root, project string, now time.Time, write bool) (*Ledger, error) {
	if err := projectElement(project); err != nil {
		return nil, err
	}
	l := &Ledger{root: root, project: project, dir: filepath.Join(root, DirLearn, project), tallies: map[string]Tally{}, readOnly: !write}
	files, sum, err := l.readState()
	if err != nil {
		l.file.Schema = SchemaLessons
		return l, err
	}
	if err := l.take(files, sum); err != nil {
		return nil, err
	}
	if !l.Quarantined {
		return l, nil
	}
	if !write {
		return l.signed(files, sum)
	}
	return l.settle(now)
}

// take makes one read of the state what l holds; l is a ledger that holds
// nothing yet (Open's, or the one a label append reads the disk into,
// stale.go). The manifest is checked, a state that does not match it is held
// quarantined, every lesson proposed, and one that matches is retiered by
// its labels. No state at all is an empty ledger.
func (l *Ledger) take(files map[string][]byte, sum []byte) error {
	defer l.note(files, sum)
	l.file.Schema = SchemaLessons
	if files == nil && sum == nil {
		return nil
	}
	key, err := l.readKey()
	if err != nil {
		return err
	}
	l.Quarantined = len(key) == 0 || !hmac.Equal(sum, []byte(sign(key, files)))
	// Quarantined or not: a file cut short fails its signature too, and read as
	// no lessons the quarantine would be written over every one it held.
	if b := files[FileLessons]; b != nil && decode(b, &l.file) != nil {
		return l.unread("does not parse")
	}
	if len(l.file.Lessons) == 0 && activeHolds(files[FileActive]) {
		return l.unread("is missing or holds no lesson, and " + FileActive + " beside it does")
	}
	l.file.Schema = SchemaLessons
	l.tallies = l.tallySince(files[FileLabels])
	l.labels = indexLabels(files[FileLabels])
	l.rows = v3Rows(files[FileLabels])
	if !l.Quarantined {
		l.retier()
		return nil
	}
	for i := range l.file.Lessons {
		l.file.Lessons[i].Tier = TierProposed
	}
	for i := range l.file.Lessons {
		l.file.Lessons[i].Holdout = nil // a state that does not check vouches for no verdict
		// Nor for a promotion, or a person's word that a text is clear.
		l.file.Lessons[i].Scope, l.file.Lessons[i].TaintScrubbed = "", false
		// Fail closed on taint when the manifest failed verification.
		l.file.Lessons[i].Tainted = true
	}
	return nil
}

// unread is take's refusal of a state it could not read the lessons from,
// where why is so of lessons.json: read as no lessons it would be written back
// as none. It names the file and how to go on, since no learn verb opens the
// ledger until a person has done one or the other.
func (l *Ledger) unread(why string) error {
	return fmt.Errorf("learn: %s %s; nothing was written. Restore that file from a backup, or move the folder %s aside to begin again with no lessons (%s in it holds the text of the approved ones)",
		filepath.Join(l.dir, FileLessons), why, l.dir, FileActive)
}

// activeHolds reports whether active.json, b, holds a lesson, or is there and
// does not say: it is then the last copy of the approved ones. The file of a
// ledger that never approved one holds none.
func activeHolds(b []byte) bool {
	var f activeFile
	return b != nil && (decode(b, &f) != nil || len(f.Lessons) > 0)
}

// projectElement refuses a project name that is not one path element.
func projectElement(project string) error {
	if project == "" || project == "." || project == ".." || strings.ContainsAny(project, `/\`) {
		return fmt.Errorf("learn: project %q is not one path element", project)
	}
	return nil
}

// verbStateMax caps each state file, and the manifest, as a learn verb reads
// it whole (readState): what a trim of the label file reads (labelsReadMax),
// so a label file a build before CapLabels wrote still opens for the miner
// to trim (boundLabels), and far past what Save writes of the others. A file
// over it is refused by its size and none of it is read.
const verbStateMax = labelsReadMax

// readState reads the three state files (nil where absent) and the manifest.
// Both nil is no state. Each is read through regfile, under verbStateMax: a
// named pipe at a state file's path is refused and never waited on, and a
// file over the cap is refused by its size, where a plain read held the verb
// on the one and took the other into memory whole (HD6-8).
func (l *Ledger) readState() (map[string][]byte, []byte, error) {
	var files map[string][]byte
	for _, name := range stateFiles {
		b, err := regfile.ReadCapped(filepath.Join(l.dir, name), verbStateMax)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		if files == nil {
			files = map[string][]byte{}
		}
		if b == nil {
			b = []byte{}
		}
		files[name] = b
	}
	sum, err := regfile.ReadCapped(filepath.Join(l.dir, FileSum), verbStateMax)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if files == nil && sum == nil {
		return nil, nil, err
	}
	if files == nil {
		files = map[string][]byte{}
	}
	return files, bytes.TrimSpace(sum), err
}

// decode is the learner's JSON read of its own files read whole and of an
// import file. Only the learn verb calls it: recap pending, a hook command,
// links this package but reads active.json through decodeActive, under its
// cap, so RES-5 allows the two by name and a hook-path caller of Open would
// show up as a new one.
func decode(b []byte, v any) error { return json.Unmarshal(b, v) }

// sign is the manifest over files read whole (Open's and Save's reads):
// signDigests over each one's SHA-256.
func sign(key []byte, files map[string][]byte) string {
	digests := make([]string, len(stateFiles))
	for i, name := range stateFiles {
		digests[i] = "-"
		if b, ok := files[name]; ok {
			digests[i] = digestHex(b)
		}
	}
	return signDigests(key, digests)
}

// signDigests is the manifest: an HMAC over each state file's name and
// digest, in stateFiles' order, "-" for one that is absent. Open and Save
// reach it through sign and ReadActive with the digests it streamed, so the
// two readers check one manifest.
func signDigests(key []byte, digests []string) string {
	m := hmac.New(sha256.New, key)
	for i, name := range stateFiles {
		fmt.Fprintf(m, "%s\x00%s\n", name, digests[i])
	}
	return hex.EncodeToString(m.Sum(nil))
}

// digestHex is b's SHA-256 in hex.
func digestHex(b []byte) string {
	d := sha256.Sum256(b)
	return hex.EncodeToString(d[:])
}

// tallies counts labels.ndjson by lesson: the rows of learned-fact/1, each
// one fire. A line that does not parse is not a fire, and neither is a row
// of a later version. A version 3 row is a pair's label so far (LEARNING.md
// section 7.2): a pair writes one each time its label moves up, and a pair
// of the holdout arm writes them for a lesson that was not shown, so none
// moves a tier here. The effects reader takes those rows (LabelRows).
func tallies(b []byte) map[string]Tally {
	out := map[string]Tally{}
	for line := range bytes.SplitSeq(b, []byte("\n")) {
		var lb struct {
			V        int         `json:"v"`
			LessonID string      `json:"lesson_id"`
			Label    steer.Label `json:"label"`
		}
		if decode(line, &lb) != nil || lb.LessonID == "" || lb.V > 1 {
			continue
		}
		t := out[lb.LessonID]
		t.add(lb.Label)
		out[lb.LessonID] = t
	}
	return out
}

// retier moves every lesson by its tally and the verdict it holds (tierOf).
func (l *Ledger) retier() {
	for i, ls := range l.file.Lessons {
		l.file.Lessons[i].Tier = tierOf(ls, l.tallies[ls.ID])
	}
}

// Lessons returns the lessons in their total order, Since then ID.
func (l *Ledger) Lessons() []Lesson {
	out := slices.Clone(l.file.Lessons)
	slices.SortFunc(out, byAge)
	return out
}

// Tally returns a lesson's labels.
func (l *Ledger) Tally(id string) Tally { return l.tallies[id] }

// QuarantinedAt is when the ledger was last quarantined; zero for never.
func (l *Ledger) QuarantinedAt() time.Time {
	if l.file.QuarantinedAtUnixMS == 0 {
		return time.Time{}
	}
	return time.UnixMilli(l.file.QuarantinedAtUnixMS)
}

func byAge(a, b Lesson) int {
	return cmp.Or(cmp.Compare(a.SinceUnixMS, b.SinceUnixMS), strings.Compare(a.ID, b.ID))
}

// Import adds the lessons of a shared file (the lessons.json shape, or a team
// pack that is good at now: teamPackLessons) at proposed, whatever tier each
// names (PF-HD5: a shared lesson is approved here or not at all). A row whose id is taken, malformed or whose text is
// empty or over store.MaxSteerTextBytes is skipped. A row whose id is
// secret-shaped (the screens a lesson id runs when it renders: a deny-list
// shape, a high-entropy run) refuses the whole file with slot.ErrSecretShaped
// and adds nothing: an id is stored and printed by the verbs, so an import
// never carries a token in as one, and the error names the row, not its
// value (Q4). A host- or address-shaped id (slot.RefuseHosts) refuses the
// whole file the same way: an id is model-visible and unquoted, and the
// error names the row, not the id. A row whose text is secret-shaped
// (secretshape, the check every kept value passes) refuses the whole file the
// same way, the error naming the row and never the text. A row keeps its taint
// and never its claim that a person cleared it, nor its scope: both were
// decided on another machine. rid is the id of the repository the ledger is of
// (baseline.RepoID), which a team pack is held to: one of another repository is
// refused unless it is an organisation's. The caller saves.
func (l *Ledger) Import(r io.Reader, now time.Time, rid string) (added, skipped int, err error) {
	b, err := io.ReadAll(io.LimitReader(r, ImportMaxBytes))
	if err != nil {
		return 0, 0, err
	}
	var in lessonsFile
	if knowledge.IsTeamPack(b) {
		if in.Lessons, err = teamPackLessons(b, now, rid); err != nil {
			return 0, 0, err
		}
	} else if err := decode(b, &in); err != nil {
		return 0, 0, fmt.Errorf("learn: the import file is not a lessons file: %w", err)
	}
	for i, ls := range in.Lessons {
		if idForm(ls.ID) && errors.Is(slot.LessonID(ls.ID).Validate(), slot.ErrSecretShaped) {
			return 0, 0, fmt.Errorf("learn: import row %d: the lesson id is secret-shaped, so nothing was imported: %w", i+1, slot.ErrSecretShaped)
		}
		if secretshape.Secretish(ls.Text) {
			return 0, 0, fmt.Errorf("learn: import row %d: the lesson text is secret-shaped, so nothing was imported: %w", i+1, slot.ErrSecretShaped)
		}
		if idForm(ls.ID) && slot.RefuseHosts(ls.ID) != nil {
			return 0, 0, fmt.Errorf("learn: import row %d: the lesson id is shaped like a host or an address, so nothing was imported", i+1)
		}
	}
	for _, ls := range in.Lessons {
		if !idForm(ls.ID) || ls.Text == "" || len(ls.Text) > store.MaxSteerTextBytes || l.index(ls.ID) >= 0 {
			skipped++
			continue
		}
		l.file.Lessons = append(l.file.Lessons, Lesson{ID: ls.ID, Tier: TierProposed, Text: ls.Text, SinceUnixMS: now.UnixMilli(),
			Key: keyOf(ls), Mode: modeOf(ls), Delta: deltaOf(ls),
			Source: sourceOf(ls), Tainted: ls.Tainted, TaintScrubbed: false})
		added++
	}
	return added, skipped, nil
}

// idForm is the slot id charset (verify.SlotID): ^[a-z0-9][a-z0-9._:@-]{0,63}$.
func idForm(s string) bool {
	if len(s) == 0 || len(s) > 64 {
		return false
	}
	for i, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || i > 0 && strings.ContainsRune("._:@-", c)) {
			return false
		}
	}
	return true
}

func (l *Ledger) index(id string) int {
	return slices.IndexFunc(l.file.Lessons, func(ls Lesson) bool { return ls.ID == id })
}

// Approve moves a lesson that awaits approval to the tier its tally gives an
// approved one and stamps now as its approval time: a proposed lesson, or
// one a build before the stamp approved. In a ledger that was ever
// quarantined its evidence starts again, so it comes back on probation and
// never at proven by its old labels (PF-HD14). The caller has had a person
// type the one-time code; this does not ask. The caller saves.
func (l *Ledger) Approve(id string, now time.Time) error {
	i := l.index(id)
	if i < 0 {
		return fmt.Errorf("no lesson %q", id)
	}
	if !l.file.Lessons[i].AwaitsApproval() {
		return fmt.Errorf("lesson %q is %s, not proposed; nothing to approve", id, l.file.Lessons[i].Tier)
	}
	// The row's own stamp is not asked: a lesson that awaits approval was last
	// approved before the quarantine or holds no stamp, and a later stamp is one
	// the write that was caught could have put there.
	if l.file.QuarantinedAtUnixMS > 0 {
		l.resetEvidence(i, now)
	}
	if l.file.Lessons[i].Holdout.demotes() {
		l.resetEvidence(i, now)
	}
	ls := l.file.Lessons[i]
	ls.Tier = TierProbation
	l.file.Lessons[i].Tier = tierOf(ls, l.tallies[id])
	l.file.Lessons[i].ApprovedUnixMS = now.UnixMilli()
	l.Quarantined = false
	return nil
}

// Withdraw sends an approved lesson back to proposed and clears its stamp,
// so it leaves active.json and reaches the agent again only once a person
// approves it (#156 D3). The caller has had a person type the one-time
// code; the caller saves.
func (l *Ledger) Withdraw(id string) error {
	i := l.index(id)
	if i < 0 {
		return fmt.Errorf("no lesson %q", id)
	}
	if l.file.Lessons[i].Tier == TierProposed {
		return fmt.Errorf("lesson %q is proposed; nothing to withdraw", id)
	}
	l.file.Lessons[i].Tier = TierProposed
	l.file.Lessons[i].ApprovedUnixMS = 0
	// Clearing the holdout verdict ensures re-approval after withdrawal or
	// rewording cannot inherit the prior text's proven/demoted verdict (H2/M6).
	if l.file.Lessons[i].Holdout.demotes() {
		l.resetEvidence(i, time.Now())
	} else {
		l.file.Lessons[i].Holdout = nil
	}
	return nil
}

// AppendLabel appends one label row and saves, under the ledger's lock:
// LABEL-WRITER1's entry.
func (l *Ledger) AppendLabel(lb Label) error {
	// Before labels.ndjson is opened: the row would land unsigned, Save would
	// then refuse, and the next Open would quarantine every lesson.
	if l.readOnly {
		return ErrReadOnly
	}
	release, err := l.lock()
	if err != nil {
		return err
	}
	defer release()
	if err := l.current(); err != nil {
		return err
	}
	if l.index(lb.LessonID) < 0 || !slices.Contains(steer.AllLabels(), lb.Label) {
		return fmt.Errorf("learn: label %q for lesson %q is not one this ledger takes", lb.Label, lb.LessonID)
	}
	b, err := json.Marshal(lb)
	if err != nil {
		return err
	}
	words := func([]byte) error { return screenWords(lb.LessonID, lb.SessionID, string(lb.Label), lb.Basis) }
	trimmed, err := appendRow(l.root, l.project, FileLabels, b, words)
	if err != nil {
		return err
	}
	if trimmed {
		// The append dropped old rows to fit: the tallies are the file's, not
		// the ones read before with this row added (HD6-6).
		if err := l.rereadLabels(); err != nil {
			return err
		}
		return l.write()
	}
	t := l.tallies[lb.LessonID]
	t.add(lb.Label)
	l.tallies[lb.LessonID] = t
	l.labels.add(lb)
	l.retier()
	return l.write()
}

// Save writes lessons.json and active.json, each whole or not at all, and
// signs the three state files. active.json past ActiveMaxBytes drops its
// oldest demoted rows first; still over, nothing is written. A ledger opened
// with OpenReadOnly returns ErrReadOnly and writes nothing, and so does one
// whose state on disk is no longer the one it read or last wrote (ErrStale).
// The compare and the write are under the ledger's lock, so no other
// command's save lands between the two.
func (l *Ledger) Save() error {
	if l.readOnly {
		return ErrReadOnly
	}
	release, err := l.lock()
	if err != nil {
		return err
	}
	defer release()
	files, sum, err := l.readState()
	if err != nil {
		return err
	}
	if stamp(files, sum) != l.seen {
		return ErrStale
	}
	return l.write()
}

// write is Save past its two refusals, and what an append ends on: the
// append has just brought the ledger up to the disk (current) and added its
// own rows, so the disk differs from seen by those rows. Its caller holds
// the lock. A file that already holds its bytes is left as it is
// (unchanged), and the manifest is replaced last.
func (l *Ledger) write() error {
	active, err := l.activeBytes()
	if err != nil {
		return err
	}
	slices.SortFunc(l.file.Lessons, byAge)
	lessons, err := json.Marshal(l.file)
	if err != nil {
		return err
	}
	key, err := ensureKey(filepath.Join(l.root, DirLearn, FileKey))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(l.dir, 0o700); err != nil {
		return err
	}
	for name, b := range map[string][]byte{FileLessons: append(lessons, '\n'), FileActive: active} {
		if unchanged(filepath.Join(l.dir, name), b) {
			continue
		}
		if err := store.ReplaceFile(filepath.Join(l.dir, name), b); err != nil {
			return err
		}
	}
	files, _, err := l.readState()
	if err != nil {
		return err
	}
	sum := sign(key, files)
	if err := store.ReplaceFile(filepath.Join(l.dir, FileSum), []byte(sum+"\n")); err != nil {
		return err
	}
	l.note(files, []byte(sum))
	return nil
}

// activeBytes is active.json: every approved lesson, in order, under the cap.
// A row leaves its verdict in lessons.json, since delivery reads the tier.
func (l *Ledger) activeBytes() ([]byte, error) {
	rows := []Lesson{}
	for _, ls := range l.Lessons() {
		if ls.Tier != TierProposed {
			rows = append(rows, ls)
			rows[len(rows)-1].Holdout = nil
		}
	}
	for {
		b, err := json.Marshal(activeFile{Schema: SchemaActive, Quarantined: l.Quarantined, Lessons: rows})
		if err != nil || len(b)+1 <= ActiveMaxBytes {
			return append(b, '\n'), err
		}
		i := slices.IndexFunc(rows, func(ls Lesson) bool { return ls.Tier == TierDemoted })
		if i < 0 {
			return nil, ErrActiveOverCap
		}
		rows = slices.Delete(rows, i, i+1)
	}
}

// ensureKey reads the learner's key, creating it (32 random bytes, 0600) on
// first use. A key that is there and does not read is an error and is never
// replaced (store.SecretKey): every project's manifest is signed under it.
func ensureKey(path string) ([]byte, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return store.SecretKey(path, 32)
}
