package store

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
)

// The unclaimed kind's notice markers (card LANG-REG1): the first time a
// session edits a file of a kind no reader here claims, the post hook says so
// once to the person, naming the kind, and the marker is how a later edit of
// that kind knows the session has had the line. Like the other notice
// markers, each is an empty file written without a sync: a crash that loses
// one says the line once more, and nothing else. Its name is
// FileNoticeKindPrefix and 16 lower-case hex digits, the start of the sha256
// of the kind's key (lang.KindKey: the extension, or the name of a file keyed
// by its name), so no key is ever a file name here. The digest keeps the name
// safe, not secret: the kinds are few and easy to guess.
//
// A session keeps at most kindNoticeLimit of them. A kind past the limit
// takes the one FileNoticeOtherKinds marker instead, whose line names no
// kind, so the limit is said once and never silently; the hook sends a key
// it will not print to that marker too (TakeNotice), and a later kind under
// the limit still takes its own.
const FileNoticeKindPrefix = "notice-kind-"

// kindDigestLen is the hex digits after FileNoticeKindPrefix.
const kindDigestLen = 16

// kindNoticeLimit is the most kind markers a session keeps.
const kindNoticeLimit = 16

// The unindexed language's notice markers: the first time a session edits a
// file whose reader is registered indexed (lang.Registry.RegisterIndexed)
// under an index that holds no records of the reader's language written by
// this version of the reader, the post hook says so once to the person,
// naming the language. Each is an empty file like the kind markers, named
// FileNoticeUnindexedPrefix and the same 16 hex digits of the language's
// name. The languages are the registry's, never a file's, so a session
// keeps at most one per registered language and no limit is needed; the
// family is apart from the kind markers, so it is never counted among them.
const FileNoticeUnindexedPrefix = "notice-unindexed-"

// The unread configuration's notice markers: the first time a session edits
// a file whose reader's configuration step refused its file under the root
// (lang.Refusal), the post hook says once to the person which file was not
// read and why. Each is an empty file like the kind markers, named
// FileNoticeUnreadPrefix and the same 16 hex digits of the refused file's
// slash path. The files are the registry's steps', never an edited file's,
// so a session keeps at most one per configuration file and no limit is
// needed; the family is apart from the kind markers.
const FileNoticeUnreadPrefix = "notice-unread-"

// The last index's notice markers: the first time a session edits a file
// whose claiming reader is admitted without overlays (lang.Resolver: its
// OverlayCarried is empty), under an index that holds records of the
// reader's language, the post hook says once to the person that the file's
// facts are those of the last index. Each is an empty file like the kind
// markers, named FileNoticeLastIndexPrefix and the same 16 hex digits of the
// language's name. The languages are the registry's, never a file's, so a
// session keeps at most one per registered language and no limit is needed;
// the family is apart from the kind markers, and from the unindexed ones,
// whose key is a language too, so a session that has had one line for a
// language still has the other.
const FileNoticeLastIndexPrefix = "notice-lastindex-"

// The outside notice markers: the first time a session edits a file whose
// configured reader places it in no unit of the index (lang.Resolver.Unit),
// the post hook says once to the person, naming the file, that the edit's
// callers and conflicts were not checked. Each is an empty file like the
// kind markers, named FileNoticeOutsidePrefix and the same 16 hex digits of
// the language's name. The languages are the registry's, never a file's,
// so a session keeps at most one per registered language and no limit is
// needed; the family is apart from the kind markers and from the other
// language families, so a session that has had one line for a language
// still has the others.
const FileNoticeOutsidePrefix = "notice-outside-"

// KindNoticeName returns the marker name for the kind key: the prefix and the
// first 16 lower-case hex digits of the key's sha256.
func KindNoticeName(key string) string { return digestName(FileNoticeKindPrefix, key) }

// IsKindNoticeFile reports whether name is one of the kind markers' file
// names: the prefix and 16 lower-case hex digits.
func IsKindNoticeFile(name string) bool { return isDigestName(FileNoticeKindPrefix, name) }

