package pylite

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// maxTableName is the most bytes a table name read from a SQL string may
// hold, a schema and its dot included.
const maxTableName = 64

// tableRef is one table a SQL string of a file names (sqlTables): the name
// as the string spells it, whether the statement writes the table, the
// 1-based line of the name, and the line of the string's opening quote,
// which decides the def around it (enclosing). last says the name ends the
// string's text.
type tableRef struct {
	name  string
	write bool
	line  int
	start int
	last  bool
}

// sqlKeywords are capitalised SQL words that are never a table's name: one
// of them right after FROM, JOIN, INTO or UPDATE keeps nothing. The list is
// in byte order, with no word twice, for slices.BinarySearch (tableName), and
// a constant slice, which a map would not be: a map literal is built at every
// start of the binary (RES-2).
var sqlKeywords = []string{
	"ALL", "AND", "AS", "BY", "CASE", "CROSS",
	"DEFAULT", "DELETE", "DISTINCT", "ELSE", "END",
	"EXISTS", "FROM", "FULL", "GROUP", "HAVING",
	"IGNORE", "IN", "INNER", "INSERT", "INTO",
	"IS", "JOIN", "LATERAL", "LEFT", "LIMIT",
	"NATURAL", "NOT", "NULL", "OFFSET", "ON",
	"ONLY", "OR", "ORDER", "OUTER", "REPLACE",
	"RETURNING", "RIGHT", "SELECT", "SET", "TABLE",
	"THEN", "UNION", "UPDATE", "USING", "VALUES",
	"WHEN", "WHERE", "WITH",
}

// sqlTables is the tables the SQL strings of src, a file's bytes as
// written, name (TABLE LINKS). It walks the string literals as blank does,
// to the same extents, and reads one only where it stands as a value
// (sqlPlace). The fields of an f-string or a t-string are not read: each is
// one brace in the text read (fieldless), and a name it touches is not
// kept. Neither is a name that ends a string more text is joined to (joined),
// as orders_ in "SELECT * FROM orders_" + year: it is the start of one. Of a
// string, only the names sqlRefs keeps leave this function.
func sqlTables(src string) []tableRef {
	var out []tableRef
	var notes [][2]int // the comments passed, from the # to the line's end
	at, line, depth := 0, 1, 0
	for i := 0; i < len(src); {
		switch src[i] {
		case '#':
			notes = append(notes, [2]int{i, lineEnd(src, i)})
			i = lineEnd(src, i)
		case '(', '[', '{':
			depth++
			i++
		case ')', ']', '}':
			depth--
			i++
		case '\'', '"':
			from, to, next := quoted(src, i, 0)
			if sqlPlace(src, i, notes) {
				text := src[from:to]
				if fstring(src, i) {
					text = fieldless(src, from, to, src[i:from])
				}
				line += strings.Count(src[at:i], "\n")
				at = i
				for _, r := range sqlRefs(text) {
					if r.last && joined(src, next, depth > 0) {
						continue
					}
					r.line += line
					r.start = line
					out = append(out, r)
				}
			}
			i = next
		default:
			i++
		}
	}
	return out
}

// sqlPlace reports whether the string literal whose opening quote is s[i]
// stands as a value the code passes or binds: past its prefix and the
// spaces, line ends and comments (notes, those before i in order) before it,
// the byte before it is an opening parenthesis or bracket, a comma or an equals
// sign. A docstring, a string alone as a statement and a string right after
// another is not read.
func sqlPlace(s string, i int, notes [][2]int) bool {
	k := i
	for k > 0 && wordByte(s[k-1]) {
		k--
	}
	if !stringPrefix(s[k:i]) {
		return false
	}
	for n := len(notes) - 1; k > 0; {
		switch {
		case strings.IndexByte(" \t\f\r\n", s[k-1]) >= 0:
			k--
		case n >= 0 && notes[n][0] < k && k <= notes[n][1]:
			k = notes[n][0]
			n--
		default:
			return strings.IndexByte("([,=", s[k-1]) >= 0
		}
	}
	return false
}

