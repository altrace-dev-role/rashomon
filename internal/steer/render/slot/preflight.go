package slot

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// The preflight note's slot types (internal/intent): lists that may be empty
// and then read "none", because a preflight line prints whether or not its
// source had anything to say. What a repository or a spec names is quoted
// and screened; an item that fails a check a repository can fail is left out
// and counted, never rendered, and the counts the producer passes (items
// given earlier, rules an untrusted spec holds, gates learned) are numbers,
// never text from their source.

// cut keeps the first maxListedPaths items and counts the rest into more.
func cut[T any](items []T, more int) ([]T, int) {
	if len(items) > maxListedPaths {
		return items[:maxListedPaths], more + len(items) - maxListedPaths
	}
	return items, more
}

// listText is a preflight list as it renders: the listed items joined by sep
// and "and {k} more", or "{k} left out" when none is listed but some were
// counted, then each non-empty tail; "none" when there is nothing at all.
func listText(items []string, sep string, more int, tails ...string) string {
	var parts []string
	switch {
	case len(items) > 0 && more > 0:
		parts = append(parts, strings.Join(items, sep)+" and "+strconv.Itoa(more)+" more")
	case len(items) > 0:
		parts = append(parts, strings.Join(items, sep))
	case more > 0:
		parts = append(parts, strconv.Itoa(more)+" left out")
	}
	for _, t := range tails {
		if t != "" {
			parts = append(parts, t)
		}
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, "; ")
}

// countTail is "{n} {words}", or empty for no n.
func countTail(n int, words string) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n) + " " + words
}

// negative refuses a list whose counts are below their floors.
func negative(slot string, counts ...int) error {
	for _, n := range counts {
		if n < 0 {
			return fmt.Errorf("slot: %s has a negative count", slot)
		}
	}
	return nil
}

// trustOf checks that e is a value of EnumTrust, not of another table.
func trustOf(slot string, e Enum) error {
	if e.table != EnumTrust {
		return fmt.Errorf("slot: %s trust is not from the trust table", slot)
	}
	return e.Validate()
}

// PathSet is the paths a preflight line names: Path's checks, at most three
// listed, a secret-shaped path left out and counted, and the paths an earlier
// note of the session named as a count. Unlike PathList it may be empty.
type PathSet struct {
	paths   []Path
	more    int
	earlier int
	// digests is the record form (PREFLIGHT1b): at record scope v4 the steer
	// line holds each named path as a keyed digest, never the path, and its
	// text is the count. paths is then empty.
	digests []string
}

// NewPathSet lists paths, with more the named paths beyond them and earlier
// the paths an earlier note of the session already gave.
func NewPathSet(paths []Path, more, earlier int) PathSet {
	return PathSet{paths: slices.Clone(paths), more: more, earlier: earlier}
}

// NewDigestPathSet is the record form of a path set at record scope v4: the
// keyed digests of the named paths (intent's digest, 64 lowercase hex each),
// with more and earlier as NewPathSet's. It renders as counts and never
// carries a path.
func NewDigestPathSet(digests []string, more, earlier int) PathSet {
	return PathSet{digests: slices.Clone(digests), more: more, earlier: earlier}
}

// Digests returns a copy of the keyed digests of the record form, nil for the
// plain form.
func (s PathSet) Digests() []string { return slices.Clone(s.digests) }

