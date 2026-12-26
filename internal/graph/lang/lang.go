// Package lang is the one interface a language implements to join the
// platform graph (contracts-v2 section 6.2). The engine never names a
// language; it reads records. A language names itself here and nowhere
// else. A program kind with no Resolver is named here too (ProgramKind),
// as a file kind a request can name, not as a language the graph reads;
// and a file kind no language reads at all is named in the kinds table
// (NonSource).
package lang

import (
	"slices"
	"sync"

	"github.com/altrace-ai/rashomon/internal/graph"
)

// Resolver is what a language supplies, in three phases. Extract is the
// full extractor, run by the index out of band, and may start a process.
// Configuration is the named step a Registry runs once per root when it
// returns the resolver for a path the resolver claims (RegisterConfigured,
// Claim): one capped read of that root's configuration, the only read the
// hook-side phases make, its error returned to the caller. Overlay is the
// reduced extractor run inside a hook over one file's post-edit content,
// on the resolver the configuration returned, and may not start a process,
// open a socket or read a file; Claims and Unit read nothing either.
// OverlayCarried is the set of predicates Overlay emits, so an overlay
// replaces the index's edges of exactly those predicates and leaves the
// rest standing. A language whose Overlay returns nil, nil is admitted
// without overlays: its OverlayCarried returns nil, its overlays replace no
// index edge, and every line about its files says so.
type Resolver interface {
	Lang() string
	Claims(root, rel string) bool
	Unit(root, rel string) (graph.ID, bool)
	Extract(root string, files []string, rev graph.Rev) ([]graph.Record, error)
	Overlay(rel string, content []byte, base graph.Rev, seq int64) ([]graph.Record, error)
	OverlayCarried() graph.Carried
}

// InProcess is a Resolver whose Extract reads what a tool of the language
// wrote beforehand, and that can also read the source itself, with no tool
// run: ExtractInProcess is Extract where the tool wrote something, and where
// it wrote nothing the records a parse of files alone gives, none of them
// proven. What the tool wrote and does not read is the error Extract gives.
// An index kept in memory asks it (index.BuildInMemory), and one that is
// written where the person asked for the source (index.BuildFromSource); any
// other asks Extract, so a person is told to run the tool and never handed less
// unasked.
//
// SourceProducer is how an index's header names the reader of the source, and
// ToolRan whether the tool has written under root, by a look at no more than
// the name it writes under.
type InProcess interface {
	ExtractInProcess(root string, files []string, rev graph.Rev) ([]graph.Record, error)
	SourceProducer() string
	ToolRan(root string) bool
}

// Versioned is a Resolver that states the producer of the records it
// writes, the string index.Build names for its language among an index
// header's producers: its extractor and version, joined by a slash. A
// Versioned resolver registered indexed is unindexed under a header whose
// producers name any other string for its language, so the records an
// older version of the reader wrote count as none (Registry.Unindexed).
type Versioned interface {
	Producer() string
}

// Kept is a Resolver that states whether a session's edits of the files it
// claims may be kept in the store's session graph log: true only where the
// consent text names files of its language among what a yes keeps of a
// session. A resolver that states none keeps nothing there
// (Registry.SessionKept), so a new reader keeps nothing until it states so,
// and a test holds each statement to the consent text.
type Kept interface {
	SessionKept() bool
}

// KeptFrom is a Kept resolver that states the first consent scope from
// which a session's edits of its files may be kept, the scope whose screen
// first names files of its language among what a yes keeps, and what the
// session graph log may hold of its records: SessionKeptAttrs is a closed
// list of entries "<record> <kind> <name>", a node's kind ("node file
// digest") or an edge's predicate ("edge calls line") before the attribute
// name, and a record whose kind the list does not name keeps no attribute.
// The list is the resolver's own and the caller only reads it. A resolver
// that states none is kept from the session-content consent alone, every
// attribute it writes kept (Go, whose language the first screen named).
type KeptFrom interface {
	SessionKeptFrom() int
	SessionKeptAttrs() []string
}

// Unwalked is a Resolver that names the files marking a folder inside a
// project that holds none of the project's own files, as pyvenv.cfg marks a
// Python virtual environment: a walk of the project's files (treestate)
// does not enter a folder holding one. A resolver that names none marks
// nothing.
type Unwalked interface {
	UnwalkedMarkers() []string
}

// BareRoot is a Resolver whose language takes a root that holds no
// manifest as one project of its own (pylite's row 4): Bare reports whether
// the root is such a root, names being the names of the files at the root
// and other whether a manifest of another language the index reads is among
// them. The session brief counts a bare root's directories by it, so the
// brief and the index read one rule (BRIEF-BARE).
type BareRoot interface {
	Bare(names []string, other bool) bool
}

