package hook

import (
	"bytes"
	"cmp"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// Knowledge trust (rulings 48, 49, 60 to 62, 95 and 117; the director's
// review of 12-02, items 1 to 8): the person's word, given at a terminal by
// `rashomon graph knowledge trust`, that one row recorded in a repository's
// .rashomon folder may reach the agent. A row is any knowledge kind
// (engine.IsKnowledge), from the graph file's "knowledge" list or imported
// under .rashomon/knowledge. Until it is trusted the row is held: every
// reader that sends the index to the agent (the prompt's brief, its unit
// briefs and conflict base, the plan check, the typed graph brief) reads it
// with the row's knowledge versions and its applies_to edges deleted
// (graph.Store.Hold), and the rule path compiles no rule from its disk rows.
// Learned lessons (slot.LessonID) are not rows here.
//
// The adversary is the repository's content: a clone, a pull or a commit
// writes .rashomon/graph.json and .rashomon/knowledge/, and may commit an
// index. It is not a program running as the person, which can read the trust
// key and write this file as it can spec-trust.json (spec/trust.go): the MAC
// is tamper evidence for a file the verb did not write, not a boundary. Its
// input opens with a fixed tag, so a MAC the spec bindings carry under the
// same key never checks here.
const (
	// KnowTrustFile is the bindings file's name under the store root.
	KnowTrustFile = knowledge.TrustFile
	// MaxKnowTrustBytes caps the file on read and on write.
	MaxKnowTrustBytes = 4 << 20
	// knowTrustTag opens the MAC's input.
	knowTrustTag = "rashomon knowledge-trust v1\x00"
	// knowShownTag opens the digest of what the verb showed.
	knowShownTag = "rashomon knowledge-shown v1\x00"
)

// ErrKnowUnsigned is a bindings file whose MAC does not check under the
// store's trust key, one with no key to check it under, or one that is not
// the file the verb writes (over its cap, not its shape). It binds nothing,
// and a trust replaces it.
var ErrKnowUnsigned = errors.New("knowledge: the trust bindings do not carry this store's MAC")

// KnowBinding is one trusted knowledge id of one repository. Repo is the
// index root as baseline.Key names it, so a trust never travels with a
// clone; ID is the node id the index keys the row under (les:B227 for an
// imported row, the graph file's own id for one of its rows). Node is the
// digest of the index node (KnowItem.N), Places its applies_to destinations,
// sorted; Decl is the digest of the disk rows with that node id (KnowItem.D),
// Lists their applies_to lists, each sorted, in the order knowledge.ReadDir
// gives the rows. Places and Lists are kept in the clear, so the verb can show
// the files added and dropped (ruling 117).
type KnowBinding struct {
	Repo      string     `json:"repo"`
	ID        string     `json:"id"`
	Node      string     `json:"node"`
	Places    []string   `json:"places"`
	Decl      string     `json:"decl"`
	Lists     [][]string `json:"lists"`
	BoundAtMS int64      `json:"bound_at_unix_ms"`
}

// KnowBindings is the file's bindings: at most one per repository and id,
// sorted by Repo then ID.
type KnowBindings struct {
	Bindings []KnowBinding
}

// signedKnow is the file's one object: the bindings, and the MAC over the
// tag and their bytes exactly as the file holds them (knowMAC).
type signedKnow struct {
	Bindings json.RawMessage `json:"bindings"`
	MAC      string          `json:"mac"`
}

// ReadKnowBindings reads the bindings file under storeRoot, and the trust
// key beside it only when there is a file to check; the key is never made
// here. A missing file is no binding and no error. A file over its cap, not
// its shape, with no key or whose MAC does not check is ErrKnowUnsigned. The
// person's verbs and the typed graph brief read it so; a hook path reads it
// through KnowBindingsAt, under a TrustedRoot.
func ReadKnowBindings(storeRoot string) (*KnowBindings, error) {
	path := filepath.Join(storeRoot, KnowTrustFile)
	data, err := regfile.ReadCapped(path, MaxKnowTrustBytes)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &KnowBindings{}, nil
	case errors.Is(err, regfile.ErrOverCap):
		return nil, fmt.Errorf("%w: %s is over its %d-byte cap", ErrKnowUnsigned, path, MaxKnowTrustBytes)
	case err != nil:
		return nil, err
	}
	var f signedKnow
	if err := knowDecodeOne(data, &f); err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrKnowUnsigned, path, err)
	}
	key, err := regfile.ReadCapped(filepath.Join(storeRoot, spec.TrustKeyFile), spec.TrustKeyBytes)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s: the trust key: %v", ErrKnowUnsigned, path, err)
	}
	if len(key) != spec.TrustKeyBytes || !hmac.Equal([]byte(f.MAC), []byte(knowMAC(key, f.Bindings))) {
		return nil, fmt.Errorf("%w: %s", ErrKnowUnsigned, path)
	}
	var b KnowBindings
	if err := knowDecodeOne(f.Bindings, &b.Bindings); err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrKnowUnsigned, path, err)
	}
	return &b, nil
}

