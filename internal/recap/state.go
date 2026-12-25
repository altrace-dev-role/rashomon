package recap

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/fault"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// StateFileName is recap's own bookkeeping, a plain file under the store
// root beside install.json and baseline/ -- not a store record, because
// nothing here is evidence about a session; it is evidence about this
// COMMAND, kept for exactly one reader: status (H-92).
//
// Exported so the disclosure inventory (internal/disclose) can name this
// file from this package's own constant rather than a second copy of the
// literal string.
const StateFileName = "recap.json"

// StateTempPrefix begins the name of every temporary file recap writes its
// state to before renaming it over StateFileName: the prefix, then a suffix
// unique to the write (writeState).
const StateTempPrefix = "." + StateFileName + ".tmp-"

// StateTempName is the one shared temporary file builds through v1.1.0 wrote
// recap's state to, and may have left behind if killed before the rename.
// Nothing writes it now; purge still removes it.
const StateTempName = StateFileName + ".tmp"

// maxTrackedSessions bounds the idempotency map. A machine that has run
// rashomon for a year across many projects has opened many sessions, and
// none of their ids are worth remembering once a claim has already done its
// one job (stopping a duplicate line on the SAME turn); an unbounded map
// would be this file's only way to grow forever.
const maxTrackedSessions = 64

// state is what recap.json holds. It is deliberately not store.Coverage
// shaped and carries no session content -- only ids it was told directly and
// the two facts H-92 asks status to be able to show.
type state struct {
	// LastEvaluatedAtUnixMS moves on EVERY run that reaches this file, found
	// something to say or not. This is the timestamp status reads: silence on
	// Stop is a notification policy (see package doc), and this field is what
	// lets status answer "was the last turn actually evaluated" instead of
	// letting a clean turn look identical to a recap that never ran at all.
	LastEvaluatedAtUnixMS int64 `json:"last_evaluated_at_unix_ms"`
	// Healthy is false when the run that last touched this file hit an
	// internal failure (RecordFailure) rather than completing normally. The
	// recap itself never prints on that path -- H-93 -- so this field is the
	// only place that failure is visible anywhere.
	Healthy bool `json:"healthy"`
	// Spoken maps a session id to the last prompt id a line was actually
	// PRINTED for in that session -- never merely evaluated. Keying on
	// "printed" rather than "evaluated" matters: a turn that found nothing
	// claims nothing here, so if the SAME prompt fires Stop again later
	// (a continuation that goes on to produce a real finding) it is still
	// free to speak once, which is what H-91 asks for and a blanket
	// "evaluated" claim would have broken.
	Spoken map[string]string `json:"spoken"`
	// Checked maps a session id to the last prompt id a recap ran for,
	// whether or not it printed. It is what lets the next prompt tell a turn
	// Stop evaluated from one it never reached: saying No at a permission
	// prompt interrupts the turn, Claude Code fires no Stop after an
	// interrupt, and a refused call -- the case the line most exists for --
	// was therefore the one case it could never show. Turn reads this.
	Checked map[string]string `json:"checked"`
	// Shown maps a session id to the fingerprint of the impact counts the
	// last printed AutoSteer clause carried (Impact.Fingerprint): the memory
	// that lets the clause print only when the counts changed (REPORT1a).
	// Counts and no content, like the two maps above; absent in a file written
	// before it, which reads as nothing shown.
	Shown map[string]string `json:"shown"`
	// Unverified maps a session id to the prompt id of the last Stop whose
	// done flag fired (DoneFlag): a strict claim the record does not back. The
	// next prompt of that session tells the agent once (TakeUnverified). A
	// prompt id and no content, like the maps above; absent in a file written
	// before it, which reads as none flagged (card c4, PF-PG9). Nil until a
	// Stop flags one, as Owed is, so the prompt's read allocates no map.
	Unverified map[string]string `json:"unverified"`
	// Noted maps a session id to the Unverified prompt id the prompt path has
	// taken, delivered or withheld: what makes the note once per flagged Stop,
	// so a Stop replayed for the same turn does not raise it again. Nil until
	// the first take.
	Noted map[string]string `json:"noted"`
	// Owed maps a session id to what its last turn end owes the next
	// prompt (Owed): a record seq, a runner's name and a file name, no
	// content. Absent in a file written before it, which reads as none; nil
	// until a turn end owes one.
	Owed map[string]Owed `json:"owed"`
	// DoneEvidence maps a session id to the digests of its done flag's
	// evidence (DoneMarks): what makes the note and the flag once per
	// evidence, so a later Stop over the same evidence says neither again.
	// Three 16-hex-digit digests, no content. Nil until a Stop flags one.
	DoneEvidence map[string]DoneMarks `json:"done_evidence"`
	// Continued maps a session id to the prompt id of a turn its Stop just
	// continued (ClaimContinue): the one turn that ends twice, so the Stop
	// that ends it may print a line though Spoken holds its prompt. That Stop
	// uses the mark, whatever it prints, and a Stop of a later prompt drops
	// it. A prompt id and no content. Nil until a Stop continues a turn.
	Continued map[string]string `json:"continued,omitempty"`
	// ContinuedAt maps the same session id to the record seq that Stop stood
	// at, so the Stop that ends the turn can tell a check that passed since
	// from one that passed before (ContinuedAt). Set and dropped with the
	// mark. A seq and no content.
	ContinuedAt map[string]int64 `json:"continued_at,omitempty"`
	// Seen maps a session id to when a Stop last claimed for it (ClaimStop's
	// now, unix ms): the cap drops the session seen longest ago first
	// (capSessions), so a session still at work is not dropped for how its id
	// sorts. A time and no content. Absent in a file written before it, where
	// every session reads as never seen and the cap drops in the order of
	// their ids, as it did then. Only a read that writes back takes it
	// (readState); a prompt's read passes over it (peekState).
	Seen map[string]int64 `json:"seen_at_unix_ms,omitempty"`

	// base is the file this state was read from (readState), nil for a state
	// made anew, and evaluated whether this run set the two evaluation facts
	// above. Neither is stored: they say what a write carries over a file
	// another process has replaced since the read (merged).
	base      *baseFile
	evaluated bool
}

