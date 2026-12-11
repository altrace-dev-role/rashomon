package store

import (
	"os"
	"path/filepath"
	"testing"
)

// TestHeldNotices_CountsTheHeldMarkersOfOneSessionAndNothingElse: the count
// the report's Lessons row says (item 4, ruling 238 item 6) is the held
// markers in the session's own run directory: one per form, repository and
// row id, taken by TakeNotice as the prompt step takes them, and no other
// file. Break: count every notice marker, match the prefix without the 16
// lower-case hex digits, read another session's directory, or leave a
// returned marker in the count.
func TestHeldNotices_CountsTheHeldMarkersOfOneSessionAndNothingElse(t *testing.T) {
	s := kindStore(t)
	if n, ok := s.HeldNotices("s1"); !ok || n != 0 {
		t.Fatalf("a run directory with no marker = %d (read %v), want 0, read", n, ok)
	}
	held := []string{
		HeldNoticeName("held", "/repo", "a"),
		HeldNoticeName("changed", "/repo", "a"), // the same row in the other form
		HeldNoticeName("held", "/repo", "b"),
	}
	for _, name := range held {
		if !s.TakeNotice("s1", name) {
			t.Fatalf("TakeNotice(%q) = false: the marker the reader counts was not created", name)
		}
	}
	// Files that sit in the same directory and are not held markers: a digest
	// one digit short, one digit long, upper-case hex, the write marker, a
	// kind marker and a plain file. TakeNotice refuses the first three, so
	// they are planted as files.
	for _, name := range []string{
		FileNoticeHeldPrefix + "0123456789abcde",
		FileNoticeHeldPrefix + "0123456789abcdef0",
		FileNoticeHeldPrefix + "0123456789ABCDEF",
		"steer.ndjson",
	} {
		if err := os.WriteFile(filepath.Join(s.RunDir("s1"), name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !s.TakeNotice("s1", FileNoticeKnowWrote) {
		t.Fatal("the write marker was not created")
	}
	if got := s.TakeKindNotice("s1", ".go"); got == "" {
		t.Fatal("the kind marker was not created")
	}
	if n, ok := s.HeldNotices("s1"); !ok || n != 3 {
		t.Errorf("held markers = %d (read %v), want 3: the other files are not held markers", n, ok)
	}

	// Another session's markers are its own.
	if err := os.MkdirAll(s.RunDir("s2"), 0o700); err != nil {
		t.Fatal(err)
	}
	if !s.TakeNotice("s2", HeldNoticeName("held", "/repo", "c")) {
		t.Fatal("the second session's marker was not created")
	}
	if n, _ := s.HeldNotices("s1"); n != 3 {
		t.Errorf("session s1 reads %d after s2 held a row, want 3", n)
	}
	if n, ok := s.HeldNotices("s2"); !ok || n != 1 {
		t.Errorf("session s2 reads %d (read %v), want 1", n, ok)
	}

	// A marker given back is no longer held.
	s.ReturnNotice("s1", held[0])
	if n, _ := s.HeldNotices("s1"); n != 2 {
		t.Errorf("held markers after one was returned = %d, want 2", n)
	}
}

// TestHeldNotices_AnUnreadableSessionIsNotASessionThatHeldNothing: a session
// whose run directory is missing, and a store that was never opened, report
// false and 0, so the caller can say nothing where it could not read, as it
// does for 0. The zero Store is refused as NoticeTaken refuses it: its
// RunDir is relative, so an unguarded read would count the markers of a
// directory the process happened to run in. Break: drop the opened check, or
// report true for a directory that could not be read.
func TestHeldNotices_AnUnreadableSessionIsNotASessionThatHeldNothing(t *testing.T) {
	s := kindStore(t)
	if n, ok := s.HeldNotices("no-such-session"); ok || n != 0 {
		t.Errorf("a session with no run directory = %d, %v; want 0, false", n, ok)
	}
	if n, ok := (&Store{}).HeldNotices("s1"); ok || n != 0 {
		t.Errorf("the zero Store = %d, %v; want 0, false", n, ok)
	}
	var none *Store
	if n, ok := none.HeldNotices("s1"); ok || n != 0 {
		t.Errorf("a nil Store = %d, %v; want 0, false", n, ok)
	}
	// The zero Store's relative RunDir must not be read: plant a marker where
	// it would look, and run from there.
	dir := t.TempDir()
	t.Chdir(dir)
	rel := (&Store{}).RunDir("s1")
	if filepath.IsAbs(rel) {
		t.Fatalf("the zero Store's RunDir = %q, want a relative path: the premise of this check", rel)
	}
	if err := os.MkdirAll(rel, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rel, HeldNoticeName("held", "/repo", "a")), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if n, ok := (&Store{}).HeldNotices("s1"); ok || n != 0 {
		t.Errorf("the zero Store beside a relative runs/s1 = %d, %v; want 0, false", n, ok)
	}
}
