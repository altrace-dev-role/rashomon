package measure

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// planted is rows for 12 developers, ten sessions per arm each, of two
// groups: "slowgood" works (good only when treated) but doubles the time per
// turn, "steady" changes nothing.
func planted() string {
	var b strings.Builder
	for i := range 12 {
		for j := range 10 {
			for _, arm := range []string{"holdout", "treated"} {
				treated := arm == "treated"
				wall := 40000
				if treated {
					wall = 80000
				}
				fmt.Fprintf(&b, `{"group":"slowgood","arm":%q,"developer":"d%d","repo":"r","completed":true,"good":%v,"turns":4,"calls":40,"wall_ms":%d,"tokens":1000,"corrections":0}`+"\n",
					arm, i, treated, wall)
				fmt.Fprintf(&b, `{"group":"steady","arm":%q,"developer":"d%d","repo":"r","completed":true,"good":%v,"turns":4,"calls":40,"wall_ms":40000,"tokens":null,"corrections":0}`+"\n",
					arm, i, j%2 == 0)
			}
		}
	}
	return b.String()
}

func TestNonInferiorityReport_PlantedRegressionIsFlaggedAndNullIsNot(t *testing.T) {
	rows, err := ReadSessions(strings.NewReader(planted()))
	if err != nil || len(rows) != 480 {
		t.Fatalf("read %d rows, err %v", len(rows), err)
	}
	var out bytes.Buffer
	if err := Guardrails(&out, rows); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if strings.Count(got, "FLAGGED") != 1 || !strings.Contains(got, "FLAGGED slowgood: effect +1.000 but it breaks 1 guardrail") {
		t.Errorf("want slowgood flagged once and steady not:\n%s", got)
	}
	if !strings.Contains(got, "tokens per session   not measured") {
		t.Errorf("a group whose tokens were not read says so:\n%s", got)
	}
	for _, l := range strings.Split(got, "\n") {
		if len(l) > 80 {
			t.Errorf("line over 80 columns: %q", l)
		}
	}
}