// unstamped is state for a read that writes nothing back: its Seen takes the
// file's in the place of state's and keeps none of it, so the read of every
// prompt (Turn) allocates no map for a field only the cap reads.
type unstamped struct {
	state
	Seen struct{} `json:"seen_at_unix_ms"`
}

// DoneMarks are a session's done-flag digests (verify.DoneEvidence): the
// last flagged Stop's, the one whose flag the person's line last printed,
// and the one whose note last reached the agent. "" for none. Backed is a
// Stop's fact and never stored: its done claim was read and the record
// backs it (DoneBacked). Continued is one too, the Stop continued its turn
// (ClaimContinue), and At the record seq it stood at.
type DoneMarks struct {
	Flagged   string `json:"flagged,omitempty"`
	Shown     string `json:"shown,omitempty"`
	Delivered string `json:"delivered,omitempty"`
	Backed    bool   `json:"-"`
	Continued bool   `json:"-"`
	At        int64  `json:"-"`
}

func newState() state {
	return state{Spoken: map[string]string{}, Checked: map[string]string{}, Shown: map[string]string{}}
}

func statePath(root string) string {
	return filepath.Join(root, StateFileName)
}

// storeExists reports whether a store has ever been opened at root, using
// the same file storeInstalled() and RecordingState() check for the same
// reason: a plain stat, never store.Open, because asking recap's own
// question must not be what mints an install identity on a machine that has
// recorded nothing (H-87's rule, applied here to a different file).
func storeExists(root string) bool {
	_, err := os.Stat(filepath.Join(root, "install.json"))
	return err == nil
}

// maxStateBytes bounds recap.json's read. maxTrackedSessions bounds what it
// holds: 64 sessions in three maps of an id and a short value, about 20 KiB,
// so 1 MiB is fifty times that. Over it the read is an error, which every
// caller takes as a fresh state (STORE-READ-REGULAR1).
const maxStateBytes = 1 << 20

