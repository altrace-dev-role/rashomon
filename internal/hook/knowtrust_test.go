package hook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

const (
	ktRepo = "/r/one"
	ktRid  = "rid1"
)

var ktRev = graph.RevCommit("C1")

// ktRow is an approved, declared lesson row id applying to the local ids
// in places, spelled as the import spells them (global ids of ktRid).
func ktRow(id string, places ...string) knowledge.Row {
	r := knowledge.Row{Schema: knowledge.Schema, ID: id, Kind: knowledge.KindLesson, Title: "title " + id, Clause: "clause",
		Text: "text", Source: knowledge.Source{File: "lessons.md", Row: id, Digest: "d0"}, Status: knowledge.StatusApproved,
		Tier: knowledge.TierDeclared}
	for _, p := range places {
		r.AppliesTo = append(r.AppliesTo, string(graph.GlobalID(ktRid, graph.ID(p))))
	}
	return r
}

// ktStore is the index knowledge.Records makes of rows, as the import
// writes it.
func ktStore(rows ...knowledge.Row) *graph.Store {
	s := graph.NewStore()
	for _, rec := range knowledge.Records(rows, ktRid, ktRev) {
		if rec.Node != nil {
			s.AssertNode(*rec.Node)
		}
		if rec.Edge != nil {
			s.AssertEdge(*rec.Edge)
		}
	}
	return s
}

// ktBound is bindings that trust each item of rows as KnowState reads
// them from s.
func ktBound(s *graph.Store, rows ...knowledge.Row) *KnowBindings {
	b := &KnowBindings{}
	for _, it := range KnowState(s, ktRev, rows) {
		b.Bind(it.Binding(ktRepo, 1))
	}
	return b
}

func ktHold(s *graph.Store, disk []knowledge.Row, b *KnowBindings) KnowHold {
	return HoldKnowledge(s, ktRev, func() string { return ktRepo }, func() []knowledge.Row { return disk },
		func() *KnowBindings { return b })
}

// TestKnowTrust_EveryFieldIsClassed is the reflection pin the design names:
// each field of a knowledge row is in the declaration digest (DECL, knowDecl),
// in the applies_to lists (PLACE, L), or read by no reader of the brief or
// the rule path (UNREAD); each field of an index node is in the node digest
// (N, knowNode) or UNREAD. A new field fails here until it is classed, so a
// field a reader starts to read cannot change under a binding unseen.
func TestKnowTrust_EveryFieldIsClassed(t *testing.T) {
	const decl, place, node, unread = "DECL", "PLACE", "N", "UNREAD"
	cases := []struct {
		typ   reflect.Type
		class map[string]string
	}{
		{reflect.TypeFor[knowledge.Row](), map[string]string{
			"ID": decl, "Kind": decl, "Title": decl, "Clause": decl, "Text": decl, "Source": decl,
			"Status": decl, "Tier": decl, "Evidence": decl, "Predicates": decl,
			// Indexed reads it to drop a row whose approval has ended.
			"InvalidAt": decl,
			"AppliesTo": place,
			// Read by no brief, rule or index reader: Records makes a node of
			// the DECL fields alone, knowledge.Rules compiles from them and
			// the applies_to list, and nothing outside internal/graph/knowledge
			// reads the others.
			"Schema": unread, "Scope": unread, "Supersedes": unread, "Contradicts": unread, "Tally": unread,
			"ValidFrom": unread, "Steps": unread, "Invariants": unread,
		}},
		{reflect.TypeFor[knowledge.Source](), map[string]string{"File": decl, "Row": decl, "Digest": unread}},
		{reflect.TypeFor[graph.Node](), map[string]string{
			"ID": node, "Kind": node, "Attrs": node, "Tier": node, "Conf": node, "Status": node,
			// A binding outlives a re-index, which writes a new revision and
			// provenance for the same words.
			"Rev": unread, "Prov": unread,
		}},
	}
	for _, c := range cases {
		var names []string
		for i := 0; i < c.typ.NumField(); i++ {
			name := c.typ.Field(i).Name
			names = append(names, name)
			if c.class[name] == "" {
				t.Errorf("%s.%s has no class: put it in the digest or class it UNREAD with the reason", c.typ.Name(), name)
			}
		}
		if len(names) != len(c.class) {
			t.Errorf("%s has fields %v, the classes name %d", c.typ.Name(), names, len(c.class))
		}
	}
	fieldNames := func(typ reflect.Type) []string {
		var out []string
		for i := 0; i < typ.NumField(); i++ {
			out = append(out, typ.Field(i).Name)
		}
		slices.Sort(out)
		return out
	}
	wantDecl := []string{"Clause", "Evidence", "ID", "InvalidAt", "Kind", "Predicates", "SourceFile", "SourceRow", "Status", "Text", "Tier", "Title"}
	if got := fieldNames(reflect.TypeFor[knowDecl]()); !slices.Equal(got, wantDecl) {
		t.Errorf("knowDecl fields = %v, want the DECL fields %v", got, wantDecl)
	}
	wantNode := []string{"Attrs", "Conf", "ID", "Kind", "Status", "Tier"}
	if got := fieldNames(reflect.TypeFor[knowNode]()); !slices.Equal(got, wantNode) {
		t.Errorf("knowNode fields = %v, want the N fields %v", got, wantNode)
	}
}

