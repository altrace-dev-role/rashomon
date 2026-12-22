package store

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func kindStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(s.RunDir("s1"), 0o700); err != nil {
		t.Fatal(err)
	}
	return s
}

// TestLANGREG1_AKindNoticeIsOncePerKindUpToSixteen: the unclaimed kind's
// marker (card LANG-REG1) is taken once per session and kind for 16
// kinds; the 17th kind takes the one marker that names no kind, and the 18th
// takes nothing. Break: take without O_EXCL, drop the limit, or count the
// other-kinds marker among the kinds, and this fails. The 16 is written out
// here and not read from kindNoticeLimit: a bound taken from the constant
// under test moves with it, so a limit raised to a million would loop a
// million times and never fail the 17th-kind check below.
func TestLANGREG1_AKindNoticeIsOncePerKindUpToSixteen(t *testing.T) {
	s := kindStore(t)
	for i := 0; i < 16; i++ {
		key := fmt.Sprintf(".k%d", i)
		if got := s.TakeKindNotice("s1", key); got != KindNoticeName(key) {
			t.Fatalf("kind %d's first take = %q, want its own marker %q", i, got, KindNoticeName(key))
		}
		if got := s.TakeKindNotice("s1", key); got != "" {
			t.Errorf("kind %d's second take = %q, want none: once per kind", i, got)
		}
	}
	if got := s.TakeKindNotice("s1", ".k16"); got != FileNoticeOtherKinds {
		t.Errorf("the 17th kind's take = %q, want %q", got, FileNoticeOtherKinds)
	}
	if got := s.TakeKindNotice("s1", ".k17"); got != "" {
		t.Errorf("the 18th kind's take = %q, want none: the other kinds are said once", got)
	}
	if got := s.TakeKindNotice("s1", ".k16"); got != "" {
		t.Errorf("the 17th kind's second take = %q, want none", got)
	}
	if got := s.TakeKindNotice("s1", ".k0"); got != "" {
		t.Errorf("the first kind's take after the limit = %q, want none", got)
	}
	if n, ok := s.kindNotices("s1"); !ok || n != 16 {
		t.Errorf("kind markers = %d (read %v), want 16", n, ok)
	}
}

// TestLANGREG1_AReturnedKindNoticeIsTakenAgain: a post that took a marker
// and could not print its line gives it back, and the kind's next edit takes
// it again; the other-kinds marker returns the same way, and a kind under
// the limit takes its own marker though a key the hook would not print took
// the other-kinds one first. Break: leave either name out of isNotice, so
// ReturnNotice removes nothing, or let the other-kinds marker silence every
// later kind, and this fails.
func TestLANGREG1_AReturnedKindNoticeIsTakenAgain(t *testing.T) {
	s := kindStore(t)
	name := s.TakeKindNotice("s1", ".rs")
	if name != KindNoticeName(".rs") {
		t.Fatalf("the first take = %q, want %q", name, KindNoticeName(".rs"))
	}
	s.ReturnNotice("s1", name)
	if got := s.TakeKindNotice("s1", ".rs"); got != name {
		t.Errorf("a take after the return = %q, want %q", got, name)
	}
	if !s.TakeNotice("s1", FileNoticeOtherKinds) {
		t.Fatal("the other-kinds marker's first take = false, want true")
	}
	if got := s.TakeKindNotice("s1", ".go2"); got != KindNoticeName(".go2") {
		t.Errorf("a kind under the limit after the other-kinds take = %q, want its own marker", got)
	}
	s.ReturnNotice("s1", FileNoticeOtherKinds)
	if !s.TakeNotice("s1", FileNoticeOtherKinds) {
		t.Error("the other-kinds marker's take after the return = false, want true")
	}
}

