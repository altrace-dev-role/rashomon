package main

import (
	"bufio"
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// knowTerminal opens the terminal the rows are shown and the answer typed
// on; a test replaces it.
var knowTerminal = openTerminal

// knowTrust is the knowledge bindings a brief reads, read on first use, and
// whether there are any to read: false where the session wrote under the
// store (hook.KnowBindingsAt), which holds every row in the second form.
type knowTrust func() (*hook.KnowBindings, bool)

// The prompt line's forms (rulings 60, 61 and 117), each the key of its
// markers (store.HeldNoticeName).
const (
	knowFormHeld    = "held"
	knowFormChanged = "changed"
)

// knowWroteLine is the second form (ruling 61): this session wrote under the
// store, so no binding is read and no row is sent, once per session.
const knowWroteLine = "rashomon: this session wrote inside rashomon's own store, so nothing recorded\n" +
	"in this repository's .rashomon folder is sent to the agent until a new session."

// knowMaxIDs is the most ids the prompt line's command names (ruling 60).
const knowMaxIDs = 8

// knowView is what the person's verbs read: the store, its bindings, the
// index root as the binding keys it (baseline.Key), the index's repository
// id, which the rows' applies_to lists name, and each knowledge id the index
// or the disk rows hold.
type knowView struct {
	st    *store.Store
	b     *hook.KnowBindings
	repo  string
	rid   string
	items []hook.KnowItem
}

// loadKnowView reads the index at or above the working directory, its rows
// under .rashomon/knowledge, the store and its bindings: one read, so the
// screen shows and the bind writes the same values (the director's item 6).
// A bindings file that does not check is said once on stdout and binds
// nothing.
func loadKnowView(stdout io.Writer) (knowView, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return knowView{}, err
	}
	root := graph.FindIndex(cwd)
	if root == "" {
		return knowView{}, errors.New("graph knowledge trust: no " + graph.GraphFile + " at or above the working directory; run rashomon graph index first")
	}
	st, err := openStoreForRead()
	if errors.Is(err, store.ErrNoStore) {
		return knowView{}, errNoStoreForTrust()
	}
	if err != nil {
		return knowView{}, err
	}
	b, err := readKnowSaying(st.Root(), stdout)
	if err != nil {
		return knowView{}, err
	}
	s, h, err := graph.LoadFile(root)
	if err != nil {
		return knowView{}, err
	}
	rows, err := knowledge.ReadDir(root)
	if err != nil {
		return knowView{}, err
	}
	return knowView{st: st, b: b, repo: baseline.Key(root), rid: h.Repo,
		items: hook.KnowState(s, graph.RevCommit(h.Rev.Commit), rows)}, nil
}

// readKnowSaying is the bindings under storeRoot as the person's verbs read
// them (hook.ReadKnowBindings): a file that does not carry the store's MAC is
// said on stdout and read as no binding, and a trust replaces it.
func readKnowSaying(storeRoot string, stdout io.Writer) (*hook.KnowBindings, error) {
	b, err := hook.ReadKnowBindings(storeRoot)
	if errors.Is(err, hook.ErrKnowUnsigned) {
		if _, err := fmt.Fprintf(stdout, "%s does not carry this store's MAC, so it trusts nothing\n", hook.KnowTrustFile); err != nil {
			return nil, err
		}
		return &hook.KnowBindings{}, nil
	}
	return b, err
}

// changeKnowTrust is changeSpecTrust for the knowledge bindings: one change
// to them as they are now, read again under the verbs' lock, written when
// change says it changed any.
func changeKnowTrust(storeRoot string, change func(*hook.KnowBindings) bool) error {
	release, err := store.LockSettings(storeRoot)
	if err != nil {
		return err
	}
	defer release()
	b, err := readKnowSaying(storeRoot, io.Discard)
	if err != nil || !change(b) {
		return err
	}
	return hook.WriteKnowBindings(storeRoot, b)
}