// readState is recap.json for a caller that writes it back: every field,
// Seen with them, so a write keeps what the cap reads.
func readState(path string) (state, error) {
	var s state
	fi, err := decodeState(path, &s)
	if err != nil {
		return state{}, err
	}
	s.base = &baseFile{info: fi}
	return s.mapped(), nil
}

// peekState is readState for a read that writes nothing back (Turn,
// StopShown): the file's Seen is passed over (unstamped). Its state's Seen is
// nil whatever the file holds, so it is never the state to write.
func peekState(path string) (state, error) {
	var u unstamped
	if _, err := decodeState(path, &u); err != nil {
		return state{}, err
	}
	return u.state.mapped(), nil
}

// mapped is s with the three maps every claim writes into made where the
// file held none.
func (s state) mapped() state {
	if s.Spoken == nil {
		s.Spoken = map[string]string{}
	}
	// A file written before Checked existed has none; nil would panic on the
	// first write into it.
	if s.Checked == nil {
		s.Checked = map[string]string{}
	}
	if s.Shown == nil {
		s.Shown = map[string]string{}
	}
	return s
}

// decodeState decodes recap.json into into, a pointer to a state or to an
// unstamped, and leaves it as it is where there is no file. It returns the
// stat of the file it read, nil where there is none.
func decodeState(path string, into any) (fs.FileInfo, error) {
	f, err := regfile.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	// One buffer sized from the file, as os.ReadFile sizes one, with
	// bytes.MinRead to spare so the read that meets end of file needs no
	// second; io.ReadAll grows from 512 bytes, about six buffers for a
	// 20 KiB recap.json (#179 F5). A file over the cap sizes at the cap.
	var buf bytes.Buffer
	fi, err := f.Stat()
	if err == nil {
		buf.Grow(int(min(fi.Size(), maxStateBytes+1)) + bytes.MinRead)
	}
	_, err = buf.ReadFrom(io.LimitReader(f, maxStateBytes+1))
	b := buf.Bytes()
	if err == nil && len(b) > maxStateBytes {
		err = fmt.Errorf("%s: over %d bytes", StateFileName, maxStateBytes)
	}
	if err != nil {
		return nil, err
	}
	return fi, json.Unmarshal(b, into)
}

// writeState replaces the file atomically, the shape internal/settings/
// write.go uses for the same reason: a temporary file of its own in the same
// directory, written, synced and closed, then renamed over the path. A reader
// (status, or a concurrent recap) must never observe a half-written file, and
// a process killed mid-write must leave either the old file or the new one,
// never a truncated third thing.
//
// The temporary name is unique per write (os.CreateTemp), never path+".tmp".
// Two recap processes overlap -- a Stop still running when the next prompt's
// catch-up starts -- and with one shared temp path the second writer opened
// and truncated the inode the first had just renamed into place, so recap.json
// read as part of one state and status said "unknown (state unreadable)".
//
// The file is every session's, and no lock is held from a caller's read to
// this rename. So a write over a file another process replaced since that
// read does not put its older copy back: it reads the file again and carries
// over it only what this call claims (merged). It looks before it writes the
// temporary file and once more when that is synced, which is where the time
// goes, and starts over at most mergeTries times. That narrows the window to
// the last look and the rename and does not close it: there the last rename
// still wins, and each state is whole. Two writers of one session are as
// they were, the later one's claim standing.
//
// current is the session this write claims for, "" for none; the cap never
// drops it (capSessions).
func writeState(path string, s state, current string) error {
	for tries := 0; ; tries++ {
		s = s.merged(path, current)
		tmp, err := stageState(path, s, current)
		if err != nil {
			return err
		}
		if tries < mergeTries && s.base.replaced(path) {
			os.Remove(tmp) //nolint:errcheck // best effort, as stageState's own is
			continue
		}
		fault.Inject(fault.PointRecapBeforeRename)
		if err := os.Rename(tmp, path); err != nil {
			os.Remove(tmp) //nolint:errcheck // the rename error is what matters
			return err
		}
		return nil
	}
}