// TestKnowTrust_DeclDigestMovesWithItsFields: an edit to any DECL field
// moves D; an edit to an UNREAD field or to the applies_to list does not
// (the list is L's, so a rebind of the list does not re-ask for the words).
func TestKnowTrust_DeclDigestMovesWithItsFields(t *testing.T) {
	base := ktRow("B1", "file:a.go")
	d0 := declDigest([]knowledge.Row{base})
	moves := map[string]func(*knowledge.Row){
		"ID":          func(r *knowledge.Row) { r.ID = "B2" },
		"Kind":        func(r *knowledge.Row) { r.Kind = knowledge.KindDecision },
		"Title":       func(r *knowledge.Row) { r.Title = "other" },
		"Clause":      func(r *knowledge.Row) { r.Clause = "other" },
		"Text":        func(r *knowledge.Row) { r.Text = "other" },
		"Source.File": func(r *knowledge.Row) { r.Source.File = "other.md" },
		"Source.Row":  func(r *knowledge.Row) { r.Source.Row = "9" },
		"Status":      func(r *knowledge.Row) { r.Status = knowledge.StatusCandidate },
		"Tier":        func(r *knowledge.Row) { r.Tier = "INFERRED" },
		"Evidence":    func(r *knowledge.Row) { r.Evidence = []string{"run 4"} },
		"Predicates":  func(r *knowledge.Row) { r.Predicates = []knowledge.Predicate{{Kind: "path", Arg: "x"}} },
		"InvalidAt":   func(r *knowledge.Row) { r.InvalidAt = "2099-01-01T00:00:00Z" },
	}
	for name, edit := range moves {
		r := base
		edit(&r)
		if declDigest([]knowledge.Row{r}) == d0 {
			t.Errorf("an edit to %s left D unchanged", name)
		}
	}
	stays := map[string]func(*knowledge.Row){
		"AppliesTo":     func(r *knowledge.Row) { r.AppliesTo = []string{string(graph.GlobalID(ktRid, "file:b.go"))} },
		"Source.Digest": func(r *knowledge.Row) { r.Source.Digest = "d1" },
		"Supersedes":    func(r *knowledge.Row) { r.Supersedes = []string{"B0"} },
		"ValidFrom":     func(r *knowledge.Row) { r.ValidFrom = "2026-01-01" },
	}
	for name, edit := range stays {
		r := base
		edit(&r)
		if declDigest([]knowledge.Row{r}) != d0 {
			t.Errorf("an edit to %s moved D", name)
		}
	}
	if declDigest(nil) != "" {
		t.Error("D of no row is not empty")
	}
}

