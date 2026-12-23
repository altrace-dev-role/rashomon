package learn

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// realSession is a session id of the form a session has, and realStamp a
// time in milliseconds of the size the clock gives: the two things the rows
// of the tests before this one never held (their stamps are 9 and i).
const (
	realSession       = "396e9977-2d46-4670-93e1-5ceab30ef6a1"
	realStamp   int64 = 1_766_400_000_000
)

// hexSecret is forty hex digits, which the secret check always refuses.
var hexSecret = strings.Repeat("0123456789abcdef", 3)[:40]

// TestROW8_ALabelRowIsCheckedWordByWord: a label row is checked for the
// shape of a secret word by word, not as the line it is written as. A line
// of JSON has no space in it, so the check read the whole row as one word,
// and a stamp in milliseconds beside the name of the next field scored as a
// random run: one row in three was refused for its stamp alone, though no
// word of it was secret-shaped. Forty rows with stamps of the clock's size
// are all kept, a row whose session id or basis is secret-shaped is still
// refused, and neither the file nor the error holds that word.
func TestROW8_ALabelRowIsCheckedWordByWord(t *testing.T) {
	root := t.TempDir()
	l := open(t, root, t0)
	importText(t, l, twoLessons)
	if err := l.Approve("npm-ci", t1); err != nil {
		t.Fatal(err)
	}
	for i := range 40 {
		at := realStamp + int64(i)*7_919_333
		row := Label{LessonID: "npm-ci", SessionID: realSession, AtUnixMS: at, Label: steer.LabelUnresolved, Basis: "the lines named no path"}
		if err := l.AppendLabel(row); err != nil {
			t.Fatalf("row %d, stamp %d, was refused: %v", i, at, err)
		}
	}
	for name, row := range map[string]Label{
		"session": {LessonID: "npm-ci", SessionID: hexSecret, AtUnixMS: 9, Label: steer.LabelUnresolved},
		"basis":   {LessonID: "npm-ci", SessionID: "s", AtUnixMS: 9, Label: steer.LabelUnresolved, Basis: "the token " + hexSecret + " was read"},
	} {
		err := l.AppendLabel(row)
		if !errors.Is(err, slot.ErrSecretShaped) {
			t.Errorf("a row with a secret-shaped %s: %v, want slot.ErrSecretShaped", name, err)
		}
		if err != nil && strings.Contains(err.Error(), hexSecret) {
			t.Errorf("the refusal of a secret-shaped %s holds it: %v", name, err)
		}
	}
	b, err := os.ReadFile(filepath.Join(l.dir, FileLabels))
	if err != nil || bytes.Contains(b, []byte(hexSecret)) {
		t.Errorf("labels.ndjson holds the secret-shaped word (read error %v)", err)
	}
	l = open(t, root, t1)
	if tl := l.Tally("npm-ci"); l.Quarantined || tl != (Tally{Fires: 40, Unresolved: 40}) {
		t.Errorf("reopened: quarantined %v, tally %+v; want 40 unresolved fires", l.Quarantined, tl)
	}
}