// mergeTries is how many times one write starts over because the file was
// replaced while its temporary file was synced. Each costs a sync, on a
// hook's time, and a third writer inside every one of them is not a case
// worth more.
const mergeTries = 2

// baseFile is the file a state was read from: its stat, nil where there was
// none.
type baseFile struct{ info fs.FileInfo }

// replaced reports whether the file at path is another than b's: every write
// renames a new one into place, so one stat tells. False for a nil b, a
// state read from no file, and where nothing is at path to merge with.
func (b *baseFile) replaced(path string) bool {
	if b == nil {
		return false
	}
	now, err := os.Stat(path)
	if err != nil {
		return false
	}
	return b.info == nil || !os.SameFile(b.info, now) || !b.info.ModTime().Equal(now.ModTime()) || b.info.Size() != now.Size()
}

// merged is s where the file at path is still the one s was read from, and
// otherwise that file's state with what this call claims over it: current's
// entry in every map, or its absence, and the two evaluation facts where the
// call set them and the file holds no later evaluation's: the last one is what
// status shows, whichever write lands last. A file that no longer reads is written over, as ClaimStop
// writes over one.
func (s state) merged(path, current string) state {
	if !s.base.replaced(path) {
		return s
	}
	disk, err := readState(path)
	if err != nil {
		s.base = nil
		return s
	}
	if s.evaluated && s.LastEvaluatedAtUnixMS >= disk.LastEvaluatedAtUnixMS {
		disk.LastEvaluatedAtUnixMS, disk.Healthy, disk.evaluated = s.LastEvaluatedAtUnixMS, s.Healthy, true
	}
	if current == "" {
		return disk
	}
	disk.Spoken = carry(disk.Spoken, s.Spoken, current)
	disk.Checked = carry(disk.Checked, s.Checked, current)
	disk.Shown = carry(disk.Shown, s.Shown, current)
	disk.Unverified = carry(disk.Unverified, s.Unverified, current)
	disk.Noted = carry(disk.Noted, s.Noted, current)
	disk.Owed = carry(disk.Owed, s.Owed, current)
	disk.DoneEvidence = carry(disk.DoneEvidence, s.DoneEvidence, current)
	disk.Continued = carry(disk.Continued, s.Continued, current)
	disk.ContinuedAt = carry(disk.ContinuedAt, s.ContinuedAt, current)
	disk.Seen = carry(disk.Seen, s.Seen, current)
	return disk
}

// carry is to with id's entry as from holds it, or with none where from has
// none; a nil map is made only for an entry to put in it.
func carry[V any](to, from map[string]V, id string) map[string]V {
	v, ok := from[id]
	if !ok {
		delete(to, id)
		return to
	}
	if to == nil {
		to = map[string]V{}
	}
	to[id] = v
	return to
}

// stageState caps s and writes it, synced, to a temporary file of its own
// beside path (writeState), whose name it returns. Nothing is left behind
// where it fails.
func stageState(path string, s state, current string) (name string, err error) {
	for _, m := range []map[string]string{s.Spoken, s.Checked, s.Shown, s.Unverified, s.Noted, s.Continued} {
		capSessions(m, current, s.Seen)
	}
	capSessions(s.ContinuedAt, current, s.Seen)
	capSessions(s.Owed, current, s.Seen)
	capSessions(s.DoneEvidence, current, s.Seen)
	// Last: every cap above reads it, so each drops the same sessions.
	capSessions(s.Seen, current, s.Seen)
	removeStaleTemps(filepath.Dir(path))
	b, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), StateTempPrefix+"*")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			os.Remove(tmp.Name()) //nolint:errcheck // best effort
		}
	}()
	if _, err := tmp.Write(b); err != nil {
		tmp.Close() //nolint:errcheck // the write error is what matters
		return "", err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close() //nolint:errcheck // the sync error is what matters
		return "", err
	}
	return tmp.Name(), tmp.Close()
}