// graphKnowledgeTrust is `rashomon graph knowledge trust [--all] [ID...]`
// (rulings 49, 60, 62, 95 and 117). Bare, it lists the rows held and binds
// nothing. With ids, or --all for every row held, it shows each row whole on
// the terminal, never stdout, and binds them only when the first 8
// characters of the digest of what it showed are typed back there. Under an
// agent signal a bind is refused (selfguard), as spec trust is; the list is
// not, since it sends nothing to the agent that the repository's own files
// do not hold.
func graphKnowledgeTrust(args []string, stdout io.Writer) error {
	all, ids := false, []string(nil)
	for _, a := range args {
		switch {
		case a == "--all":
			all = true
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unknown argument %q", a)
		default:
			ids = append(ids, a)
		}
	}
	if all && len(ids) > 0 {
		return errors.New("graph knowledge trust takes ids or --all, not both")
	}
	if s := selfguard.AgentSignal(os.Getenv); s != "" && (all || len(ids) > 0) {
		return selfguard.Refusal(s, "a trusted row is sent to your agent", "graph knowledge trust "+shellWords(args), "written")
	}
	if all || len(ids) > 0 {
		if err := refuseRecent("a trusted row is sent to your agent", "graph knowledge trust "+shellWords(args), "written"); err != nil {
			return err
		}
	}
	v, err := loadKnowView(stdout)
	if err != nil {
		return err
	}
	if !all && len(ids) == 0 {
		return listHeld(v, stdout)
	}
	sel, err := selectKnow(v, all, ids)
	if err != nil || len(sel) == 0 {
		if err == nil {
			_, err = fmt.Fprintln(stdout, "no row of this repository is held, so nothing was asked")
		}
		return err
	}
	in, out, closeTTY, err := knowTerminal()
	if err != nil {
		return errors.New("there is no terminal to ask on, so nothing was trusted; a person trusts a row at a terminal")
	}
	defer closeTTY()
	for _, it := range sel {
		knowScreen(out, v, it)
	}
	digest := hook.KnowShown(v.repo, sel)
	fmt.Fprintf(out, "digest %s\ntype the first 8 characters of the digest to trust %s: ", digest, plural(len(sel), "it", "them"))
	line, _ := bufio.NewReader(in).ReadString('\n')
	if strings.TrimSpace(line) != digest[:8] {
		return errors.New("the characters typed did not match the digest, so nothing was trusted")
	}
	now := time.Now().UnixMilli()
	names := make([]string, len(sel))
	if err := changeKnowTrust(v.st.Root(), func(b *hook.KnowBindings) bool {
		for i, it := range sel {
			b.Bind(it.Binding(v.repo, now))
			names[i] = string(it.ID)
		}
		return true
	}); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "trusted %d row(s) at digest %s, recorded in %s: from the next prompt on, each is sent to the agent while its words and files stay as shown\n  undo: rashomon graph knowledge untrust %s\n",
		len(sel), digest[:8], filepath.Join(v.st.Root(), hook.KnowTrustFile), shellWords(names))
	return err
}

// selectKnow is the rows the verb shows and binds, in the index's id order:
// every row held for --all, else each id named. An id that is no knowledge
// row of this repository, one the index does not hold, or one whose index
// node is not what its files under .rashomon/knowledge make (IndexAgrees) is
// the error, and nothing is bound; under --all, so is a held row whose index
// differs, since the one answer would bind it too.
func selectKnow(v knowView, all bool, ids []string) ([]hook.KnowItem, error) {
	var sel []hook.KnowItem
	if all {
		for _, it := range v.items {
			if !it.InIndex || v.b.Check(v.repo, it).Trusted {
				continue
			}
			if !it.IndexAgrees() {
				return nil, fmt.Errorf("the index differs from the files under .rashomon/knowledge for %q, so nothing was trusted; run rashomon graph index, then trust it", string(it.ID))
			}
			sel = append(sel, it)
		}
		return sel, nil
	}
	for _, id := range ids {
		i := slices.IndexFunc(v.items, func(it hook.KnowItem) bool { return string(it.ID) == id })
		switch {
		case i < 0:
			return nil, fmt.Errorf("%q is not a knowledge row of this repository's index or .rashomon/knowledge folder, so nothing was trusted; rashomon graph knowledge trust lists the rows held", id)
		case !v.items[i].InIndex:
			return nil, fmt.Errorf("%q is under .rashomon/knowledge but not in the index, so nothing was trusted; run rashomon graph index, then trust it", id)
		case !v.items[i].IndexAgrees():
			return nil, fmt.Errorf("the index differs from the files under .rashomon/knowledge for %q, so nothing was trusted; run rashomon graph index, then trust it", id)
		}
		if !slices.ContainsFunc(sel, func(it hook.KnowItem) bool { return it.ID == v.items[i].ID }) {
			sel = append(sel, v.items[i])
		}
	}
	slices.SortFunc(sel, func(p, q hook.KnowItem) int { return cmp.Compare(p.ID, q.ID) })
	return sel, nil
}