// KnowBindingsAt is the bindings a hook path reads under root: false for the
// empty TrustedRoot, a session that wrote under the store (TrustRoot, D173),
// which holds every row and says so in the second form (ruling 61); a file
// that cannot be read or does not check is no binding, every row held in the
// first form (fail closed).
func KnowBindingsAt(root TrustedRoot) (*KnowBindings, bool) {
	if root.root == "" {
		return nil, false
	}
	b, err := ReadKnowBindings(root.root)
	if err != nil {
		return &KnowBindings{}, true
	}
	return b, true
}

// WriteKnowBindings writes b as the bindings file under storeRoot
// (store.ReplaceFile: 0600, renamed over the old one), signed under the
// store's trust key, made at the first binding (specTrustKey). Only the
// person's verbs call it: trust, untrust and the person's own import.
func WriteKnowBindings(storeRoot string, b *KnowBindings) error {
	key, err := specTrustKey(storeRoot)
	if err != nil {
		return err
	}
	list := b.Bindings
	if list == nil {
		list = []KnowBinding{}
	}
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	data, err := json.Marshal(signedKnow{Bindings: raw, MAC: knowMAC(key, raw)})
	if err != nil {
		return err
	}
	if data = append(data, '\n'); len(data) > MaxKnowTrustBytes {
		return fmt.Errorf("knowledge: the trust bindings would be over their %d-byte cap; untrust a row first", MaxKnowTrustBytes)
	}
	return store.ReplaceFile(filepath.Join(storeRoot, KnowTrustFile), data)
}

// knowMAC is the hex HMAC-SHA256 under key over the tag and the bindings'
// bytes.
func knowMAC(key, bindings []byte) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(knowTrustTag))
	m.Write(bindings)
	return hex.EncodeToString(m.Sum(nil))
}

// knowDecodeOne decodes data, one JSON value with no field v does not name,
// into v.
func knowDecodeOne(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("data after its one value")
	}
	return nil
}

// Of is the binding of the repository and id, and whether there is one. A
// nil KnowBindings has none.
func (b *KnowBindings) Of(repo, id string) (KnowBinding, bool) {
	if b == nil {
		return KnowBinding{}, false
	}
	i := slices.IndexFunc(b.Bindings, func(x KnowBinding) bool { return x.Repo == repo && x.ID == id })
	if i < 0 {
		return KnowBinding{}, false
	}
	return b.Bindings[i], true
}

// Bind adds x, replacing any binding of its repository and id.
func (b *KnowBindings) Bind(x KnowBinding) {
	b.Unbind(x.Repo, x.ID)
	b.Bindings = append(b.Bindings, x)
	slices.SortFunc(b.Bindings, func(p, q KnowBinding) int {
		return cmp.Or(cmp.Compare(p.Repo, q.Repo), cmp.Compare(p.ID, q.ID))
	})
}

// Unbind removes the binding of the repository and id and reports whether
// there was one.
func (b *KnowBindings) Unbind(repo, id string) bool {
	n := len(b.Bindings)
	b.Bindings = slices.DeleteFunc(b.Bindings, func(x KnowBinding) bool { return x.Repo == repo && x.ID == id })
	return len(b.Bindings) < n
}

// KnowItem is what a reader holds now for one knowledge id: the index node,
// when the latest version a reader at the index's revision admits is of a
// knowledge kind (InIndex); its applies_to destinations (Places, sorted);
// the disk rows with its node id that the index would hold (knowledge.Indexed),
// in ReadDir order; and the four values a binding compares. N and Places are
// empty where the index holds no such node, D and L where there is no row.
type KnowItem struct {
	ID      graph.ID
	Node    graph.Node
	InIndex bool
	Places  []string
	Rows    []knowledge.Row
	N, D    string
	L       [][]string
}

// knowNode is the index node's part of a binding: every field a reader of
// the brief reads (the reflection pin in knowtrust_test.go classes the rest).
type knowNode struct {
	ID     graph.ID
	Kind   string
	Tier   graph.Tier
	Conf   float64
	Status graph.Status
	Attrs  [][2]string
}

// knowDecl is one disk row's part of a binding: every field the rule path,
// the import's index or the verb's screen reads, but the applies_to list,
// which L holds apart so that a rebind of the list does not re-ask for the
// words (the director's 7:57 PM input). InvalidAt is here as well as in the
// index node's attributes, since the index may be older than the file: an edit
// that moves the end of an approval would otherwise extend it until the next
// index. It is left out where the row names no end, so the digest of such a row
// is what it was before the field was read.
type knowDecl struct {
	ID, Kind, Title, Clause, Text string
	SourceFile, SourceRow         string
	Status, Tier                  string
	Evidence                      []string
	Predicates                    []knowledge.Predicate
	InvalidAt                     string `json:",omitempty"`
}