func TestNonInferiorityReport_RefusesBadRowsWithTheirLine(t *testing.T) {
	for in, want := range map[string]string{
		"{\"group\":\"g\",\"arm\":\"off\"}\n":                  "line 1",
		"\n{\"group\":\"\",\"arm\":\"holdout\"}\n":             "line 2",
		"{\"group\":\"g\",\"arm\":\"holdout\",\"turns\":-1}\n": "line 1",
		"not json\n": "line 1",
	} {
		if _, err := ReadSessions(strings.NewReader(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want it to name %q", in, err, want)
		}
	}
	var out bytes.Buffer
	if err := Guardrails(&out, nil); err != nil || !strings.Contains(out.String(), "nothing to measure") {
		t.Errorf("no rows: %q, %v", out.String(), err)
	}
}

// A row that spells completed "complete" has a field no row has, and a row
// that leaves completed out does not say whether the session finished: each
// is refused with its line, where it once read as a session that failed and
// counted against the completion guardrail. A row that says false is read as
// false. Break: decode with json.Unmarshal into a bool, and all of them read
// as false with no error.
func TestNonInferiorityReport_ARowThatDoesNotSayCompletedIsRefused(t *testing.T) {
	const head = `{"group":"g","arm":"holdout","developer":"d","repo":"r",`
	for in, want := range map[string]string{
		head + `"complete":true,"turns":1}` + "\n":                            `line 1: json: unknown field "complete"`,
		head + `"completed":true,"complete":true}` + "\n":                     `line 1: json: unknown field "complete"`,
		head + `"turns":1}` + "\n":                                            "line 1: a row says completed",
		head + `"completed":null}` + "\n":                                     "line 1: a row says completed",
		"\n" + head + `"completed":true}` + "\n" + head + `"turns":1}` + "\n": "line 3: a row says completed",
		head + `"completed":true} {"group":"h"}` + "\n":                       "line 1: more than one JSON value",
		head + `"completed":true}]` + "\n":                                    "line 1: more than one JSON value",
		head + `"completed":"yes"}` + "\n":                                    "line 1",
	} {
		rows, err := ReadSessions(strings.NewReader(in))
		if err == nil || !strings.Contains(err.Error(), want) || rows != nil {
			t.Errorf("%q: %d rows, error %v, want no row and an error naming %q", in, len(rows), err, want)
		}
	}
	rows, err := ReadSessions(strings.NewReader(head + `"completed":false}` + "\n" + head + `"completed":true}` + "\n"))
	if err != nil || len(rows) != 2 || rows[0].Completed || !rows[1].Completed {
		t.Errorf("completed false, then true: %+v, %v", rows, err)
	}
}

// clipTo cuts on a character's boundary and counts characters, so a name of
// many-byte characters is neither cut inside one nor cut short of its width.
// Break: cut s[:n-3], and the name ends in a part of a character.
func TestClipTo_CutsOnACharacterNeverInsideOne(t *testing.T) {
	for _, c := range []struct {
		in   string
		n    int
		want string
	}{
		{"steady", 40, "steady"},
		{strings.Repeat("a", 40), 40, strings.Repeat("a", 40)},
		{strings.Repeat("a", 41), 40, strings.Repeat("a", 37) + "..."},
		{strings.Repeat("é", 40), 40, strings.Repeat("é", 40)},
		{strings.Repeat("é", 41), 40, strings.Repeat("é", 37) + "..."},
		{strings.Repeat("a", 36) + "日本語の名前", 40, strings.Repeat("a", 36) + "日..."},
		{"a\xffb", 40, "a\uFFFDb"},
		{strings.Repeat("\xff", 41), 40, "\uFFFD"},
		{strings.Repeat("a\xff", 41), 40, strings.Repeat("a\uFFFD", 18) + "a..."},
		{"a\nb\r\tc\u2028d\u2029e\x00f\x1bg\u0085h", 40, "a b  c d e f g h"},
	} {
		got := clipTo(c.in, c.n)
		if got != c.want || !utf8.ValidString(got) || utf8.RuneCountInString(got) > c.n {
			t.Errorf("clipTo(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}

// A group name is the rows' own text, and the report prints it: one holding
// a newline is printed as one line, so it cannot write a line that reads as
// the report's own FLAGGED row. Break: print the name as it is, and the
// report holds a FLAGGED line no group earned.
func TestNonInferiorityReport_AGroupNameCannotStartALineOfItsOwn(t *testing.T) {
	forged := "steady\nFLAGGED other: effect +1.000 but it breaks 1 guardrail(s);\r\n\u2028x\u2029y\x1b[2Kz\x00"
	name, err := json.Marshal(forged)
	if err != nil {
		t.Fatal(err)
	}
	in := strings.ReplaceAll(planted(), `"group":"slowgood"`, `"group":`+string(name))
	rows, err := ReadSessions(strings.NewReader(in))
	if err != nil || len(rows) != 480 || rows[0].Group != forged {
		t.Fatalf("read %d rows, err %v", len(rows), err)
	}
	var out bytes.Buffer
	if err := Guardrails(&out, rows); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	var flagged int
	for _, l := range strings.Split(got, "\n") {
		if !strings.HasPrefix(l, "FLAGGED") {
			continue
		}
		flagged++
		if !strings.HasPrefix(l, "FLAGGED steady FLAGGED other: effect +1.000 b...: effect +1.000 but it breaks 1 guardrail") {
			t.Errorf("the flagged line is not the group's own, on one line: %q", l)
		}
	}
	if flagged != 1 {
		t.Errorf("%d lines start FLAGGED, want the one the group earned:\n%s", flagged, got)
	}
	if strings.ContainsAny(got, "\r\x1b\x00\u2028\u2029") {
		t.Errorf("the report holds a control character or a line separator of the name:\n%q", got)
	}
	if !strings.Contains(got, "\nsteady FLAGGED other: effect +1.000 but it brea...: holdout 120 sessions, treated 120\n") {
		t.Errorf("the group's own line is not its name on one line:\n%s", got)
	}
}