// listHeld is the bare verb: each row the index holds that is not trusted,
// with its kind, title and the size of its trust screen, then the rows under
// .rashomon/knowledge the index does not hold, then the two ways on (ruling
// 49). Every value the repository wrote is quoted.
func listHeld(v knowView, stdout io.Writer) error {
	held, unindexed := 0, 0
	for _, it := range v.items {
		if !it.InIndex {
			unindexed++
			continue
		}
		if v.b.Check(v.repo, it).Trusted {
			continue
		}
		held++
		var screen bytes.Buffer
		knowScreen(&screen, v, it)
		fmt.Fprintf(stdout, "held  %q  %q  %q  (%d bytes to read)\n", string(it.ID), it.Node.Kind, it.Node.Attrs["title"], screen.Len())
	}
	if unindexed > 0 {
		fmt.Fprintf(stdout, "%d row(s) under .rashomon/knowledge are not in the index yet; run rashomon graph index first\n", unindexed)
	}
	if held == 0 {
		_, err := fmt.Fprintln(stdout, "no row of this repository is held")
		return err
	}
	_, err := fmt.Fprintf(stdout, "%d row(s) held: the agent is not sent them until you trust them. To read and trust some, in a terminal:\n"+
		"  rashomon graph knowledge trust ID...\nor to read every one and trust them all with one answer:\n  rashomon graph knowledge trust --all\n", held)
	return err
}

// knowScreen writes one row as the verb shows it: its id and state, for a
// row whose words are the ones trusted the files added and dropped and a line
// saying so (ruling 117), then the node as the index holds it (every value
// of its digest, N, and its places, E) and each disk row with that id whole
// (every value of D and its list, L): kind, status, tier, title, clause,
// text, source, each evidence entry, each predicate (ruling 117). Every
// field prints whole and quoted (ruling 62: whole, or a cut that states its
// size; here never cut).
func knowScreen(w io.Writer, v knowView, it hook.KnowItem) {
	c := v.b.Check(v.repo, it)
	fmt.Fprintf(w, "%q  %s\n", string(it.ID), knowStateWords(c))
	if c.SameWords {
		x, _ := v.b.Of(v.repo, string(it.ID))
		added, dropped := placeDiff(v.rid, x.Places, x.Lists, it.Places, it.L)
		fmt.Fprintf(w, "  files added:   %s\n  files dropped: %s\n  its words equal the words trusted\n", quotedList(added), quotedList(dropped))
	}
	n := it.Node
	fmt.Fprintf(w, "  in the index: kind %q, status %q, tier %q, confidence %g\n", n.Kind, string(n.Status), string(n.Tier), n.Conf)
	keys := make([]string, 0, len(n.Attrs))
	for k := range n.Attrs {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		fmt.Fprintf(w, "    %q: %q\n", k, n.Attrs[k])
	}
	fmt.Fprintf(w, "    applies to: %s\n", quotedList(shownPlaces(v.rid, it.Places)))
	for i, r := range it.Rows {
		fmt.Fprintf(w, "  row %d of %d under .rashomon/knowledge: id %q, kind %q, status %q, tier %q\n", i+1, len(it.Rows), r.ID, r.Kind, r.Status, r.Tier)
		fmt.Fprintf(w, "    title:  %q\n    clause: %q\n    text:   %q\n    source: %q, row %q\n", r.Title, r.Clause, r.Text, r.Source.File, r.Source.Row)
		for _, e := range r.Evidence {
			fmt.Fprintf(w, "    evidence:  %q\n", e)
		}
		for _, p := range r.Predicates {
			fmt.Fprintf(w, "    predicate: %q %q\n", p.Kind, p.Arg)
		}
		fmt.Fprintf(w, "    applies to: %s\n", quotedList(shownPlaces(v.rid, it.L[i])))
	}
}

