package slot

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The contract line of the graph brief: an event or a route with the code
// that provides it and the code that uses it, some of it another
// repository's of the workspace (Elsewhere), which the index joined to the
// contract as it joins a table's writers and readers. It is the one road
// from this repository to a subscriber or a caller it cannot read. Split
// from graph.go for Law 10.

// KindContract is a contract line's kind (GraphLine.Kind).
const KindContract = "contract"

// The contract kinds a line names, as the graph's contract ids spell them.
const (
	ContractEvent = "event"
	ContractHTTP  = "http"
)

// ContractKind is whether a contract line has a form for kind.
func ContractKind(kind string) bool { return kind == ContractEvent || kind == ContractHTTP }

// ContractName is an event's topic or a route as the graph holds it: a
// topic is one word (invoice.paid, order-created); a route is its method,
// then ':' (the graph's canonical form, GET:/items/{}) or a space, then
// its path. A repository names it, so it renders inside a quote, and it is
// screened as a knowledge id is: the secret checks, no host, no URL scheme
// and none of the four banned words, since a topic is free text a
// repository chose.
type ContractName string

var contractNameRE = &lazyRegexp{pattern: `^(?:[A-Z]{1,10}[: ])?[A-Za-z0-9_/][A-Za-z0-9_./:{}*-]{0,127}$`}

// contractMethodRE is a route's method and the ':' after it.
var contractMethodRE = &lazyRegexp{pattern: `^[A-Z]{1,10}:`}

func (n ContractName) Validate() error {
	s := string(n)
	if err := charset("contract name", s, contractNameRE); err != nil {
		return err
	}
	if err := screened("contract name", s); err != nil {
		return err
	}
	if err := RefuseHosts(s); err != nil {
		return err
	}
	if urlSchemeRE.get().MatchString(s) {
		return errors.New("slot: contract name holds a URL scheme")
	}
	if w, ok := firstWordOf(s, approvedBanned); ok {
		return fmt.Errorf("slot: contract name holds the banned word %q", w)
	}
	return nil
}

// Text is the name in its quote. A ContractName is a part of a contract
// line and no slot of its own, so it has no bind.
func (n ContractName) Text() string { return quoted(string(n)) }

// routeText is a route's name in its quote with its method and path a
// space apart: 'GET /items/{}' for the graph's GET:/items/{}, so no route
// reads as a URL's scheme. An event's topic renders as it is (Text).
func (n ContractName) routeText() string {
	s := string(n)
	if m := contractMethodRE.get().FindString(s); m != "" {
		s = m[:len(m)-1] + " " + s[len(m):]
	}
	return quoted(s)
}

// ContractFact is a contract of the brief with the code that provides it
// (publishes the event, exposes the route) and the code that uses it
// (subscribes to it, consumes it), some of it another repository's
// (Elsewhere). Kind is ContractEvent or ContractHTTP. A line's counts hold
// the providers left out under Writers and the users under Readers.
type ContractFact struct {
	Kind      string
	Name      ContractName
	Providers []Ident
	Users     []Ident
	Lessons   []KnowledgeID
}

// NewContractLine is a line for f.
func NewContractLine(f ContractFact) GraphLine { return GraphLine{contract: &f} }

// Contract is the line's contract fact and whether it is of that kind; in
// the record form (Record) its lists are empty and its name "".
func (l GraphLine) Contract() (ContractFact, bool) {
	if l.contract == nil {
		return ContractFact{}, false
	}
	return *l.contract, true
}

// validateEnd is Validate for a contract's provider or user: another
// repository's as a table line's writer is (validateUser), this
// repository's as an identifier or as the path-shaped name a symbol has
// where its unit is a file (src/events.publishInvoicePaid).
func (i Ident) validateEnd() error {
	if _, _, ok := i.elsewhere(); ok || i.Validate() == nil {
		return i.validateUser()
	}
	return Path(i).Validate()
}

func (f ContractFact) validate() error {
	if !ContractKind(f.Kind) {
		return errors.New("slot: contract line has a kind outside event and http")
	}
	if err := f.Name.Validate(); err != nil {
		return err
	}
	for _, it := range slices.Concat(f.Providers, f.Users) {
		if err := it.validateEnd(); err != nil {
			return err
		}
	}
	return validIDs(f.Lessons)
}

// bindContract is bind for a contract line: the kind and the name the line
// stands on refuse it; an end a check refuses is left out and counted.
func (l GraphLine) bindContract() (Value, error) {
	c, m := *l.contract, l.more
	if !ContractKind(c.Kind) {
		return nil, errors.New("slot: contract line has a kind outside event and http")
	}
	if err := c.Name.Validate(); err != nil {
		return nil, err
	}
	c.Providers, m.Writers = keptNames(c.Providers, m.Writers, maxLineIdents, Ident.validateEnd)
	c.Users, m.Readers = keptNames(c.Users, m.Readers, maxLineIdents, Ident.validateEnd)
	c.Lessons, m.Lessons = keptIDs(c.Lessons, m.Lessons)
	return GraphLine{contract: &c, more: m}, nil
}

// recordContract is Record for a contract line: its kind, a word of the
// two, and its lessons kept; the name left out and each end counted.
func (l GraphLine) recordContract(out GraphLine) GraphLine {
	c := *l.contract
	out.more.Writers += len(c.Providers)
	out.more.Readers += len(c.Users)
	out.contract = &ContractFact{Kind: c.Kind, Lessons: slices.Clone(c.Lessons)}
	return out
}

// validateRecord checks a contract line's record form: its kind and its
// lessons, and no name of the contract or of an end.
func (f ContractFact) validateRecord() error {
	if f.Name != "" || len(f.Providers)+len(f.Users) > 0 {
		return errors.New("slot: keyed graph line holds a contract's name or a name")
	}
	if !ContractKind(f.Kind) {
		return errors.New("slot: contract line has a kind outside event and http")
	}
	return validIDs(f.Lessons)
}

// contractWords is how a contract line of kind names itself, its record
// form, and the verbs and nouns of its two ends.
func contractWords(kind string) (noun, onRecord, provided, providers, used, users string) {
	if kind == ContractHTTP {
		return "route", "a route on record", "is exposed by", "providers", "is consumed by", "consumers"
	}
	return "event", "an event on record", "is published by", "publishers", "is subscribed to by", "subscribers"
}

func (l GraphLine) contractText() string {
	c, m := *l.contract, l.more
	noun, onRecord, provided, providers, used, users := contractWords(c.Kind)
	head := noun + " " + c.Name.Text()
	if c.Kind == ContractHTTP {
		head = noun + " " + c.Name.routeText()
	}
	if l.keyed {
		head = onRecord
	}
	var parts []string
	if p := phrase(provided, userTexts(c.Providers), m.Writers, providers); p != "" {
		parts = append(parts, p)
	}
	if p := phrase(used, userTexts(c.Users), m.Readers, users); p != "" {
		parts = append(parts, p)
	}
	if p := applies(c.Lessons, m.Lessons); p != "" {
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return head
	}
	return head + " " + strings.Join(parts, "; ")
}