// UnindexedNoticeName returns the marker name for the language lang: the
// prefix and the first 16 lower-case hex digits of its sha256.
func UnindexedNoticeName(lang string) string { return digestName(FileNoticeUnindexedPrefix, lang) }

// IsUnindexedNoticeFile reports whether name is one of the unindexed
// language markers' file names: the prefix and 16 lower-case hex digits.
func IsUnindexedNoticeFile(name string) bool { return isDigestName(FileNoticeUnindexedPrefix, name) }

// UnreadNoticeName returns the marker name for the refused configuration
// file, a slash path: the prefix and the first 16 lower-case hex digits of
// its sha256.
func UnreadNoticeName(file string) string { return digestName(FileNoticeUnreadPrefix, file) }

// IsUnreadNoticeFile reports whether name is one of the unread
// configuration markers' file names: the prefix and 16 lower-case hex digits.
func IsUnreadNoticeFile(name string) bool { return isDigestName(FileNoticeUnreadPrefix, name) }

// LastIndexNoticeName returns the marker name for the language lang, whose
// reader is admitted without overlays: the prefix and the first 16
// lower-case hex digits of its sha256.
func LastIndexNoticeName(lang string) string { return digestName(FileNoticeLastIndexPrefix, lang) }

// IsLastIndexNoticeFile reports whether name is one of the last index
// markers' file names: the prefix and 16 lower-case hex digits.
func IsLastIndexNoticeFile(name string) bool { return isDigestName(FileNoticeLastIndexPrefix, name) }

// OutsideNoticeName returns the marker name for the language lang, whose
// reader placed an edited file in no unit: the prefix and the first 16
// lower-case hex digits of its sha256.
func OutsideNoticeName(lang string) string { return digestName(FileNoticeOutsidePrefix, lang) }

// IsOutsideNoticeFile reports whether name is one of the outside markers'
// file names: the prefix and 16 lower-case hex digits.
func IsOutsideNoticeFile(name string) bool { return isDigestName(FileNoticeOutsidePrefix, name) }

// FileNoticeHeldPrefix names the prompt's markers for a knowledge row held
// until a person trusts it (internal/hook, knowtrust.go): one per form,
// repository and row id, so the prompt line names a row once per session in
// each form, and prints again when a row the session was not told of is
// held. FileNoticeKnowWrote is the one marker of the second form (ruling
// 61): this session wrote under the store, so no row is sent.
const (
	FileNoticeHeldPrefix = "notice-held-"
	FileNoticeKnowWrote  = "notice-knowledge-wrote"
)

// HeldNoticeName returns the marker name for row id of the repository repo
// held in form: the prefix and the first 16 lower-case hex digits of their
// sha256.
func HeldNoticeName(form, repo, id string) string {
	return digestName(FileNoticeHeldPrefix, form+"\x00"+repo+"\x00"+id)
}

// IsHeldNoticeFile reports whether name is one of the held markers' file
// names: the prefix and 16 lower-case hex digits.
func IsHeldNoticeFile(name string) bool { return isDigestName(FileNoticeHeldPrefix, name) }

// digestName is prefix and the first 16 lower-case hex digits of key's
// sha256.
func digestName(prefix, key string) string {
	sum := sha256.Sum256([]byte(key))
	return prefix + hex.EncodeToString(sum[:kindDigestLen/2])
}