// Uses is what one extractor's records say of where a symbol, a contract or
// a table is used. Carried is the use predicates it writes for each such
// place it can read in a file it indexed: a predicate it writes for some
// kinds of use alone is not among them. Edited is the ones it writes again
// for one edited file in a hook (OverlayCarried). Whole is the ones of
// Carried that rest on every file of the language at once, not on the file
// an edge is from: which method a call may reach is one, since a type in any
// file can add it. An edit anywhere puts those out of date until the next
// whole reading, and the others in the edited file alone (PF-PL6). Proves is
// whether its calls are proven where its reading decides them. A count of the edges of
// a predicate is a count of the uses only over files whose extractor
// carries it, so an extractor that states nothing carries nothing: a zero
// under it is unknown, never a zero (PF-PL11).
type Uses struct {
	Extractor string
	// Lang optionally scopes this entry when one extractor serves several
	// languages with different carried predicates (empty matches any lang).
	Lang string
	// Suffixes is the endings of the files of Lang the extractor reads, each
	// with its dot, so a file refused, which has no node, is told as one of
	// Lang even where no file of Lang was read. With an empty Lang they say
	// nothing.
	Suffixes []string
	Carried  graph.Carried
	Edited   graph.Carried
	Whole    graph.Carried
	Proves   bool
}

// Stated is a Resolver that states the Uses of each extractor it writes a
// file's node under. A resolver that states none has every count of its
// language's uses unknown.
type Stated interface {
	Uses() []Uses
}

// Uses is what the registered resolvers state of their extractors
// (Stated), in the order they were registered.
func (g *Registry) Uses() []Uses {
	var out []Uses
	for _, e := range g.es {
		if s, ok := e.r.(Stated); ok {
			out = append(out, s.Uses()...)
		}
	}
	return out
}

// UnwalkedMarkers is every marker the registered resolvers name
// (Unwalked), each once, in the order they were registered.
func (g *Registry) UnwalkedMarkers() []string {
	var out []string
	for _, e := range g.es {
		u, ok := e.r.(Unwalked)
		if !ok {
			continue
		}
		for _, m := range u.UnwalkedMarkers() {
			if !slices.Contains(out, m) {
				out = append(out, m)
			}
		}
	}
	return out
}

// Named is a Resolver that states its language's name as the person reads
// it in a printed line, "Python" where its Lang is "py". Lang stays the
// language's key in every record, file name and marker; Name is only ever
// printed. A resolver that states none, or states "", is printed by its
// Lang (Registry.Name).
type Named interface {
	Name() string
}

// Registry is an ordered set of resolvers; the first that claims a file
// resolves it. It is built by the caller that wires languages (the index
// command, index.Wire for a hook), never at init. Its entries are values,
// so Register allocates nothing past the growth of the list: a Go Stop
// builds a registry from its producers (index.UnitOf), and the Stop's
// allocation budget counts every allocation it makes. A configured entry's
// step is held by pointer, so a Registry copied by value shares each
// configured resolver and the lock that guards it.
type Registry struct{ es []entry }

// entry is one registered resolver and its configuration step, nil for a
// resolver with none. indexed is a resolver registered by RegisterIndexed.
type entry struct {
	r       Resolver
	st      *step
	indexed bool
}

// step is an entry's configuration step and what it returned for each root
// it ran under.
type step struct {
	configure func(root string) (Resolver, error)
	mu        sync.Mutex
	by        map[string]configured
}

// configured is one run of an entry's configuration step.
type configured struct {
	r   Resolver
	err error
}

// Register appends r, which needs no configuration: Claim returns r itself.
func (g *Registry) Register(r Resolver) { g.es = append(g.es, entry{r: r}) }

// RegisterConfigured appends r with its configuration step. r answers
// Claims and Lang; configure(root) returns the resolver that reads files
// under root, or the error that refused root's configuration. It runs at
// most once per root, on the first Claim of a path r claims under it.
func (g *Registry) RegisterConfigured(r Resolver, configure func(root string) (Resolver, error)) {
	g.es = append(g.es, entry{r: r, st: &step{configure: configure}})
}

