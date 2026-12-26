package xray

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-ai/rashomon/internal/ui/graphview"
)

var shopFiles = map[string]string{
	"pyproject.toml":    "[project]\nname = \"shop\"\n[tool.pytest.ini_options]\ntestpaths = [\"tests\"]\n",
	"store/__init__.py": "", "api/__init__.py": "", "tests/__init__.py": "",
	"store/db.py":       "def load(cur, id):\n    cur.execute(\"SELECT * FROM orders WHERE id = %s\", (id,))\n",
	"api/app.py":        "from fastapi import FastAPI\nfrom store.db import load\n\napp = FastAPI()\n\n@app.get(\"/orders\")\ndef listing():\n    load(None, 1)\n",
	"tests/test_api.py": "from api.app import listing\n\ndef test_listing():\n    listing()\n",
}

// day0Model is the X-Ray model of files, with no session read.
func day0Model(t *testing.T, files map[string]string) Model {
	t.Helper()
	root := project(t, files)
	g, err := LoadGraph(root)
	if err != nil {
		t.Fatal(err)
	}
	return BuildModel(root, nil, 0, g, time.Now(), false)
}

func TestDay0IsReadFromTheIndex(t *testing.T) {
	d := day0Model(t, shopFiles).Day0
	if d == nil || d.Summary == nil {
		t.Fatalf("day 0 = %+v, want what the index holds", d)
	}
	if d.Summary.Units != 2 || d.Summary.Tests != 1 || len(d.Folders) != 0 {
		t.Errorf("%d units, %d of tests, folders %v; want 2, 1 and none", d.Summary.Units, d.Summary.Tests, d.Folders)
	}
	if !slices.Equal(d.Routes, []string{"GET /orders"}) || !slices.Equal(d.Tables, []string{"orders"}) {
		t.Errorf("routes %v, tables %v", d.Routes, d.Tables)
	}
	if len(d.Symbols) == 0 || !slices.ContainsFunc(d.Symbols, func(s graphview.Symbol) bool { return s.Name == "store.db.load" && s.Unit == "store" }) {
		t.Errorf("symbols %+v, want store.db.load with its unit", d.Symbols)
	}
	if len(d.Gates) != 1 || d.Gates[0].Command != "pytest" || d.Gates[0].From != "pyproject.toml" {
		t.Errorf("gates %+v, want pytest from pyproject.toml", d.Gates)
	}
}

// With no index the folders are counted by the names of their files, two
// levels down, and what the project did not write is not counted.
func TestDay0WithNoIndexCountsFileNames(t *testing.T) {
	d := day0Model(t, map[string]string{"a.sh": "", "lib/x/one.sh": "", "lib/x/deep/two.sh": "", "lib/notes.txt": "",
		"node_modules/p/i.sh": "", ".hidden/h.sh": "", "vendor/v/v.sh": ""}).Day0
	if d == nil || d.Summary != nil {
		t.Fatalf("day 0 = %+v, want one with no index", d)
	}
	if want := []Folder{{"lib/x", 2}, {".", 1}}; !slices.Equal(d.Folders, want) {
		t.Errorf("folders %+v, want %+v", d.Folders, want)
	}
}

// A root that is no directory here, as that of made-up sessions is, has no
// day 0, and neither has a project with a session.
func TestDay0IsOnlyForAProjectWithNoSession(t *testing.T) {
	if d := BuildDay0(filepath.Join(t.TempDir(), "gone"), Graph{}); d != nil {
		t.Errorf("a missing directory has the day 0 %+v", d)
	}
	if m := BuildModel(t.TempDir(), sample(t), 0, Graph{}, time.Now(), false); m.Day0 != nil {
		t.Errorf("a project with sessions has the day 0 %+v", m.Day0)
	}
}

// The page of day 0 leads with the code and the one command to run, and still
// says what it did not measure.
func TestThePageOfDay0LeadsWithTheCode(t *testing.T) {
	m := day0Model(t, shopFiles)
	html := usedXRay(t, m, `const pause = () => new Promise(r => setTimeout(r, 30)), got = [];
Object.defineProperty(navigator, "clipboard", { value: { writeText: async s => { got.push(s); } }, configurable: true });
const sec = one("#day0"), before = (a, b) => !!(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING);
say("kind", sec.dataset.gad);
say("first", before(one("h1"), sec) && before(sec, one(".layers3")) && before(sec, one("#mistakes")));
say("holds", ["GET /orders", "orders", "store.db.load", "pytest", "Declared in pyproject.toml"].every(w => sec.textContent.includes(w)));
say("unmeasured", all(".layers3 strong").map(n => n.textContent).join("|"));
say("wide", document.documentElement.scrollWidth <= innerWidth);
(async () => { sec.querySelector(".command .btn").click(); await pause(); say("copied", got.join("|")); })();`)
	holds(t, html, `kind="G"`, `first="true"`, `holds="true"`, `unmeasured="3 units|Not measured|Not measured"`, `wide="true"`,
		`copied="rashomon watch --agent all --index"`)
	for _, want := range []string{"This page shows the code alone.", "no card to share"} {
		if !strings.Contains(html, want) {
			t.Errorf("the page of day 0 does not say %q", want)
		}
	}
	if with := rendered(t, measured()); strings.Contains(with, `id="day0"`) {
		t.Error("a page of sessions has a day 0")
	}
}

func TestThePageOfDay0WithNoIndexSaysWhatItCounted(t *testing.T) {
	html := rendered(t, day0Model(t, map[string]string{"lib/one.sh": ""}))
	for _, want := range []string{"1 source file", "Counted from file names: there is no index: no project file", "No test command was found"} {
		if !strings.Contains(html, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
}