// knowStateWords is the screen's word on a row as the bindings hold it.
func knowStateWords(c hook.KnowCheck) string {
	switch {
	case c.Trusted:
		return "now trusted: it is sent to the agent"
	case c.SameWords:
		return "now held: its words are the ones trusted, the files it applies to are not"
	case c.Bound:
		return "now held: its words changed since it was trusted"
	}
	return "now held: never trusted, so the agent is not sent it"
}

// shownPlace is one place a row applies to as the screen names it: a file by
// its path, a unit by its path and a slash, anything else by its id; a
// global id of this repository (rid) by its local form.
func shownPlace(rid, id string) string {
	if r, local, ok := graph.SplitGlobal(graph.ID(id)); ok && r == rid {
		id = string(local)
	}
	if p, ok := strings.CutPrefix(id, "file:"); ok {
		return p
	}
	if rest, ok := strings.CutPrefix(id, "unit:"); ok {
		if _, p, ok := strings.Cut(rest, ":"); ok {
			return p + "/"
		}
	}
	return id
}

func shownPlaces(rid string, ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = shownPlace(rid, id)
	}
	return out
}

// placeDiff is the places, as shown, in the index's list and the rows' lists
// now that the binding's did not hold (added), and the reverse (dropped),
// each sorted and unique.
func placeDiff(rid string, wasPlaces []string, wasLists [][]string, places []string, lists [][]string) (added, dropped []string) {
	set := func(p []string, l [][]string) map[string]bool {
		m := map[string]bool{}
		for _, x := range p {
			m[shownPlace(rid, x)] = true
		}
		for _, xs := range l {
			for _, x := range xs {
				m[shownPlace(rid, x)] = true
			}
		}
		return m
	}
	was, now := set(wasPlaces, wasLists), set(places, lists)
	for p := range now {
		if !was[p] {
			added = append(added, p)
		}
	}
	for p := range was {
		if !now[p] {
			dropped = append(dropped, p)
		}
	}
	slices.Sort(added)
	slices.Sort(dropped)
	return added, dropped
}

// quotedList is each of xs quoted, comma separated, or "none".
func quotedList(xs []string) string {
	if len(xs) == 0 {
		return "none"
	}
	q := make([]string, len(xs))
	for i, x := range xs {
		q[i] = fmt.Sprintf("%q", x)
	}
	return strings.Join(q, ", ")
}

// graphKnowledgeUntrust is `rashomon graph knowledge untrust ID...`: each
// binding of this repository's ids is removed, so the row is held from the
// next prompt on. Refused under an agent signal: it stops what a person
// trusted reaching the agent, as spec untrust is refused.
func graphKnowledgeUntrust(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("graph knowledge untrust takes ID...")
	}
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			return fmt.Errorf("unknown argument %q", a)
		}
	}
	if s := selfguard.AgentSignal(os.Getenv); s != "" {
		return selfguard.Refusal(s, "untrusting a row stops it reaching your agent", "graph knowledge untrust "+shellWords(args), "written")
	}
	if err := refuseRecent("untrusting a row stops it reaching your agent", "graph knowledge untrust "+shellWords(args), "written"); err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	root := graph.FindIndex(cwd)
	if root == "" {
		return errors.New("graph knowledge untrust: no " + graph.GraphFile + " at or above the working directory; run it where the repository was trusted")
	}
	st, err := openStoreForRead()
	if errors.Is(err, store.ErrNoStore) {
		_, err = fmt.Fprintf(stdout, "%s: not trusted\n", shellWords(args))
		return err
	}
	if err != nil {
		return err
	}
	if _, err := readKnowSaying(st.Root(), stdout); err != nil {
		return err
	}
	repo := baseline.Key(root)
	var gone, not []string
	if err := changeKnowTrust(st.Root(), func(b *hook.KnowBindings) bool {
		for _, id := range args {
			if b.Unbind(repo, id) {
				gone = append(gone, id)
			} else {
				not = append(not, id)
			}
		}
		return len(gone) > 0
	}); err != nil {
		return err
	}
	if len(not) > 0 {
		fmt.Fprintf(stdout, "%s: not trusted\n", shellWords(not))
	}
	if len(gone) == 0 {
		return nil
	}
	_, err = fmt.Fprintf(stdout, "untrusted %s: from the next prompt on %s not sent to the agent; a brief already written for the last prompt may still be read until then\n",
		shellWords(gone), plural(len(gone), "it is", "they are"))
	return err
}

