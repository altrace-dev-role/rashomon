package pylite

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// tlName64 is a table name of maxTableName bytes, the longest one kept.
var tlName64 = strings.Repeat("t", maxTableName)

// tlCases are Python sources holding SQL strings and the tables sqlTables
// keeps from them (TABLE LINKS), each as its name, w for a write or r for a
// read, and its line in the file. A word holding tlcanary stands where a
// value, a column, prose or a comment is, and is never kept. The rows named
// cost are what the rules give up: the table there is not linked.
var tlCases = []struct{ why, src, want string }{
	{"a read keeps the table and not the WHERE value", `q = "SELECT id FROM users WHERE token = 'tlcanary_where'"`, "users r 1"},
	{"a column is no table", `q = "SELECT tlcanary_col FROM users"`, "users r 1"},
	{"one edge per verb", `a = "SELECT * FROM t_read"
b = "INSERT INTO t_ins (id) VALUES (1)"
c = "UPDATE t_upd SET x = 1"
d = "DELETE FROM t_del WHERE x = 1"`, "t_read r 1, t_ins w 2, t_upd w 3, t_del w 4"},
	{"UPDATE writes its target and reads its FROM", `q = "UPDATE a SET x = b.x FROM b WHERE a.id = b.id"`, "a w 1, b r 1"},
	{"INSERT with a SELECT writes its INTO and reads its FROM", `q = "INSERT INTO archive SELECT * FROM orders"`, "archive w 1, orders r 1"},
	{"DELETE writes its first FROM and reads a later one", `q = "DELETE FROM a WHERE id IN (SELECT id FROM b WHERE x = 1)"`, "a w 1, b r 1"},
	{"JOIN reads, and a schema stays on the name", `q = "SELECT * FROM public.orders o JOIN public.users u ON u.id = o.uid"`, "public.orders r 1, public.users r 1"},
	{"a string passed, bound by keyword, listed or raw is read", `run(sql="SELECT * FROM kw_tbl")
qs = ["SELECT * FROM l_one", "SELECT * FROM l_two"]
q = r"SELECT * FROM raw_tbl"`, "kw_tbl r 1, l_one r 2, l_two r 2, raw_tbl r 3"},
	{"lines count from the file's first, across a long string", `x = 1


def f(db):
    db.execute("SELECT * FROM late")
    return db.execute("""
SELECT id
FROM users
JOIN orgs ON orgs.id = users.org_id
""")`, "late r 5, users r 8, orgs r 9"},
	{"a comment line's quotes open no string", `# don't read "SELECT * FROM tlcanary_hash"
q = "SELECT * FROM y"`, "y r 2"},
	{"prose in capitals is no statement", `print("Select a file from disk")
log.warning("UPDATE failed for tlcanary_prose")
log.info("SELECT the tlcanary_noun option")`, ""},
	{"a docstring, a bare string and a returned string are not read", `"""DELETE FROM tlcanary_mod"""
def f(db):
    """SELECT id FROM tlcanary_doc"""
    "SELECT * FROM tlcanary_bare"
    return "SELECT * FROM tlcanary_ret"`, ""},
	{"a string right after another is not read", `q = ("SELECT * " "FROM tlcanary_cat")`, ""},
	{"an f-string's fields are not read and refuse a name they touch", `a = f"SELECT * FROM {table} WHERE id = {uid}"
b = f"SELECT * FROM t_{n}"
c = f"SELECT * FROM users WHERE id = {uid}"
d = f"""SELECT * FROM e WHERE id = {
    uid
} AND EXISTS (SELECT 1 FROM g WHERE g.id = e.id)"""`, "users r 3, e r 4, g r 6"},
	{"a placeholder is no name", `a = "SELECT * FROM {}"
b = "SELECT * FROM %s"
c = "SELECT * FROM :tbl"
d = "SELECT * FROM $1"
e = "SELECT * FROM ?"`, ""},
	{"a quoted or bracketed name is refused, never trimmed", "a = 'SELECT * FROM \"users\"'\nb = \"SELECT * FROM `users`\"\nc = \"SELECT * FROM [users]\"", ""},
	{"a comment or a comma before the name refuses it", `a = "SELECT * FROM /* tlcanary_c */ users"
b = """SELECT * FROM -- pick one
users"""
c = "SELECT * FROM users -- tlcanary_tail"
d = "SELECT * FROM a, b"`, "users r 4, a r 5"},
	{"a name holds at most one dot", `a = "SELECT * FROM a.b.c"
b = "SELECT * FROM s.t"
c = "SELECT * FROM .t"`, "s.t r 2"},
	{"a name holds at most 64 bytes", "a = \"SELECT * FROM " + tlName64 + "\"\nb = \"SELECT * FROM " + tlName64 + "x\"", tlName64 + " r 1"},
	{"a keyword is no name", `a = "DELETE FROM WHERE id = 1"
b = "SELECT * FROM JOIN"`, ""},
	{"a FROM right after DISTINCT is an operator's and opens no table", `a = "SELECT a FROM t WHERE a IS DISTINCT FROM tlcanary_isd"
b = "SELECT a FROM t WHERE a IS NOT DISTINCT FROM tlcanary_isnd"
c = "DELETE FROM t_del WHERE a IS DISTINCT FROM tlcanary_del"`, "t r 1, t r 2, t_del w 3"},
	{"a FROM inside a call's parentheses opens no table", `a = "SELECT SUBSTRING(code FROM tlcanary_sub FOR 3) FROM t"
b = "SELECT EXTRACT(YEAR FROM tlcanary_ext + 1) FROM t"
c = "SELECT TRIM(BOTH 'x' FROM tlcanary_trim || y) FROM t"
d = "SELECT OVERLAY(s PLACING 'x' FROM tlcanary_ovl FOR 2) FROM t"
e = "SELECT EXTRACT(YEAR FROM tlcanary_eg), TRIM(BOTH 'x' FROM tlcanary_tg) FROM t"
f = "SELECT SUBSTRING(code FROM tlcanary_only FOR 3)"`, "t r 1, t r 2, t r 3, t r 4, t r 5"},
	{"a query in parentheses still reads, inside a call too", `a = "SELECT a FROM t WHERE id IN (SELECT a FROM t1 WHERE x = 1)"
b = "SELECT COALESCE((SELECT a FROM t2 WHERE x = 1), 0) FROM t"
c = "SELECT a FROM t WHERE EXISTS ( SELECT 1 FROM t3 WHERE x = 1 )"
d = "SELECT a FROM t WHERE id IN (WITH w AS (SELECT 1) SELECT id FROM t4 )"`, "t r 1, t1 r 1, t2 r 2, t r 2, t r 3, t3 r 3, t r 4, t4 r 4"},
	{"a group's first word is read in any case and may open inside a word", `a = "SELECT a FROM t WHERE x IN (select b FROM u WHERE y = 1)"
b = "SELECT a FROM t WHERE x IN(SELECT b FROM u WHERE y = 1)"`, "t r 1, u r 1, t r 2, u r 2"},
	{"a closing parenthesis with no group open pops nothing", `q = "SELECT f(a)) FROM t WHERE x = 1"`, "t r 1"},
	{"cost: lowercase SQL is not read", `q = "select id from users"`, ""},
	{"cost: a name joined to its column list is refused", `q = "INSERT INTO users(id) VALUES (?)"`, ""},
	{"cost: a statement that opens with WITH is not read", `q = "WITH t AS (SELECT 1) SELECT * FROM t"`, ""},
	{"cost: a subquery's name joined to its closing parenthesis is refused", `q = "SELECT a FROM t WHERE id IN (SELECT a FROM t1)"`, "t r 1"},
}