// staleTempAge is how old a StateTempPrefix file must be before
// removeStaleTemps clears it unexamined. A write holds its own temp file for
// a few syscalls, not a minute, so a file this old was orphaned by a process
// killed between CreateTemp and the rename -- the one case the temp file's
// own deferred Remove never runs for -- and a minute leaves no realistic
// window to mistake a concurrent writer's live file for one.
const staleTempAge = time.Minute

// removeStaleTemps clears recap's own orphaned temp files from a past killed
// write, riding this write's own call rather than a goroutine of its own:
// nothing here is worth a process that runs between writes, and every write
// is itself best-effort (Claim's doc). Errors are ignored for the same
// reason the write's own cleanup ignores them.
func removeStaleTemps(dir string) {
	matches, err := filepath.Glob(filepath.Join(dir, StateTempPrefix+"*"))
	if err != nil {
		return
	}
	now := time.Now()
	for _, m := range matches {
		info, err := os.Stat(m)
		if err != nil || now.Sub(info.ModTime()) < staleTempAge {
			continue
		}
		os.Remove(m) //nolint:errcheck // best effort
	}
}

// capSessions drops sessions from m until it holds maxTrackedSessions, the
// one seen longest ago first (oldestFirst): in the order of their ids the cap
// dropped a session still at work whenever its id sorted before 64 others,
// and its next Stop then found no claim and printed its line again. The
// order is fixed by seen and the ids, so the cap is the same on every run
// and in every map of one write. It never drops current. That is the claim
// just made, and dropping it let a replayed Stop for the same turn find no
// claim and print its line twice (lld-7).
func capSessions[V any](m map[string]V, current string, seen map[string]int64) {
	if len(m) <= maxTrackedSessions {
		return
	}
	for _, id := range oldestFirst(m, seen) {
		if len(m) <= maxTrackedSessions {
			return
		}
		if id != current {
			delete(m, id)
		}
	}
}

// oldestFirst is m's sessions in the order the cap drops them: by when each
// was last seen (state.Seen), then by id. A session that seen holds no time
// for reads as never seen and goes before every one it does, so a file
// written before Seen is capped in the order of its ids, as it was.
func oldestFirst[V any](m map[string]V, seen map[string]int64) []string {
	return slices.SortedFunc(maps.Keys(m), func(a, b string) int {
		return cmp.Or(cmp.Compare(max(seen[a], 0), max(seen[b], 0)), cmp.Compare(a, b))
	})
}

// Claim is recap's one piece of persistent bookkeeping.
//
// It ALWAYS timestamps this evaluation when a store exists here -- see
// storeExists's doc for why nothing is written when one does not -- so
// status can move "last evaluated" on every run, whether or not this run
// found anything. It reports the final speak decision: wantSpeak, unless
// this exact (sessionID, promptID) pair already produced a line, in which
// case speak comes back false regardless of what the caller asked for --
// H-101's guard against a Stop a continuation replays for the same turn.
//
// A read or write failure never changes the speak decision it already made
// in memory: recap.json is bookkeeping, not evidence, and losing it must
// cost at most a future duplicate or a stale health timestamp, never a
// missing line and never a hook error. The caller is expected to ignore the
// returned error for exactly that reason and is told so at the call site.
func Claim(root, sessionID, promptID string, now time.Time, wantSpeak bool) (speak bool, err error) {
	return ClaimShown(root, sessionID, promptID, now, wantSpeak, "", Owed{})
}

// ClaimShown is Claim for a line that carried an AutoSteer clause: shown is
// that clause's Impact.Fingerprint, kept for the session when the line is
// printed, so the next Stop prints a clause only if the counts differ
// (ImpactShown). "" claims no clause, and a line that was not printed
// remembers nothing: the clause was not seen. owed is what this turn end
// leaves the session's next prompt, kept whether or not the line printed
// (the prompt's note is the agent's, not the line's), and the zero Owed
// clears what an earlier turn end left.
func ClaimShown(root, sessionID, promptID string, now time.Time, wantSpeak bool, shown string, owed Owed) (speak bool, err error) {
	return ClaimTurn(root, sessionID, promptID, now, wantSpeak, shown, owed, false)
}

