package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// Rows of card RC-8 (pm ruling 209; rulings 4, 25 and 29 in
// verification-root-causes.md): the report rebuilds the last Stop's line
// from the readings its checkpoint keeps, says so where it cannot, and says
// what reads now where that differs. Each row reads the report's first
// screen only, through identifiers the tree had before RC-8, so the same
// file runs red on the tree before it.

// rc8Stopped is a session under history h whose one turn edits app/core.py
// and passes pytest, ended by a Stop, and the line that Stop printed.
func rc8Stopped(t *testing.T, h vrHistory) (*vrFx, string) {
	t.Helper()
	x := vrArranged(t, h)
	x.edit("s", x.cwd+"/app/core.py")
	x.bash("s", vrHomeCmd, vrPass)
	v, line := x.stop("s")
	x.show("s", v, line)
	return x, line
}

// rc8EditStop rewrites the session's last verify record in place through
// edit, as an older, a newer or a damaged record reads; a run with no such
// record is the arrangement failing.
func rc8EditStop(t *testing.T, x *vrFx, session string, edit func(rec map[string]any)) {
	t.Helper()
	path := filepath.Join(x.st.RunDir(session), store.FileRecords)
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSuffix(body, []byte("\n")), []byte("\n"))
	last := -1
	for i, l := range lines {
		var head struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(l, &head) == nil && head.Type == store.TypeVerify {
			last = i
		}
	}
	if last < 0 {
		t.Fatalf("arrangement: no verify record in %s", path)
	}
	dec := json.NewDecoder(bytes.NewReader(lines[last]))
	dec.UseNumber()
	var rec map[string]any
	if err := dec.Decode(&rec); err != nil {
		t.Fatal(err)
	}
	edit(rec)
	out, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	lines[last] = out
	if err := os.WriteFile(path, append(bytes.Join(lines, []byte("\n")), '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

// rc8Stop is the record's stop object, made where the record has none, so a
// row that edits it also runs on a tree that writes none.
func rc8Stop(rec map[string]any) map[string]any {
	stop, _ := rec["stop"].(map[string]any)
	if stop == nil {
		stop = map[string]any{}
		rec["stop"] = stop
	}
	return stop
}

// rc8NotRebuilt fails the row unless the overview says the Stop's line
// cannot be rebuilt, heads the box NOT VERIFIED, and gives the item's next
// step; and never heads it green, which rests on gates read now.
func rc8NotRebuilt(t *testing.T, ov string) {
	t.Helper()
	flat := vrFlat(ov)
	for _, want := range []string{
		"TASK COMPLETION NOT VERIFIED",
		"this build cannot rebuild the line that Stop printed. Read now, not at the Stop: ",
		"The last Stop's line cannot be rebuilt",
		"Run the project's tests or build on the current code yourself.",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("the overview does not say %q; overview:\n%s", want, ov)
		}
	}
	if strings.Contains(flat, "GATES GREEN AFTER THE LAST EDIT") {
		t.Errorf("the overview heads green beside a line it cannot rebuild; overview:\n%s", ov)
	}
}

// TestRC8_ReportQuotesTheStopAndWhatReadsNow is T26 with both halves
// required: after the edited file changes, the sentence after "At the last
// Stop" is still the one the Stop printed, and the line read now follows,
// said to be read now; before the change the two agree and no read-now line
// prints. Under both histories.
func TestRC8_ReportQuotesTheStopAndWhatReadsNow(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x, line := rc8Stopped(t, h)
		ov := x.overview("s")
		if s := vrStopSentence(t, ov); !strings.Contains(vrFlat(line), s) {
			t.Errorf("history %q: on the unchanged tree the report quotes %q, which the Stop did not print; Stop line:\n%s", h, s, line)
		}
		if strings.Contains(vrFlat(ov), "Read now, not at the Stop") {
			t.Errorf("history %q: on the unchanged tree a read-now line prints; overview:\n%s", h, ov)
		}
		x.file("app/core.py", "def add(a, b):\n    return a - b\n")
		ov = x.overview("s")
		if s := vrStopSentence(t, ov); !strings.Contains(vrFlat(line), s) {
			t.Errorf("history %q: after the change the report quotes %q, which the Stop did not print; Stop line:\n%s", h, s, line)
		}
		if !strings.Contains(vrFlat(ov), "Read now, not at the Stop: ") {
			t.Errorf("history %q: after the change no read-now line prints; overview:\n%s", h, ov)
		}
	})
}

