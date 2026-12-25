package xray

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/ui/graphview"
)

type marked struct {
	GAD  string
	Read *bool
}

func decoded(t *testing.T, v, into any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, into); err != nil {
		t.Fatal(err)
	}
}

// sampleView is the graph page's data for the sample sessions, with one
// recorded decision on a unit they touch.
func sampleView(t *testing.T) graphview.View {
	t.Helper()
	ss := sample(t)
	in := graphview.Input{Name: "sample", Root: ss[0].Root}
	for _, s := range ss {
		if editCount(s) > 0 {
			in.Steps, in.Root = s.Steps, s.Root
		}
		in.History = append(in.History, s.Steps)
	}
	units := graphview.Build(in).Units
	if len(units) == 0 {
		t.Fatal("premise: the sample sessions touch no unit")
	}
	in.Rows = []knowledge.Row{{ID: "D1", Kind: "decision", Title: "one", AppliesTo: []string{"file:" + units[0].Path + "/x"}}}
	return graphview.Build(in)
}

// Whoever reads the page's data, not only its pixels, can tell what the project
// knows (G) from what the agent was exposed to or acted on (A) and from what
// was observed (D).
func TestTheXRayDataSaysWhichKindEachRecordIs(t *testing.T) {
	var got struct {
		Known, Amnesia marked
		Mistakes       struct {
			GAD      string
			Verified *bool
		}
		Hotspots []struct{ G, A marked }
	}
	decoded(t, BuildModel(sampleRoot, sample(t), 0, Graph{}, time.Now(), true), &got)
	if got.Known.GAD != "G" || got.Amnesia.GAD != "A" || got.Mistakes.GAD != "D" {
		t.Errorf("known %q, amnesia %q, mistakes %q, want G, A, D", got.Known.GAD, got.Amnesia.GAD, got.Mistakes.GAD)
	}
	if got.Mistakes.Verified == nil || *got.Mistakes.Verified {
		t.Error("mistakes are read from session output and have to say they are not verified")
	}
	if len(got.Hotspots) == 0 {
		t.Fatal("premise: no hotspot in the sample")
	}
	for _, h := range got.Hotspots {
		if h.G.GAD != "G" || h.A.GAD != "A" {
			t.Errorf("a hotspot's dependents are %q and its edits %q, want G and A", h.G.GAD, h.A.GAD)
		}
	}
}

func TestTheGraphDataSaysWhichKindEachRecordIs(t *testing.T) {
	var got struct {
		Units, Notes, Frames []marked
		Flow, Observed       marked
	}
	decoded(t, sampleView(t), &got)
	for name, want := range map[string]struct {
		rows []marked
		kind string
	}{"units": {got.Units, "G"}, "notes": {got.Notes, "G"}, "frames": {got.Frames, "A"}} {
		if len(want.rows) == 0 {
			t.Errorf("premise: no %s", name)
		}
		for _, r := range want.rows {
			if r.GAD != want.kind {
				t.Errorf("one of the %s is %q, want %s", name, r.GAD, want.kind)
			}
		}
	}
	if got.Flow.GAD != "A" {
		t.Errorf("the order of work is %q, want A", got.Flow.GAD)
	}
	if got.Observed.GAD != "D" || got.Observed.Read == nil || *got.Observed.Read {
		t.Errorf("observed = %q, want D, stated as not read", got.Observed.GAD)
	}
}

var pageScripts = regexp.MustCompile(`(?s)<script\b.*?</script>`)

