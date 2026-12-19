package measure

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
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
