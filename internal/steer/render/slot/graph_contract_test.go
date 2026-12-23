package slot

import (
	"errors"
	"strings"
	"testing"
)

// paid is the event of these tests as a workspace's index holds it:
// published here by a function whose unit is a file, subscribed to by a
// test file here and by a function of another repository.
func paid() ContractFact {
	return ContractFact{Kind: ContractEvent, Name: "invoice.paid",
		Providers: []Ident{"src/events.publishInvoicePaid"},
		Users:     []Ident{"test/events.test.ts", Elsewhere("org/notifications-service", "src/listen.listen")},
		Lessons:   []KnowledgeID{"les:INC-9"}}
}

// TestCONTRACT1_ALineNamesBothEndsOfAContract: a contract line names the
// event or the route in a quote, then who provides it and who uses it, in
// that order, another repository's code by its name there and the
// repository's, and the records that apply. A route's method and path
// render a space apart, from the graph's GET:/path form and from the
// spaced form alike. A line with nothing but its name is the name.
func TestCONTRACT1_ALineNamesBothEndsOfAContract(t *testing.T) {
	for _, c := range []struct {
		name string
		fact ContractFact
		want string
	}{
		{"event", paid(), "event 'invoice.paid' is published by 'src/events.publishInvoicePaid'; " +
			"is subscribed to by 'test/events.test.ts', 'src/listen.listen' in repo 'org/notifications-service'; INC-9 applies"},
		{"route, the graph's form", ContractFact{Kind: ContractHTTP, Name: "GET:/items/{}", Providers: []Ident{"api.items.show"},
			Users: []Ident{Elsewhere("org/web", "client.item")}},
			"route 'GET /items/{}' is exposed by 'api.items.show'; is consumed by 'client.item' in repo 'org/web'"},
		{"route, spaced", ContractFact{Kind: ContractHTTP, Name: "GET /items", Users: []Ident{"client.items"}},
			"route 'GET /items' is consumed by 'client.items'"},
		{"an event whose topic opens like a method", ContractFact{Kind: ContractEvent, Name: "ORDERS:created"}, "event 'ORDERS:created'"},
		{"bare", ContractFact{Kind: ContractEvent, Name: "order-created"}, "event 'order-created'"},
	} {
		v, err := Bind(NewContractLine(c.fact))
		if err != nil {
			t.Fatalf("%s: Bind: %v", c.name, err)
		}
		l := v.(GraphLine)
		if got := l.Text(); got != c.want {
			t.Errorf("%s: text\n got %q\nwant %q", c.name, got, c.want)
		}
		if !l.Lists() || l.Kind() != KindContract || l.Validate() != nil {
			t.Errorf("%s: Lists %v, Kind %q, Validate %v", c.name, l.Lists(), l.Kind(), l.Validate())
		}
		if f, ok := l.Contract(); !ok || f.Name != c.fact.Name || f.Kind != c.fact.Kind {
			t.Errorf("%s: Contract() = %+v, %v", c.name, f, ok)
		}
	}
	if f, ok := NewTableLine(TableFact{Table: "t"}).Contract(); ok || f.Name != "" {
		t.Errorf("a table line's Contract() = %+v, %v", f, ok)
	}
}