// stringPrefix reports whether p is what may stand right before a string's
// opening quote, nothing included.
func stringPrefix(p string) bool {
	switch strings.ToLower(p) {
	case "", "r", "u", "b", "f", "t", "br", "rb", "fr", "rf", "tr", "rt":
		return true
	}
	return false
}

// joined reports whether more text is put after the string that ends before
// s[i]: past spaces, comments and joined lines, and past line ends where a
// bracket is open, a + or another string follows it.
func joined(s string, i int, open bool) bool {
	for i < len(s) {
		switch c := s[i]; {
		case c == '#':
			i = lineEnd(s, i)
		case c == ' ' || c == '\t' || c == '\f' || open && (c == '\r' || c == '\n'):
			i++
		case c == '\\' && i+1 < len(s) && (s[i+1] == '\r' || s[i+1] == '\n'):
			i += 2
			if s[i-1] == '\r' && i < len(s) && s[i] == '\n' {
				i++
			}
		default:
			k := i
			for k < len(s) && k < i+2 && wordByte(s[k]) {
				k++
			}
			return c == '+' || k < len(s) && (s[k] == '\'' || s[k] == '"') && stringPrefix(s[i:k])
		}
	}
	return false
}

// fieldless is the inside s[from:to] of an f-string or a t-string whose
// closing quotes are cl, each field (its braces, its expression and its
// format spec) replaced by one brace and the field's line ends, so no byte
// of a field is read and no line moves. A doubled brace is text, and a
// backslash takes no brace after it, as inside reads them.
func fieldless(s string, from, to int, cl string) string {
	var b strings.Builder
	for j := from; j < to; {
		c := s[j]
		switch {
		case c == '\\' && braceAfter(s, j):
			b.WriteByte(c)
			j++
		case c == '\\':
			k := min(escape(s, j), to)
			b.WriteString(s[j:k])
			j = k
		case strings.HasPrefix(s[j:to], "{{"):
			b.WriteString("{{")
			j += 2
		case c == '{':
			k := min(field(s, j+1, cl, 1), to)
			b.WriteByte('{')
			for range strings.Count(s[j:k], "\n") {
				b.WriteByte('\n')
			}
			j = k
		default:
			b.WriteByte(c)
			j++
		}
	}
	return b.String()
}

// sqlWord is one word of a SQL string's text: where it starts, its bytes,
// whether it holds a quote (a quoted name, a literal, or part of one), and
// whether only white space lies between it and the word before it.
type sqlWord struct {
	at    int
	text  string
	quote bool
	tight bool
}

// sqlWords splits text into words at white space, commas and semicolons. A
// quote (', " or `) and what it holds up to its closing quote, a doubled
// quote taken as text, is part of the word it is in, and one that does not
// close runs to the end. A comment (-- to the line end, /* to */) ends a
// word and is none. A comma, a semicolon or a comment between two words
// leaves the second one not tight.
func sqlWords(text string) []sqlWord {
	var out []sqlWord
	w := sqlWord{at: -1}
	clean := true
	flush := func(j int) {
		if w.at >= 0 {
			w.text = text[w.at:j]
			out = append(out, w)
			clean = true
		}
		w = sqlWord{at: -1}
	}
	open := func(j int) {
		if w.at < 0 {
			w = sqlWord{at: j, tight: clean}
		}
	}
	for j := 0; j < len(text); {
		c := text[j]
		switch {
		case strings.HasPrefix(text[j:], "--"):
			flush(j)
			clean = false
			j = lineEnd(text, j)
		case strings.HasPrefix(text[j:], "/*"):
			flush(j)
			clean = false
			if k := strings.Index(text[j+2:], "*/"); k >= 0 {
				j += k + 4
			} else {
				j = len(text)
			}
		case strings.IndexByte(" \t\n\r\f\v", c) >= 0:
			flush(j)
			j++
		case c == ',' || c == ';':
			flush(j)
			clean = false
			j++
		case c == '\'' || c == '"' || c == '`':
			open(j)
			w.quote = true
			j = sqlQuoteEnd(text, j)
		default:
			open(j)
			j++
		}
	}
	flush(len(text))
	return out
}

