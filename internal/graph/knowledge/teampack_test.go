package knowledge

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

var packNow = time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)

const packTarget = "g:" + rid + "#file:cmd/rashomon/graph.go"

// packBody is a pack as the producer digests it, written out by hand and not
// through teamPack, so a member out of order there, or an encoder that leaves
// < and & as they are, does not agree with itself here. Its row is approved
// for the 90 days that end at expires, where that is a time.
func packBody(expires string) string {
	from := "2026-12-01T12:00:00Z"
	if end, err := time.Parse(time.RFC3339, expires); err == nil {
		from = end.Add(-MaxPackTTL).Format(time.RFC3339)
	}
	return `{"schema":1,"repo":"github.com/x/y","tier":"repository","expires_at":"` + expires + `","digest":"","rows":[` +
		`{"schema":1,"id":"altrace-no-print-0a1b2c3d","kind":"lesson","title":"Keep the list",` +
		`"clause":"Use a \u003c b \u0026\u0026 c, not a \u003e b.","text":"Read it first.",` +
		`"source":{"file":"pr-7","row":"` + strings.Repeat("0a1b", 10) + `","digest":"` + strings.Repeat("ab", 32) + `"},` +
		`"applies_to":["` + packTarget + `"],"scope":{"paths":[],"languages":[]},"status":"approved",` +
		`"supersedes":[],"contradicts":[],"evidence":["approved by octocat at 2026-12-01T12:00:00Z"],"tier":"DECLARED",` +
		`"tally":{"k":0,"n":0},"valid_from":"` + from + `","invalid_at":"` + expires + `",` +
		`"steps":[],"invariants":[],"predicates":[]}],"artifacts":[]}`
}

// sealPack writes body's digest into it and indents it, as the producer's
// file is.
func sealPack(t *testing.T, body string) []byte {
	t.Helper()
	sealed := strings.Replace(body, `"digest":"","rows"`, fmt.Sprintf(`"digest":"sha256:%x","rows"`, sha256.Sum256([]byte(body))), 1)
	if sealed == body {
		t.Fatal("the pack's digest was not written")
	}
	var b bytes.Buffer
	if err := json.Indent(&b, []byte(sealed), "", "  "); err != nil {
		t.Fatal(err)
	}
	b.WriteByte('\n')
	return b.Bytes()
}

func at(d time.Duration) string { return packNow.Add(d).Format(time.RFC3339) }

// TestTeamPack_ReadsTheProducersBytes (PF-HD7): a pack in the producer's
// encoding is read, indented or not, with its text unescaped.
func TestTeamPack_ReadsTheProducersBytes(t *testing.T) {
	b := sealPack(t, packBody(at(24*time.Hour)))
	var compact bytes.Buffer
	if err := json.Compact(&compact, b); err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"indented": b, "compact": compact.Bytes()} {
		if !IsTeamPack(b) {
			t.Errorf("%s: not taken for a pack", name)
		}
		rows, err := ParseTeamPack(b, packNow)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(rows) != 1 || rows[0].ID != "altrace-no-print-0a1b2c3d" || rows[0].Clause != "Use a < b && c, not a > b." {
			t.Errorf("%s: rows %+v", name, rows)
		}
	}
	for _, other := range []string{truthTableText, `{"schema":"lessons/1","digest":"x","rows":[]}`, `{"schema":1,"rows":[]}`} {
		if IsTeamPack([]byte(other)) {
			t.Errorf("taken for a pack: %s", other)
		}
	}
}

// TestTeamPack_Expiry (PF-HD7): a pack is good to the second it names and no
// later, and for 90 days and five minutes ahead.
func TestTeamPack_Expiry(t *testing.T) {
	const day = 24 * time.Hour
	for name, c := range map[string]struct{ expires, refusal string }{
		"now":              {at(0), ""},
		"a second ago":     {at(-time.Second), "expired"},
		"90 days":          {at(90 * day), ""},
		"90 days and 2m":   {at(90*day + 2*time.Minute), ""},
		"90 days and 6m":   {at(90*day + 6*time.Minute), "more than 90 days"},
		"no time":          {"soon", "not an RFC 3339 time"},
		"a date, no clock": {"2027-01-01", "not an RFC 3339 time"},
	} {
		_, err := ParseTeamPack(sealPack(t, packBody(c.expires)), packNow)
		refused(t, name, err, c.refusal)
	}
	none := strings.Replace(packBody("X"), `"expires_at":"X",`, "", 1)
	_, err := ParseTeamPack(sealPack(t, none), packNow)
	refused(t, "no expires_at", err, "names no expires_at")
}