// TestKnowTrust_AMovedEndIsHeldOverAStaleIndex (H1): the index is built when
// HEAD moves and not when a file is edited, so an edit of a trusted row's
// invalid_at on disk leaves the index node, and N, as they were. The row is
// held all the same, whichever way the end went, and its disk row reaches no
// rule. A row that names no end keeps the digest it had before the field was
// read, so no trust given to one is lost. Break: leave InvalidAt out of
// knowDecl, and the row outlives the approval a person gave.
func TestKnowTrust_AMovedEndIsHeldOverAStaleIndex(t *testing.T) {
	row := ktRow("B1", "file:a.go")
	row.InvalidAt = "2098-01-01T00:00:00Z"
	b := ktBound(ktStore(row), row)
	if h := ktHold(ktStore(row), []knowledge.Row{row}, b); len(h.Rows) != 1 || len(h.Held) != 0 {
		t.Fatalf("premise: the row as it was bound is not trusted: %+v", h)
	}
	for name, end := range map[string]string{"later": "2099-01-01T00:00:00Z", "none": "", "sooner": "2097-01-01T00:00:00Z"} {
		edited := row
		edited.InvalidAt = end
		stale := ktStore(row)
		h := ktHold(stale, []knowledge.Row{edited}, b)
		if len(h.Rows) != 0 || !slices.Equal(h.Held, []graph.ID{"les:B1"}) {
			t.Errorf("an end moved to %s on disk alone: Held %v, %d rows; want les:B1 held and no row", name, h.Held, len(h.Rows))
		}
		if _, ok := stale.Node("les:B1", ktRev); ok {
			t.Errorf("an end moved to %s on disk alone: the index still gives the row's node to a reader", name)
		}
	}
	before := struct {
		ID, Kind, Title, Clause, Text string
		SourceFile, SourceRow         string
		Status, Tier                  string
		Evidence                      []string
		Predicates                    []knowledge.Predicate
	}{ID: "B1", Kind: row.Kind, Title: row.Title, Clause: row.Clause, Text: row.Text, SourceFile: row.Source.File,
		SourceRow: row.Source.Row, Status: row.Status, Tier: row.Tier}
	if got := declDigest([]knowledge.Row{ktRow("B1", "file:a.go")}); got != knowDigest([]any{before}) {
		t.Error("the digest of a row that names no end moved, so every trust given to one is lost")
	}
}