// tlRefs is the tables sqlTables reads from src, each as its name, w or r,
// and its line, joined by commas.
func tlRefs(src string) string {
	var out []string
	for _, r := range sqlTables(src) {
		rw := "r"
		if r.write {
			rw = "w"
		}
		out = append(out, fmt.Sprintf("%s %s %d", r.name, rw, r.line))
	}
	return strings.Join(out, ", ")
}

// TestTABLELINKS_TheReaderKeepsTheseNames: of each tlCases source, the
// tables sqlTables keeps are exactly the row's, with their verbs and lines,
// and no tlcanary word leaves it. Break: read a lowercase, prose, docstring
// or returned string, trim a name, keep a placeholder, a quoted name or a
// field, take a name past a comment or a comma, count a line from the
// string and not from the file, read a FROM after DISTINCT or inside a
// call's parentheses, take a query's parentheses (spaced, opened inside a
// word, by WITH, in lowercase or inside a call) for a call's, or fail on a
// closing parenthesis with no group open.
func TestTABLELINKS_TheReaderKeepsTheseNames(t *testing.T) {
	for _, c := range tlCases {
		got := tlRefs(c.src)
		if got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.why, got, c.want)
		}
		if strings.Contains(got, "tlcanary") {
			t.Errorf("%s: a canary left the reader: %q", c.why, got)
		}
	}
}

