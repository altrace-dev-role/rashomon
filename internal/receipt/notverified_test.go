package receipt

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// S7 (commit 2b, ruling 88): the last-session line counts the repositories
// the record does not show verified, by verify.NotVerifiedOf over the keys
// the head decode keeps, after the gates' count and before integrity. Each
// want is written by hand from the ruling's words.

// s7Line is a step-1 checkpoint line of project /p: gates as the array's
// body, the written field's body, its cut and its marker ("null" for none).
func s7Line(green bool, gates, written string, omitted int, marker string, unresolved int) string {
	return s7LineCut(green, gates, 0, written, omitted, marker, unresolved)
}

// s7LineCut is s7Line for a checkpoint whose gate cut took gatesOmitted rows
// (gates_omitted).
func s7LineCut(green bool, gates string, gatesOmitted int, written string, omitted int, marker string, unresolved int) string {
	entries := make([]string, unresolved)
	for i := range entries {
		entries[i] = `{"kind":"x"}`
	}
	return fmt.Sprintf(`{"type":"verify","schema_version":%d,"recorded_at_unix_ms":%d,"session_id":"s","project_root":"/p",`+
		`"point_seq":9,"spec_digest":null,"spec_trust":null,"record_green":%t,"gates":[%s],"gates_omitted":%d,`+
		`"integrity":{"unresolved":[%s]},"integrity_omitted":0,"written":%s,"written_omitted":%d,"written_unknown":%s}`,
		store.EventSchemaVersion, time.Date(2026, 10, 29, 16, 20, 0, 0, time.UTC).UnixMilli(), green, gates, gatesOmitted,
		strings.Join(entries, ","), written, omitted, marker)
}

// s7Gate is a stored row with its reason, last run and last write (0 for
// none) and its root ("" for the checkpoint's own).
func s7Gate(name string, required bool, state, reason string, run, wrote int64, root string) string {
	s := fmt.Sprintf(`{"gate":%q,"required":%t,"state":%q,"reason":%q`, name, required, state, reason)
	if run > 0 {
		s += fmt.Sprintf(`,"last_run_seq":%d`, run)
	}
	if wrote > 0 {
		s += fmt.Sprintf(`,"last_write_seq":%d,"writes_since_green":1`, wrote)
	}
	if root != "" {
		s += fmt.Sprintf(`,"project_root":%q`, root)
	}
	return s + "}"
}

// s7Pointer is the plugin's pointer, the shorter of the two.
const s7Pointer = "/rashomon:report last"