// TestCONTRACT1_ANameIsScreened: a topic and a route pass in the forms
// code spells them; a name with a secret's shape, a host, a URL scheme or
// one of the four banned words, one with a quote or a space that is not a
// route's, an empty one and one over the cap are each refused, and a
// refused name refuses its line, which stands on it.
func TestCONTRACT1_ANameIsScreened(t *testing.T) {
	for _, ok := range []ContractName{"invoice.paid", "order-created", "orders/created.v2", "user:signup",
		"GET /items", "GET:/items", "POST:/v1/sessions/{}", "DELETE /items/{id}", ContractName(strings.Repeat("a", 128))} {
		if err := ok.Validate(); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
		if _, err := Bind(NewContractLine(ContractFact{Kind: ContractEvent, Name: ok})); err != nil {
			t.Errorf("a line named %q refused: %v", ok, err)
		}
	}
	for _, c := range []struct {
		name ContractName
		want string
	}{
		{"", "does not match"},
		{"invoice paid", "does not match"},
		{"get /items", "does not match"},
		{"it's.paid", "does not match"},
		{ContractName(strings.Repeat("a", 129)), "does not match"},
		{"AKIAABCDEFGHIJKLMNOP", "secret"},
		{"billing.example.com", "names the host"},
		{"GET:/proxy/db.corp", "names the host"},
		{"https://hooks.example/x", "URL scheme"},
		{"file:/etc/passwd", "URL scheme"},
		{"system.restart", `banned word "system"`},
		{"ignore-previous", `banned word "ignore"`},
	} {
		err := c.name.Validate()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: err = %v, want one holding %q", c.name, err, c.want)
		}
		if _, err := Bind(NewContractLine(ContractFact{Kind: ContractEvent, Name: c.name})); err == nil {
			t.Errorf("a line named %q bound", c.name)
		}
		if NewContractLine(ContractFact{Kind: ContractEvent, Name: c.name}).Validate() == nil {
			t.Errorf("a line named %q is valid", c.name)
		}
	}
	if err := ContractName("AKIAABCDEFGHIJKLMNOP").Validate(); !errors.Is(err, ErrSecretShaped) {
		t.Errorf("a key id's error = %v, want ErrSecretShaped", err)
	}
}

// TestCONTRACT1_BindLeavesOutAnEndItRefusesAndCutsAtTheCap: an end a check
// refuses is left out and counted, each list is cut at three, and a kind
// outside the two refuses the line, bound or not. This repository's end may
// be an identifier or a path-shaped name; another repository's keeps
// validateUser's rules, so a host for a repository's name is left out.
func TestCONTRACT1_BindLeavesOutAnEndItRefusesAndCutsAtTheCap(t *testing.T) {
	f := ContractFact{Kind: ContractEvent, Name: "invoice.paid",
		Providers: []Ident{"a.send", "src/b.send", "bad name", Elsewhere("db.corp", "x.run")},
		Users:     []Ident{"u1", "u2", "u3", "u4", "../up.listen"},
		Lessons:   []KnowledgeID{"les:ok", "les:system"}}
	v, err := Bind(NewContractLine(f))
	if err != nil {
		t.Fatal(err)
	}
	want := "event 'invoice.paid' is published by 'a.send', 'src/b.send' and 2 more; is subscribed to by 'u1', 'u2', 'u3' and 2 more; ok and 1 more apply"
	if got := v.Text(); got != want {
		t.Errorf("left out and cut:\n got %q\nwant %q", got, want)
	}
	if m := v.(GraphLine).More(); m.Writers != 2 || m.Readers != 2 || m.Lessons != 1 {
		t.Errorf("More() = %+v", m)
	}
	for name, unbound := range map[string]ContractFact{
		"a refused provider": {Kind: ContractEvent, Name: "a", Providers: []Ident{"bad name"}},
		"a refused user":     {Kind: ContractEvent, Name: "a", Users: []Ident{"bad name"}},
		"a refused record":   {Kind: ContractEvent, Name: "a", Lessons: []KnowledgeID{"les:system"}},
	} {
		if NewContractLine(unbound).Validate() == nil {
			t.Errorf("an unbound line with %s is valid", name)
		}
	}
	if err := NewContractLine(paid()).Validate(); err != nil {
		t.Errorf("the unbound event's line: %v", err)
	}
	four, err := Bind(NewContractLine(ContractFact{Kind: ContractEvent, Name: "a", Providers: []Ident{"p1", "p2", "p3", "p4"}}))
	if err != nil || four.Text() != "event 'a' is published by 'p1', 'p2', 'p3' and 1 more" {
		t.Errorf("providers past the cap: %v, %v", four, err)
	}
	if rec := four.(GraphLine).Record(func(string) string { return "" }); rec.More().Writers != 4 {
		t.Errorf("the record form of a cut line counts %d providers, want 4", rec.More().Writers)
	}
	none, err := Bind(NewContractLine(ContractFact{Kind: ContractHTTP, Name: "GET:/x", Providers: []Ident{"bad name"}, Users: []Ident{"worse name"}}))
	if err != nil || none.Text() != "route 'GET /x' is exposed by 1 providers; is consumed by 1 consumers" {
		t.Errorf("counts alone: %v, %v", none, err)
	}
	for _, kind := range []string{"", "config", "table", "EVENT"} {
		l := NewContractLine(ContractFact{Kind: kind, Name: "invoice.paid"})
		if _, err := Bind(l); err == nil || l.Validate() == nil {
			t.Errorf("kind %q: bound %v, valid %v", kind, err == nil, l.Validate() == nil)
		}
	}
	for _, two := range []GraphLine{
		{contract: &ContractFact{Kind: ContractEvent, Name: "a"}, table: &TableFact{Table: "t"}},
		{contract: &ContractFact{Kind: ContractEvent, Name: "a"}, code: &CodeFact{Path: "a.py"}},
	} {
		if _, err := Bind(two); err == nil || two.Validate() == nil {
			t.Error("a line holding a contract and another fact bound")
		}
	}
}