// TestKnowTrust_HoldKeepsOnlyTrustedRows: a trusted row keeps its node, its
// applies_to edge and its disk row; an untrusted row loses its node and
// edge and is Held with its places as Targets. An edit to the words holds
// it; an edit to the places alone holds it as Changed (the third form); a
// binding of another repository, or bindings the caller could not read
// (nil), trusts nothing; disk rows that do not read hold a bound row too.
func TestKnowTrust_HoldKeepsOnlyTrustedRows(t *testing.T) {
	r1, r2 := ktRow("B1", "file:a.go"), ktRow("B2", "file:b.go")
	disk := []knowledge.Row{r1, r2}
	b := ktBound(ktStore(r1), r1)

	s := ktStore(r1, r2)
	h := ktHold(s, disk, b)
	if _, ok := s.Node("les:B1", ktRev); !ok || len(s.Out("les:B1", ktRev, graph.AppliesTo)) != 1 {
		t.Error("the trusted row lost its node or its applies_to edge")
	}
	if _, ok := s.Node("les:B2", ktRev); ok || len(s.Out("les:B2", ktRev, graph.AppliesTo)) != 0 {
		t.Error("the untrusted row kept its node or its applies_to edge")
	}
	if !h.Any || !slices.Equal(h.Held, []graph.ID{"les:B2"}) || len(h.Changed) != 0 {
		t.Errorf("hold = Any %v Held %v Changed %v, want Any, Held [les:B2]", h.Any, h.Held, h.Changed)
	}
	if len(h.Rows) != 1 || h.Rows[0].ID != "B1" {
		t.Errorf("Rows = %+v, want r1 alone", h.Rows)
	}
	if !slices.Equal(h.Targets["les:B2"], []graph.ID{"file:b.go"}) {
		t.Errorf("Targets[les:B2] = %v, want [file:b.go]", h.Targets["les:B2"])
	}

	words := r1
	words.Text = "changed"
	if h := ktHold(ktStore(words), []knowledge.Row{words}, b); !slices.Equal(h.Held, []graph.ID{"les:B1"}) || len(h.Rows) != 0 {
		t.Errorf("words changed: Held %v Rows %d, want les:B1 held, no row", h.Held, len(h.Rows))
	}
	moved := ktRow("B1", "file:c.go")
	if h := ktHold(ktStore(moved), []knowledge.Row{moved}, b); !slices.Equal(h.Changed, []graph.ID{"les:B1"}) || len(h.Held) != 0 || len(h.Rows) != 0 {
		t.Errorf("places moved: Held %v Changed %v Rows %d, want les:B1 changed, no row", h.Held, h.Changed, len(h.Rows))
	}
	if h := ktHold(ktStore(r1), []knowledge.Row{words}, b); !slices.Equal(h.Held, []graph.ID{"les:B1"}) {
		t.Errorf("disk differs from the index: Held %v, want les:B1", h.Held)
	}
	other := HoldKnowledge(ktStore(r1), ktRev, func() string { return "/r/two" }, func() []knowledge.Row { return []knowledge.Row{r1} },
		func() *KnowBindings { return b })
	if !slices.Equal(other.Held, []graph.ID{"les:B1"}) {
		t.Errorf("another repository's binding: Held %v, want les:B1", other.Held)
	}
	if h := ktHold(ktStore(r1), []knowledge.Row{r1}, nil); !slices.Equal(h.Held, []graph.ID{"les:B1"}) {
		t.Errorf("nil bindings: Held %v, want les:B1", h.Held)
	}
	if h := HoldKnowledge(ktStore(r1), ktRev, func() string { return ktRepo }, nil, nil); !slices.Equal(h.Held, []graph.ID{"les:B1"}) {
		t.Errorf("no rows and no trust: Held %v, want les:B1", h.Held)
	}
	if h := ktHold(ktStore(r1), nil, b); !slices.Equal(h.Held, []graph.ID{"les:B1"}) {
		t.Errorf("disk rows that did not read: Held %v, want les:B1", h.Held)
	}
}

// TestKnowTrust_HoldReadsNothingWithoutKnowledge: an index with no
// knowledge node reads no repository key, no disk row and no binding.
func TestKnowTrust_HoldReadsNothingWithoutKnowledge(t *testing.T) {
	s := graph.NewStore()
	s.AssertNode(graph.Node{ID: "file:a.go", Kind: "file", Rev: ktRev})
	read := 0
	h := HoldKnowledge(s, ktRev, func() string { read++; return ktRepo }, func() []knowledge.Row { read++; return nil },
		func() *KnowBindings { read++; return nil })
	if read != 0 || h.Any {
		t.Errorf("reads = %d, Any = %v, want none and false", read, h.Any)
	}
	if _, ok := s.Node("file:a.go", ktRev); !ok {
		t.Error("the code node was held")
	}
}