// dom is what a browser builds from the page, without its scripts, so that
// text only the data block holds does not count as shown.
func dom(t *testing.T, page []byte) string {
	t.Helper()
	chrome := os.Getenv("ALTRACE_CHROME")
	if chrome == "" {
		chrome = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	}
	if _, err := os.Stat(chrome); err != nil {
		t.Skipf("no browser to render with: %v", err)
	}
	file := filepath.Join(t.TempDir(), "page.html")
	if err := os.WriteFile(file, page, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu", "--virtual-time-budget=4000", "--dump-dom", "file://"+file)
	// A helper the browser started can hold its output open after it has gone,
	// and the read would wait for that one past any deadline.
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.Output()
	doc, err := domOf(out, err)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	return pageScripts.ReplaceAllString(doc, "")
}

// domOf is the document a browser wrote, given how it left. One that wrote
// the whole document and then left with an error has still rendered the page,
// and the page is what these tests read. Chrome 159 was seen to do it on
// macOS: the document, then "Teardown watchdog expired" ten seconds later and
// status 2, on every page. A document cut short is not read, however the
// browser left. External review page tests hold the
// same function for the same reason; a test file cannot be shared across the
// two modules.
func domOf(out []byte, err error) (string, error) {
	whole := strings.HasSuffix(strings.TrimSpace(string(out)), "</html>")
	if err != nil && !whole {
		return "", err
	}
	if !whole {
		return "", errors.New("the browser left cleanly and wrote no whole document")
	}
	return string(out), nil
}

func TestDomOf_AWholeDocumentIsReadHoweverTheBrowserLeft(t *testing.T) {
	whole, left := "<html><body>x</body></html>\n", errors.New("exit status 2")
	for _, c := range []struct {
		name, out string
		err       error
		want      string
	}{
		{"whole, and a clean exit", whole, nil, whole},
		{"whole, then an error", whole, left, whole},
		{"cut short, and an error", "<html><body>x", left, ""},
		{"nothing, and an error", "", left, ""},
		{"cut short, and a clean exit", "<html><body>x", nil, ""},
	} {
		got, err := domOf([]byte(c.out), c.err)
		if got != c.want || (err != nil) != (c.want == "") {
			t.Errorf("%s: domOf = %q, %v; want %q and an error only with no document", c.name, got, err, c.want)
		}
	}
	if _, err := domOf([]byte("<html>"), left); err != left {
		t.Errorf("a document cut short reports %v, not the browser's own error", err)
	}
}

// every checks that the elements opening with re exist and are all marked kind.
func every(t *testing.T, html, re, kind string) {
	t.Helper()
	tags := regexp.MustCompile(re).FindAllString(html, -1)
	if len(tags) == 0 {
		t.Errorf("no element matches %s", re)
	}
	for _, tag := range tags {
		if !strings.Contains(tag, `data-gad="`+kind+`"`) {
			t.Errorf("%s is not marked %s", tag, kind)
		}
	}
}

func TestTheXRayPageMarksEachElementWithItsKind(t *testing.T) {
	b, err := Render(BuildModel(sampleRoot, sample(t), 0, Graph{}, time.Now(), true))
	if err != nil {
		t.Fatal(err)
	}
	html := dom(t, b)
	for _, k := range []string{"G", "A", "D"} {
		every(t, html, `<div class="layer"[^>]*><div class="head"><b class="badge `+k+`">`, k)
	}
	every(t, html, `<section[^>]*><h2>What each compaction kept`, "A")
	every(t, html, `<section[^>]*><h2>Mistakes your agent repeated`, "D")
	every(t, html, `<td[^>]*class="dependents"[^>]*>`, "G")
	every(t, html, `<td[^>]*class="edits"[^>]*>`, "A")
}

func TestTheGraphPageMarksEachElementWithItsKind(t *testing.T) {
	b, err := graphview.Render(sampleView(t))
	if err != nil {
		t.Fatal(err)
	}
	html := dom(t, b)
	every(t, html, `<g[^>]*data-layer="platform"[^>]*>`, "G")
	every(t, html, `<g[^>]*data-layer="knowledge"[^>]*>`, "G")
	every(t, html, `<g[^>]*data-layer="session"[^>]*>`, "A")
	every(t, html, `<svg id="flow"[^>]*>`, "A")
	every(t, html, `<div class="note"[^>]*>`, "G")
	every(t, html, `<span class="gad-note"[^>]*>`, "D")
	for _, k := range []string{"G", "A"} {
		every(t, html, `<b class="gad"[^>]*>`+k+`</b>`, k)
	}
}