func TestS7_TheLastSessionLineCountsTheRepositoriesNotVerified(t *testing.T) {
	goGreen := s7Gate("go test", true, "green", "ok", 8, 3, "")
	cases := []struct {
		name, line, want string
	}{
		{"one entry", s7Line(false, goGreen, `[{"root":"/q","last_write_seq":4,"edited":true}]`, 0, "null", 0),
			"1 repository not verified"},
		{"two entries", s7Line(false, goGreen,
			`[{"root":"/q","last_write_seq":4,"edited":true},{"root":"/r","last_write_seq":5,"edited":false}]`, 0, "null", 0),
			"2 repositories not verified"},
		{"an entry and a cut", s7Line(false, goGreen, `[{"root":"/q","last_write_seq":4,"edited":true}]`, 2, "null", 0),
			"3 repositories not verified"},
		{"a marker that holds the flag: a floor", s7Line(false, goGreen, `[]`, 0, `"no_project"`, 0),
			"at least 1 repository not verified"},
		{"an entry beside the oversize marker", s7Line(false, goGreen, `[{"root":"/q","last_write_seq":4,"edited":true}]`, 0, `"oversize"`, 0),
			"at least 1 repository not verified"},
		// The gates' cut takes every green row first, so the count is a floor
		// only where it left none (ruling 232 item 4(c)).
		{"the gates cut past every green row: a floor", s7LineCut(false, ``, 2, `[{"root":"/q","last_write_seq":4,"edited":true}]`, 0, "null", 0),
			"at least 1 repository not verified"},
		{"the gates cut with a green row kept: the count is whole", s7LineCut(false, goGreen, 3, `[{"root":"/q","last_write_seq":4,"edited":true}]`, 0, "null", 0),
			"1 repository not verified"},
		{"a failed run nobody owes, at home and in another repository",
			s7Line(false, goGreen+","+s7Gate("mypy", false, "red", "failed_exit", 9, 0, "")+","+
				s7Gate("ruff", false, "red", "failed_exit", 10, 0, "/q"), `[]`, 0, "null", 0),
			"2 repositories not verified"},
		{"the gates' count comes first", s7Line(false, s7Gate("go test", true, "stale", "writes_after_green", 3, 7, ""),
			`[{"root":"/q","last_write_seq":4,"edited":true}]`, 0, "null", 0),
			"1 check not green"},
		{"before integrity", s7Line(false, goGreen, `[{"root":"/q","last_write_seq":4,"edited":true}]`, 0, "null", 1),
			"1 repository not verified"},
		{"no_consent adds nothing", s7Line(false, goGreen, `[]`, 0, `"no_consent"`, 0), "not green"},
		{"a green record", s7Line(true, goGreen, `[]`, 0, "null", 0), "record green"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, ok := Decode([]byte(c.line))
			if !ok {
				t.Fatalf("the line does not decode: %s", c.line)
			}
			if got := reason(p); got != c.want {
				t.Errorf("reason %q, want %q", got, c.want)
			}
			// The line keeps the reason where it fits 80 columns with its
			// indent, and otherwise drops it and keeps the pointer.
			line := PreviousLine(p, Scan{Found: true}, s7Pointer)
			full := "last session: 10-29 16:20, " + c.want + "; " + s7Pointer
			switch fits := utf8.RuneCountInString("  "+full) <= 80; {
			case fits && line != full:
				t.Errorf("line %q, want %q", line, full)
			case !fits && line != "last session: 10-29 16:20; "+s7Pointer:
				t.Errorf("a reason past 80 columns is dropped: %q", line)
			}
			// The line counts what the box names: the same predicate over
			// the whole record, decoded as verify's own type.
			var cp verify.Checkpoint
			if err := json.Unmarshal([]byte(c.line), &cp); err != nil {
				t.Fatal(err)
			}
			if n, least := verify.NotVerifiedOf(&cp).Count(); n != p.NotVerified || least != p.NotVerifiedAtLeast {
				t.Errorf("the head decode counts %d (at least %v); the whole record counts %d (at least %v)",
					p.NotVerified, p.NotVerifiedAtLeast, n, least)
			}
		})
	}
}

// TestS7_TheFloorFormDoesNotFitTheLine measures, for the pm (ruling 88's
// words), that "at least N repositories not verified" never fits 80 columns
// beside the plugin's pointer, so the line drops it, while the counted forms
// up to 9 fit.
func TestS7_TheFloorFormDoesNotFitTheLine(t *testing.T) {
	width := func(r string) int {
		return utf8.RuneCountInString("  last session: 10-29 16:20, " + r + "; " + s7Pointer)
	}
	for _, c := range []struct {
		r    string
		fits bool
	}{
		{"1 repository not verified", true},
		{"9 repositories not verified", true},
		{"at least 1 repository not verified", false},
	} {
		if got := width(c.r) <= 80; got != c.fits {
			t.Errorf("%q: %d columns, fits %v, want %v", c.r, width(c.r), got, c.fits)
		}
	}
}

// TestS7_ARecordBeforeStep1SaysNothingNew: no written key, so a failed run
// nobody owes reads as before, and the count is 0.
func TestS7_ARecordBeforeStep1SaysNothingNew(t *testing.T) {
	line := ckpt{project: "/p", session: "s", ms: 1, seq: 9, unresolved: 1,
		gates: gate("go", false, "red") + "," + gate("npm", true, "green")}.line()
	p, ok := Decode([]byte(line))
	if !ok || p.NotVerified != 0 || p.NotVerifiedAtLeast {
		t.Fatalf("decode %v, not verified %d at least %v; want 0 and false", ok, p.NotVerified, p.NotVerifiedAtLeast)
	}
	if got := PreviousLine(p, Scan{Found: true}, "/rashomon:report last"); !strings.Contains(got, ", integrity unresolved;") {
		t.Errorf("%q: a record before step 1 should read as before", got)
	}
}