// TestTeamPack_ExpiryIsItsRows (PF-HD7): a pack sealed again with an
// expires_at its rows do not have is refused, whichever way the two differ, and
// so is a row whose approval is unbounded, runs backwards or lasts more than
// 90 days. The earliest row is the pack's end, in any zone. Break: judge the
// pack by its expires_at alone, and an ended approval is imported.
func TestTeamPack_ExpiryIsItsRows(t *testing.T) {
	const day = 24 * time.Hour
	row := func(id, from, end string) string {
		return strings.NewReplacer("0a1b2c3d", id, "FROM", from, "END", end).Replace(
			`{"schema":1,"id":"altrace-no-print-0a1b2c3d","kind":"lesson","title":"Keep the list","clause":"Read it.","text":"",` +
				`"source":{"file":"pr-7","row":"","digest":""},"applies_to":[],"scope":{"paths":[],"languages":[]},"status":"approved",` +
				`"supersedes":[],"contradicts":[],"evidence":[],"tier":"DECLARED","tally":{"k":0,"n":0},"valid_from":"FROM","invalid_at":"END",` +
				`"steps":[],"invariants":[],"predicates":[]}`)
	}
	zoned := packNow.Add(5 * day).In(time.FixedZone("", 2*60*60)).Format(time.RFC3339)
	for name, c := range map[string]struct {
		expires string
		rows    []string
		refusal string
	}{
		"the earliest of two":     {at(5 * day), []string{row("00000001", at(-day), at(9*day)), row("00000002", at(-day), at(5*day))}, ""},
		"the same time elsewhere": {at(5 * day), []string{row("00000001", at(-day), zoned)}, ""},
		"no beginning":            {at(5 * day), []string{row("00000001", "", at(5*day))}, ""},
		"exactly 90 days":         {at(5 * day), []string{row("00000001", at(-85*day), at(5*day))}, ""},
		"the later of two":        {at(9 * day), []string{row("00000001", at(-day), at(9*day)), row("00000002", at(-day), at(5*day))}, "not the earliest"},
		"an ended row":            {at(9 * day), []string{row("00000001", at(-9*day), at(-day))}, "not the earliest"},
		"before its row":          {at(5 * day), []string{row("00000001", at(-day), at(9*day))}, "not the earliest"},
		"no end":                  {at(5 * day), []string{row("00000001", at(-day), "")}, "row 1: invalid_at"},
		"an end that is no time":  {at(5 * day), []string{row("00000001", at(-day), at(5*day)), row("00000002", at(-day), "later")}, "row 2: invalid_at"},
		"a beginning of no time":  {at(5 * day), []string{row("00000001", "then", at(5*day))}, "row 1: valid_from"},
		"backwards":               {at(5 * day), []string{row("00000001", at(5*day), at(5*day))}, "row 1 ends before"},
		"over 90 days":            {at(5 * day), []string{row("00000001", at(-85*day-time.Second), at(5*day))}, "row 1 is approved for more"},
	} {
		body := `{"schema":1,"repo":"github.com/x/y","expires_at":"` + c.expires + `","digest":"","rows":[` + strings.Join(c.rows, ",") + `],"artifacts":[]}`
		_, err := ParseTeamPack(sealPack(t, body), packNow)
		refused(t, name, err, c.refusal)
	}
}