// sqlQuoteEnd is the index after the quote that closes the one at text[j],
// a doubled quote inside taken as text, or len(text) when none closes it.
func sqlQuoteEnd(text string, j int) int {
	q := text[j]
	for k := j + 1; k < len(text); k++ {
		if text[k] != q {
			continue
		}
		if k+1 < len(text) && text[k+1] == q {
			k++
			continue
		}
		return k + 1
	}
	return len(text)
}

// sqlRefs is the tables one SQL string's text names, each line counted
// from the string's first (0). The text's first word is its verb, in
// capitals: SELECT, which needs a FROM; INSERT, which needs an INTO and,
// after it, a VALUES or a SELECT; UPDATE, which needs a SET; or DELETE,
// which needs a FROM. Any other first word, or a verb without its partner,
// names nothing. A name is the word right after FROM, JOIN, INSERT's first
// INTO or the verb UPDATE, with only white space between them, and is kept
// only when tableName holds for it whole and it holds no quote. A write is
// the name after INSERT's INTO, after UPDATE, or after DELETE's first FROM;
// the name after any other FROM or JOIN is a read. A FROM right after
// DISTINCT (IS DISTINCT FROM) or inside a call's parentheses (sqlInCall,
// as in EXTRACT(YEAR FROM d)) is an operator's word and opens no table.
func sqlRefs(text string) []tableRef {
	ws := sqlWords(text)
	if len(ws) == 0 || ws[0].quote {
		return nil
	}
	find := func(from int, kw string) int {
		for k := from; k < len(ws); k++ {
			if !ws[k].quote && ws[k].text == kw {
				return k
			}
		}
		return -1
	}
	target := -1
	switch ws[0].text {
	case "SELECT":
		if find(1, "FROM") < 0 {
			return nil
		}
	case "INSERT":
		into := find(1, "INTO")
		if into < 0 || (find(into+1, "VALUES") < 0 && find(into+1, "SELECT") < 0) {
			return nil
		}
		target = into
	case "UPDATE":
		if find(1, "SET") < 0 {
			return nil
		}
		target = 0
	case "DELETE":
		if target = find(1, "FROM"); target < 0 {
			return nil
		}
	default:
		return nil
	}
	call := sqlInCall(ws)
	var out []tableRef
	at, line := 0, 0 // the lines are counted on from the name before
	for k := 0; k+1 < len(ws); k++ {
		read := !ws[k].quote && (ws[k].text == "JOIN" || (ws[k].text == "FROM" && !call[k] && (k == 0 || ws[k-1].text != "DISTINCT")))
		if k != target && !read {
			continue
		}
		n := ws[k+1]
		if !n.tight || n.quote || !tableName(n.text) {
			continue
		}
		line += strings.Count(text[at:n.at], "\n")
		at = n.at
		out = append(out, tableRef{name: n.text, write: k == target, line: line, last: n.at+len(n.text) == len(text)})
	}
	return out
}

// sqlInCall marks each word of ws whose innermost open parenthesis, when
// the word starts, holds no query: a group is a query when its first word
// is SELECT or WITH in any ASCII case (IN (SELECT ...)), and any other
// group is a call's arguments (SUBSTRING(s FROM i FOR 3)). A group may open
// inside a word, as IN(SELECT does: its first word is the rest of the word
// after the parenthesis or, when none is left, the next word. A parenthesis
// inside quotes is text, and a closing one with no group open pops nothing.
func sqlInCall(ws []sqlWord) []bool {
	marks := make([]bool, len(ws))
	var query []bool
	for k, w := range ws {
		marks[k] = len(query) > 0 && !query[len(query)-1]
		for i := 0; i < len(w.text); i++ {
			switch w.text[i] {
			case '\'', '"', '`':
				i = sqlQuoteEnd(w.text, i) - 1
			case '(':
				first := w.text[i+1:]
				if first == "" && k+1 < len(ws) {
					first = ws[k+1].text
				}
				query = append(query, sqlQueryWord(first))
			case ')':
				if len(query) > 0 {
					query = query[:len(query)-1]
				}
			}
		}
	}
	return marks
}

