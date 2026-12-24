package treesit

import (
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// calledIn is the calls among recs, each as its caller, its callee, the
// arguments passed and the line, without the ids' common part, sorted.
func calledIn(l string, recs []graph.Record) []string {
	short := strings.NewReplacer("sym:"+l+":.:", "", "file:", "")
	var out []string
	for _, r := range recs {
		if e := r.Edge; e != nil && e.Pred == graph.Calls {
			argc := e.Attrs["argc"]
			if argc == "" {
				argc = "-"
			}
			out = append(out, short.Replace(string(e.Src)+" > "+string(e.Dst))+" "+argc+" @"+e.Attrs["line"])
		}
	}
	sort.Strings(out)
	return out
}

// libTS is what the TypeScript tests call.
const libTS = "export function open(a: string, b?: number) {}\nexport class Store {\n  static make() {}\n  get(k: string) {}\n}\nexport default function boot() {}\n"

// TestCalls_TS: a call ends at the declaration the file's own names lead to:
// a name imported, under its own name, another or as the default; one of a
// module imported whole or required; one of the class around it; a class
// made. What a value the file does not name gives is followed nowhere.
func TestCalls_TS(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"named, aliased and default", map[string]string{"a.ts": "import boot, { open, Store as S, type Row } from './lib';\nexport function run() {\n  open('x', 1);\n  boot();\n  new S();\n  S.make();\n}\n"},
			[]string{"func:a.run > class:lib.Store 0 @5", "func:a.run > func:lib.boot 0 @4", "func:a.run > func:lib.open 2 @3", "func:a.run > method:lib.Store.make 0 @6"}},
		{"a namespace", map[string]string{"a.ts": "import * as lib from './lib';\nlib.open('x');\nconst s = new lib.Store;\n"},
			[]string{"a.ts > class:lib.Store 0 @3", "a.ts > func:lib.open 1 @2"}},
		{"require", map[string]string{
			"a.js":   "const lib = require('./lib');\nconst { open: o, boot } = require('./lib');\nconst S = require('./lib').Store;\nfunction f() {\n  lib.open(1);\n}\nfunction g() {\n  o(1, 2);\n  boot();\n  new S(3);\n}\n",
			"lib.js": "function open(a) {}\nfunction boot() {}\nclass Store {}\nmodule.exports = { open, boot, Store };\n"},
			[]string{"func:a.f > func:lib.open 1 @5", "func:a.g > class:lib.Store 1 @10", "func:a.g > func:lib.boot 0 @9", "func:a.g > func:lib.open 2 @8"}},
		{"a module that is a function", map[string]string{"a.js": "const start = require('./one');\nstart();\n", "one.js": "function go() {}\nmodule.exports = go;\n"},
			[]string{"a.js > func:one.go 0 @2"}},
		{"re-exports", map[string]string{
			"a.ts": "import { begin, open, boot } from './all';\nbegin();\nopen('x');\nboot();\n", "all.ts": "export { default as begin } from './lib';\nexport * from './mid';\nexport { boot } from './loop';\n",
			"mid.ts": "import { open } from './lib';\nexport { open };\n", "loop.ts": "export { boot } from './all';\n"},
			[]string{"a.ts > func:lib.boot 0 @2", "a.ts > func:lib.open 1 @3"}},
		{"this, optional calls and type arguments", map[string]string{"a.ts": "import { open } from './lib';\nclass A {\n  private n = 1;\n  one(): void {\n    this.two<Map<string, number>>(1, 2);\n    open?.('x');\n  }\n  two = (a: number, b: number) => {\n    return open<string>('x', ...rest);\n  }\n}\n"},
			[]string{"method:a.A.one > func:lib.open 1 @6", "method:a.A.one > method:a.A.two 2 @5", "method:a.A.two > func:lib.open - @9"}},
		{"a package of the repository", map[string]string{"package.json": `{"name": "whole"}`, "src/index.ts": "export function top() {}\n", "a.ts": "import { top } from 'whole';\ntop();\n"},
			[]string{"a.ts > func:src.top 0 @2"}},
		{"a namespace of the file", map[string]string{"a.ts": "namespace N {\n  export function f() {}\n  export function g() { f() }\n}\nN.g();\n"},
			[]string{"a.ts > func:a.N.g 0 @5", "func:a.N.g > func:a.N.f 0 @3"}},
		{"what is followed nowhere", map[string]string{"a.ts": "import { Store } from './lib';\nconst s = new Store();\ns.get('k');\nmake().open('x');\na.b.open('x');\nother();\n"},
			[]string{"a.ts > class:lib.Store 0 @2"}},
	} {
		if c.files["lib.js"] == "" {
			c.files["lib.ts"] = libTS
		}
		eq(t, c.name, calledIn("ts", extract(t, "ts", []string{"."}, c.files)), c.want)
	}
}