// ClaimTurn is ClaimShown for a Stop that also says whether its done flag
// fired: unverified keeps promptID as the session's flagged Stop, whether or
// not a line printed, for the next prompt's note (TakeUnverified). It is
// ClaimStop with each flagged Stop taken as evidence of its own (its prompt
// id for the digest), the rule before digests.
func ClaimTurn(root, sessionID, promptID string, now time.Time, wantSpeak bool, shown string, owed Owed, unverified bool) (speak bool, err error) {
	var done DoneMarks
	if unverified {
		done.Flagged = promptID
	}
	return ClaimStop(root, sessionID, promptID, now, wantSpeak, shown, owed, done, true)
}

// ClaimStop is ClaimShown for a Stop that also carries its done flag's
// digests: done.Flagged, the digest of a Stop whose flag fired, "" for
// none, keeps promptID as the session's flagged Stop for the next prompt's
// note (TakeUnverified) unless that digest's note already reached the agent
// (NoteDelivered), whether or not a line printed; done.Shown, the digest of
// a flag the line printed, is kept only when the line printed. Both are
// written with the claim, so a Stop adds no write of its own. done.Backed,
// a Stop whose done claim was read and backed, clears the session's flagged
// Stop where that is this prompt's: the claim it flagged is now met, and the
// note would tell the agent otherwise. The marks of the evidence stay.
//
// declared is whether promptID's turn holds a declaration. Only such a turn
// is checked: the catch-up selects only a prompt that holds one, so a turn
// with none, checked, could never match a selection (Turn), and every later
// catch-up would read the turn before it as unreached and run it again.
func ClaimStop(root, sessionID, promptID string, now time.Time, wantSpeak bool, shown string, owed Owed, done DoneMarks, declared bool) (speak bool, err error) {
	if !storeExists(root) {
		return wantSpeak, nil
	}
	path := statePath(root)
	s, rerr := readState(path)
	if rerr != nil {
		// A corrupt bookkeeping file must not block a real finding, and must
		// not stop this run from re-establishing a clean one either.
		s = newState()
	}

	speak = wantSpeak
	if wantSpeak && sessionID != "" && promptID != "" && s.Spoken[sessionID] == promptID && s.Continued[sessionID] != promptID {
		speak = false
	}
	s.markContinued(sessionID, promptID, done)
	s.LastEvaluatedAtUnixMS = now.UnixMilli()
	s.Healthy = true
	s.evaluated = true
	s.see(sessionID, now)
	if speak && sessionID != "" && promptID != "" {
		s.Spoken[sessionID] = promptID
	}
	if declared && sessionID != "" && promptID != "" {
		s.Checked[sessionID] = promptID
	}
	if speak && sessionID != "" && shown != "" {
		s.Shown[sessionID] = shown
	}
	if done.Flagged != "" && sessionID != "" && promptID != "" && done.Flagged != s.DoneEvidence[sessionID].Delivered {
		if s.Unverified == nil {
			s.Unverified = map[string]string{}
		}
		s.Unverified[sessionID] = promptID
	}
	if done.Backed && sessionID != "" && promptID != "" && s.Unverified[sessionID] == promptID {
		delete(s.Unverified, sessionID)
	}
	if sessionID != "" && (done.Flagged != "" || speak && done.Shown != "") {
		if s.DoneEvidence == nil {
			s.DoneEvidence = map[string]DoneMarks{}
		}
		m := s.DoneEvidence[sessionID]
		if done.Flagged != "" {
			m.Flagged = done.Flagged
		}
		if speak && done.Shown != "" {
			m.Shown = done.Shown
		}
		s.DoneEvidence[sessionID] = m
	}
	switch {
	case sessionID == "":
	case owed.Seq > 0:
		// Made here, the one write, so the prompt's read allocates no map.
		if s.Owed == nil {
			s.Owed = map[string]Owed{}
		}
		s.Owed[sessionID] = owed
	default:
		delete(s.Owed, sessionID)
	}
	return speak, writeState(path, s, sessionID)
}

