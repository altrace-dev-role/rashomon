package engine

import (
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// TestEndpoints_Order: code comes before tests, by each mark a test's path
// carries and in whichever repository; within each the other repositories
// come by name and this one last, one endpoint each a round; one
// repository's endpoints keep the order they came in. Breaks: drop a mark,
// read the repository's name as part of the path, or list a repository
// whole.
func TestEndpoints_Order(t *testing.T) {
	notify := func(name string) slot.Ident { return slot.Elsewhere("org/notifications-service", name) }
	analytics := func(name string) slot.Ident { return slot.Elsewhere("org/analytics-service", name) }
	for _, c := range []struct {
		name     string
		ids, out []slot.Ident
	}{
		{"none", nil, nil},
		{"repositories in turn",
			[]slot.Ident{"src/read.local", notify("src/a.one"), notify("src/b.two"), analytics("src/c.three")},
			[]slot.Ident{analytics("src/c.three"), notify("src/a.one"), "src/read.local", notify("src/b.two")}},
		{"code before a test", []slot.Ident{"test/receipt.test.ts", "src/create.createInvoice"},
			[]slot.Ident{"src/create.createInvoice", "test/receipt.test.ts"}},
		{"another repository's test after this one's code", []slot.Ident{notify("test/a.run"), "src/z.run"},
			[]slot.Ident{"src/z.run", notify("test/a.run")}},
		{"a repository named for tests holds code", []slot.Ident{"src/z.run", slot.Elsewhere("test/kit", "src/a.run")},
			[]slot.Ident{slot.Elsewhere("test/kit", "src/a.run"), "src/z.run"}},
		{"every mark, in the order given",
			[]slot.Ident{"Test/a.run", "tests/b.run", "x/test/c.run", "x/tests/d.run", "e_test.x", "f.test.x", "g_spec.x", "h.spec.x", "latest/z.run", "b.run", "a.run"},
			[]slot.Ident{"latest/z.run", "b.run", "a.run", "Test/a.run", "tests/b.run", "x/test/c.run", "x/tests/d.run", "e_test.x", "f.test.x", "g_spec.x", "h.spec.x"}},
		{"every dotted mark, in the order given",
			[]slot.Ident{"test.pay.run", "Tests.pay.run", "app.test_pay.run", "app.tests.pay.run", notify("tests.pay.run"),
				"latest.pay.run", "app.contests.run", "app.latest_pay.run", "app.testing.run"},
			[]slot.Ident{"latest.pay.run", "app.contests.run", "app.latest_pay.run", "app.testing.run",
				notify("tests.pay.run"), "test.pay.run", "Tests.pay.run", "app.test_pay.run", "app.tests.pay.run"}},
	} {
		in := slices.Clone(c.ids)
		if got := orderEndpoints(in); !slices.Equal(got, c.out) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.out)
		}
		if !slices.Equal(in, c.ids) {
			t.Errorf("%s: the endpoints given were changed: %q", c.name, in)
		}
	}
}

// TestEndpoints_BothHubsTakeTheOrder: a table's writers and readers and a
// contract's providers and users are each in that order. In each the test's
// file was asserted first and its id sorts first. Break: leave any one of
// the four as the graph gives it.
func TestEndpoints_BothHubsTakeTheOrder(t *testing.T) {
	f := newFx()
	test := f.file("a", "a/test/receipt.test.ts", fxC1)
	src := f.file("src", "src/create.ts", fxC1)
	code := f.sym(src, "src", "func", "src/create.createInvoice", fxC1, nil)
	table, event := graph.TableID("invoices"), graph.ID("contract:event:?:invoice.created")
	for hub, preds := range map[graph.ID][]graph.Pred{
		table: {graph.Writes, graph.Reads},
		event: {graph.Publishes, graph.Subscribes},
	} {
		kind := "table"
		if hub == event {
			kind = "contract"
		}
		f.s.AssertNode(graph.Node{ID: hub, Kind: kind, Rev: fxC1})
		for _, p := range preds {
			f.edge(test, p, hub, fxC1, nil)
			f.edge(code, p, hub, fxC1, nil)
		}
	}
	want := []slot.Ident{"src/create.createInvoice", "a/test/receipt.test.ts"}
	tf := tableFact(f.s, fxC1, Line{Key: table}, nil)
	cf := contractFact(f.s, fxC1, Line{Key: event}, nil)
	for name, got := range map[string][]slot.Ident{"writers": tf.Writers, "readers": tf.Readers, "providers": cf.Providers, "users": cf.Users} {
		if !slices.Equal(got, want) {
			t.Errorf("%s %q, want %q", name, got, want)
		}
	}
}