// RegisterIndexed is RegisterConfigured for a resolver whose files a hook
// reads only where the index holds records of its language written by this
// version of it: where an index header's producers name none, or, for a
// Versioned resolver, a string other than its own, Unindexed reports the
// language, and the hook builds no overlay of its files there and runs no
// configuration step.
func (g *Registry) RegisterIndexed(r Resolver, configure func(root string) (Resolver, error)) {
	g.es = append(g.es, entry{r: r, st: &step{configure: configure}, indexed: true})
}

// Unindexed is the language of the resolver that claims rel, true where it
// was registered by RegisterIndexed and producers, an index header's, names
// no producer of that language or, for a Versioned resolver, one other than
// the string it states, compared for equality alone, never by prefix or
// order. Any other claimant, and a path none claims, is "" and false. It
// runs no configuration step: the string compared is the registered
// resolver's.
func (g *Registry) Unindexed(root, rel string, producers map[string]string) (string, bool) {
	e, ok := g.claimant(root, rel)
	if !ok || !e.indexed {
		return "", false
	}
	l := e.r.Lang()
	if _, has := producers[l]; !has {
		return l, true
	}
	if v, ok := e.r.(Versioned); ok && producers[l] != v.Producer() {
		return l, true
	}
	return "", false
}

// SessionKept is whether the resolver that claims rel states that a
// session's edits of its files may be kept (Kept), false for a resolver
// that states none and for a path none claims. It runs no configuration
// step: the statement read is the registered resolver's.
func (g *Registry) SessionKept(root, rel string) bool {
	e, ok := g.claimant(root, rel)
	if !ok {
		return false
	}
	k, ok := e.r.(Kept)
	return ok && k.SessionKept()
}

// SessionKeptFrom is the first consent scope from which the resolver that
// claims rel states a session's edits of its files are kept, and its list of
// the attributes kept (KeptFrom): 0 and nil for a resolver that states none
// and for a path none claims. It runs no configuration step: the statement
// read is the registered resolver's.
func (g *Registry) SessionKeptFrom(root, rel string) (int, []string) {
	e, ok := g.claimant(root, rel)
	if !ok {
		return 0, nil
	}
	k, ok := e.r.(KeptFrom)
	if !ok {
		return 0, nil
	}
	return k.SessionKeptFrom(), k.SessionKeptAttrs()
}

// For is the resolver that claims rel, false when none does. It runs no
// configuration step: the resolver is the one registered.
func (g *Registry) For(root, rel string) (Resolver, bool) {
	if e, ok := g.claimant(root, rel); ok {
		return e.r, true
	}
	return nil, false
}

// Claim is the resolver that reads rel under root: the first registered
// resolver that claims rel, configured for root. A resolver with no
// configuration step is returned as registered. With a step, the step's
// resolver for root is returned, or, where the step refused, nil and its
// error, the same on every Claim under that root. false, with no error and
// no step run, when no resolver claims rel.
func (g *Registry) Claim(root, rel string) (Resolver, bool, error) {
	e, ok := g.claimant(root, rel)
	if !ok {
		return nil, false, nil
	}
	if e.st == nil {
		return e.r, true, nil
	}
	c := e.st.at(root)
	if c.err != nil {
		return nil, true, c.err
	}
	return c.r, true, nil
}

// Langs is the registered languages in the order they were registered,
// each once.
func (g *Registry) Langs() []string {
	out := make([]string, 0, len(g.es))
	for _, e := range g.es {
		if l := e.r.Lang(); !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out
}

// Name is the printed name of the language l: the name the first resolver
// registered for l states (Named), else l itself. It allocates nothing.
func (g *Registry) Name(l string) string {
	for _, e := range g.es {
		if e.r.Lang() != l {
			continue
		}
		if n, ok := e.r.(Named); ok {
			if s := n.Name(); s != "" {
				return s
			}
		}
		return l
	}
	return l
}

// Names is Langs, each language by its printed name (Name), in the same
// order.
func (g *Registry) Names() []string {
	out := g.Langs()
	for i, l := range out {
		out[i] = g.Name(l)
	}
	return out
}

// claimant is the first entry whose resolver claims rel, false for none.
func (g *Registry) claimant(root, rel string) (entry, bool) {
	for _, e := range g.es {
		if e.r.Claims(root, rel) {
			return e, true
		}
	}
	return entry{}, false
}

// at is the step's result under root, running the step the first time
// root is asked for and keeping its result, error included, for every
// later ask. The lock is held across the step, so two Claims under one
// root cannot both run it.
func (s *step) at(root string) configured {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.by[root]; ok {
		return c
	}
	r, err := s.configure(root)
	c := configured{r: r, err: err}
	if s.by == nil {
		s.by = map[string]configured{}
	}
	s.by[root] = c
	return c
}