// TestRC8_OlderRecordSaysItIsReadNow: a Stop recorded before the readings
// were kept (no stop object) is read now, as before, and the line says so
// in place of "At the last Stop".
func TestRC8_OlderRecordSaysItIsReadNow(t *testing.T) {
	x, _ := rc8Stopped(t, vrNone)
	rc8EditStop(t, x, "s", func(rec map[string]any) { delete(rec, "stop") })
	ov := x.overview("s")
	flat := vrFlat(ov)
	older := regexp.MustCompile(`The last Stop \(call [0-9]+\), read now, not at the Stop \(the record keeps no readings for that Stop\): .+?\. Gates: `)
	if !older.MatchString(flat) {
		t.Errorf("an older record's line is not said to be read now; overview:\n%s", ov)
	}
	if strings.Contains(flat, "At the last Stop (call") || rc8Printed.MatchString(flat) {
		t.Errorf("an older record's line read now is quoted as the Stop's; overview:\n%s", ov)
	}
}

// rc8Printed is the activity row's quote of a line as the words a Stop
// printed, which only a line rebuilt by this build's own versions, with no
// clause standing for names, may carry (ruling 214 3(a)).
var rc8Printed = regexp.MustCompile(`The last Stop \(call [0-9]+\) printed: `)

// TestRC8_NewerBuildSaysSo: a Stop a build with an older verify version
// recorded is rebuilt by this one's rules, and the line says so.
func TestRC8_NewerBuildSaysSo(t *testing.T) {
	x, line := rc8Stopped(t, vrNone)
	// Control: this build's own record is quoted as printed, so the check
	// below that a newer rebuild is not has a row to read.
	if before := x.overview("s"); !rc8Printed.MatchString(vrFlat(before)) {
		t.Fatalf("control: the Stop's own line is not quoted as printed; overview:\n%s", before)
	}
	rc8EditStop(t, x, "s", func(rec map[string]any) { rec["verify_version"] = 1 })
	ov := x.overview("s")
	newer := regexp.MustCompile(`At the last Stop \(call [0-9]+\): (.*?) \(rebuilt by a newer rashomon\)\. Gates: `)
	m := newer.FindStringSubmatch(vrFlat(ov))
	if m == nil {
		t.Fatalf("a Stop of an older verify version is not marked rebuilt by a newer rashomon; overview:\n%s", ov)
	}
	if !strings.Contains(vrFlat(line), m[1]) {
		t.Errorf("the rebuilt line %q is not the Stop's; Stop line:\n%s", m[1], line)
	}
	if rc8Printed.MatchString(vrFlat(ov)) {
		t.Errorf("a line a newer rashomon rebuilt is quoted as printed; overview:\n%s", ov)
	}
}

// TestRC8_RecordOfANewerBuildIsNotRebuilt: a Stop a newer verify version
// recorded holds rules this build does not, so its line is not rebuilt.
func TestRC8_RecordOfANewerBuildIsNotRebuilt(t *testing.T) {
	x, _ := rc8Stopped(t, vrNone)
	rc8EditStop(t, x, "s", func(rec map[string]any) { rec["verify_version"] = 1 << 20 })
	rc8NotRebuilt(t, x.overview("s"))
}

// TestRC8_EditedRowIsNotRebuilt: a stored row the rebuild does not reach
// (here, edited) is not quoted as the Stop's.
func TestRC8_EditedRowIsNotRebuilt(t *testing.T) {
	x, _ := rc8Stopped(t, vrNone)
	rc8EditStop(t, x, "s", func(rec map[string]any) { rc8Stop(rec)["row"] = "red" })
	rc8NotRebuilt(t, x.overview("s"))
}

// TestRC8_CommandChangedAfterTheStopIsNotRebuilt: a Makefile with a test
// target written after the Stop makes the command read from the project
// make test, not the pytest that Stop judged, so its line is not rebuilt.
func TestRC8_CommandChangedAfterTheStopIsNotRebuilt(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x, _ := rc8Stopped(t, h)
		x.file("Makefile", "test:\n\tpytest\n")
		rc8NotRebuilt(t, x.overview("s"))
	})
}