// TestCalls_TSDeclaresNothingItCalls: a name with parentheses after it that
// declares, a function, an overload, a member of a class, of an object or of
// a type, is no call; nor is a keyword; nor is a function's call of itself a
// use of it. Break: drop the check of the names declared, or of what follows
// the parentheses.
func TestCalls_TSDeclaresNothingItCalls(t *testing.T) {
	src := `export function a(x: string): void;
export function a(x: any) { a(x) }
export function b() {}
interface I { a(x: string): void; b() }
type T = { a(x: string): void; b(): void };
class C {
  b() {}
  a(x: string): string { return x }
}
const o = {
  a(x: string) { return x },
  async b(): Promise<void> {},
};
if (o) {}
`
	eq(t, "calls", calledIn("ts", extract(t, "ts", []string{"."}, map[string]string{"m.ts": src})), nil)
}

// TestCalls_ALocalIsNotTheModules: a parameter, a name of a pattern, a
// const, a nested function or a loop's name hides the module's name inside
// its scope and nowhere past it. Break: take no local in, or let one last to
// the file's end.
func TestCalls_ALocalIsNotTheModules(t *testing.T) {
	src := `import { open } from './lib';
function f1(open: any) { open('x') }
function f2({ a: open }: any) { open('x') }
function f3() { if (1) { const open = g; open('x') } }
function f4() { function open() {} open() }
const f5 = (open) => open('x');
const f6 = [1].map(open => open('x'));
function f7(xs) { for (const open of xs) { open('x') } }
function f8(x) { const [a, open] = x; open('x') }
function g() { open('x') }
`
	eq(t, "ts", calledIn("ts", extract(t, "ts", []string{"."}, map[string]string{"a.ts": src, "lib.ts": libTS})),
		[]string{"func:a.g > func:lib.open 1 @10"})
	rust := `fn open() {}
fn g1(open: F) { open(); }
fn g2() { let open = open(); open(); }
fn g3() { xs.map(|open| open()); }
fn g4() { open(); }
`
	eq(t, "rust", calledIn("rust", extract(t, "rust", []string{"."}, map[string]string{"src/lib.rs": rust})),
		[]string{"func:src/lib.g2 > func:src/lib.open 0 @3", "func:src/lib.g4 > func:src/lib.open 0 @5"})
}

// TestCalls_Rust: a call ends at the function a use or a path leads to, or
// at the method of the type the caller is one of. A macro's name calls
// nothing and what it is passed does; its rules and an attribute do not.
func TestCalls_Rust(t *testing.T) {
	files := map[string]string{
		"src/lib.rs":     "mod db;\nmod store;\n",
		"src/db/mod.rs":  "mod pool;\npub use self::pool::start as begin;\npub fn open(a: u8, b: u8) -> u8 { 0 }\npub fn many<T>(a: T) {}\n",
		"src/db/pool.rs": "pub fn start() {}\npub fn stop() { super::open(1, 2); }\n",
		"src/store.rs": `use crate::db::{self, open as o, many};
use crate::db::pool::*;
pub struct Store;
impl Store {
    pub fn new(n: u8) -> Self { Store }
    fn get(&self, k: u8) { self.put(k, 1); Self::new(k); self.inner.put(k, 2); }
    fn put(&self, k: u8, v: u8) {}
}
impl Drop for Store {
    fn drop(&mut self) { stop() }
}
pub fn run(s: Store) {
    o(1, 2);
    db::open(3, 4);
    db::begin();
    many::<Vec<u8>>(vec![1]);
    Store::new(1);
    s.put(1, 2);
    if (true) {}
}
#[cfg(open())]
pub fn told() { println!("{}", db::many(|a, b| a)); open!(1); }
macro_rules! twice { ($e:expr) => { run($e); run($e) } }
mod tests {
    use super::*;
    fn t() { run(Store); super::told(); self::help(); }
    fn help() {}
}
`,
	}
	eq(t, "calls", calledIn("rust", extract(t, "rust", []string{"."}, files)), []string{
		"func:src/db/pool.stop > func:src/db.open 2 @2",
		"func:src/store.run > func:src/db.many 1 @16",
		"func:src/store.run > func:src/db.open 2 @13",
		"func:src/store.run > func:src/db/pool.start 0 @15",
		"func:src/store.run > method:src/store.Store.new - @17",
		"func:src/store.tests.t > func:src/store.run 1 @26",
		"func:src/store.tests.t > func:src/store.tests.help 0 @26",
		"func:src/store.tests.t > func:src/store.told 0 @26",
		"func:src/store.told > func:src/db.many 1 @22",
		"method:src/store.Store.drop > func:src/db/pool.stop 0 @10",
		"method:src/store.Store.get > method:src/store.Store.new - @6",
		"method:src/store.Store.get > method:src/store.Store.put 2 @6",
	})
}

// TestCalls_AMethodOfAnotherValue: what a chain of names ends in, and a
// method of a value that is neither this nor self, have no type here to be
// looked up by, though a name in the chain is a module's and the method's
// is one of the type around. Break: read the last two names of a chain, or
// any receiver as self.
func TestCalls_AMethodOfAnotherValue(t *testing.T) {
	eq(t, "ts", calledIn("ts", extract(t, "ts", []string{"."}, map[string]string{
		"a.ts": "import * as b from './lib';\na.b.open('x');\n", "lib.ts": libTS})), nil)
	eq(t, "rust", calledIn("rust", extract(t, "rust", []string{"."}, map[string]string{
		"src/lib.rs": "struct A;\nimpl A {\n    fn a(&self, o: A) { self.b.c(); o.c(); }\n    fn c(&self) {}\n}\n"})), nil)
}