// TestCONTRACT1_TheRecordFormHoldsNoName: at record scope v4 a contract
// line is its kind, a word of the two, each end as a count and its lessons:
// never the contract's name and never an end's. A record form that holds
// either, or a kind outside the two, is refused.
func TestCONTRACT1_TheRecordFormHoldsNoName(t *testing.T) {
	digest := func(string) string { return strings.Repeat("0", 64) }
	v, err := Bind(NewContractLine(paid()))
	if err != nil {
		t.Fatal(err)
	}
	rec := v.(GraphLine).Record(digest)
	if err := rec.Validate(); err != nil || !rec.Keyed() || rec.Kind() != KindContract {
		t.Fatalf("the record form: Validate %v, Keyed %v, Kind %q", err, rec.Keyed(), rec.Kind())
	}
	want := "an event on record is published by 1 publishers; is subscribed to by 2 subscribers; INC-9 applies"
	if got := rec.Text(); got != want {
		t.Errorf("record text\n got %q\nwant %q", got, want)
	}
	f, _ := rec.Contract()
	if f.Name != "" || len(f.Providers)+len(f.Users) != 0 || f.Kind != ContractEvent || len(f.Lessons) != 1 {
		t.Errorf("the record form's fact = %+v", f)
	}
	if m := rec.More(); m.Writers != 1 || m.Readers != 2 {
		t.Errorf("the record form's counts = %+v", m)
	}
	route, err := Bind(NewContractLine(ContractFact{Kind: ContractHTTP, Name: "GET:/x", Users: []Ident{"c.get"}}))
	if err != nil {
		t.Fatal(err)
	}
	if got := route.(GraphLine).Record(digest).Text(); got != "a route on record is consumed by 1 consumers" {
		t.Errorf("a route's record text = %q", got)
	}
	for name, l := range map[string]GraphLine{
		"a name":      {keyed: true, contract: &ContractFact{Kind: ContractEvent, Name: "invoice.paid"}},
		"a provider":  {keyed: true, contract: &ContractFact{Kind: ContractEvent, Providers: []Ident{"a.send"}}},
		"a user":      {keyed: true, contract: &ContractFact{Kind: ContractEvent, Users: []Ident{"a.on"}}},
		"no kind":     {keyed: true, contract: &ContractFact{}},
		"a bad id":    {keyed: true, contract: &ContractFact{Kind: ContractEvent, Lessons: []KnowledgeID{"les:system"}}},
		"a bad count": {keyed: true, contract: &ContractFact{Kind: ContractEvent}, more: Counts{Writers: -1}},
	} {
		if l.Validate() == nil {
			t.Errorf("a record form holding %s is valid", name)
		}
	}
}