// TestTeamPack_Refuses (PF-HD7): a pack changed after it was sealed, or
// sealed over content a pack may not hold, is refused for that reason.
func TestTeamPack_Refuses(t *testing.T) {
	body := packBody(at(24 * time.Hour))
	edit := func(s, old, new string) string {
		t.Helper()
		if !strings.Contains(s, old) {
			t.Fatalf("the pack holds no %q", old)
		}
		return strings.Replace(s, old, new, 1)
	}
	key := "AKIA" + strings.Repeat("Q", 16)
	good := string(sealPack(t, body))
	for name, c := range map[string]struct{ pack, refusal string }{
		"tampered":        {edit(good, "Keep the list", "Drop the list"), "digest does not match"},
		"unknown member":  {edit(good, `"repo":`, `"note": "x", "repo":`), "unknown"},
		"repeated member": {edit(good, `"repo":`, `"repo": "github.com/a/b", "repo":`), "unknown"},
		"raw escape":      {edit(good, `\u003c`, `<`), "unknown"},
		"trailing text":   {good + "{}", "not JSON"},
		"another schema":  {string(sealPack(t, edit(body, `{"schema":1`, `{"schema":2`))), "schema 2"},
		"another tier":    {string(sealPack(t, edit(body, `"tier":"repository"`, `"tier":"galaxy"`))), "tier"},
		"bad repository":  {string(sealPack(t, edit(body, "github.com/x/y", "y"))), "host/owner/name"},
		"not approved":    {string(sealPack(t, edit(body, `"status":"approved"`, `"status":"candidate"`))), "row 1 is not approved"},
		"no id":           {string(sealPack(t, edit(body, "altrace-no-print-0a1b2c3d", ""))), "row 1 has no id"},
	} {
		_, err := ParseTeamPack([]byte(c.pack), packNow)
		refused(t, name, err, c.refusal)
	}
	for _, old := range []string{"altrace-no-print-0a1b2c3d", "Keep the list", "Read it first.", "pr-7", strings.Repeat("0a1b", 10), packTarget, "approved by octocat"} {
		_, err := ParseTeamPack(sealPack(t, edit(body, old, key)), packNow)
		if !errors.Is(err, slot.ErrSecretShaped) || strings.Contains(err.Error(), key) {
			t.Errorf("a key in place of %q: %v", old, err)
		}
	}
}

func refused(t *testing.T, name string, err error, want string) {
	t.Helper()
	switch {
	case want == "" && err != nil:
		t.Errorf("%s: refused: %v", name, err)
	case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
		t.Errorf("%s: error %v, want one that says %q", name, err, want)
	}
}

// TestGeneratedID: only a tool's own form of id skips the secret screen.
func TestGeneratedID(t *testing.T) {
	random := "9f3a7c1e5b2d" + "8064af1c3e7b9d25" // assembled, for the scanners
	for id, want := range map[string]string{
		"diagnose-0a1b2c3d4e5f":                  "0a1b2c3d4e5f",
		"altrace-no-print-0a1b2c3d":              "0a1b2c3d",
		"altrace-documentation-6f7e8d9c":         "6f7e8d9c",
		"diagnose-" + random:                     "",
		"diagnose-0A1B2C3D4E5F":                  "",
		"altrace-" + random:                      "",
		"altrace-no-print-" + random:             "",
		"altrace-q7x9k2m4v8z1w5-0a1b2c3d":        "",
		"altrace-s" + "k-ant-abcdefghi-0a1b2c3d": "",
		"other-no-print-0a1b2c3d":                "",
		"altrace-":                               "",
	} {
		if got, ok := GeneratedID(id); got != want || ok != (want != "") {
			t.Errorf("GeneratedID(%q) = %q, %v; want %q", id, got, ok, want)
		}
	}
}

// TestImport_TeamPack (PF-HD7): a pack imports with the source and targets
// its rows name; one that is not good writes nothing, and is not read as a
// truth table instead, whatever its file is called.
func TestImport_TeamPack(t *testing.T) {
	root := t.TempDir()
	body := packBody(time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339))
	src := put(t, filepath.Join(root, ".rashomon", TeamPackFile), string(sealPack(t, body)))
	if _, err := Import(root, []string{src}, indexed(), rid, rev); err != nil {
		t.Fatal(err)
	}
	rows, err := ReadDir(root)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows %+v, %v", rows, err)
	}
	r := rows[0]
	if r.Source.File != "pr-7" || r.Source.Digest != strings.Repeat("ab", 32) || r.Kind != KindLesson || r.Clause == "" {
		t.Errorf("row = %+v; want its own source, kind and clause", r)
	}
	if len(r.AppliesTo) != 1 || r.AppliesTo[0] != packTarget {
		t.Errorf("applies_to %v, want the pack's %q", r.AppliesTo, packTarget)
	}
	for name, text := range map[string]string{
		"tampered.json": strings.Replace(string(sealPack(t, body)), "Keep the list", "Drop the list", 1),
		"schema.json":   string(sealPack(t, strings.Replace(body, `{"schema":1`, `{"schema":2`, 1))),
		TeamPackFile:    `{"rows":[{"id":"PF-1","title":"No digest"}]}`,
	} {
		root := t.TempDir()
		if _, err := Import(root, []string{put(t, filepath.Join(root, "in", name), text)}, indexed(), rid, rev); err == nil {
			t.Errorf("%s was imported", name)
		}
		if rows, err := ReadDir(root); err != nil || len(rows) != 0 {
			t.Errorf("%s: wrote %+v, %v", name, rows, err)
		}
	}
}
