package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// demoPageData is the data block a written page carries, decoded into v. The
// page's script draws from this block and nothing else, so what it holds is
// what the page can show.
func demoPageData(t *testing.T, page []byte, v any) {
	t.Helper()
	const open = `<script type="application/json" id="data">`
	_, rest, ok := strings.Cut(string(page), open)
	if !ok {
		t.Fatal("the page has no data block")
	}
	block, _, ok := strings.Cut(rest, "</script>")
	if !ok {
		t.Fatal("the page's data block is not closed")
	}
	if err := json.Unmarshal([]byte(block), v); err != nil {
		t.Fatalf("the page's data block does not decode: %v", err)
	}
}

func TestPL14_DemoPageWritesStructureAndProcessGraphOffline(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "rashomon")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build rashomon: %v\n%s", err, out)
	}
	outDir := filepath.Join(t.TempDir(), "pages")
	stdout, err := exec.Command(bin, "demo", "--page", outDir).CombinedOutput()
	if err != nil {
		t.Fatalf("rashomon demo --page: %v\n%s", err, stdout)
	}
	if !strings.Contains(string(stdout), "rashomon-xray.html") || !strings.Contains(string(stdout), "rashomon-graph.html") {
		t.Errorf("stdout missing generated file names:\n%s", stdout)
	}

	xrayHTML, err := os.ReadFile(filepath.Join(outDir, "rashomon-xray.html"))
	if err != nil {
		t.Fatalf("read xray html: %v", err)
	}
	graphHTML, err := os.ReadFile(filepath.Join(outDir, "rashomon-graph.html"))
	if err != nil {
		t.Fatalf("read graph html: %v", err)
	}
	const passedOff = "recorded" + " session"
	for name, body := range map[string]string{"xray": string(xrayHTML), "graph": string(graphHTML)} {
		cleaned := strings.ReplaceAll(body, "http://www.w3.org/2000/svg", "")
		if strings.Contains(cleaned, "https://") || strings.Contains(cleaned, "http://") {
			t.Errorf("%s page contains external URL", name)
		}
		// The example is sample data: neither page, nor what the command
		// printed, may pass it off as a session that was recorded.
		if strings.Contains(strings.ToLower(body), passedOff) {
			t.Errorf("%s page calls the example a %s", name, passedOff)
		}
	}
	if strings.Contains(strings.ToLower(string(stdout)), passedOff) {
		t.Errorf("stdout calls the example a %s:\n%s", passedOff, stdout)
	}
	if !strings.Contains(string(xrayHTML), `"sample":true`) {
		t.Errorf("xray page missing sample flag")
	}
	if !strings.Contains(string(graphHTML), `"flow":`) || !strings.Contains(string(graphHTML), `"units":`) {
		t.Errorf("graph page missing structure units or process flow")
	}

	t.Run("the X-Ray page shows three sessions of one named project", func(t *testing.T) {
		var m struct {
			Name     string
			Sessions int
			Sample   bool
			Explorer string
			Known    struct{ Units int }
			Mistakes struct {
				Regressions int
				List        []struct {
					Kind, Title, Evidence string
					Times, Sessions       int
				}
			}
			Amnesia struct {
				Compactions, Rules, RulesLost, Checks, Dropped, Restated int
				Tapes                                                    []struct {
					Cuts  int
					Rules []struct {
						Said string
						Kept []bool
					}
				}
			}
		}
		demoPageData(t, xrayHTML, &m)
		if m.Name != "calc" || m.Sessions != 3 || !m.Sample {
			t.Errorf("name %q, %d sessions, sample %v; want calc, 3 sessions, sample data", m.Name, m.Sessions, m.Sample)
		}
		if m.Explorer != "rashomon-graph.html" {
			t.Errorf("the X-Ray page links to %q, want the graph page beside it", m.Explorer)
		}
		// The root package and the three that call one another.
		if m.Known.Units != 4 {
			t.Errorf("the index holds %d units, want 4", m.Known.Units)
		}

		// The repeated mistake: the same test run broke the same way after an
		// edit in each of the three sessions.
		repeated := false
		for _, mk := range m.Mistakes.List {
			if mk.Kind == "check_regression" && mk.Sessions == 3 && mk.Times >= 3 && strings.Contains(mk.Evidence, "TestDiscount") {
				repeated = true
			}
		}
		if !repeated || m.Mistakes.Regressions < 3 {
			t.Errorf("no test failure repeated across the three sessions: %d regressions, list %+v", m.Mistakes.Regressions, m.Mistakes.List)
		}

		// The compaction tapes: one for each written session, and on each a
		// rule the person typed that the summary left out.
		a := m.Amnesia
		if a.Compactions != 2 || len(a.Tapes) != 2 {
			t.Fatalf("%d compactions on %d tapes, want 2 on 2", a.Compactions, len(a.Tapes))
		}
		kept, dropped := map[string]bool{}, map[string]bool{}
		for _, tape := range a.Tapes {
			lost := false
			for _, r := range tape.Rules {
				for _, k := range r.Kept {
					if k {
						kept[r.Said] = true
					} else {
						dropped[r.Said], lost = true, true
					}
				}
			}
			if tape.Cuts != 1 || !lost {
				t.Errorf("a tape with %d compactions drops a rule: %v; want 1 compaction that drops one (%+v)", tape.Cuts, lost, tape.Rules)
			}
		}
		if !dropped["Never change the signature of Discount."] {
			t.Errorf("no tape shows the signature rule dropped: dropped %v", dropped)
		}
		if !kept["Always round money to whole cents."] {
			t.Errorf("no tape shows the rounding rule carried: kept %v", kept)
		}
		if a.RulesLost == 0 || a.Dropped == 0 || a.Dropped >= a.Checks {
			t.Errorf("%d of %d rule checks dropped, %d rules lost; want some dropped and some carried", a.Dropped, a.Checks, a.RulesLost)
		}
		if a.Restated != 1 {
			t.Errorf("%d rules said again after a compaction, want 1", a.Restated)
		}
	})

	t.Run("the graph page says it is sample data and links back", func(t *testing.T) {
		var v struct {
			Name   string
			Sample bool
			Back   string
			Units  []struct {
				Path, Role string
				Calls      []string
			}
			Frames []struct{ Act string }
			Flow   struct {
				Nodes []struct{ Name string }
			}
			Unreplayed map[string]string
		}
		demoPageData(t, graphHTML, &v)
		if v.Name != "calc" || !v.Sample {
			t.Errorf("name %q, sample %v; want calc, marked as sample data", v.Name, v.Sample)
		}
		if v.Back != "rashomon-xray.html" {
			t.Errorf("the graph page links back to %q, want the X-Ray page beside it", v.Back)
		}
		// The badge and the link are in the page, hidden, and its script shows
		// each when the data sets it.
		for _, want := range []string{
			`<span id="sample" hidden`, `>Sample data</span>`, `if (V.sample) $("sample").hidden = false;`,
			`<a id="back" hidden>← Agent X-Ray</a>`, `$("back").href = "./" + encodeURIComponent(V.back);`,
		} {
			if !strings.Contains(string(graphHTML), want) {
				t.Errorf("the graph page does not hold %q", want)
			}
		}

		// The structure: four units with calls between them, some edited by
		// the session replayed and some that depend on those edits.
		roles, calls := map[string]int{}, 0
		for _, u := range v.Units {
			roles[u.Role]++
			calls += len(u.Calls)
		}
		if len(v.Units) != 4 || calls < 5 || roles["edited"] == 0 || roles["dependent"] == 0 {
			t.Errorf("%d units, %d calls between them, roles %v; want 4 units that call one another, edited and dependent among them", len(v.Units), calls, roles)
		}
		// The process: a replay, and an order of work drawn from every session.
		if len(v.Frames) == 0 || len(v.Flow.Nodes) < 2 {
			t.Errorf("%d frames and %d steps in the order of work, want a replay and an order", len(v.Frames), len(v.Flow.Nodes))
		}
		// No session here delegates, asks or plans, so no step is marked as
		// one the replay leaves out.
		if len(v.Unreplayed) != 0 {
			t.Errorf("steps marked as never replayed: %v, want none", v.Unreplayed)
		}
	})

	// Refuse to overwrite existing files and reject combining --full with --page.
	if out, err := exec.Command(bin, "demo", "--page", outDir).CombinedOutput(); err == nil {
		t.Errorf("demo --page overwrote existing files:\n%s", out)
	}
	if out, err := exec.Command(bin, "demo", "--full", "--page", t.TempDir()).CombinedOutput(); err == nil {
		t.Errorf("demo allowed --full with --page:\n%s", out)
	}
	if out, err := exec.Command(bin, "demo", "--page").CombinedOutput(); err == nil {
		t.Errorf("demo allowed missing --page directory:\n%s", out)
	}

	// The graph page is written beside the X-Ray page: a name with a
	// separator in it is refused, and nothing is written.
	for _, name := range []string{"../rashomon-graph.html", `sub\rashomon-graph.html`, "/tmp/rashomon-graph.html", "x.html"} {
		dir := t.TempDir()
		out, err := exec.Command(bin, "xray", "--root", dir, "--transcripts", dir, "--out", filepath.Join(dir, "x.html"), "--explorer", name).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "--explorer") {
			t.Errorf("xray --explorer %q: %v, want it refused by name\n%s", name, err, out)
		}
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("xray --explorer %q wrote %d files, want none", name, len(left))
		}
	}

	// A project with no graph to draw gets no graph page, and its X-Ray page
	// links to none.
	bare := t.TempDir()
	xrayOut := filepath.Join(bare, "out", "x.html")
	if err := os.Mkdir(filepath.Dir(xrayOut), 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(bin, "xray", "--root", bare, "--transcripts", bare, "--out", xrayOut).CombinedOutput(); err != nil {
		t.Fatalf("xray of a project with no graph: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(xrayOut), "rashomon-graph.html")); err == nil {
		t.Error("xray wrote a graph page for a project with no graph")
	}
	alone, err := os.ReadFile(xrayOut)
	if err != nil {
		t.Fatalf("read the X-Ray page of a project with no graph: %v", err)
	}
	var m struct{ Explorer string }
	demoPageData(t, alone, &m)
	if m.Explorer != "" {
		t.Errorf("the X-Ray page of a project with no graph links to %q, want no link", m.Explorer)
	}
}