// TestKnowTrust_HostileIndex: the index is the repository's content. An
// applies_to edge whose source has no node, and one whose source is of a
// kind no list names, are held; a knowledge version written under a code
// node's id, at a later sequence, is held and the code version stands; an
// edge of another predicate from the same source stands.
func TestKnowTrust_HostileIndex(t *testing.T) {
	r1 := ktRow("B1", "file:a.go")
	s := ktStore(r1)
	s.AssertEdge(graph.Edge{Src: "les:ghost", Pred: graph.AppliesTo, Dst: "file:x.go", Rev: ktRev})
	s.AssertEdge(graph.Edge{Src: "les:ghost", Pred: graph.Calls, Dst: "file:x.go", Rev: ktRev})
	s.AssertNode(graph.Node{ID: "odd:1", Kind: "oddkind", Rev: ktRev})
	s.AssertEdge(graph.Edge{Src: "odd:1", Pred: graph.AppliesTo, Dst: "file:y.go", Rev: ktRev})
	s.AssertNode(graph.Node{ID: "file:z.go", Kind: "file", Rev: ktRev})
	s.AssertNode(graph.Node{ID: "file:z.go", Kind: knowledge.KindLesson, Rev: graph.Rev{Kind: ktRev.Kind, Commit: ktRev.Commit, Seq: 5}})

	ktHold(s, []knowledge.Row{r1}, ktBound(ktStore(r1), r1))

	if got := s.Out("les:ghost", ktRev, graph.AppliesTo); len(got) != 0 {
		t.Errorf("an applies_to edge with no source node stands: %+v", got)
	}
	if got := s.Out("les:ghost", ktRev, graph.Calls); len(got) != 1 {
		t.Errorf("the calls edge of the same source = %+v, want it to stand", got)
	}
	if got := s.Out("odd:1", ktRev, graph.AppliesTo); len(got) != 0 {
		t.Errorf("an applies_to edge from an unlisted kind stands: %+v", got)
	}
	if _, ok := s.Node("odd:1", ktRev); !ok {
		t.Error("the unlisted kind's node was held; only its applies_to edge is")
	}
	if ids := s.NodeIDs(func(n graph.Node) bool { return n.Kind == knowledge.KindLesson }); !slices.Equal(ids, []graph.ID{"les:B1"}) {
		t.Errorf("knowledge ids after the hold = %v, want [les:B1]", ids)
	}
	if n, ok := s.Node("file:z.go", ktRev); !ok || n.Kind != "file" {
		t.Errorf("file:z.go = %+v %v, want its code version", n, ok)
	}
	if got := s.Out("les:B1", ktRev, graph.AppliesTo); len(got) != 1 {
		t.Errorf("the trusted row's edge = %+v, want it to stand", got)
	}
}

// TestKnowTrust_IndexAgrees: the index node agrees with the files when
// knowledge.Records of one of the id's disk rows makes the same node; with
// duplicate rows under one id, one agreeing row is enough.
func TestKnowTrust_IndexAgrees(t *testing.T) {
	r1 := ktRow("B1", "file:a.go")
	stale := r1
	stale.Title = "edited after the index"
	s := ktStore(r1)
	one := func(rows ...knowledge.Row) KnowItem { return KnowState(s, ktRev, rows)[0] }
	if !one(r1).IndexAgrees() {
		t.Error("the index built from the row does not agree with it")
	}
	if one(stale).IndexAgrees() {
		t.Error("an index older than the row's words agrees")
	}
	if !one(stale, r1).IndexAgrees() {
		t.Error("with duplicate rows, one of which agrees, the index does not agree")
	}
	if !one().IndexAgrees() {
		t.Error("an id with no disk row (a graph file's row) does not agree")
	}
	if KnowState(graph.NewStore(), ktRev, []knowledge.Row{r1})[0].IndexAgrees() {
		t.Error("an id the index does not hold agrees")
	}
}

