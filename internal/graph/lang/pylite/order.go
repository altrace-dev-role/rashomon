package pylite

import (
	"slices"
	"strconv"
	"strings"
)

// The method order of a class, apart from reach.go, which looks a call up by
// it (Law 10).

// maxOrder is how many classes past a class its method order is made for.
// Each class of a chain of bases merges the order of the one before it, so a
// chain of a file's length would cost its cube. A longer order is cut there
// and open: what is past the cut is not known, and no lookup passes it.
const maxOrder = 64

// order is the method order of a class as far as it is known: keys holds
// the class, then each class Python's C3 puts after it (merge), every one a
// class of the table. open is true when what follows is not known: a base
// the table does not hold, or a class that may come after it, ends the
// order. bad is true when no order can be made: for a class that is its own
// base through the table, a class with such a base, or one whose bases C3
// cannot merge, or that writes one base twice, which Python refuses at its
// definition; and for one of more than maxOrder bases, which is not read. A
// bad order holds the class alone and is open.
type order struct {
	keys      []string
	open, bad bool
}

// order is the method order of the class at key, made once. Each base is
// resolved in the file that declares the class: a dotless name in a nested
// class first as a class of the body it is written in, where Python reads
// it, and else as any name is (class). object is left out. A base the table
// does not hold is an opaque entry, one no lookup passes.
func (t *table) order(key string) order {
	if o, ok := t.orders[key]; ok {
		return o
	}
	c := t.classes[key]
	if c == nil {
		return order{bad: true}
	}
	bad := order{keys: []string{key}, open: true, bad: true}
	// A base that leads back to key while its order is made finds it bad.
	t.orders[key] = bad
	if len(c.bases) > maxOrder {
		return bad
	}
	var seqs []seq
	var written []string
	for i, b := range c.bases {
		if b == "object" {
			continue
		}
		k, ok := t.base(c, b)
		if !ok {
			op := "\x01" + key + "\x00" + strconv.Itoa(i)
			seqs = append(seqs, seq{keys: []string{op}, open: true})
			written = append(written, op)
			continue
		}
		if slices.Contains(written, k) {
			return bad
		}
		o := t.order(k)
		if o.bad {
			return bad
		}
		keys := slices.Clone(o.keys)
		if o.open {
			keys = append(keys, "\x01\x01"+k)
		}
		seqs = append(seqs, seq{keys: keys, open: o.open})
		written = append(written, k)
	}
	after, open, ok := merge(append(seqs, seq{keys: written}))
	o := bad
	if ok {
		o = order{keys: append([]string{key}, after...), open: open}
	}
	t.orders[key] = o
	return o
}

// base is the key of base b of class c, when the table holds it (order).
func (t *table) base(c *classInfo, b string) (string, bool) {
	if b == "" {
		return "", false
	}
	if dot := strings.LastIndex(c.path, "."); dot >= 0 && !strings.Contains(b, ".") {
		if k := classKey(c.unit, c.mod+"."+c.path[:dot]+"."+b); t.classes[k] != nil {
			return k, true
		}
	}
	return t.class(c.from, b)
}

// seq is one list C3 merges: the order of one base, or the bases as the
// class writes them. An open seq ends in an opaque entry, a key that starts
// with \x01: a base the table does not hold, or the end of what is known of
// a base's order. No class key starts with \x01.
type seq struct {
	keys []string
	open bool
}

// merge is C3's merge of seqs as far as it is certain, with whether it
// stopped short (open) and false when C3 can take no head. Each step takes
// the first head, in the order of seqs, that is in no seq's tail, and drops
// it from the head of each seq. It stops when that head is opaque, or when
// an open seq may hold it in the part that is not known (certain), as the
// true merge could then take it later, or at maxOrder classes, whatever is
// left to merge. tails counts the seqs that hold a key past their head, kept
// as the heads are dropped: asked of every seq for every head instead, one
// class of maxOrder bases would cost the fourth power of it.
func merge(seqs []seq) ([]string, bool, bool) {
	var out []string
	tails := map[string]int{}
	for _, s := range seqs {
		for _, k := range s.keys[min(1, len(s.keys)):] {
			tails[k]++
		}
	}
	for {
		live := seqs[:0]
		for _, s := range seqs {
			if len(s.keys) > 0 {
				live = append(live, s)
			}
		}
		seqs = live
		if len(seqs) == 0 {
			return out, false, true
		}
		if len(out) >= maxOrder {
			return out, true, true
		}
		h := ""
		for _, s := range seqs {
			if tails[s.keys[0]] == 0 {
				h = s.keys[0]
				break
			}
		}
		switch {
		case h == "":
			return nil, false, false
		case strings.HasPrefix(h, "\x01") || !certain(seqs, h):
			return out, true, true
		}
		out = append(out, h)
		for i := range seqs {
			if seqs[i].keys[0] == h {
				if seqs[i].keys = seqs[i].keys[1:]; len(seqs[i].keys) > 0 {
					tails[seqs[i].keys[0]]--
				}
			}
		}
	}
}

// certain reports whether no open seq can hold h in its part that is not
// known: for each open seq that does not hold h, some seq holds h before
// that seq's opaque last entry. Python's order keeps the order of every seq,
// so h written before an opaque base is no class that base inherits. h is in
// no seq's tail (merge), so a seq that holds it has it as its head.
func certain(seqs []seq, h string) bool {
	for _, s := range seqs {
		if !s.open || s.keys[0] == h {
			continue
		}
		last := s.keys[len(s.keys)-1]
		if !slices.ContainsFunc(seqs, func(o seq) bool { return o.keys[0] == h && slices.Contains(o.keys[1:], last) }) {
			return false
		}
	}
	return true
}
