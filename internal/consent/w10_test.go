package consent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/disclose"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// ledger writes recs as root's consent.json, as appends would have.
func ledger(t *testing.T, root string, recs ...Record) {
	t.Helper()
	var b bytes.Buffer
	for _, r := range recs {
		line, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(append(line, '\n'))
	}
	if err := os.WriteFile(Path(root), b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestW10_AppendsAtTheCapLoseNone (W10 L1): of several appends to a file at its
// cap each compacts it or adds to what another compacted, and every one that
// said it was written is on file. Break: append without the lock.
func TestW10_AppendsAtTheCapLoseNone(t *testing.T) {
	for round := range 5 {
		root := t.TempDir()
		one := record(ViaFirstRunNotice, 1, 0, RecordScopeV4)
		line, err := json.Marshal(one)
		if err != nil {
			t.Fatal(err)
		}
		ledger(t, root, slices.Repeat([]Record{one}, CapBytes/(len(line)+1))...) // the next goes past it
		const writers = 8
		var wg sync.WaitGroup
		errs := make([]error, writers)
		for i := range writers {
			wg.Go(func() { errs[i] = Append(root, record(ViaConsentYes, 100+i, 0, RecordScopeV5)) })
		}
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			t.Fatal(err)
		}
		recs, err := Read(root)
		if err != nil {
			t.Fatal(err)
		}
		on := map[int]bool{}
		for _, r := range recs {
			on[r.ScopeVersion] = true
		}
		for i := range writers {
			if !on[100+i] {
				t.Errorf("round %d: the record of writer %d is gone", round, i)
			}
		}
		wantMirror(t, root, "after the appends")
	}
}

// TestW10_AppendWaitsForTheLockAndWritesNothingWithoutIt: while a verb holds
// the lock an append does not touch the file or its markers, and says why.
func TestW10_AppendWaitsForTheLockAndWritesNothingWithoutIt(t *testing.T) {
	root := t.TempDir()
	mustAppend(t, root, record(ViaConsentYes, 1, 0, RecordScopeV5))
	before, err := os.ReadFile(Path(root))
	if err != nil {
		t.Fatal(err)
	}
	release, err := store.LockSettings(root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := Append(root, record(ViaConsentYes, 2, 0, RecordScopeV5)); !errors.Is(err, store.ErrLockTimeout) {
		t.Errorf("Append under a held lock = %v, want ErrLockTimeout", err)
	}
	if after, err := os.ReadFile(Path(root)); err != nil || !bytes.Equal(after, before) {
		t.Errorf("consent.json changed without the lock (%v)", err)
	}
	wantMirror(t, root, "after an append that got no lock")
}

// TestW10_AFileOverTheReadersBoundIsNoConsent (W10 L2): a withdrawal past the
// bound was not read, and the grant before it was taken for the person's last
// word. Such a file is refused whole at every reader, and an append does not
// compact it away. Break: read its first bytes alone.
func TestW10_AFileOverTheReadersBoundIsNoConsent(t *testing.T) {
	root := t.TempDir()
	line := func(on bool) []byte {
		b, err := json.Marshal(unitRecord("bodies", on, 1))
		if err != nil {
			t.Fatal(err)
		}
		return append(b, '\n')
	}
	install, err := json.Marshal(record(ViaConsentYes, disclose.ScopeVersion, 9, RecordScopeV5))
	if err != nil {
		t.Fatal(err)
	}
	head := append(append(install, '\n'), line(true)...)
	off := line(false)
	pad := func(n int) []byte { return append(bytes.Repeat([]byte{' '}, n-1), '\n') }
	for _, over := range []int{0, 1} {
		data := bytes.Join([][]byte{head, pad(maxReadBytes - len(head) - len(off) + over), off}, nil)
		if err := os.WriteFile(Path(root), data, 0o600); err != nil {
			t.Fatal(err)
		}
		on, err := Has(root, "bodies")
		if on || (err != nil) != (over > 0) || over > 0 && !errors.Is(err, regfile.ErrOverCap) {
			t.Errorf("%d bytes past the bound: bodies granted %v, %v", over, on, err)
		}
		if over == 0 {
			continue
		}
		current, _ := Current(root)
		covered, _ := ScopeCovered(root)
		content, _ := SessionContent(root)
		scope, _ := RecordScope(root)
		if current || covered || content || scope != RecordScopeV4 {
			t.Errorf("read as consent: steer %v, scope %v, content %v, record scope %s", current, covered, content, scope)
		}
		if err := Append(root, record(ViaConsentYes, 1, 0, RecordScopeV5)); !errors.Is(err, regfile.ErrOverCap) {
			t.Errorf("Append = %v, want the file refused", err)
		}
		if after, err := os.ReadFile(Path(root)); err != nil || !bytes.Equal(after, data) {
			t.Errorf("an append rewrote a file it could not read (%v)", err)
		}
	}
}

// TestW10_AScreenHoldsNoCharacterATerminalObeys (W10 L3): a path, or the
// version on a record, with an escape, a carriage return or a mark that turns
// the text around is no screen at all, in either length. A name in any script
// prints. Break: drop the check in line, or look for control characters alone.
func TestW10_AScreenHoldsNoCharacterATerminalObeys(t *testing.T) {
	inv, err := disclose.Default()
	if err != nil {
		t.Fatal(err)
	}
	screens := map[string]func(disclose.Inventory, ScreenInput) ([]byte, error){"full": Screen, "short": Short}
	for name, show := range screens {
		for _, c := range []struct {
			text string
			ok   bool
		}{
			{"plain", true}, {"/Users/жанна/プロジェクト/e\u0301t\u00e9", true},
			{"\x1b[2J", false}, {"a\x07", false}, {"a\u009bb", false}, {"a\u202eb", false}, {"a\x7f", false}, {"a\xffb", true}, // prints as the mark of a byte that is no text
		} {
			prior := record(ViaConsentYes, disclose.ScopeVersion-1, 0, RecordScopeV5)
			prior.BinaryVersion = c.text
			atRoot, atPrior := testInput(), testInput()
			atRoot.StoreRoot = c.text
			atPrior.Prior = &prior
			for at, in := range map[string]ScreenInput{"the store root": atRoot, "the prior version": atPrior} {
				b, err := show(inv, in)
				if (err == nil) != c.ok || err != nil && (b != nil || strings.Contains(err.Error(), c.text)) {
					t.Errorf("%s screen, %q as %s: %d bytes, %v", name, c.text, at, len(b), err)
				}
			}
		}
	}
	if q := fmt.Sprintf(QuestionWorkTree, "/a\x1b[2J", "/b\u202e"); strings.ContainsAny(q, "\x1b\u202e") {
		t.Errorf("the question holds the characters themselves: %q", q)
	}
}

// FuzzCompactionKeepsAnswers: whatever records are on file, compaction moves no
// reader's answer: the record scope, the steer disclosure, each unit, whether
// session content is kept, and the notice status names. script gives each record
// its via, its scope, its disclosure and what else it says, a byte each.
func FuzzCompactionKeepsAnswers(f *testing.F) {
	f.Add([]byte{0, 1, 3, 0, 3, 2, 0, 1, 3, 2, 0, 2})
	f.Add([]byte{5, 0, 0, 3, 6, 0, 0, 11, 5, 0, 0, 19, 0, 9, 9, 1})
	f.Add([]byte{2, 5, 1, 1, 4, 7, 0, 0, 4, 7, 2, 2, 4, 6, 0, 1})
	f.Add([]byte{0, 1, 5, 0, 0, 1, 0, 0}) // a newer record of the same kind that discloses less
	f.Add([]byte{0, 1, 0, 2, 0, 1, 3, 0}) // and one that names no record scope
	f.Add([]byte{})
	root := f.TempDir() // one for them all: each case writes the file anew
	f.Fuzz(func(t *testing.T, script []byte) {
		if len(script) > 256 {
			return
		}
		scopes := []string{"", RecordScopeV4, RecordScopeV5}
		var recs []Record
		for ; len(script) >= 4; script = script[4:] {
			r := Record{V: RecordVersion, Via: Vias[int(script[0])%len(Vias)], At: int64(len(recs))}
			if say := int(script[3]); say%4 == 3 {
				r.Unit, r.UnitOn = Units[say/8%len(Units)], say/4%2 == 0
			} else {
				r.ScopeVersion, r.SteerDisclosure, r.RecordScope = disclose.ScopeVersion+2-int(script[1])%8, int(script[2])%6-1, scopes[say%4]
			}
			recs = append(recs, r)
		}
		type answers struct {
			scope      string
			disclosure int
			units      [5]bool
			content    bool
			covered    bool
			notice     Record
			noticed    bool
		}
		read := func(recs []Record) (a answers) {
			ledger(t, root, recs...)
			var errs [4]error
			a.scope, errs[0] = RecordScope(root)
			a.disclosure, errs[1] = SteerDisclosure(root)
			a.content, errs[2] = SessionContent(root)
			for i, u := range append([]string{UnitRecord}, Units...) {
				on, err := Has(root, u)
				a.units[i], errs[3] = on, errors.Join(errs[3], err)
			}
			if err := errors.Join(errs[:]...); err != nil {
				t.Fatal(err)
			}
			a.covered = ScopeCoveredBy(recs)
			a.notice, a.noticed = ScopeNotice(recs)
			return a
		}
		kept := keepForCompaction(recs)
		if before, after := read(recs), read(kept); before != after {
			t.Fatalf("compaction of %+v\nkept %+v\nand moved the answers from %+v\nto %+v", recs, kept, before, after)
		}
	})
}
