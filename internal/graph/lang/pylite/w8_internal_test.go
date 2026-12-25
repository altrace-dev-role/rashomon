package pylite

import (
	"strconv"
	"strings"
	"testing"
)

// chainTable is the table of one file of classes C0 to C<n>, each the base
// of the next, C0 defining the method root.
func chainTable(t *testing.T, n int) *table {
	t.Helper()
	var b strings.Builder
	b.WriteString("class C0:\n    def root(self):\n        return 0\n")
	for i := 1; i <= n; i++ {
		b.WriteString("class C" + strconv.Itoa(i) + "(C" + strconv.Itoa(i-1) + "):\n    pass\n")
	}
	f, err := scan(b.String())
	if err != nil {
		t.Fatal(err)
	}
	return newTable(Resolver{}, []scanned{{rel: "m.py", u: Unit{Path: "u"}, mod: "m", f: f}})
}

// TestW8_AMethodOrderIsCutAtMaxOrder (X16): the order of a class is made for
// maxOrder classes past it, and is open where it is cut, so no lookup passes
// the cut. Before, each class of a chain of bases merged the whole order of
// the one before it: three thousand classes cost the cube of that. A chain
// under the cap is whole, and a method at its end is found.
func TestW8_AMethodOrderIsCutAtMaxOrder(t *testing.T) {
	const n = 3000
	long := chainTable(t, n)
	key := func(i int) string { return classKey("u", "m.C"+strconv.Itoa(i)) }
	for i := 0; i <= n; i++ {
		o := long.order(key(i))
		if o.bad || len(o.keys) > maxOrder+1 || (i > maxOrder) != o.open {
			t.Fatalf("the order of C%d holds %d classes, open %v bad %v; want at most %d and open past the cap alone",
				i, len(o.keys), o.open, o.bad, maxOrder+1)
		}
		if i > 0 && o.keys[1] != key(i-1) {
			t.Fatalf("the order of C%d goes on at %q; want its base", i, o.keys[1])
		}
	}
	if id, ok, _ := long.lookup(key(n), "root", 0); ok {
		t.Errorf("root is found past the cut as %s; want no symbol", id)
	}
	if id, ok, past := long.lookup(key(maxOrder), "root", 0); !ok || !past {
		t.Errorf("root is %q (%v, past %v) from C%d; want the method of C0, the last class of a whole order", id, ok, past, maxOrder)
	}
}

// TestW8C_TargetsSaysWhichNamesAreSet (Wave VIII-C M2): of the names an
// assignment's targets spell, the ones a target of its own sets are not loose,
// and the ones the targets only read are: the head of a subscript, a call or
// an attribute, a name inside such brackets, an annotation, and whatever
// follows the word lambda. None is left out.
func TestW8C_TargetsSaysWhichNamesAreSet(t *testing.T) {
	for text, want := range map[string]string{
		"d[f(x)] ":             "d? f? x?",
		"a, b ":                "a b",
		"(a, [b, c]) ":         "a b c",
		"*a, b ":               "a b",
		"a = b ":               "a b",
		"a = d[k] ":            "a d? k?",
		"o.a ":                 "o?",
		"f(x).y, z ":           "f? x? z",
		"a [i], b ":            "a? i? b",
		"d[k]: T ":             "d? k? T?",
		"o.a: T = b ":          "o? T? b",
		"self.a, b ":           "a b",
		"self.a[k] ":           "a? k?",
		"x = lambda a=g(c), b": "x lambda? a? g? c? b?",
		"a, b = d[{k: v}] ":    "a b d? k? v?",
		"a) b ":                "a b",
	} {
		var got []string
		targets(text, func(_ bool, name string, loose bool) {
			if loose {
				name += "?"
			}
			got = append(got, name)
		})
		if s := strings.Join(got, " "); s != want {
			t.Errorf("targets(%q) = %q; want %q (a ? marks a name read and not set)", text, s, want)
		}
	}
}

// TestW8_ANameOfManyDotsIsInNoTable (X16): a name of more than maxNameDots
// dots is looked up nowhere. Before, each dot was one more prefix to try, as
// long as the name: half a million dots cost their square.
func TestW8_ANameOfManyDotsIsInNoTable(t *testing.T) {
	tb := chainTable(t, 1)
	from := fileRef{unit: Unit{Path: "u"}, mod: "m", imports: map[string]importRef{}}
	asked := 0
	has := func(k string) bool {
		asked++
		return tb.classes[k] != nil
	}
	if k, ok := tb.find(from, "C1", has); !ok || k != classKey("u", "m.C1") {
		t.Fatalf("C1 is %q (%v); want the class of the module", k, ok)
	}
	asked = 0
	if k, ok := tb.find(from, strings.Repeat("a.", 500000)+"b", has); ok || asked != 0 {
		t.Errorf("a name of 500000 dots is %q (%v) after %d lookups; want none and no lookup", k, ok, asked)
	}
	asked = 0
	if _, ok := tb.find(from, strings.Repeat("a.", maxNameDots)+"b", has); ok || asked != 1 {
		t.Errorf("a name of %d dots is looked up %d times (%v); want once, and not found", maxNameDots, asked, ok)
	}
}