// digestShaped reports a 64-character lowercase hex string.
func digestShaped(d string) bool {
	if len(d) != 64 {
		return false
	}
	for i := 0; i < len(d); i++ {
		if c := d[i]; !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func (s PathSet) Paths() []Path { return slices.Clone(s.paths) }
func (s PathSet) More() int     { return s.more }
func (s PathSet) Earlier() int  { return s.earlier }

func (s PathSet) Validate() error {
	if err := negative("path set", s.more, s.earlier); err != nil {
		return err
	}
	if len(s.digests) > 0 && len(s.paths) > 0 {
		return errors.New("slot: path set holds both paths and digests")
	}
	for _, d := range s.digests {
		if !digestShaped(d) {
			return errors.New("slot: path set digest is not 64 lowercase hex")
		}
	}
	for _, p := range s.paths {
		if err := p.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func (s PathSet) Text() string {
	if len(s.digests) > 0 {
		n := ""
		if c := len(s.digests) + s.more; c > 0 {
			n = strconv.Itoa(c)
		}
		return listText(nil, ", ", 0, n, countTail(s.earlier, "given earlier"))
	}
	shown, more := cut(s.paths, s.more)
	texts := make([]string, len(shown))
	for i, p := range shown {
		texts[i] = p.Text()
	}
	return listText(texts, ", ", more, countTail(s.earlier, "given earlier"))
}

// bind leaves out and counts a secret-shaped path; a path of any other wrong
// shape refuses the set, as it does PathList.
func (s PathSet) bind() (Value, error) {
	if err := negative("path set", s.more, s.earlier); err != nil {
		return nil, err
	}
	if len(s.digests) > 0 {
		return checked(s, s.Validate())
	}
	kept, more := make([]Path, 0, len(s.paths)), s.more
	for _, p := range s.paths {
		err := p.Validate()
		switch {
		case errors.Is(err, ErrSecretShaped):
			more++
		case err != nil:
			return nil, err
		default:
			kept = append(kept, p)
		}
	}
	kept, more = cut(kept, more)
	return PathSet{paths: kept, more: more, earlier: s.earlier}, nil
}

// RuleRef is one spec rule a preflight line names: its id, the trust of the
// spec that holds it, and its why, which renders only when Approved passes.
type RuleRef struct {
	ID    string
	Trust Enum
	Why   Approved
}

// specRuleIDRE is the spec's rule id pattern (spec.idString).
var specRuleIDRE = &lazyRegexp{pattern: `^[a-z0-9][a-z0-9._-]{0,47}$`}

func (r RuleRef) idErr() error {
	if err := charset("rule id", r.ID, specRuleIDRE); err != nil {
		return err
	}
	return screened("rule id", r.ID)
}

func (r RuleRef) text() string {
	s := quoted(r.ID) + " (" + r.Trust.Text() + ")"
	if r.Why != "" && r.Why.Validate() == nil {
		s += " " + r.Why.Text()
	}
	return s
}

// RuleRefs is the rules a preflight line names, at most three listed, then
// the rules an earlier note gave and those an untrusted spec holds, which
// are counted and never quoted.
type RuleRefs struct {
	items    []RuleRef
	more     int
	earlier  int
	withheld int
}

// NewRuleRefs lists items, with more the applying rules beyond them, earlier
// those an earlier note gave and withheld those an untrusted spec holds.
func NewRuleRefs(items []RuleRef, more, earlier, withheld int) RuleRefs {
	return RuleRefs{items: slices.Clone(items), more: more, earlier: earlier, withheld: withheld}
}

func (r RuleRefs) Items() []RuleRef { return slices.Clone(r.items) }
func (r RuleRefs) More() int        { return r.more }
func (r RuleRefs) Earlier() int     { return r.earlier }
func (r RuleRefs) Withheld() int    { return r.withheld }

func (r RuleRefs) Validate() error {
	if err := negative("rule refs", r.more, r.earlier, r.withheld); err != nil {
		return err
	}
	for _, it := range r.items {
		if err := trustOf("rule", it.Trust); err != nil {
			return err
		}
		if err := it.idErr(); err != nil {
			return err
		}
	}
	return nil
}

func (r RuleRefs) Text() string {
	shown, more := cut(r.items, r.more)
	texts := make([]string, len(shown))
	for i, it := range shown {
		texts[i] = it.text()
	}
	return listText(texts, "; ", more, countTail(r.earlier, "given earlier"), countTail(r.withheld, "not shown, spec untrusted"))
}

// bind refuses a trust outside the trust table (the producer's error), leaves
// out and counts an id the spec's pattern or the secret checks refuse, and
// drops a why Approved refuses, so the bound list holds no text that may not
// render.
func (r RuleRefs) bind() (Value, error) {
	if err := negative("rule refs", r.more, r.earlier, r.withheld); err != nil {
		return nil, err
	}
	kept, more := make([]RuleRef, 0, len(r.items)), r.more
	for _, it := range r.items {
		if err := trustOf("rule", it.Trust); err != nil {
			return nil, err
		}
		if it.idErr() != nil {
			more++
			continue
		}
		if it.Why != "" && it.Why.Validate() != nil {
			it.Why = ""
		}
		kept = append(kept, it)
	}
	kept, more = cut(kept, more)
	return RuleRefs{items: kept, more: more, earlier: r.earlier, withheld: r.withheld}, nil
}

// GateRef is one gate a preflight line names: its command words and the
// trust of what declared it.
type GateRef struct {
	Words Gate
	Trust Enum
}

// GateRefs is the gates a preflight line names, at most three listed, then
// how many gate families earlier sessions made required; learned is -1 when
// the project has no index, which reads as none.
type GateRefs struct {
	items   []GateRef
	more    int
	learned int
}

// NewGateRefs lists items, with more the gates beyond them and learned the
// families earlier sessions made required (-1: no index).
func NewGateRefs(items []GateRef, more, learned int) GateRefs {
	return GateRefs{items: slices.Clone(items), more: more, learned: learned}
}

func (g GateRefs) Items() []GateRef { return slices.Clone(g.items) }
func (g GateRefs) More() int        { return g.more }
func (g GateRefs) Learned() int     { return g.learned }

func (g GateRefs) Validate() error {
	if err := negative("gate refs", g.more, g.learned+1); err != nil {
		return err
	}
	for _, it := range g.items {
		if err := trustOf("gate", it.Trust); err != nil {
			return err
		}
		if err := it.Words.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func (g GateRefs) Text() string {
	shown, more := cut(g.items, g.more)
	texts := make([]string, len(shown))
	for i, it := range shown {
		texts[i] = it.Words.Text() + " (" + it.Trust.Text() + ")"
	}
	return listText(texts, "; ", more, countTail(g.learned, "learned from earlier sessions"))
}

// bind refuses a trust outside the trust table and leaves out and counts a
// gate Gate refuses: its words come from a spec or the index.
func (g GateRefs) bind() (Value, error) {
	if err := negative("gate refs", g.more, g.learned+1); err != nil {
		return nil, err
	}
	kept, more := make([]GateRef, 0, len(g.items)), g.more
	for _, it := range g.items {
		if err := trustOf("gate", it.Trust); err != nil {
			return nil, err
		}
		if it.Words.Validate() != nil {
			more++
			continue
		}
		kept = append(kept, it)
	}
	kept, more = cut(kept, more)
	return GateRefs{items: kept, more: more, learned: g.learned}, nil
}

// EnumList is values of one closed table, each at most once, joined by "; "
// because a value may hold a comma; "none" when empty.
type EnumList struct {
	table  EnumTable
	values []string
}

// NewEnumList lists values of table; Validate checks them.
func NewEnumList(table EnumTable, values []string) EnumList {
	return EnumList{table: table, values: slices.Clone(values)}
}

func (l EnumList) Values() []string { return slices.Clone(l.values) }

func (l EnumList) Validate() error {
	for i, v := range l.values {
		if err := NewEnum(l.table, v).Validate(); err != nil {
			return err
		}
		if slices.Contains(l.values[:i], v) {
			return errors.New("slot: enum list names a value twice")
		}
	}
	return nil
}

// Text is what a line prints. The stored values stay the table's literals
// (Values is what the steer line keeps and what ReadDelivered reads back); for
// the evidence kinds the printed words are the person's, one phrase per kind
// (spec.EvidenceKindText), and the "; " join stays because one phrase holds a
// comma.
func (l EnumList) Text() string {
	if len(l.values) == 0 {
		return "none"
	}
	if l.table != EnumEvidenceKinds {
		return strings.Join(l.values, "; ")
	}
	words := make([]string, len(l.values))
	for i, v := range l.values {
		words[i] = spec.EvidenceKindText(v)
	}
	return strings.Join(words, "; ")
}

func (l EnumList) bind() (Value, error) { return checked(l, l.Validate()) }

// SymbolFact is one symbol a preflight line names (PW1b-ON-230 step 3): its
// spelling after its package (F, T, or T.M), the directory of the package
// that declares it, and its direct callers and the packages they are in,
// all from a platform graph read that proves them (internal/platform
// Symbols). Inclusive is the count of its callers by PROVEN or possible
// calls (internal/platform Figures, fan-in), a fact only where InclusiveKnown
// is set; where it is not, the line says nothing of it, never a 0.
type SymbolFact struct {
	Name           string
	Dir            Path
	Callers        int
	Packages       int
	Inclusive      int
	InclusiveKnown bool
}

var symbolNameRE = &lazyRegexp{pattern: `^[A-Za-z_][A-Za-z0-9_]{0,63}(\.[A-Za-z_][A-Za-z0-9_]{0,63})?$`}

// check is the fact's every rule: a Go identifier, or two joined by a dot,
// screened like a path; Dir a Path; counts in range, and packages only
// where there are callers, never more of them. The fan-in is held to its
// range alone, not to the direct callers: the two are read by different
// rules, and a fact left out for a mismatch would cost the line its symbol.
func (f SymbolFact) check() error {
	if err := charset("symbol", f.Name, symbolNameRE); err != nil {
		return err
	}
	if err := denied("symbol", f.Name); err != nil {
		return err
	}
	if len(f.Name) >= entropyMinRun && highEntropy(f.Name) {
		return fmt.Errorf("%w: a symbol fails the entropy test", ErrSecretShaped)
	}
	if err := inRange("callers", f.Callers, 0, maxCount); err != nil {
		return err
	}
	if f.Packages < 0 || f.Packages > f.Callers || f.Callers > 0 && f.Packages == 0 {
		return errors.New("slot: symbol caller packages do not fit its callers")
	}
	if err := inRange("proven or possible callers", f.Inclusive, 0, maxCount); err != nil {
		return err
	}
	return f.Dir.Validate()
}

// text is the fact as the line prints it: the direct callers, then, where
// the fan-in is known, the callers by proven or possible calls. The clause
// is said whenever the fan-in is known, a 0 included, since a known 0 is a
// reading that found no caller in the log and not a symbol that was never
// read; where it is not known the line is as it was before the figure.
func (f SymbolFact) text() string {
	s := quoted(f.Name) + " declared in " + f.Dir.Text()
	if f.Callers == 0 {
		s += ", no direct callers"
	} else {
		pkgs := " packages"
		if f.Packages == 1 {
			pkgs = " package"
		}
		s += ", direct callers " + strconv.Itoa(f.Callers) + " in " + strconv.Itoa(f.Packages) + pkgs
	}
	switch {
	case !f.InclusiveKnown:
		return s
	case f.Inclusive == 0:
		return s + ", no proven or possible callers"
	case f.Inclusive == 1:
		return s + ", 1 proven or possible caller"
	}
	return s + ", " + strconv.Itoa(f.Inclusive) + " proven or possible callers"
}

// SymbolFacts is the symbols a preflight line names, at most three listed,
// one that fails a check left out and counted. Its record form (Counted) is
// the count alone: the names are the request's words, so at record scope
// v4 the steer line holds none of them.
type SymbolFacts struct {
	items   []SymbolFact
	more    int
	counted bool
}

// NewSymbolFacts lists items, with more the symbols beyond them.
func NewSymbolFacts(items []SymbolFact, more int) SymbolFacts {
	return SymbolFacts{items: slices.Clone(items), more: more}
}

// Counted is s's record form: the count of its symbols, no name or path.
func (s SymbolFacts) Counted() SymbolFacts {
	return SymbolFacts{more: len(s.items) + s.more, counted: true}
}

func (s SymbolFacts) Items() []SymbolFact { return slices.Clone(s.items) }
func (s SymbolFacts) More() int           { return s.more }

func (s SymbolFacts) Validate() error {
	if err := negative("symbol facts", s.more); err != nil {
		return err
	}
	if s.counted && len(s.items) > 0 {
		return errors.New("slot: counted symbol facts hold a symbol")
	}
	for _, it := range s.items {
		if err := it.check(); err != nil {
			return err
		}
	}
	return nil
}

func (s SymbolFacts) Text() string {
	if s.counted {
		return listText(nil, "; ", 0, countTail(s.more, "from the platform graph"))
	}
	shown, more := cut(s.items, s.more)
	texts := make([]string, len(shown))
	for i, it := range shown {
		texts[i] = it.text()
	}
	return listText(texts, "; ", more)
}

// bind leaves out and counts a symbol that fails a check: its name is the
// request's and its directory the repository's.
func (s SymbolFacts) bind() (Value, error) {
	if s.counted {
		return checked(s, s.Validate())
	}
	if err := negative("symbol facts", s.more); err != nil {
		return nil, err
	}
	kept, more := make([]SymbolFact, 0, len(s.items)), s.more
	for _, it := range s.items {
		if it.check() != nil {
			more++
			continue
		}
		kept = append(kept, it)
	}
	kept, more = cut(kept, more)
	return SymbolFacts{items: kept, more: more}, nil
}
