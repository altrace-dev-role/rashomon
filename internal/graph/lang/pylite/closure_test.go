package pylite_test

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/pylite"
)

// clickSrc is shaped as click's core and decorators are: a context class, a
// def whose return annotation names it, a decorator factory whose callback
// takes it, and a command that makes one in a with statement.
const clickSrc = `from typing import Optional


class Context:
    def __enter__(self):
        return self

    def invoke(self, f):
        return f

    def close(self):
        pass


class Other:
    def close(self):
        pass


def get_current_context() -> Context:
    return Context()


def maybe_context() -> Optional[Context]:
    return None


def either_context() -> "Context" | None:
    return None


def union_context() -> Context | None:
    return None


async def later_context() -> Context:
    return Context()


def pass_context(f):
    def new_func(ctx: Context, *args):
        return ctx.invoke(f)
    return new_func


def make_pass(kind,
              ensure=False):
    def decorator(f):
        def new_func(
            ctx: Context,
            *args,
            **kwargs,
        ) -> None:
            return ctx.close()
        return new_func
    return decorator


def keeps(ctx: Context):
    def inner(ctx: Other):
        return ctx
    ctx.invoke(inner)


def shadows(ctx: Context):
    def inner(ctx):
        ctx.invoke(1)
    return inner


def relabels(ctx: Context):
    def inner():
        ctx = Other()
        ctx.close()
    ctx.invoke(inner)


def captures(ctx: Context):
    made = Other()
    def inner():
        def deeper():
            ctx.invoke(1)
        made.close()
        return deeper
    return inner


def current():
    ctx = get_current_context()
    ctx.close()


def optional():
    a = maybe_context()
    a.close()


def union():
    b = union_context()
    b.close()


def awaited():
    c = later_context()
    c.close()


def rebinds():
    d = Context()
    def inner():
        nonlocal d
        d = unknown()
    d.close()


def one_line():
    def inner(ctx: Context): ctx.close()
    return inner


class Command:
    def make_context(self) -> Context:
        return Context()

    def main(self):
        with self.make_context() as ctx:
            ctx.invoke(self)

    def twice(self):
        with open("x") as f, self.make_context() as ctx:
            ctx.close()
            f.close()
`

// reachesOf is each call edge of src in recs to a method of lib.m, as the
// method's name and the edge's confidence, sorted.
func reachesOf(recs []graph.Record, src graph.ID) []string {
	var out []string
	prefix := string(pyrSym("method", ""))
	for _, r := range recs {
		if r.Edge == nil || r.Edge.Src != src || r.Edge.Pred != graph.Calls {
			continue
		}
		if m, ok := strings.CutPrefix(string(r.Edge.Dst), prefix); ok {
			conf := "certain"
			if r.Edge.Conf <= 0.5 {
				conf = "guess"
			}
			out = append(out, m+" "+conf)
		}
	}
	slices.Sort(out)
	return out
}

// TestClosure_ANameIsReadInItsOwnScope: a def nested in a def's body is a
// scope of its own. Its annotated parameter reaches the class's method, its
// parameters are none of the outer def's names, a name it does not bind is
// the one the def around it binds, and every edge is still the outer def's.
// A local set to a call of a def whose return annotation names one class, or
// bound to one by a with statement, reaches that class at the lower value.
// Break: tag every bind with the outer scope (relabels reaches nothing), stop
// the walk at the innermost scope (captures reaches nothing), or read the
// value of an async def's call (awaited reaches Context.close).
func TestClosure_ANameIsReadInItsOwnScope(t *testing.T) {
	for _, b := range pyrBoth(t, "r/lib/m.py", clickSrc) {
		for _, w := range []struct {
			kind, name string
			want       []string
		}{
			{"func", "pass_context", []string{"Context.invoke guess"}},
			{"func", "make_pass", []string{"Context.close guess"}},
			{"func", "keeps", []string{"Context.invoke guess"}},
			{"func", "shadows", nil},
			{"func", "relabels", []string{"Context.invoke guess", "Other.close certain"}},
			{"func", "captures", []string{"Context.invoke guess", "Other.close certain"}},
			{"func", "current", []string{"Context.close guess"}},
			{"func", "optional", []string{"Context.close guess"}},
			{"func", "union", []string{"Context.close guess"}},
			{"func", "awaited", nil},
			{"func", "rebinds", nil},
			{"func", "one_line", []string{"Context.close guess"}},
			{"method", "Command.main", []string{"Command.make_context certain", "Context.invoke guess"}},
			{"method", "Command.twice", []string{"Command.make_context certain", "Context.close guess"}},
		} {
			if got := reachesOf(b.recs, pyrSym(w.kind, w.name)); !slices.Equal(got, w.want) {
				t.Errorf("%s: %s reaches %q; want %q", b.how, w.name, got, w.want)
			}
		}
		for _, n := range []string{"inner", "deeper", "new_func", "decorator"} {
			if id := pyrSym("func", n); hasNode(b.recs, id) {
				t.Errorf("%s: the nested def has the symbol %s; want none", b.how, id)
			}
		}
	}
}