// sqlQueryWord reports whether s opens with SELECT or WITH, in any ASCII
// case, as a whole word. Its first len(kw) bytes fold to kw's ASCII letters
// only when they are ASCII: a byte beyond ASCII leaves fewer letters.
func sqlQueryWord(s string) bool {
	for _, kw := range []string{"SELECT", "WITH"} {
		n := len(kw)
		if len(s) >= n && strings.EqualFold(s[:n], kw) && (len(s) == n || !wordByte(s[n])) {
			return true
		}
	}
	return false
}

// tableName reports whether w may be kept as a table's name as it is: an
// ASCII name (a letter or an underscore, then letters, digits and
// underscores), or two joined by one dot (schema.table), of at most
// maxTableName bytes, and no word of sqlKeywords. Anything else, a brace,
// a quote, a parenthesis, a backslash or a placeholder's %, ?, : or $
// among them, keeps nothing; nothing is trimmed off a name.
func tableName(w string) bool {
	if len(w) > maxTableName {
		return false
	}
	if _, keyword := slices.BinarySearch(sqlKeywords, w); keyword {
		return false
	}
	schema, name, dotted := strings.Cut(w, ".")
	if !dotted {
		return plainName(w)
	}
	return plainName(schema) && plainName(name)
}

// plainName reports whether p is one ASCII name: a letter or an
// underscore, then letters, digits and underscores.
func plainName(p string) bool {
	if p == "" {
		return false
	}
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c == '_' || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z'):
		case '0' <= c && c <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

// enclosing is the key of the def whose lines, line to end, hold line, or ""
// when none does. The defs scan reads are in the order of their lines and no
// two share one, a def in another's body being part of that body, so the last
// that starts at line or before it is the only one that may hold it.
func enclosing(defs []def, line int) string {
	n := sort.Search(len(defs), func(k int) bool { return defs[k].line > line })
	if n == 0 || line > defs[n-1].end {
		return ""
	}
	return defs[n-1].key()
}

// tableRecords is the records of the tables refs names in file: a table
// node per name, its one attribute the name, and per ref a reads or writes
// edge, its one attribute the name's line, from the def around the string
// (enclosing, through byKey) or from the file when none is. write emits
// them on a committed write alone: Overlay carries no table.
func tableRecords(refs []tableRef, defs []def, byKey map[string]graph.ID, file graph.ID, rev graph.Rev, conf float64, algo graph.Prov) []graph.Record {
	var recs []graph.Record
	seen := map[string]bool{}
	for _, q := range refs {
		tbl := graph.TableID(q.name)
		if !seen[q.name] {
			seen[q.name] = true
			recs = append(recs, graph.Record{Node: &graph.Node{ID: tbl, Kind: "table", Tier: graph.Algorithmic, Conf: conf, Rev: rev, Prov: algo,
				Attrs: map[string]string{"name": q.name}}})
		}
		src := file
		if k := enclosing(defs, q.start); k != "" {
			src = byKey[k]
		}
		pred := graph.Reads
		if q.write {
			pred = graph.Writes
		}
		recs = append(recs, graph.Record{Edge: &graph.Edge{Src: src, Pred: pred, Dst: tbl, Tier: graph.Algorithmic, Conf: conf, Rev: rev, Prov: algo,
			Attrs: map[string]string{"line": strconv.Itoa(q.line)}}})
	}
	return recs
}