// TestCalls_AreUncertain: no compiler confirms a call read by name, so each
// is algorithmic at 0.7, under the confidence of a certain edge. Break:
// write it at 0.9.
func TestCalls_AreUncertain(t *testing.T) {
	n := 0
	for _, r := range extract(t, "ts", []string{"."}, map[string]string{"a.ts": "function f() {}\nf();\n"}) {
		if e := r.Edge; e != nil && e.Pred == graph.Calls {
			n++
			if e.Conf != 0.7 || e.Conf >= graph.CertainConf || e.Tier != graph.Algorithmic {
				t.Errorf("%s is %s at %v, want algorithmic at 0.7", e.Key(), e.Tier, e.Conf)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d calls, want 1", n)
	}
}

// TestUses_CallsWhereTheyAreRead: the reader says it reads calls for the
// languages it does and for no other, whose callers would then read as none;
// and an overlay, which reads one file, carries none.
func TestUses_CallsWhereTheyAreRead(t *testing.T) {
	for _, l := range Langs() {
		r := Resolver{Of: l}
		if got, want := r.Uses()[0].Carried.Has(graph.Calls), l == "ts" || l == "rust" || l == "java" || l == "php" || l == "ruby"; got != want {
			t.Errorf("%s: calls read %v, want %v", l, got, want)
		}
		if r.OverlayCarried().Has(graph.Calls) {
			t.Errorf("%s: an overlay carries calls", l)
		}
	}
}

// TestCalls_ArgumentsAreReadOnce: calls nested to a depth no walk by calls
// of itself would stand, and a line of comparisons that never close, are
// read in one pass and count the same arguments.
func TestCalls_ArgumentsAreReadOnce(t *testing.T) {
	const deep = 20000
	src := "function f(a) {}\nfunction g() { " + strings.Repeat("f(1, ", deep) + "1" + strings.Repeat(")", deep) + " }\n" +
		"function h(a) { return [" + strings.Repeat("a < ", deep) + "a] }\n"
	f, err := scanFile("a.js", []byte(src), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != deep || slices.ContainsFunc(f.calls, func(c Call) bool { return c.Name != "f" || c.Argc != 2 }) {
		t.Errorf("%d calls, want %d of f with two arguments", len(f.calls), deep)
	}
}

// TestRouteScope: a test's and a benchmark's file are known by the marks
// tools find them by, the name before the directory, and a name that only
// holds the word is the program's own.
func TestRouteScope(t *testing.T) {
	for rel, want := range map[string]string{
		"src/a.ts": "", "test/a.ts": "test", "x/tests/a.rs": "test", "src/__tests__/a.ts": "test", "a_test.py": "test", "a.test.ts": "test",
		"a_spec.rb": "test", "a.spec.ts": "test", "bench/a.ts": "benchmark", "x/benchmarks/a.rs": "benchmark", "a_bench.rs": "benchmark", "a.bench.ts": "benchmark",
		"tests/bench/a.ts": "benchmark", "bench/a.test.ts": "test", "latest/a.ts": "", "src/attest.ts": "", "src/test.ts": "", "workbench/a.ts": "",
	} {
		if got := routeScope(rel); got != want {
			t.Errorf("%s: %q, want %q", rel, got, want)
		}
	}
}

// TestContracts_ATestsRouteIsMarked: a route a test or a benchmark serves or
// requests is written, with what it is run for and under every other route's
// confidence; a table it reads is a table read. Break: write it as the
// program's own, or not at all.
func TestContracts_ATestsRouteIsMarked(t *testing.T) {
	const src = "app.get('/v1/x', h);\nfetch('/v1/y');\ndb.query('SELECT a FROM users');\n"
	recs := extract(t, "ts", []string{"."}, map[string]string{"src/a.ts": src, "test/a.ts": src, "src/a.bench.ts": src})
	got := map[string]int{}
	for _, r := range recs {
		e := r.Edge
		if e == nil || !slices.Contains([]graph.Pred{graph.Exposes, graph.Consumes, graph.Reads}, e.Pred) {
			continue
		}
		scope, conf := "", 0.7
		switch {
		case e.Pred == graph.Reads:
			conf = 0.9
		case e.Src == "file:test/a.ts":
			scope, conf = "test", 0.3
		case e.Src == "file:src/a.bench.ts":
			scope, conf = "benchmark", 0.3
		}
		if e.Attrs["scope"] != scope || e.Conf != conf {
			t.Errorf("%s: scope %q at %v, want %q at %v", e.Key(), e.Attrs["scope"], e.Conf, scope, conf)
		}
		got[string(e.Pred)]++
	}
	for _, p := range []graph.Pred{graph.Exposes, graph.Consumes, graph.Reads} {
		if got[string(p)] != 3 {
			t.Errorf("%d %s edges, want one a file", got[string(p)], p)
		}
	}
}