// isDigestName reports whether name is prefix and 16 lower-case hex digits.
func isDigestName(prefix, name string) bool {
	d, ok := strings.CutPrefix(name, prefix)
	if !ok || len(d) != kindDigestLen {
		return false
	}
	for i := 0; i < len(d); i++ {
		if c := d[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// TakeKindNotice takes the session's notice for the kind key and returns the
// marker it took: the kind's own (KindNoticeName), FileNoticeOtherKinds when
// the session already keeps kindNoticeLimit kinds, or "" when no line is
// owed: the kind's marker is there already, the session is past the limit
// and FileNoticeOtherKinds is there too, or a read or create failed. The
// caller says the kind's line for the kind's marker and the line naming no
// kind for FileNoticeOtherKinds, and gives the marker back (ReturnNotice)
// when it could not say it.
//
// The kinds are counted again after the create, and a take that made them
// more than the limit removes its own marker and takes FileNoticeOtherKinds,
// so posts that race never leave more than the limit: two that pass it at
// once both fall back, and the line naming no kind is said once. A count
// that cannot be read takes nothing, a missed line and never one more than
// the limit.
func (s *Store) TakeKindNotice(sessionID, key string) string {
	if s == nil || s.opened() != nil {
		return ""
	}
	name := KindNoticeName(key)
	if s.NoticeTaken(sessionID, name) {
		return ""
	}
	n, ok := s.kindNotices(sessionID)
	if !ok {
		return ""
	}
	if n >= kindNoticeLimit {
		return s.takeOtherKinds(sessionID)
	}
	return s.takeOwnKind(sessionID, name)
}

// takeOwnKind is the second step of TakeKindNotice: it creates the kind's
// marker, counts the kinds again, and gives the marker back when that count
// is past the limit. It is a function of its own so a test can build the
// state the recount exists for, kindNoticeLimit markers on disk before the
// create, and need no race to reach it. It returns name when the marker
// stays, FileNoticeOtherKinds when the marker was given back and that one
// was taken, and "" when the create failed, the count could not be read, or
// FileNoticeOtherKinds was taken before.
func (s *Store) takeOwnKind(sessionID, name string) string {
	if !s.createMarker(sessionID, name) {
		return ""
	}
	n, ok := s.kindNotices(sessionID)
	if !ok || n > kindNoticeLimit {
		s.ReturnNotice(sessionID, name)
		if !ok {
			return ""
		}
		return s.takeOtherKinds(sessionID)
	}
	return name
}

// takeOtherKinds takes FileNoticeOtherKinds and returns it, or "" when an
// earlier call took it or the create failed.
func (s *Store) takeOtherKinds(sessionID string) string {
	if s.TakeNotice(sessionID, FileNoticeOtherKinds) {
		return FileNoticeOtherKinds
	}
	return ""
}

// kindNotices counts the session's kind markers, and reports false when its
// run directory could not be read.
func (s *Store) kindNotices(sessionID string) (int, bool) {
	ents, err := os.ReadDir(s.RunDir(sessionID))
	if err != nil {
		return 0, false
	}
	n := 0
	for _, e := range ents {
		if IsKindNoticeFile(e.Name()) {
			n++
		}
	}
	return n, true
}

// HeldNotices counts the held markers of the session (HeldNoticeName): the
// rows the prompt step held back from the agent during it, one marker per
// form, repository and row id. It reads file names in the session's run
// directory and no file's content, and reports false when the store was never
// opened or the directory could not be read, so a caller can tell an
// unreadable session from one that held nothing. The zero Store is refused
// as NoticeTaken refuses it: its RunDir is relative and would be read from
// wherever the process runs.
//
// The count is of markers, not of distinct rows, and of what the prompt step
// held during the session, not of what is held now: a row held in both forms
// counts twice, and the markers of an evicted or purged session are gone, so
// the count is then 0 with the directory unread or absent, which a caller
// reads as no word and never as "held: 0" (ruling 238 item 6; karthik-43,
// 5:17 PM 12-09).
func (s *Store) HeldNotices(sessionID string) (int, bool) {
	if s == nil || s.opened() != nil {
		return 0, false
	}
	ents, err := os.ReadDir(s.RunDir(sessionID))
	if err != nil {
		return 0, false
	}
	n := 0
	for _, e := range ents {
		if IsHeldNoticeFile(e.Name()) {
			n++
		}
	}
	return n, true
}