// knowImportTail is what graph knowledge import prints after it indexes
// again (rulings 49 and 95; the director's 7:00 PM and 7:57 PM inputs). It
// never binds a row. A trusted row whose words are the ones trusted and
// whose list of files this import moved (its index places or its rows'
// lists differ from before) is bound again with no ask, one line each, where
// the person ran the import (no agent signal) and a store holds bindings; a
// list moved by anything else stays held in the third form. It ends with
// the count of rows held and the trust command with their ids.
func knowImportTail(root string, before []hook.KnowItem, stdout io.Writer) error {
	var b *hook.KnowBindings
	st, err := openStoreForRead()
	switch {
	case errors.Is(err, store.ErrNoStore):
		st = nil
	case err != nil:
		return err
	default:
		if b, err = readKnowSaying(st.Root(), stdout); err != nil {
			return err
		}
	}
	s, h, err := graph.LoadFile(root)
	if err != nil {
		return err
	}
	rows, err := knowledge.ReadDir(root)
	if err != nil {
		return err
	}
	repo, agent := baseline.Key(root), selfguard.AgentSignal(os.Getenv) != ""
	was := map[graph.ID]hook.KnowItem{}
	for _, it := range before {
		was[it.ID] = it
	}
	var held []string
	items, now := hook.KnowState(s, graph.RevCommit(h.Rev.Commit), rows), time.Now().UnixMilli()
	// tail reads each row against b, binds again what this import moved and
	// says so, and is whether it bound any.
	tail := func(b *hook.KnowBindings) (rebound bool) {
		for _, it := range items {
			if !it.InIndex {
				continue
			}
			c := b.Check(repo, it)
			if c.Trusted {
				continue
			}
			if c.SameWords && st != nil && !agent && placesMoved(was[it.ID], it) {
				x, _ := b.Of(repo, string(it.ID))
				added, dropped := placeDiff(h.Repo, x.Places, x.Lists, it.Places, it.L)
				b.Bind(it.Binding(repo, now))
				rebound = true
				fmt.Fprintf(stdout, "still trusted %q: its words are the ones you trusted; files added %s; files dropped %s\n", string(it.ID), quotedList(added), quotedList(dropped))
				continue
			}
			held = append(held, string(it.ID))
		}
		return rebound
	}
	if st == nil || agent {
		tail(b)
	} else if err := changeKnowTrust(st.Root(), tail); err != nil {
		return err
	}
	if len(held) == 0 {
		_, err = fmt.Fprintln(stdout, "no row of this repository is held")
		return err
	}
	_, err = fmt.Fprintf(stdout, "%d row(s) held: the agent is not sent them until you trust them. To read and trust them, in a terminal:\n%s\n",
		len(held), knowTrustCommand(trustCommandWord(), held))
	return err
}

// placesMoved reports whether a row's places, the index's or its rows'
// lists, differ between the two reads.
func placesMoved(was, now hook.KnowItem) bool {
	return !slices.Equal(was.Places, now.Places) || !slices.EqualFunc(was.L, now.L, slices.Equal[[]string])
}