// ClaimContinue is ClaimStop for the Stop that continues its turn: what it
// printed counts as the turn's line, and the mark lets the Stop that ends the
// turn print one more (state.Continued). at is the record seq the Stop stood
// at, kept beside the mark (ContinuedAt). It flags nothing for the next
// prompt's done note, since the agent has just been told: the Stop that ends
// the turn flags the claim if it still stands.
func ClaimContinue(root, sessionID, promptID string, now time.Time, at int64, owed Owed, declared bool) error {
	_, err := ClaimStop(root, sessionID, promptID, now, true, "", owed, DoneMarks{Continued: true, At: at}, declared)
	return err
}

// see stamps sessionID as seen at now, the time the cap orders it by (Seen);
// a claim that names no session stamps none.
func (s *state) see(sessionID string, now time.Time) {
	if sessionID == "" {
		return
	}
	if s.Seen == nil {
		s.Seen = map[string]int64{}
	}
	s.Seen[sessionID] = now.UnixMilli()
}

// markContinued sets the session's continued turn to promptID where this Stop
// continued it, and drops the mark at any other Stop: the one that ends the
// turn has used it, and another prompt's Stop says that one never came.
func (s *state) markContinued(sessionID, promptID string, done DoneMarks) {
	if !done.Continued {
		delete(s.Continued, sessionID)
		delete(s.ContinuedAt, sessionID)
		return
	}
	if sessionID == "" || promptID == "" {
		return
	}
	if s.Continued == nil {
		s.Continued = map[string]string{}
	}
	if s.ContinuedAt == nil {
		s.ContinuedAt = map[string]int64{}
	}
	s.Continued[sessionID], s.ContinuedAt[sessionID] = promptID, done.At
}

// TakeUnverified reports whether sessionID's last flagged Stop has not been
// taken, and takes it: the prompt path calls it where Turn's read saw one to
// take, the take reads again and checks again before it writes, and the
// answer is true once per flagged Stop, whatever the prompt then does with it
// (a switch that withholds the note consumes it, so turning steering on later
// does not deliver a stale one). A missing or unreadable file, a write that
// fails, or no flagged Stop answers false: a note lost costs one sentence, a
// note repeated costs the agent's trust, so the take is written before it is
// answered.
func TakeUnverified(root, sessionID string) bool {
	if sessionID == "" || !storeExists(root) {
		return false
	}
	path := statePath(root)
	s, err := readState(path)
	if err != nil {
		return false
	}
	flagged := s.Unverified[sessionID]
	if flagged == "" || flagged == s.Noted[sessionID] {
		return false
	}
	if s.Noted == nil {
		s.Noted = map[string]string{}
	}
	s.Noted[sessionID] = flagged
	return writeState(path, s, sessionID) == nil
}

// NoteDelivered marks the session's flagged done evidence delivered: the
// prompt calls it only when the note it printed is the done note, so a
// prompt another note won leaves the evidence owed to the next flagged Stop.
func NoteDelivered(root, sessionID string) {
	path := statePath(root)
	s, err := readState(path)
	if m, ok := s.DoneEvidence[sessionID]; err == nil && ok && m.Flagged != m.Delivered {
		m.Delivered = m.Flagged
		s.DoneEvidence[sessionID] = m
		_ = writeState(path, s, sessionID)
	}
}

// RecordFailure marks this evaluation as unhealthy, for the one path where
// cmdRecap gave up before it could even build a decision: a digest read that
// itself errored. It is best-effort in the same sense Claim is -- see its
// doc -- and is a no-op where no store exists yet, for the same reason. A
// write that fails is returned, not dropped here: what happens to it is the
// caller's rule (H-93 for cmdRecap), stated once where it applies.
func RecordFailure(root string, now time.Time) error {
	if !storeExists(root) {
		return nil
	}
	path := statePath(root)
	s, err := readState(path)
	if err != nil {
		s = newState()
	}
	s.LastEvaluatedAtUnixMS = now.UnixMilli()
	s.Healthy = false
	s.evaluated = true
	return writeState(path, s, "")
}