// TestClosure_AnExtractedGuessIsAtOneHalf: an edge read from a return
// annotation is at 0.5 on Extract, under the value of a certain edge. Break:
// drop the guess localClasses gives (0.9).
func TestClosure_AnExtractedGuessIsAtOneHalf(t *testing.T) {
	recs := pyrBoth(t, "r/lib/m.py", clickSrc)[0].recs
	n := 0
	for _, r := range recs {
		if r.Edge != nil && r.Edge.Src == pyrSym("func", "current") && r.Edge.Dst == pyrSym("method", "Context.close") {
			n++
			if r.Edge.Conf != 0.5 || r.Edge.Tier != graph.Algorithmic {
				t.Errorf("the edge is %s at %v; want algorithmic at 0.5", r.Edge.Tier, r.Edge.Conf)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d edges from current to Context.close; want 1", n)
	}
}

// TestClosure_AReturnedClassIsFollowedThroughAnImport: the def called may be
// one the file imports, and its annotation is a name of the file that
// declares it. Break: look the annotation up in the caller's file.
func TestClosure_AReturnedClassIsFollowedThroughAnImport(t *testing.T) {
	recs, _ := extractFiles(t, pyrResolver, map[string]string{
		"r/lib/core.py": "class Context:\n    def close(self):\n        pass\n",
		"r/lib/glob.py": "from lib.core import Context as Ctx\n\n\ndef current() -> Ctx:\n    return Ctx()\n",
		"r/lib/m.py":    "from lib.glob import current\n\n\ndef use():\n    ctx = current()\n    ctx.close()\n",
	})
	if want := graph.SymID("py", "r", "method", "lib.core.Context.close"); !hasEdge(recs, pyrSym("func", "use"), graph.Calls, want) {
		t.Errorf("use calls %v; want %s among them", callsFrom(recs, pyrSym("func", "use")), want)
	}
}

// TestClosure_OverloadsThatDisagreeGiveNoClass: two defs of one name whose
// return annotations differ say nothing of what a call gives. Break: keep
// the last annotation.
func TestClosure_OverloadsThatDisagreeGiveNoClass(t *testing.T) {
	src := "class A:\n    def go(self):\n        pass\n\n\ndef make(x: int) -> None: ...\n\n\ndef make(x) -> A:\n    return A()\n\n\ndef use():\n    a = make(1)\n    a.go()\n"
	for _, b := range pyrBoth(t, "r/lib/m.py", src) {
		if got := reachesOf(b.recs, pyrSym("func", "use")); len(got) != 0 {
			t.Errorf("%s: use reaches %q; want nothing", b.how, got)
		}
	}
}

// TestClosure_AHeaderIsReadPastADefaultThatSpansLines: a nested def's default
// may be a call over lines, and the defaults after its close are read too,
// each once, one that spans lines itself among them. Break: go on at the line
// after the one the call closes on.
func TestClosure_AHeaderIsReadPastADefaultThatSpansLines(t *testing.T) {
	src := "def first(x):\n    return x\n\n\ndef second(x):\n    return x\n\n\ndef third():\n    return 1\n\n\n" +
		"def outer():\n    def inner(a=first(\n            1), b=second(\n            2), c=third()):\n        return a\n    return inner\n"
	for _, b := range pyrBoth(t, "r/lib/m.py", src) {
		for _, name := range []string{"first", "second", "third"} {
			if !hasEdge(b.recs, pyrSym("func", "outer"), graph.Calls, pyrSym("func", name)) {
				t.Errorf("%s: outer calls %v; want %s among them", b.how, callsFrom(b.recs, pyrSym("func", "outer")), name)
			}
		}
		if got := callsFrom(b.recs, pyrSym("func", "outer")); len(got) != 3 {
			t.Errorf("%s: outer calls %v; want three", b.how, got)
		}
	}
}

// TestClosure_ACallAfterAMultiLineCallIsRead: what stands after the close of
// a call that spans lines is read too, on the line it closes on, each call
// once and at its own line, and on from there where a call after it spans
// lines itself. A call on a line between, inside the arguments, is still not
// read. Break: read the first line's calls alone, or start again at the first
// column of the line a call closes on.
func TestClosure_ACallAfterAMultiLineCallIsRead(t *testing.T) {
	const defs = "def first(x):\n    return x\n\n\ndef second(x):\n    return x\n\n\ndef third():\n    return 1\n\n\n"
	for _, c := range []struct {
		name, body string
		want       []string // each call's name and its line, the def's being 0
	}{
		{"after an operator", "    return first(\n        1\n    ) + third()\n", []string{"first 1", "third 3"}},
		{"after a semicolon", "    first(\n        1\n    ); third()\n", []string{"first 1", "third 3"}},
		{"a chain over lines", "    return first(\n        1\n    ) + second(\n        2\n    ) + third()\n",
			[]string{"first 1", "second 3", "third 5"}},
		{"the statement after a chain", "    first(\n        1\n    ) + second(\n        2\n    )\n    third()\n",
			[]string{"first 1", "second 3", "third 6"}},
		{"inside the arguments", "    first(1,\n        third()\n    )\n", []string{"first 1"}},
		{"inside the arguments that close the call", "    first(\n        third()) + second(2)\n", []string{"first 1", "second 2"}},
	} {
		at, err := strconv.Atoi(lineOf(t, defs+"def outer():\n", "def outer"))
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range pyrBoth(t, "r/lib/m.py", defs+"def outer():\n"+c.body) {
			var got []string
			for _, r := range b.recs {
				if r.Edge == nil || r.Edge.Src != pyrSym("func", "outer") || r.Edge.Pred != graph.Calls {
					continue
				}
				line, err := strconv.Atoi(r.Edge.Attrs["line"])
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, strings.TrimPrefix(string(r.Edge.Dst), string(pyrSym("func", "")))+" "+strconv.Itoa(line-at))
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("%s: %s: outer calls %q; want %q", b.how, c.name, got, c.want)
			}
		}
	}
}

// nestedDefs is a file of one def with n more nested in it, each in the one
// before, each line indented by one space more.
func nestedDefs(n int) string {
	var b strings.Builder
	for i := range n + 1 {
		b.WriteString(strings.Repeat(" ", i) + "def f():\n")
	}
	b.WriteString(strings.Repeat(" ", n+1) + "pass\n")
	return b.String()
}

// TestClosure_DefsNestedTooFarAreRefused: 128 defs open inside one def's
// body are read, and one more refuses the file at its line, so the scopes a
// name is looked up through are bounded. Break: count no depth.
func TestClosure_DefsNestedTooFarAreRefused(t *testing.T) {
	if _, err := pyrResolver.Overlay("r/lib/m.py", []byte(nestedDefs(128)), graph.RevCommit("c1"), 1); err != nil {
		t.Errorf("128 nested defs: %v; want them read", err)
	}
	_, err := pyrResolver.Overlay("r/lib/m.py", []byte(nestedDefs(129)), graph.RevCommit("c1"), 1)
	if !errors.Is(err, pylite.ErrParse) || !strings.Contains(err.Error(), "line 130") {
		t.Errorf("129 nested defs: %v; want a parse refusal at line 130", err)
	}
}