// TestKnowTrust_FileCarriesItsOwnTag: the bindings read back as written,
// 0600; a MAC over the same bytes under the same key with no tag (the
// spec bindings' form) does not check, nor does an edited file or one with
// no key; KnowBindingsAt fails closed on each, and is false for the empty
// root.
func TestKnowTrust_FileCarriesItsOwnTag(t *testing.T) {
	root := t.TempDir()
	if b, err := ReadKnowBindings(root); err != nil || len(b.Bindings) != 0 {
		t.Fatalf("no file: %+v, %v, want no binding and no error", b, err)
	}
	b := &KnowBindings{}
	b.Bind(KnowBinding{Repo: ktRepo, ID: "les:B1", Node: "n", Places: []string{"file:a.go"}, Decl: "d", Lists: [][]string{{"x"}}, BoundAtMS: 1})
	if err := WriteKnowBindings(root, b); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, KnowTrustFile)
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("stat = %v, %v, want mode 0600", fi, err)
	}
	got, err := ReadKnowBindings(root)
	if err != nil || !reflect.DeepEqual(got, b) {
		t.Fatalf("read back = %+v, %v, want %+v", got, err, b)
	}

	key, err := os.ReadFile(filepath.Join(root, spec.TrustKeyFile))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(b.Bindings)
	if err != nil {
		t.Fatal(err)
	}
	untagged := hmac.New(sha256.New, key)
	untagged.Write(raw)
	forged, err := json.Marshal(signedKnow{Bindings: raw, MAC: hex.EncodeToString(untagged.Sum(nil))})
	if err != nil {
		t.Fatal(err)
	}
	edited, err := json.Marshal(signedKnow{Bindings: []byte(`[]`), MAC: knowMAC(key, raw)})
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"untagged MAC": forged, "edited bindings": edited} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadKnowBindings(root); !errors.Is(err, ErrKnowUnsigned) {
			t.Errorf("%s: err = %v, want ErrKnowUnsigned", name, err)
		}
		if got, ok := KnowBindingsAt(TrustedRoot{root: root}); !ok || got == nil || len(got.Bindings) != 0 {
			t.Errorf("%s: KnowBindingsAt = %+v %v, want no binding, true", name, got, ok)
		}
	}
	if err := WriteKnowBindings(root, b); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, spec.TrustKeyFile)); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadKnowBindings(root); !errors.Is(err, ErrKnowUnsigned) {
		t.Errorf("no key: err = %v, want ErrKnowUnsigned", err)
	}
	if got, ok := KnowBindingsAt(TrustedRoot{}); ok || got != nil {
		t.Errorf("empty root: %+v %v, want nil, false", got, ok)
	}
}

// TestKnowTrust_CheckForms: Check is Trusted on all four values, SameWords
// when N and D hold and a place list does not, and Bound alone otherwise;
// an id the index does not hold is never trusted.
func TestKnowTrust_CheckForms(t *testing.T) {
	r1 := ktRow("B1", "file:a.go")
	s := ktStore(r1)
	it := KnowState(s, ktRev, []knowledge.Row{r1})[0]
	b := &KnowBindings{}
	b.Bind(it.Binding(ktRepo, 1))
	if c := b.Check(ktRepo, it); c != (KnowCheck{Trusted: true, Bound: true}) {
		t.Errorf("same item: %+v", c)
	}
	moved := it
	moved.L = [][]string{{"elsewhere"}}
	if c := b.Check(ktRepo, moved); c != (KnowCheck{SameWords: true, Bound: true}) {
		t.Errorf("list moved: %+v", c)
	}
	worded := it
	worded.D = "other"
	if c := b.Check(ktRepo, worded); c != (KnowCheck{Bound: true}) {
		t.Errorf("words moved: %+v", c)
	}
	gone := it
	gone.InIndex = false
	if c := b.Check(ktRepo, gone); c.Trusted || c.SameWords || !c.Bound {
		t.Errorf("not in the index: %+v", c)
	}
	if c := b.Check("/r/two", it); c != (KnowCheck{}) {
		t.Errorf("another repository: %+v", c)
	}
	if !b.Unbind(ktRepo, "les:B1") || b.Unbind(ktRepo, "les:B1") {
		t.Error("Unbind did not report the one binding once")
	}
}