// Status reports recap's own evaluation history for `status` to render
// (H-92): whether a Stop has ever been evaluated here, when the last one
// was, and whether it completed cleanly. Silence on Stop is a notification
// policy and never a claim that the turn was clean -- see the package doc --
// so this is the fact silence itself cannot carry, read the same read-only
// way RecordingState reads pause's marker: one read of the file, nothing
// that creates anything.
func Status(root string) (evaluated bool, lastAt time.Time, healthy bool, err error) {
	// Capped and regular-only, as readState's read is: a named pipe at the
	// path returns at once with an error and cannot hold `rashomon status`,
	// and a file over the cap is an error, never read whole.
	b, err := regfile.ReadCapped(statePath(root), maxStateBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return false, time.Time{}, false, nil
	}
	if err != nil {
		return false, time.Time{}, false, err
	}
	var s state
	if err := json.Unmarshal(b, &s); err != nil {
		return false, time.Time{}, false, err
	}
	if s.LastEvaluatedAtUnixMS == 0 {
		return false, time.Time{}, false, nil
	}
	return true, time.UnixMilli(s.LastEvaluatedAtUnixMS), s.Healthy, nil
}

// Turn reads the file once for the catch-up. pending reports whether
// promptID is a turn in sessionID that no recap has checked yet -- the turn a
// refused permission prompt interrupted before its Stop could fire. owed is
// what the session's last turn end owes its next prompt (Owed). flagged
// reports whether the session's last flagged Stop is not yet taken, so the
// prompt calls TakeUnverified, which writes, only where there is one to take
// and pays no second read where there is none. A missing or unreadable
// bookkeeping file answers false, none and false: with nothing to say which
// turns were checked, catching up could only repeat a line Stop already
// printed, and a duplicate is the failure this file exists to prevent.
func Turn(root, sessionID, promptID string) (pending bool, owed Owed, flagged bool) {
	if sessionID == "" || !storeExists(root) {
		return false, Owed{}, false
	}
	s, err := peekState(statePath(root))
	if err != nil {
		return false, Owed{}, false
	}
	u := s.Unverified[sessionID]
	return promptID != "" && s.Checked[sessionID] != promptID, s.Owed[sessionID], u != "" && u != s.Noted[sessionID]
}

// ImpactShown is the fingerprint of the counts the last printed clause of
// sessionID carried, "" when none was printed or the file does not read:
// nothing known shown, so the clause prints.
func ImpactShown(root, sessionID string) string {
	impact, _ := StopShown(root, sessionID)
	return impact
}

// StopShown is ImpactShown and the digest of the done flag the person's line
// last printed for sessionID, in one read: "" for either when none was
// printed or the file does not read, so the line prints.
func StopShown(root, sessionID string) (impact, done string) {
	if sessionID == "" || !storeExists(root) {
		return "", ""
	}
	s, err := peekState(statePath(root))
	if err != nil {
		return "", ""
	}
	return s.Shown[sessionID], s.DoneEvidence[sessionID].Shown
}

// Owed is what a turn end leaves the session's next prompt (card
// GATE-INFER1, W5): the record seq of the Stop point that judged the
// project's inferred test command not run after the turn's last edit,
// whether it had run before that edit (stale) or not at all, the runner's
// name the Stop's line gives it, and the project-relative file it was read
// from. Packages is the project-relative directories of the changed Go
// packages the Stop's platform read owed a go test (OwedPackages), which the
// next prompt's note gives the model with the gate's, or alone where no gate
// is owed (PW1b-ON-230 step 3, #218); Gate is then "". The zero Owed is
// none.
type Owed struct {
	Seq      int64    `json:"seq"`
	Stale    bool     `json:"stale,omitempty"`
	Gate     string   `json:"gate"`
	From     string   `json:"from"`
	Packages []string `json:"packages,omitempty"`
}
