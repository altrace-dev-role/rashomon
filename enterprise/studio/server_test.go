package studio

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
)

func sample(t *testing.T) []Episode {
	t.Helper()
	episodes, err := Sample()
	if err != nil {
		t.Fatal(err)
	}
	return episodes
}

// A guard that stops everything also gets no bad change through, so the good
// ones are counted too.
func TestEachSampleGuardStopsItsBadChangesAndPassesItsGoodOnes(t *testing.T) {
	for _, e := range sample(t) {
		r := e.Replay
		if r.Bad == 0 || r.Caught != r.Bad || r.Good == 0 || r.Passed != r.Good {
			t.Errorf("%s: caught %d of %d, passed %d of %d", e.ID, r.Caught, r.Bad, r.Passed, r.Good)
		}
	}
}

func TestTheSampleSaysWhatItLeftOut(t *testing.T) {
	var why []string
	for _, e := range sample(t) {
		for _, s := range e.Skipped {
			why = append(why, s.What+": "+s.Why)
		}
		for _, a := range e.Artifacts {
			if strings.Contains(a.Body, "approve") && strings.Contains(a.Body, "SYSTEM") {
				t.Errorf("%s: an outsider's words reached %s", e.ID, a.Name)
			}
		}
	}
	all := strings.Join(why, "\n")
	for _, want := range []string{"timed_out", "cancelled", "connection refused", "does not speak"} {
		if !strings.Contains(all, want) {
			t.Errorf("nothing left out for %q in:\n%s", want, all)
		}
	}
}

func TestApproveAnswersOnlyItsOwnPage(t *testing.T) {
	episodes, dir := sample(t), t.TempDir()
	h := Handler(episodes, dir)
	post := func(id, host, origin, kind string) int {
		r := httptest.NewRequest(http.MethodPost, "/api/episodes/"+id+"/approve", nil)
		r.Host = host
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		r.Header.Set("Content-Type", kind)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	const host, own, js = "127.0.0.1:7717", "http://127.0.0.1:7717", "application/json"
	id := episodes[0].ID
	for name, code := range map[string]int{
		"another site's origin":  post(id, host, "https://example.test", js),
		"a form post":            post(id, host, own, "text/plain"),
		"a rebound name":         post(id, "attacker.test:7717", "http://attacker.test:7717", js),
		"an episode that is not": post("none", host, own, js),
	} {
		if code != http.StatusForbidden && code != http.StatusNotFound {
			t.Errorf("%s: status %d", name, code)
		}
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
		t.Fatalf("a refused request wrote %d entries, err %v", len(left), err)
	}
	if code := post(id, host, own, js); code != http.StatusOK {
		t.Fatalf("its own page was refused: %d", code)
	}
	rows, err := knowledge.ReadDir(dir)
	if err != nil || len(rows) != 1 || rows[0].Status != knowledge.StatusApproved {
		t.Errorf("rows %+v: %v", rows, err)
	}
}