// knowDigest is the hex sha256 of v's JSON.
func knowDigest(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // the types above always encode
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// nodeDigest is N for n.
func nodeDigest(n graph.Node) string {
	k := knowNode{ID: n.ID, Kind: n.Kind, Tier: n.Tier, Conf: n.Conf, Status: n.Status}
	for key, v := range n.Attrs {
		k.Attrs = append(k.Attrs, [2]string{key, v})
	}
	slices.SortFunc(k.Attrs, func(p, q [2]string) int { return cmp.Compare(p[0], q[0]) })
	return knowDigest(k)
}

// declDigest is D for rows, "" for none.
func declDigest(rows []knowledge.Row) string {
	if len(rows) == 0 {
		return ""
	}
	ds := make([]knowDecl, len(rows))
	for i, r := range rows {
		ds[i] = knowDecl{ID: r.ID, Kind: r.Kind, Title: r.Title, Clause: r.Clause, Text: r.Text,
			SourceFile: r.Source.File, SourceRow: r.Source.Row, Status: r.Status, Tier: r.Tier,
			Evidence: r.Evidence, Predicates: r.Predicates, InvalidAt: r.InvalidAt}
	}
	return knowDigest(ds)
}

// KnowState is each knowledge id the index or the disk rows hold, by id: an
// id with a node version of a knowledge kind at any revision, or a disk row
// the index would hold.
func KnowState(s *graph.Store, rev graph.Rev, rows []knowledge.Row) []KnowItem {
	byID := map[graph.ID]*KnowItem{}
	var ids []graph.ID
	item := func(id graph.ID) *KnowItem {
		if it := byID[id]; it != nil {
			return it
		}
		ids = append(ids, id)
		byID[id] = &KnowItem{ID: id}
		return byID[id]
	}
	for _, id := range s.NodeIDs(func(n graph.Node) bool { return engine.IsKnowledge(n.Kind) }) {
		it := item(id)
		if n, ok := s.Node(id, rev); ok && engine.IsKnowledge(n.Kind) {
			it.Node, it.InIndex = n, true
			it.N = nodeDigest(n)
			for _, e := range s.Out(id, rev, graph.AppliesTo) {
				it.Places = append(it.Places, string(e.Dst))
			}
			slices.Sort(it.Places)
		}
	}
	for _, r := range rows {
		if !knowledge.Indexed(r) {
			continue
		}
		it := item(knowledge.NodeID(r.Kind, r.ID))
		it.Rows = append(it.Rows, r)
		l := slices.Clone(r.AppliesTo)
		slices.Sort(l)
		it.L = append(it.L, l)
	}
	out := make([]KnowItem, 0, len(ids))
	for _, id := range ids {
		it := byID[id]
		it.D = declDigest(it.Rows)
		out = append(out, *it)
	}
	slices.SortFunc(out, func(p, q KnowItem) int { return cmp.Compare(p.ID, q.ID) })
	return out
}

// Binding is it as a binding of repo at ms: what the verb writes for a row it
// showed.
func (it KnowItem) Binding(repo string, ms int64) KnowBinding {
	return KnowBinding{Repo: repo, ID: string(it.ID), Node: it.N, Places: knowOr(it.Places), Decl: it.D, Lists: knowOrLists(it.L), BoundAtMS: ms}
}

// IndexAgrees reports whether the index node is the node knowledge.Records
// makes of one of the item's disk rows, compared as a binding compares it
// (N, so Rev and Prov aside). Where it is not, the index is stale or was not
// built from these files, and the verb binds nothing for the id (the
// director's item 4). An item with no disk row, a graph file's row or a
// committed index's, agrees; one the index does not hold does not.
func (it KnowItem) IndexAgrees() bool {
	if !it.InIndex {
		return false
	}
	if len(it.Rows) == 0 {
		return true
	}
	for _, rec := range knowledge.Records(it.Rows, "", it.Node.Rev) {
		if rec.Node == nil || rec.Node.ID != it.ID {
			continue
		}
		// Compared as a store holds it: AssertNode writes an empty status as
		// Asserted, and the index was written through it.
		one := graph.NewStore()
		one.AssertNode(*rec.Node)
		if n, ok := one.Node(it.ID, it.Node.Rev); ok && nodeDigest(n) == it.N {
			return true
		}
	}
	return false
}

func knowOr(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func knowOrLists(l [][]string) [][]string {
	if l == nil {
		return [][]string{}
	}
	out := make([][]string, len(l))
	for i, x := range l {
		out[i] = knowOr(x)
	}
	return out
}

// KnowCheck is the one answer every reader takes for an item (the director's
// item 1): Trusted where a binding of repo and the id holds, the index holds
// the node, and N, Places, D and L all equal it; SameWords where a binding
// holds and N and D equal it but Places or L do not, the third form (ruling
// 117). Bound is whether there is a binding at all.
type KnowCheck struct {
	Trusted, SameWords, Bound bool
}

// Check is it against b for repo.
func (b *KnowBindings) Check(repo string, it KnowItem) KnowCheck {
	x, ok := b.Of(repo, string(it.ID))
	if !ok || !it.InIndex {
		return KnowCheck{Bound: ok}
	}
	words := x.Node == it.N && x.Decl == it.D
	places := slices.Equal(x.Places, knowOr(it.Places)) && slices.EqualFunc(x.Lists, knowOrLists(it.L), slices.Equal[[]string])
	return KnowCheck{Trusted: words && places, SameWords: words && !places, Bound: true}
}

// KnowHold is what HoldKnowledge did. Rows is the disk rows of the trusted
// ids, in ReadDir order: the only rows the rule path compiles. Held is the
// ids the index held as knowledge that are not trusted, but those of
// Changed, the trusted ids whose words are the same and whose places are not
// (ruling 117); each sorted. Targets is each held or changed id's applies_to
// destinations as the index held them before the hold, for the prompt line's
// order. Any is whether the index held a knowledge node.
type KnowHold struct {
	Rows    []knowledge.Row
	Held    []graph.ID
	Changed []graph.ID
	Targets map[graph.ID][]graph.ID
	Any     bool
}

// HoldKnowledge holds, in s, every knowledge id b does not trust for the
// repository repo gives (baseline.Key of the index root): each knowledge-kind
// version of the id is deleted, so a code node's own version under the same
// id stands (the director's item 4), and so is every version of each
// applies_to edge whose source is not a trusted id: one with no node, one of
// a kind that is not knowledge, one held. rows is read only when s holds a
// knowledge node at all: an id the index does not hold is never trusted, so
// with none the rule path has no row to take and the disk is not read; trust
// and repo are read on the same condition. A nil trust, or one that gives
// nil, trusts nothing. The only non-test makers of applies_to edges are
// knowledge.Records and the graph file's rows (index.go), so the hold never
// deletes a code edge.
func HoldKnowledge(s *graph.Store, rev graph.Rev, repo func() string, rows func() []knowledge.Row, trust func() *KnowBindings) KnowHold {
	var h KnowHold
	trusted := map[graph.ID]bool{}
	if ids := s.NodeIDs(func(n graph.Node) bool { return engine.IsKnowledge(n.Kind) }); len(ids) > 0 {
		h.Any = true
		var disk []knowledge.Row
		if rows != nil {
			disk = rows()
		}
		var b *KnowBindings
		if trust != nil {
			b = trust()
		}
		h.Targets = map[graph.ID][]graph.ID{}
		key := repo()
		for _, it := range KnowState(s, rev, disk) {
			c := b.Check(key, it)
			switch {
			case c.Trusted:
				trusted[it.ID] = true
				continue
			case !it.InIndex:
				continue
			case c.SameWords:
				h.Changed = append(h.Changed, it.ID)
			default:
				h.Held = append(h.Held, it.ID)
			}
			for _, p := range it.Places {
				h.Targets[it.ID] = append(h.Targets[it.ID], graph.ID(p))
			}
		}
		for _, r := range disk {
			if knowledge.Indexed(r) && trusted[knowledge.NodeID(r.Kind, r.ID)] {
				h.Rows = append(h.Rows, r)
			}
		}
	}
	s.Hold(func(n graph.Node) bool { return engine.IsKnowledge(n.Kind) && !trusted[n.ID] },
		func(e graph.Edge) bool { return e.Pred == graph.AppliesTo && !trusted[e.Src] })
	return h
}

// KnowShown is the digest of what the verb showed for items, whose first 8
// characters the person types back: every value the bindings it writes
// carry, so a typed prefix answers for those bytes and no others (the
// director's item 6).
func KnowShown(repo string, items []KnowItem) string {
	m := sha256.New()
	m.Write([]byte(knowShownTag))
	b, err := json.Marshal(struct {
		Repo  string
		Items []KnowBinding
	}{Repo: repo, Items: shownBindings(repo, items)})
	if err != nil {
		panic(err)
	}
	m.Write(b)
	return hex.EncodeToString(m.Sum(nil))
}

func shownBindings(repo string, items []KnowItem) []KnowBinding {
	out := make([]KnowBinding, len(items))
	for i, it := range items {
		out[i] = it.Binding(repo, 0)
	}
	return out
}