// TestLANGREG1_AKindMarkerNameIsADigestOfTheKey: a marker's name is the
// prefix and the first 16 hex digits of the key's sha256, whatever bytes the
// key holds, and the other-kinds marker is outside the family. Break: put
// the key in the name, change the digest, or let the other-kinds name match
// the family, and this fails.
func TestLANGREG1_AKindMarkerNameIsADigestOfTheKey(t *testing.T) {
	if got, want := KindNoticeName(".py"), FileNoticeKindPrefix+"8a702c2572f9aa05"; got != want {
		t.Errorf("KindNoticeName(.py) = %q, want %q", got, want)
	}
	if got, want := KindNoticeName("Makefile"), FileNoticeKindPrefix+"76ed074a9305c040"; got != want {
		t.Errorf("KindNoticeName(Makefile) = %q, want %q", got, want)
	}
	for _, key := range []string{".py", "../../x", ".a\x1b[31m", "a/b", ""} {
		if name := KindNoticeName(key); !IsKindNoticeFile(name) {
			t.Errorf("KindNoticeName(%q) = %q, not a marker name", key, name)
		}
	}
	for _, bad := range []string{FileNoticeOtherKinds, FileNoticeKindPrefix + "0123456789ABCDEF", FileNoticeKindPrefix + "0123",
		FileNoticeKindPrefix + "0123456789abcdef0", FileBlastReadPrefix + "0123456789abcdef", "../" + FileNoticeKindPrefix + "0123456789abcdef"} {
		if IsKindNoticeFile(bad) {
			t.Errorf("%q reads as a kind marker", bad)
		}
	}
}

// TestLANGREG1_RacingKindsNeverPassTheLimit: posts that take new kinds at
// once leave at most 16 kind markers, each one a kind that took its own, and
// the line naming no kind is taken once. Break: drop the count after the
// create, or the removal of a marker past the limit, and this fails.
//
// One round of this race is not a reliable judge. With either break in place,
// a single round passed in 6 to 18 percent of runs (300 runs per break, one
// machine), because the takes only overlap when the scheduler lets them. So
// the round is played 12 times, each on a session of its own with no marker
// left from an earlier round. In 300 runs of each break on one machine every
// run failed, and the fewest failing rounds in any run were 2 of 12 for the
// first break and 5 of 12 for the second. The rounds share the machine's
// load, so they are not fully independent: no odds are claimed beyond those
// runs.
func TestLANGREG1_RacingKindsNeverPassTheLimit(t *testing.T) {
	s := kindStore(t)
	const kinds = 32 // twice the 16, written out: see the first test above
	const rounds = 12
	for r := 0; r < rounds; r++ {
		sid := fmt.Sprintf("race%d", r)
		if err := os.MkdirAll(s.RunDir(sid), 0o700); err != nil {
			t.Fatal(err)
		}
		got := make([]string, kinds)
		var wg sync.WaitGroup
		for i := 0; i < kinds; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				got[i] = s.TakeKindNotice(sid, fmt.Sprintf(".k%d", i))
			}(i)
		}
		wg.Wait()
		own, other := 0, 0
		for i, g := range got {
			switch g {
			case "":
			case FileNoticeOtherKinds:
				other++
			case KindNoticeName(fmt.Sprintf(".k%d", i)):
				own++
			default:
				t.Errorf("round %d: kind %d took %q", r, i, g)
			}
		}
		n, ok := s.kindNotices(sid)
		if !ok || n != own || own > 16 || other != 1 {
			t.Errorf("round %d: markers %d (read %v), own takes %d, other-kinds takes %d; want markers equal to own takes, at most 16, and one other-kinds take",
				r, n, ok, own, other)
		}
	}
}

