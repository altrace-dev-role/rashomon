package pylite_test

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// The Wave VIII audit's shapes (W8-Audit-3, X3, X4 and X17): each test is one
// file the reader lost a declaration of, or wrote a call edge for that the
// program does not make, or wrote none for one it does.

// typeParamSrc has a class and a def with type parameters (PEP 695), a class
// and a def named past ASCII, and a bare call of the name the classes'
// methods share.
const typeParamSrc = `class Box[T]:
    def get(self):
        return 1


class Ünit:
    def get(self):
        return 2


class Pair[K, V: list[int]](Box[K]):
    def left(self):
        return 3


def first[T](xs):
    return xs


async def pick[T: list[int], *Ts](xs):
    return xs


def größe():
    return 0


def use():
    get()
    first([1])
`

// TestW8_ATypeParameterAndANamePastASCIIDeclare: a class or a def with type
// parameters after its name, or named in letters past ASCII, is the class or
// the def it is. Break: the two patterns of scan take ASCII names with no
// bracket after them (the methods of Box and of Ünit are then module defs
// named get, the bare get() in use is a call of one at full confidence, and
// first, pick and größe are no symbols).
func TestW8_ATypeParameterAndANamePastASCIIDeclare(t *testing.T) {
	recs := scopeOverlay(t, "services/auth/auth/w8.py", typeParamSrc)
	for _, id := range []graph.ID{
		symID("method", "auth.w8.Box.get"), symID("method", "auth.w8.Ünit.get"), symID("method", "auth.w8.Pair.left"),
		symID("func", "auth.w8.first"), symID("func", "auth.w8.pick"), symID("func", "auth.w8.größe"), symID("func", "auth.w8.use"),
	} {
		if !hasNode(recs, id) {
			t.Errorf("no symbol %s; want the declaration read", id)
		}
	}
	if id := symID("func", "auth.w8.get"); hasNode(recs, id) {
		t.Errorf("a method is the module def %s; want it its class's alone", id)
	}
	use := symID("func", "auth.w8.use")
	if got := callsFrom(recs, use); len(got) != 1 || got[0] != symID("func", "auth.w8.first") {
		t.Errorf("use calls %v; want first alone: a bare get() is no method's call", got)
	}
}

// shadowSrc has a module def, save, and defs whose own scope binds that name:
// as a parameter, as a loop's target, as a def nested in the body, and in a
// def nested in one whose parameter it is. keep binds it nowhere.
const shadowSrc = `from orgs.settings import org_timeout


def save():
    pass


def run(save):
    save()


def loop(items):
    for save in items:
        save()


def outer():
    def save():
        pass
    save()


def deep(save):
    def inner():
        save()
    return inner


def timed(org_timeout):
    org_timeout()


def keep():
    save()
    org_timeout()
`

// TestW8_ABareNameItsScopeBindsIsNoModuleDef: a bare call of a name a scope
// around it binds, a parameter or a local, is no call of the module's def or
// import of that name. Break: calleeOf asks no scope before it takes the
// name for the module's (run, loop, outer, deep and timed then each call the
// module's save or the imported org_timeout at full confidence).
func TestW8_ABareNameItsScopeBindsIsNoModuleDef(t *testing.T) {
	recs := scopeOverlay(t, "services/auth/auth/w8.py", shadowSrc)
	for _, name := range []string{"run", "loop", "outer", "deep", "timed"} {
		if got := callsFrom(recs, symID("func", "auth.w8."+name)); len(got) != 0 {
			t.Errorf("%s calls %v; want no edge: its own scope binds the name it calls", name, got)
		}
	}
	keep := symID("func", "auth.w8.keep")
	if !hasEdge(recs, keep, graph.Calls, symID("func", "auth.w8.save")) {
		t.Errorf("keep has no call of save; want the module def a bare name no scope binds is")
	}
	if !hasEdge(recs, keep, graph.Calls, graph.SymID("py", "services/orgs", "func", "orgs.settings.org_timeout")) {
		t.Errorf("keep has no call of org_timeout; want the import a bare name no scope binds is")
	}
}

// inlineSrc has defs whose body is on the line their header ends on: of the
// module, of a class, with a header over two lines, with a body over two
// lines, and with a default that is a call. after's body is on its own line.
const inlineSrc = `def b(x):
    return x


def a(x): return b(x)


class C:
    def m(self): return b(1)


def two(x,
        y): return b(x)


def spans(x): return b(x,
    1)


def default(x=b(0)): pass


def after():
    b(2)
`

// TestW8_ABodyOnTheDefsLineIsRead: the statement a def writes after its
// header's colon, on that line, is its body, and its calls are the def's.
// Break: scan goes on at the line after the header (a, C.m, two and spans
// then call nothing). A default's call is the module's, never the def's.
func TestW8_ABodyOnTheDefsLineIsRead(t *testing.T) {
	recs := scopeOverlay(t, "services/auth/auth/w8.py", inlineSrc)
	b := symID("func", "auth.w8.b")
	for _, id := range []graph.ID{symID("func", "auth.w8.a"), symID("method", "auth.w8.C.m"), symID("func", "auth.w8.two"),
		symID("func", "auth.w8.spans"), symID("func", "auth.w8.after")} {
		if got := callsFrom(recs, id); len(got) != 1 || got[0] != b {
			t.Errorf("%s calls %v; want b alone", id, got)
		}
	}
	if got := callsFrom(recs, symID("func", "auth.w8.default")); len(got) != 0 {
		t.Errorf("default calls %v; want none: its default is evaluated where the def is", got)
	}
	for name, want := range map[string][2]string{"a": {"5", "5"}, "two": {"12", "13"}, "spans": {"16", "17"}, "default": {"20", "20"}} {
		n, ok := nodeOf(recs, symID("func", "auth.w8."+name))
		if !ok || n.Attrs["line"] != want[0] || n.Attrs["end"] != want[1] {
			t.Errorf("%s spans lines %s to %s; want %s to %s", name, n.Attrs["line"], n.Attrs["end"], want[0], want[1])
		}
	}
}
