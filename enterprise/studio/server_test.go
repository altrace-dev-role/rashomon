package studio

import (
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/enterprise/compiler"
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

func episode(t *testing.T, id string) Episode {
	t.Helper()
	for _, e := range sample(t) {
		if e.ID == id {
			return e
		}
	}
	t.Fatalf("no sample episode %q", id)
	return Episode{}
}

// A guard that stops everything also gets no bad change through, so the valid
// ones are counted too.
func TestTheSoundSampleGuardsStopBadChangesAndPassValidOnes(t *testing.T) {
	for _, id := range []string{"allowlist-exact-lines", "generated-client"} {
		r := episode(t, id).Replay
		if r.Bad == 0 || r.Caught != r.Bad || r.Good == 0 || r.Passed != r.Good {
			t.Errorf("%s: caught %d of %d, passed %d of %d", id, r.Caught, r.Bad, r.Passed, r.Good)
		}
	}
}

// The person's fix is the one change known from history to be right, so a
// guard that would have blocked it is wrong whatever else it does.
func TestThePersonsOwnFixIsReplayedAsValid(t *testing.T) {
	for _, e := range sample(t) {
		i := slices.IndexFunc(e.Replay.Results, func(r Result) bool { return r.Label == fixLabel })
		if i < 0 {
			t.Errorf("%s: the fix was not replayed", e.ID)
			continue
		}
		if r := e.Replay.Results[i]; r.Bad || r.Blocked || (len(r.Lines) == 0 && e.Rule.Shape != compiler.OwnerApproval) {
			t.Errorf("%s: the fix %q: bad %v, blocked %v", e.ID, r.Lines, r.Bad, r.Blocked)
		}
	}
}

func TestAGuardThatBlocksWhatCIAcceptedCannotBeApproved(t *testing.T) {
	r := episode(t, "oasdiff-whole-line").Replay
	if blocked := r.Good - r.Passed; blocked != 3 {
		t.Fatalf("valid changes blocked: %d of %d, want 3", blocked, r.Good)
	}
	dir := t.TempDir()
	req := httptest.NewRequest(http.MethodPost, "/api/episodes/oasdiff-whole-line/approve", nil)
	req.Host = "127.0.0.1:7717"
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	Handler(sample(t), dir).ServeHTTP(w, req)
	if w.Code != http.StatusConflict {
		t.Errorf("status %d, want 409", w.Code)
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
		t.Errorf("an unsafe guard wrote %d entries, err %v", len(left), err)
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