// TestLANGREG1_AKindTakePastTheLimitGivesItsMarkerBack: the second step of a
// kind take (takeOwnKind) creates the kind's marker and counts the kinds
// again; with 16 kind markers already on disk, the 17th kind's create makes
// 17, so the marker is removed and the take returns the other-kinds marker,
// and the 18th kind's take, with that one taken, returns nothing and leaves
// no 18th marker. Break: drop the count after the create, or the removal of
// a marker past the limit, and this fails.
//
// The race test (TestLANGREG1_RacingKindsNeverPassTheLimit) is not a reliable
// judge of these two breaks, because its takes only overlap when the
// scheduler lets them. This test builds the state by hand and runs no
// goroutine, so it gives the same answer on every run. The 16 is written out
// here and not read from kindNoticeLimit, as in the first test above.
func TestLANGREG1_AKindTakePastTheLimitGivesItsMarkerBack(t *testing.T) {
	s := kindStore(t)
	for i := 0; i < 16; i++ {
		key := fmt.Sprintf(".k%d", i)
		if got := s.TakeKindNotice("s1", key); got != KindNoticeName(key) {
			t.Fatalf("kind %d's take = %q, want its own marker %q", i, got, KindNoticeName(key))
		}
	}
	over := KindNoticeName(".k16")
	if got := s.takeOwnKind("s1", over); got != FileNoticeOtherKinds {
		t.Errorf("the 17th kind's second step = %q, want %q", got, FileNoticeOtherKinds)
	}
	if n, ok := s.kindNotices("s1"); !ok || n != 16 {
		t.Errorf("kind markers after the 17th kind's second step = %d (read %v), want 16", n, ok)
	}
	for i := 0; i < 16; i++ {
		name := KindNoticeName(fmt.Sprintf(".k%d", i))
		if _, err := os.Lstat(filepath.Join(s.RunDir("s1"), name)); err != nil {
			t.Errorf("the marker of kind %d is gone: %v", i, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(s.RunDir("s1"), over)); err == nil {
		t.Errorf("the 17th kind's marker %q is still there, want it given back", over)
	}
	if !s.NoticeTaken("s1", FileNoticeOtherKinds) {
		t.Error("the other-kinds marker is not taken after the 17th kind's second step")
	}
	last := KindNoticeName(".k17")
	if got := s.takeOwnKind("s1", last); got != "" {
		t.Errorf("the 18th kind's second step = %q, want none: the other kinds are said once", got)
	}
	if _, err := os.Lstat(filepath.Join(s.RunDir("s1"), last)); err == nil {
		t.Errorf("the 18th kind's marker %q is still there, want it given back", last)
	}
	if n, ok := s.kindNotices("s1"); !ok || n != 16 {
		t.Errorf("kind markers after the 18th kind's second step = %d (read %v), want 16", n, ok)
	}
}

// TestUnindexedNotice_IsADigestOfTheLanguageApartFromTheKinds: the unindexed
// language's marker is its prefix and the first 16 hex digits of the
// language's sha256; no kind marker reads as one, and none of them reads as
// a kind marker, so they are never counted toward the kinds' limit. It is
// taken once per session and language, and a returned one is taken again.
// Break: share the kind prefix (counted among the kinds), leave the family
// out of the notice markers (never taken), or put the language in the name.
func TestUnindexedNotice_IsADigestOfTheLanguageApartFromTheKinds(t *testing.T) {
	if got, want := UnindexedNoticeName("py"), FileNoticeUnindexedPrefix+"6e491c02882ac36e"; got != want {
		t.Errorf("UnindexedNoticeName(py) = %q, want %q", got, want)
	}
	if got, want := UnindexedNoticeName("go"), FileNoticeUnindexedPrefix+"4cd0e21a9a0795a1"; got != want {
		t.Errorf("UnindexedNoticeName(go) = %q, want %q", got, want)
	}
	for _, l := range []string{"py", "go", ""} {
		if name := UnindexedNoticeName(l); !IsUnindexedNoticeFile(name) || IsKindNoticeFile(name) {
			t.Errorf("UnindexedNoticeName(%q) = %q: unindexed %v, kind %v; want only unindexed", l, name,
				IsUnindexedNoticeFile(name), IsKindNoticeFile(name))
		}
		if name := KindNoticeName(l); IsUnindexedNoticeFile(name) {
			t.Errorf("the kind marker %q reads as an unindexed one", name)
		}
	}
	for _, bad := range []string{FileNoticeUnindexedPrefix + "py", FileNoticeUnindexedPrefix + "0123456789ABCDEF",
		FileNoticeUnindexedPrefix + "0123", FileNoticeOtherKinds} {
		if IsUnindexedNoticeFile(bad) {
			t.Errorf("%q reads as an unindexed marker", bad)
		}
	}
	s := kindStore(t)
	name := UnindexedNoticeName("py")
	if !s.TakeNotice("s1", name) || s.TakeNotice("s1", name) {
		t.Fatal("the unindexed marker is not taken exactly once")
	}
	if n, ok := s.kindNotices("s1"); !ok || n != 0 {
		t.Errorf("the session counts %d kind markers (%v); want 0", n, ok)
	}
	s.ReturnNotice("s1", name)
	if !s.TakeNotice("s1", name) {
		t.Error("a returned unindexed marker is not taken again")
	}
}

// TestUnreadNotice_IsADigestOfTheFileApartFromTheOthers: the unread
// configuration's marker is its prefix and the first 16 hex digits of the
// refused file's sha256; it reads as neither a kind marker nor an unindexed
// one, and neither of those reads as it, so it is never counted toward the
// kinds' limit. It is taken once per session and file, and a returned one
// is taken again. Break: share another family's prefix, leave the family
// out of the notice markers (never taken), or put the file in the name.
func TestUnreadNotice_IsADigestOfTheFileApartFromTheOthers(t *testing.T) {
	if got, want := UnreadNoticeName(".rashomon/graph.json"), FileNoticeUnreadPrefix+"6a99901b23723ba6"; got != want {
		t.Errorf("UnreadNoticeName(.rashomon/graph.json) = %q, want %q", got, want)
	}
	if got, want := UnreadNoticeName("go.mod"), FileNoticeUnreadPrefix+"33ef32bf6c23acb9"; got != want {
		t.Errorf("UnreadNoticeName(go.mod) = %q, want %q", got, want)
	}
	for _, f := range []string{"go.mod", ".rashomon/graph.json", ""} {
		if name := UnreadNoticeName(f); !IsUnreadNoticeFile(name) || IsKindNoticeFile(name) || IsUnindexedNoticeFile(name) {
			t.Errorf("UnreadNoticeName(%q) = %q reads as another family's marker, or not as its own", f, name)
		}
		if IsUnreadNoticeFile(KindNoticeName(f)) || IsUnreadNoticeFile(UnindexedNoticeName(f)) {
			t.Errorf("another family's marker for %q reads as an unread one", f)
		}
	}
	for _, bad := range []string{FileNoticeUnreadPrefix + "go.mod", FileNoticeUnreadPrefix + "0123456789ABCDEF",
		FileNoticeUnreadPrefix + "0123", FileNoticeOtherKinds} {
		if IsUnreadNoticeFile(bad) {
			t.Errorf("%q reads as an unread marker", bad)
		}
	}
	s := kindStore(t)
	name := UnreadNoticeName("go.mod")
	if !s.TakeNotice("s1", name) || s.TakeNotice("s1", name) {
		t.Fatal("the unread marker is not taken exactly once")
	}
	if n, ok := s.kindNotices("s1"); !ok || n != 0 {
		t.Errorf("the session counts %d kind markers (%v); want 0", n, ok)
	}
	s.ReturnNotice("s1", name)
	if !s.TakeNotice("s1", name) {
		t.Error("a returned unread marker is not taken again")
	}
}

// TestLastIndexNotice_IsADigestOfTheLanguageApartFromTheOthers: the last
// index's marker is its prefix and the first 16 hex digits of the language's
// sha256; it reads as no kind, unindexed or unread marker, and none of those
// reads as it, so a session that has had the unindexed line for a language
// still has this one, and it is never counted toward the kinds' limit. It
// is taken once per session and language, and a returned one is taken
// again. Break: share the unindexed prefix (one line silences the other),
// leave the family out of the notice markers (never taken), or put the
// language in the name.
func TestLastIndexNotice_IsADigestOfTheLanguageApartFromTheOthers(t *testing.T) {
	if got, want := LastIndexNoticeName("fake"), FileNoticeLastIndexPrefix+"b5d54c39e66671c9"; got != want {
		t.Errorf("LastIndexNoticeName(fake) = %q, want %q", got, want)
	}
	if got, want := LastIndexNoticeName("py"), FileNoticeLastIndexPrefix+"6e491c02882ac36e"; got != want {
		t.Errorf("LastIndexNoticeName(py) = %q, want %q", got, want)
	}
	for _, l := range []string{"fake", "py", ""} {
		name := LastIndexNoticeName(l)
		if !IsLastIndexNoticeFile(name) || IsKindNoticeFile(name) || IsUnindexedNoticeFile(name) || IsUnreadNoticeFile(name) {
			t.Errorf("LastIndexNoticeName(%q) = %q reads as another family's marker, or not as its own", l, name)
		}
		if IsLastIndexNoticeFile(KindNoticeName(l)) || IsLastIndexNoticeFile(UnindexedNoticeName(l)) || IsLastIndexNoticeFile(UnreadNoticeName(l)) {
			t.Errorf("another family's marker for %q reads as a last index one", l)
		}
	}
	for _, bad := range []string{FileNoticeLastIndexPrefix + "fake", FileNoticeLastIndexPrefix + "0123456789ABCDEF",
		FileNoticeLastIndexPrefix + "0123", FileNoticeOtherKinds} {
		if IsLastIndexNoticeFile(bad) {
			t.Errorf("%q reads as a last index marker", bad)
		}
	}
	s := kindStore(t)
	name := LastIndexNoticeName("fake")
	if !s.TakeNotice("s1", UnindexedNoticeName("fake")) {
		t.Fatal("the unindexed marker is not taken")
	}
	if !s.TakeNotice("s1", name) || s.TakeNotice("s1", name) {
		t.Fatal("the last index marker is not taken exactly once beside the language's unindexed one")
	}
	if n, ok := s.kindNotices("s1"); !ok || n != 0 {
		t.Errorf("the session counts %d kind markers (%v); want 0", n, ok)
	}
	s.ReturnNotice("s1", name)
	if !s.TakeNotice("s1", name) {
		t.Error("a returned last index marker is not taken again")
	}
}

// TestOutsideNotice_IsADigestOfTheLanguageApartFromTheOthers: the outside
// marker is its prefix and the first 16 hex digits of the language's
// sha256; it reads as no kind, unindexed, unread or last index marker, and
// none of those reads as it, so a session that has had the last index line
// for a language still has this one, and it is never counted toward the
// kinds' limit. It is taken once per session and language, and a returned
// one is taken again. Break: share the last index prefix (one line
// silences the other), leave the family out of the notice markers (never
// taken), or put the language in the name.
func TestOutsideNotice_IsADigestOfTheLanguageApartFromTheOthers(t *testing.T) {
	if got, want := OutsideNoticeName("fake"), FileNoticeOutsidePrefix+"b5d54c39e66671c9"; got != want {
		t.Errorf("OutsideNoticeName(fake) = %q, want %q", got, want)
	}
	if got, want := OutsideNoticeName("py"), FileNoticeOutsidePrefix+"6e491c02882ac36e"; got != want {
		t.Errorf("OutsideNoticeName(py) = %q, want %q", got, want)
	}
	others := []struct {
		name string
		of   func(string) string
		is   func(string) bool
	}{{"kind", KindNoticeName, IsKindNoticeFile}, {"unindexed", UnindexedNoticeName, IsUnindexedNoticeFile},
		{"unread", UnreadNoticeName, IsUnreadNoticeFile}, {"last index", LastIndexNoticeName, IsLastIndexNoticeFile}}
	for _, l := range []string{"fake", "py", ""} {
		name := OutsideNoticeName(l)
		if !IsOutsideNoticeFile(name) {
			t.Errorf("OutsideNoticeName(%q) = %q does not read as an outside marker", l, name)
		}
		for _, o := range others {
			if o.is(name) {
				t.Errorf("OutsideNoticeName(%q) = %q reads as a %s marker", l, name, o.name)
			}
			if IsOutsideNoticeFile(o.of(l)) {
				t.Errorf("the %s marker for %q reads as an outside one", o.name, l)
			}
		}
	}
	for _, bad := range []string{FileNoticeOutsidePrefix + "fake", FileNoticeOutsidePrefix + "0123456789ABCDEF",
		FileNoticeOutsidePrefix + "0123", FileNoticeOtherKinds} {
		if IsOutsideNoticeFile(bad) {
			t.Errorf("%q reads as an outside marker", bad)
		}
	}
	s := kindStore(t)
	name := OutsideNoticeName("fake")
	if !s.TakeNotice("s1", LastIndexNoticeName("fake")) {
		t.Fatal("the last index marker is not taken")
	}
	if !s.TakeNotice("s1", name) || s.TakeNotice("s1", name) {
		t.Fatal("the outside marker is not taken exactly once beside the language's last index one")
	}
	if n, ok := s.kindNotices("s1"); !ok || n != 0 {
		t.Errorf("the session counts %d kind markers (%v); want 0", n, ok)
	}
	s.ReturnNotice("s1", name)
	if !s.TakeNotice("s1", name) {
		t.Error("a returned outside marker is not taken again")
	}
}
