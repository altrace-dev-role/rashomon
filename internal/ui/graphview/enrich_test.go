package graphview

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/altrace-ai/rashomon/internal/graph"
	"github.com/altrace-ai/rashomon/internal/graph/index"
	"github.com/altrace-ai/rashomon/internal/trace"
)

// orders is the index of a small service, read from its source by the indexer
// itself: api calls billing and store, billing calls store and events, and a
// test calls api and store.
func orders(t *testing.T) (*graph.Store, graph.Rev) {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{
		"pyproject.toml": "[project]\nname = \"orders\"\n",
		"store/db.py": `def load(cur, id):
    cur.execute("SELECT * FROM orders WHERE id = %s", (id,))
    return only(cur)

def save(cur, row):
    cur.execute("INSERT INTO orders (id) VALUES (%s)", (row,))
    only(cur)
    check(cur)

def only(cur):
    return cur.fetchone()

def check(cur):
    only(cur)
`,
		"events/bus.py":     "def emit(bus, x):\n    bus.publish(\"order.created\", x)\n",
		"billing/charge.py": "from store.db import load\nfrom events.bus import emit\n\ndef charge(cur, bus, id):\n    load(cur, id)\n    emit(bus, id)\n",
		"api/app.py": `from fastapi import FastAPI
from store.db import load, save
from billing.charge import charge

app = FastAPI()

@app.get("/orders/{id}")
def get_order(id):
    return load(None, id)

@app.post("/orders")
def create_order(id):
    save(None, id)
    charge(None, None, id)
`,
		"tests/test_api.py": "from api.app import get_order\nfrom store.db import load\n\ndef test_get():\n    get_order(1)\n    load(None, 1)\n",
	} {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{"store", "events", "billing", "api", "tests"} {
		if err := os.WriteFile(filepath.Join(root, dir, "__init__.py"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const rev = "0123456789012345678901234567890123456789"
	r, err := index.BuildInMemory(root, rev)
	if err != nil {
		t.Fatal(err)
	}
	return r.Store, graph.RevCommit(rev)
}

// A unit's card names the symbols other units call before those only its own
// code does, however often it does, and what the unit serves and stores.
func TestAUnitsCardHoldsWhatAChangeToItReaches(t *testing.T) {
	st, rev := orders(t)
	f := FactsOf(st, rev, DepsOf(st, rev))
	a := f.around("store", nil)
	var names []string
	for _, s := range a.TopSymbols {
		names = append(names, s.Name)
	}
	if len(names) != 4 || names[0] != "store.db.load" || names[1] != "store.db.save" || names[2] != "store.db.only" {
		t.Errorf("symbols %+v, want load, save, then only, which no other unit calls", a.TopSymbols)
	}
	if s := a.TopSymbols[0]; s.Outside != 3 || s.Callers < s.Outside {
		t.Errorf("load has %d callers, %d in other units, want 3 in other units", s.Callers, s.Outside)
	}
	if want := []Contract{{"table", "orders", "reads"}, {"table", "orders", "writes"}}; !slices.Equal(a.Contracts, want) {
		t.Errorf("store holds %+v, want %+v", a.Contracts, want)
	}
	if got, want := f.around("api", nil).Contracts, []Contract{{"route", "GET /orders/{}", "serves"}, {"route", "POST /orders", "serves"}}; !slices.Equal(got, want) {
		t.Errorf("api holds %+v, want %+v", got, want)
	}
	if got, want := f.around("events", nil).Contracts, []Contract{{"topic", "order.created", "publishes"}}; !slices.Equal(got, want) {
		t.Errorf("events holds %+v, want %+v", got, want)
	}
	if a.FanIn != 3 || a.FanOut != 0 || !slices.Equal(a.Upstream, []string{"api", "billing", "tests"}) {
		t.Errorf("store: %d in, %d out, from %v; want api, billing and, last, the tests", a.FanIn, a.FanOut, a.Upstream)
	}
	// api depends on events through billing alone, and the tests through api.
	if e := f.around("events", nil); !slices.Equal(e.Upstream, []string{"billing"}) || !slices.Equal(e.Far, []string{"api", "tests"}) || e.FarCount != 2 {
		t.Errorf("events: called by %v, reaches %v of %d; want billing, then api and tests", e.Upstream, e.Far, e.FarCount)
	}
}

// What is over a card's room is counted.
func TestACardCountsWhatItLeavesOut(t *testing.T) {
	var cs []Contract
	for i := range maxContracts + 3 {
		cs = append(cs, Contract{Kind: "table", Name: string(rune('a' + i)), How: "reads"})
	}
	a := Facts{deps: Deps{}, contracts: map[string][]Contract{"store": cs}}.around("store", nil)
	if len(a.Contracts) != maxContracts || a.MoreContracts != 3 {
		t.Errorf("%d contracts and %d more, want %d and 3", len(a.Contracts), a.MoreContracts, maxContracts)
	}
}

// A command that checks one directory is on the cards of that directory alone.
func TestAGateIsOnTheUnitsItChecks(t *testing.T) {
	f := Facts{deps: Deps{}}
	all, web := Gate{Command: "make check"}, Gate{Command: "npm test", Dir: "web"}
	for unit, want := range map[string]int{"web": 2, "web/cart": 2, "website": 1, "api": 1} {
		if got := f.around(unit, []Gate{all, web}).Gates; len(got) != want {
			t.Errorf("%s has the gates %+v, want %d", unit, got, want)
		}
	}
}

// The summary counts the code, the tests apart, and names the units most
// others call. It is there only where no session was read and an index was.
func TestTheSummaryOfTheCodeAlone(t *testing.T) {
	st, rev := orders(t)
	s := Build(Input{Name: "orders", Store: st, Rev: rev}).Summary
	if s == nil {
		t.Fatal("a view of the code alone has no summary")
	}
	if got, want := [6]int{s.Units, s.Tests, s.Calls, s.Routes, s.Tables, s.Topics}, [6]int{4, 1, 4, 2, 1, 1}; got != want {
		t.Errorf("units, tests, calls, routes, tables, topics = %v, want %v", got, want)
	}
	if len(s.Hotspots) != maxHotspots || s.Hotspots[0].Path != "store" || s.Hotspots[0].FanIn != 3 {
		t.Errorf("hotspots %+v, want store first, with its 3 callers", s.Hotspots)
	}
	for _, h := range s.Hotspots {
		if IsTest(h.Path) {
			t.Errorf("a unit of tests is a hotspot: %+v", h)
		}
	}
	if v := Build(Input{Name: "orders"}); v.Summary != nil {
		t.Errorf("a view with no index has the summary %+v", v.Summary)
	}
	// A helper every test calls is the tests' own, and no hotspot of the code.
	helped := called(map[string][]string{"api": {"store"}, "test/a": {"test/helpers"}, "test/b": {"test/helpers"}, "test/c": {"test/helpers", "api"}})
	if hs := (Facts{deps: helped}).Summary().Hotspots; len(hs) != 2 || hs[0].Path != "api" || hs[1].Path != "store" {
		t.Errorf("hotspots %+v, want api and store", hs)
	}
	history := [][]trace.Step{ran("make check", false, false)}
	if v := Build(Input{Name: "orders", Store: st, Rev: rev, History: history}); v.Summary != nil {
		t.Errorf("a view with sessions has the summary %+v", v.Summary)
	}
}
