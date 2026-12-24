package engine

import (
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// The contract fixture: billing's one function publishes invoice.paid, its
// test file subscribes to it here, and a function of another repository of
// the workspace subscribes to it there, as the index's join writes it.
const (
	ctPaid    = graph.ID("contract:event:broker:main:invoice.paid")
	ctItems   = graph.ID("contract:http:comp:api:GET:/items/{}")
	ctForeign = "host.example/org/notifications-service"
)

type contractFx struct {
	*fx
	events, test, publish, listen graph.ID
}

func newContractFx() contractFx {
	f := contractFx{fx: newFx()}
	f.events = f.file("src", "src/events.ts", fxC1)
	f.test = f.file("test", "test/events.test.ts", fxC1)
	f.publish = f.sym(f.events, ".", "func", "src/events.publishInvoicePaid", fxC1, nil)
	f.listen = graph.GlobalID(ctForeign, "sym:ts:.:func:src/listen.listen")
	f.s.AssertNode(graph.Node{ID: ctPaid, Kind: "contract", Tier: graph.Algorithmic, Conf: 0.7, Rev: fxC1,
		Attrs: map[string]string{"ckind": "event", "name": "invoice.paid"}})
	f.s.AssertNode(graph.Node{ID: f.listen, Kind: "foreign", Tier: graph.Algorithmic, Conf: 0.7, Rev: fxC1})
	f.edge(f.publish, graph.Publishes, ctPaid, fxC1, nil)
	f.edge(f.test, graph.Subscribes, ctPaid, fxC1, nil)
	f.edge(f.listen, graph.Subscribes, ctPaid, fxC1, nil)
	return f
}

// lesson asserts a lesson that applies to target.
func (f contractFx) lesson(id, target graph.ID) {
	f.s.AssertNode(graph.Node{ID: id, Kind: "lesson", Tier: graph.Declared, Conf: 1, Rev: fxC1})
	f.edge(id, graph.AppliesTo, target, fxC1, nil)
}

func same(p string) string { return p }

// fourEnds is the four predicates that join an end to a contract, written
// out here so that a test over them does not read the list it tests.
func fourEnds() []graph.Pred {
	return []graph.Pred{graph.Exposes, graph.Publishes, graph.Consumes, graph.Subscribes}
}

// TestCONTRACT1_TheTraversalWalksThroughAnEvent: from the publisher the
// event is one step away and its subscriber in the other repository two;
// from that subscriber the publisher is two. Before, publishes and
// subscribes were not walked and neither side reached the other.
func TestCONTRACT1_TheTraversalWalksThroughAnEvent(t *testing.T) {
	f := newContractFx()
	nb := Traverse(f.s, []graph.ID{f.publish}, 2, fxC1)
	if d, ok := nb.Distance[ctPaid]; !ok || d != 1 {
		t.Errorf("the event from its publisher: distance %d, reached %v; want 1", d, ok)
	}
	if d, ok := nb.Distance[f.listen]; !ok || d != 2 {
		t.Errorf("the subscriber elsewhere from the publisher: distance %d, reached %v; want 2", d, ok)
	}
	back := Traverse(f.s, []graph.ID{f.listen}, 2, fxC1)
	if d, ok := back.Distance[f.publish]; !ok || d != 2 {
		t.Errorf("the publisher from the subscriber: distance %d, reached %v; want 2", d, ok)
	}
	if got, want := via(f.s, ctPaid, 1, nb), string(f.publish)+" publishes"; got != want {
		t.Errorf("via(event) = %q, want %q", got, want)
	}
	if got, want := via(f.s, f.listen, 2, nb), "subscribes -> "+string(ctPaid); got != want {
		t.Errorf("via(subscriber) = %q, want %q", got, want)
	}
}

// TestCONTRACT1_AContractIsOutsideWhenAnEndIs: a contract is code the
// agent cannot read on demand when any of its ends is, by each of the four
// predicates that join an end to it, and is not when every end is under
// the working directory.
func TestCONTRACT1_AContractIsOutsideWhenAnEndIs(t *testing.T) {
	f := newContractFx()
	outside := Outside(f.s, fxC1, same)
	if !outside(ctPaid) {
		t.Error("an event another repository subscribes to is not outside")
	}
	for _, p := range fourEnds() {
		g := newFx()
		here := g.file("src", "src/a.ts", fxC1)
		local, far := graph.ID("contract:event:?:local."+string(p)), graph.ID("contract:event:?:far."+string(p))
		for _, id := range []graph.ID{local, far} {
			g.s.AssertNode(graph.Node{ID: id, Kind: "contract", Rev: fxC1})
		}
		g.edge(here, p, local, fxC1, nil)
		g.edge(graph.GlobalID("host.example/org/web", "file:app/b.ts"), p, far, fxC1, nil)
		out := Outside(g.s, fxC1, same)
		if out(local) || !out(far) {
			t.Errorf("%s: outside(local) = %v, outside(far) = %v; want false, true", p, out(local), out(far))
		}
	}
}

// TestCONTRACT1_ARecordOnAContractReachesItsEnds: a lesson that applies to
// a contract is knowledge of the code that provides it and of the code
// that uses it, by each of the four predicates, as a lesson on a table
// still is of its writers and readers; it is not knowledge of a file that
// only declares such code.
func TestCONTRACT1_ARecordOnAContractReachesItsEnds(t *testing.T) {
	for _, p := range append(fourEnds(), graph.Reads, graph.Writes) {
		g := contractFx{fx: newFx()}
		file := g.file("src", "src/a.ts", fxC1)
		end := g.sym(file, "src", "func", "a.end", fxC1, nil)
		c := graph.ID("contract:event:?:t." + string(p))
		if p == graph.Reads || p == graph.Writes {
			c = graph.TableID("t_" + string(p))
		}
		g.s.AssertNode(graph.Node{ID: c, Kind: "contract", Rev: fxC1})
		g.edge(end, p, c, fxC1, nil)
		g.lesson("les:INC-9", c)
		if got := knowledgeOf(g.s, end, fxC1); !slices.Equal(got, []graph.ID{"les:INC-9"}) {
			t.Errorf("%s: knowledge of the end = %v, want the contract's lesson", p, got)
		}
		if got := knowledgeOf(g.s, file, fxC1); len(got) != 0 {
			t.Errorf("%s: knowledge of the declaring file = %v, want none", p, got)
		}
	}
}

// TestCONTRACT1_AContractTakesALineOfItsOwn: an event and a route are each
// the key of their own line, a contract of a kind the brief has no
// sentence for takes none, and a contract line keeps its slot when a file
// of one of its ends ranks past the budget: no file line names the
// contract, so nothing repeats it (a table's line gives way there).
func TestCONTRACT1_AContractTakesALineOfItsOwn(t *testing.T) {
	f := newContractFx()
	for id, want := range map[graph.ID]bool{ctPaid: true, ctItems: true, "contract:event:?:order-created": true,
		"contract:config:repo:x:FEATURE_FLAG": false, "contract:rpc:?:Billing.Charge": false} {
		key, ok := lineKey(f.s, fxC1, Candidate{ID: id, Kind: "contract"})
		if ok != want || ok && key != id {
			t.Errorf("lineKey(%s) = %q, %v; want its own line %v", id, key, ok, want)
		}
	}
	cands := []Candidate{{ID: ctPaid, Kind: "contract", Score: 0.9}}
	for i, name := range []string{"a", "b", "c", "d", "e"} {
		id := f.file("src", "src/"+name+".ts", fxC1)
		cands = append(cands, Candidate{ID: id, Kind: "file", Score: 0.8 - float64(i)/100})
	}
	cands = append(cands, Candidate{ID: f.publish, Kind: "sym", Score: 0.1})
	lines, decisions := Select(f.s, fxC1, cands)
	if len(lines) != MaxLines || lines[0].Key != ctPaid {
		t.Fatalf("the lines kept: %+v", lines)
	}
	for _, d := range decisions {
		if d.ID == ctPaid && d.Why != "selected" {
			t.Errorf("the event's decision = %+v", d)
		}
		if d.ID == f.publish && !strings.HasPrefix(d.Why, "cut: budget") {
			t.Errorf("the premise: the publisher's file ranks past the budget (%+v)", d)
		}
	}
}

// TestCONTRACT1_ALineNamesItsEndsInTheirRepositories: the line of an
// event names its publisher here, its subscriber here and its subscriber
// in the other repository by that repository's name, less the host; the
// line of a route names who exposes it and who consumes it, under its
// method and path whatever scope its id is under; and a record that
// applies to the contract rides on its line.
func TestCONTRACT1_ALineNamesItsEndsInTheirRepositories(t *testing.T) {
	f := newContractFx()
	f.lesson("les:INC-9", ctPaid)
	text := func(key graph.ID) string {
		t.Helper()
		byID := map[graph.ID]Candidate{key: {ID: key, Kind: "contract", Knowledge: knowledgeOf(f.s, key, fxC1)}}
		v, err := slot.Bind(lineFact(f.s, fxC1, Line{Key: key, Members: []graph.ID{key}}, byID, same))
		if err != nil {
			t.Fatal(err)
		}
		if v.(slot.GraphLine).Kind() != slot.KindContract {
			t.Fatalf("the line of %s is of kind %q", key, v.(slot.GraphLine).Kind())
		}
		return v.Text()
	}
	want := "event 'invoice.paid' is published by 'src/events.publishInvoicePaid'; " +
		"is subscribed to by 'src/listen.listen' in repo 'org/notifications-service', 'test/events.test.ts'; INC-9 applies"
	if got := text(ctPaid); got != want {
		t.Errorf("the event's line\n got %q\nwant %q", got, want)
	}
	f.s.AssertNode(graph.Node{ID: ctItems, Kind: "contract", Rev: fxC1})
	api := f.file("api", "api/items.py", fxC1)
	f.edge(f.sym(api, "api", "func", "api.items.show", fxC1, nil), graph.Exposes, ctItems, fxC1, nil)
	f.edge(graph.GlobalID("host.example/org/web", "sym:ts:app:func:client.item"), graph.Consumes, ctItems, fxC1, nil)
	want = "route 'GET /items/{}' is exposed by 'api.items.show'; is consumed by 'client.item' in repo 'org/web'"
	if got := text(ctItems); got != want {
		t.Errorf("the route's line\n got %q\nwant %q", got, want)
	}
	const unbound = graph.ID("contract:http:?:POST:/v1/login")
	f.s.AssertNode(graph.Node{ID: unbound, Kind: "contract", Rev: fxC1})
	f.edge(f.publish, graph.Consumes, unbound, fxC1, nil)
	if got := text(unbound); got != "route 'POST /v1/login' is consumed by 'src/events.publishInvoicePaid'" {
		t.Errorf("a route no component is bound to: %q", got)
	}
}

// TestCONTRACT1_TheBriefDeliversTheLine: ranked from the publisher, the
// event gains the reach bonus its subscriber elsewhere earns it and its
// line is among those Select keeps, bound and rendered.
func TestCONTRACT1_TheBriefDeliversTheLine(t *testing.T) {
	f := newContractFx()
	nb := Traverse(f.s, []graph.ID{f.publish}, Depth, fxC1)
	cands := Rank(f.s, nb, []ScopeRow{{ID: f.publish, Score: 1}}, Outside(f.s, fxC1, same), nil)
	var event Candidate
	for _, c := range cands {
		if c.ID == ctPaid {
			event = c
		}
	}
	if !event.Reach || event.Kind != "contract" || event.Score < ReachBonus {
		t.Fatalf("the event's candidate = %+v", event)
	}
	lines, _ := Select(f.s, fxC1, cands)
	if !slices.ContainsFunc(lines, func(l Line) bool { return l.Key == ctPaid }) {
		t.Errorf("no line is the event's: %+v", lines)
	}
}