// tlSource is a Python file whose SQL strings stand at the module's top, in
// a function and in a method, under a module docstring that holds SQL.
const tlSource = `"""DELETE FROM tlcanary_doc"""
AUDIT = "INSERT INTO audit (id) VALUES (1)"


def load(key):
    return run("""
SELECT id
FROM users WHERE token = 'tlcanary_extract'
""", key)


class Store:
    def put(self, key):
        return self.db.execute("INSERT INTO kv (k) VALUES (?)", key)
`

// tlResolver reads the unit u, which holds the top-level module app.
func tlResolver() Resolver {
	return Resolver{Units: []Unit{{Path: "u", ModRoot: "u"}}, Modules: map[string]string{"app": "u"}}
}

// TestTABLELINKS_ExtractWritesEachTableFromItsDef: of tlSource's SQL
// strings, Extract writes one table node per name, the name its one
// attribute, and per name a reads or writes edge, the line its one
// attribute, from the function or method whose lines hold the string's
// opening line, or from the file at the module's top; the docstring and the
// canaries give nothing. Break: take an edge from the wrong def or from the
// file, drop the line, add a key, or read the docstring.
func TestTABLELINKS_ExtractWritesEachTableFromItsDef(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "u", "app", "main.py")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(tlSource), 0o644); err != nil {
		t.Fatal(err)
	}
	recs, err := tlResolver().Extract(root, []string{"u/app/main.py"}, graph.RevCommit("c1"))
	if err != nil {
		t.Fatal(err)
	}
	var tables, links []string
	for _, r := range recs {
		switch {
		case r.Node != nil && r.Node.Kind == "table":
			tables = append(tables, fmt.Sprintf("%s %v", r.Node.ID, r.Node.Attrs))
		case r.Edge != nil && (r.Edge.Pred == graph.Reads || r.Edge.Pred == graph.Writes):
			links = append(links, fmt.Sprintf("%s %s %s %v", r.Edge.Src, r.Edge.Pred, r.Edge.Dst, r.Edge.Attrs))
		}
	}
	if got, want := strings.Join(tables, "; "), "tbl:audit map[name:audit]; tbl:users map[name:users]; tbl:kv map[name:kv]"; got != want {
		t.Errorf("tables\n got %q\nwant %q", got, want)
	}
	want := strings.Join([]string{
		string(graph.FileID("u/app/main.py")) + " writes tbl:audit map[line:2]",
		string(graph.SymID(Lang, "u", "func", "app.main.load")) + " reads tbl:users map[line:8]",
		string(graph.SymID(Lang, "u", "method", "app.main.Store.put")) + " writes tbl:kv map[line:14]",
	}, "; ")
	if got := strings.Join(links, "; "); got != want {
		t.Errorf("reads and writes\n got %q\nwant %q", got, want)
	}
	b, err := json.Marshal(recs)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "tlcanary") {
		t.Errorf("a canary word is in the records: %s", b)
	}
}

// TestTABLELINKS_OverlayWritesNoTable: Overlay over tlSource returns the
// file's functions but no table node and no reads or writes edge: a table
// is written by a committed write alone, so an edit leaves the index's
// links standing. Break: emit tableRecords from write when committed is
// false.
func TestTABLELINKS_OverlayWritesNoTable(t *testing.T) {
	recs, err := tlResolver().Overlay("u/app/main.py", []byte(tlSource), graph.RevCommit("c1"), 1)
	if err != nil {
		t.Fatal(err)
	}
	load := graph.SymID(Lang, "u", "func", "app.main.load")
	seen := false
	for _, r := range recs {
		seen = seen || (r.Node != nil && r.Node.ID == load)
		if r.Node != nil && r.Node.Kind == "table" {
			t.Errorf("the overlay has the table node %s", r.Node.ID)
		}
		if r.Edge != nil && (r.Edge.Pred == graph.Reads || r.Edge.Pred == graph.Writes) {
			t.Errorf("the overlay has the %s edge from %s to %s", r.Edge.Pred, r.Edge.Src, r.Edge.Dst)
		}
	}
	if !seen {
		t.Fatalf("premise: the overlay has no node %s", load)
	}
}
