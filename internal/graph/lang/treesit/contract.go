package treesit

import (
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/pylite"
)

// The kinds of contract a file is read for.
const (
	kindHTTP  = "http"
	kindEvent = "event"
	kindTable = "table"
)

// prefixes is the path each class of a file states for its routes, and which
// class's routes a byte is in: of two classes that hold it, the last written.
type prefixes struct {
	paths []string
	in    *sweep
}

// contracts reads what the file serves, sends, publishes and takes, and the
// tables its SQL strings name, in the order written: each from a literal at
// a call or an annotation whose shape says which. A call whose receiver
// says neither server nor client is none.
func (r *reader) contracts() {
	pre := r.prefixes()
	for i := range r.t {
		switch t := r.t[i]; {
		case t.kind == str:
			r.tables(i)
		case t.kind == word:
			r.call(i)
		case t.text == "@" && r.isWord(i+1):
			r.annotation(i, pre)
		case t.text == "#" && r.is(i+1, "[") && r.is(i+3, "("):
			if verb := httpVerb(r.text(i + 2)); verb != "" && r.isStr(i+4) {
				r.expose(verb, r.t[i+4].text, i)
			}
		}
	}
}

// maxContractBytes is how long the name of a contract may be: a path, a topic
// or a table's name. A class's path is spelled again for each route under it,
// so one of a file's length would cost its square. No name people write nears
// it, and one past it makes no contract: cut, it would be another's.
const maxContractBytes = 1024

// maxMethodBytes is how long the method of a request or a route may be. The
// longest one registered has 17 bytes. A request inside another finds the
// innermost's method, so one of a file's length would be kept once for each.
const maxMethodBytes = 32

// contract writes one contract, read at token i.
func (r *reader) contract(c Contract, i int) {
	if len(c.Name) > maxContractBytes || len(c.Method) > maxMethodBytes {
		return
	}
	c.Line, c.At = r.t[i].line, r.t[i].at
	r.f.Contracts = append(r.f.Contracts, c)
}

// expose writes a route the file serves, where path is one.
func (r *reader) expose(verb, path string, i int) {
	if path = route(path); strings.HasPrefix(path, "/") {
		r.contract(Contract{Kind: kindHTTP, Method: verb, Name: path, Pred: graph.Exposes}, i)
	}
}

// route is a path as it may stand in an id: up to its query, "" for text
// with white space in it, which is no path.
func route(path string) string {
	if k := strings.IndexAny(path, "?#"); k >= 0 {
		path = path[:k]
	}
	if strings.ContainsAny(path, " \t\r\n") {
		return ""
	}
	return path
}

// httpVerb is the method a call or an attribute of that name sends or
// serves, "" for any other name.
func httpVerb(name string) string {
	switch name {
	case "get", "post", "put", "patch", "delete", "head", "options":
		return strings.ToUpper(name)
	}
	return ""
}

// receiver is the name a call's method is of, in lower case and without its
// sigil, "" for a call on another call's result; dotted is false for a call
// of a bare name.
func (r *reader) receiver(i int) (name string, dotted bool) {
	if !r.in(i-1, ".", "->", "::", "?.", "?->", "&.") {
		return "", false
	}
	return strings.ToLower(strings.TrimLeft(r.text(i-2), "$@#")), true
}

// serves reports whether a receiver of that name is one routes are set on.
func serves(name string) bool {
	return slices.Contains([]string{"app", "router", "server", "fastify", "route", "blueprint", "bp"}, name) ||
		strings.HasSuffix(name, "router") || strings.HasSuffix(name, "app") || strings.HasSuffix(name, "server")
}

// sends reports whether a receiver of that name is one requests are made
// by.
func sends(name string) bool {
	return slices.Contains([]string{"axios", "requests", "httparty", "got", "ky", "httpx"}, name) ||
		strings.HasSuffix(name, "client") || strings.HasSuffix(name, "http")
}

// call reads the call of the name at i.
func (r *reader) call(i int) {
	if !r.is(i+1, "(") {
		if r.sp.marks {
			r.bareRoute(i)
		}
		return
	}
	args := r.parts(i+1, false)
	if len(args) == 0 {
		return
	}
	name := r.text(i)
	recv, dotted := r.receiver(i)
	verb := httpVerb(name)
	switch {
	case !dotted && name == "fetch":
		r.consume(r.methodOf(args[1:]), args[0], i)
	case !dotted:
	case verb != "" && sends(recv):
		r.consume(verb, args[0], i)
	case verb != "" && serves(recv):
		if path, base, ok := r.address(args[0]); ok && base == "" && r.isStr(args[0][0]) {
			r.expose(verb, path, i)
		}
	case name == "route" && r.isStr(args[0][0]):
		r.routes(i, args, serves(recv))
	default:
		r.event(name, args, i)
	}
}

// bareRoute reads a route set by a call with no receiver and no
// parentheses: the verb first on its line, a path, and on the same line a
// block or what the path goes to.
func (r *reader) bareRoute(i int) {
	verb := httpVerb(r.text(i))
	if verb == "" || !r.t[i].first || !r.isStr(i+1) || r.t[i+1].first {
		return
	}
	for k := i + 2; k < len(r.t) && !r.t[k].first; k++ {
		if r.in(k, "do", "to:", "=>") {
			r.expose(verb, "/"+strings.TrimPrefix(r.t[i+1].text, "/"), i)
			return
		}
	}
}

// routes reads a call that sets a path, args its arguments: the methods it
// lists, or the handler of each one, or each one called on its result. A
// method is a string of the list itself: one a call in the list holds is that
// call's, and read here too, a list inside a list inside a list would serve
// the innermost's strings once for every level. The path is cut to its route
// once, and not again for each method.
func (r *reader) routes(i int, args [][2]int, server bool) {
	path := route(r.t[args[0][0]].text)
	if len(path) > maxContractBytes {
		return // no route of it is kept (contract)
	}
	found := false
	each := func(k, end int) {
		for ; k < end; k = r.past(k) {
			if verb := httpVerb(r.text(k)); verb != "" && r.is(k+1, "(") {
				r.expose(verb, path, i)
				found = true
			}
		}
	}
	for _, a := range args[1:] {
		if r.is(a[0], "methods") && r.is(a[0]+2, "[") {
			for k := a[0] + 3; k < a[1]; k = r.past(k) {
				if r.isStr(k) {
					r.expose(strings.ToUpper(r.t[k].text), path, i)
					found = true
				}
			}
			continue
		}
		each(a[0], a[1])
	}
	if !server {
		return
	}
	for k := r.past(i + 1); r.is(k, ".") && r.is(k+2, "("); k = r.past(k + 2) {
		each(k+1, k+2)
	}
	if !found && r.sp.lang == "py" {
		r.expose("GET", path, i)
	}
}

// methodOf is the text of the string set under the key method in the braces of
// args, in capitals, or GET. One past maxMethodBytes is given as the file
// spells it, which copies nothing, and contract drops the request.
func (r *reader) methodOf(args [][2]int) string {
	if len(args) > 0 { // from the first to the end of the last, the commas between no key
		if k := firstOf(r.spotted().methods, args[0][0], args[len(args)-1][1]); k >= 0 {
			text := r.t[k+2].text
			if len(text) > maxMethodBytes {
				return text
			}
			return strings.ToUpper(text)
		}
	}
	return "GET"
}

// consume writes a request to the address the argument arg spells.
func (r *reader) consume(verb string, arg [2]int, i int) {
	path, base, ok := r.address(arg)
	if path = route(path); !ok || !strings.HasPrefix(path, "/") {
		return
	}
	r.contract(Contract{Kind: kindHTTP, Method: verb, Name: path, Base: base, Pred: graph.Consumes}, i)
}

// event writes an event a call publishes or takes. The names emit and on
// are a page's too, so theirs is one only where a mark parts its words.
func (r *reader) event(name string, args [][2]int, i int) {
	pred := graph.Publishes
	switch name {
	case "publish", "emit":
	case "subscribe", "on":
		pred = graph.Subscribes
	default:
		return
	}
	k := args[0][0]
	if !r.isStr(k) || args[0][1] != k+1 || r.t[k].fields && strings.Contains(r.t[k].text, r.sp.field) {
		return
	}
	topic := r.t[k].text
	if !isTopic(topic) || (name == "emit" || name == "on") && !strings.ContainsAny(topic, ".:/") {
		return
	}
	r.contract(Contract{Kind: kindEvent, Name: topic, Pred: pred}, i)
}

// isTopic reports whether s may be an event's name: one word of letters,
// digits and marks, no longer than a contract's name may be.
func isTopic(s string) bool {
	if len(s) > maxContractBytes {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; !(letter(c) && c < 0x80 || digit(c) || strings.IndexByte(".:/-", c) >= 0) {
			return false
		}
	}
	return s != ""
}

// annotated is what an annotation of that name says of what it stands on:
// the method of a route, or, of an event taken, the contract's kind.
func annotated(name string) (verb string, event bool) {
	switch name {
	case "Get", "GetMapping", "RequestMapping":
		return "GET", false
	case "Post", "PostMapping":
		return "POST", false
	case "Put", "PutMapping":
		return "PUT", false
	case "Patch", "PatchMapping":
		return "PATCH", false
	case "Delete", "DeleteMapping":
		return "DELETE", false
	case "KafkaListener":
		return "", true
	}
	return "", false
}

// owner is the innermost class, type, method or function the token at i is in,
// by its place among the declarations, or -1.
func (r *reader) owner(i int) int {
	if r.own == nil {
		r.own = innermost(r.f.Decls, "class", "type", "method", "func")
	}
	return r.own.at(r.t[i].at)
}

// annotation reads the annotation at i.
func (r *reader) annotation(i int, pre prefixes) {
	verb, event := annotated(r.text(i + 1))
	switch {
	case event:
		if topic := r.annotationText(i + 2); isTopic(topic) {
			r.contract(Contract{Kind: kindEvent, Name: topic, Pred: graph.Subscribes}, i)
		}
	case verb != "":
		if d := r.owner(i); d < 0 || r.f.Decls[d].Kind != "method" {
			return // a class's own is the prefix of its routes
		}
		base, path := "", r.annotationText(i+2)
		if p := pre.in.at(r.t[i].at); p >= 0 {
			base = pre.paths[p]
		}
		if len(base) > maxContractBytes || len(path) > maxContractBytes {
			return // no route of either is kept (contract), and none copies it
		}
		if r.is(i+1, "RequestMapping") && r.is(i+2, "(") {
			if k := lastOf(r.spotted().verbs, i+3, r.t[i+2].pair); k >= 0 {
				verb = r.text(k + 2)
			}
		}
		r.expose(verb, joined(base, path), i)
	}
}

// joined is a class's path and its method's as one, with one slash before
// each.
func joined(base, path string) string {
	out := ""
	for _, p := range [2]string{base, path} {
		if p = strings.Trim(p, "/"); p != "" {
			out += "/" + p
		}
	}
	if out == "" {
		return "/"
	}
	return out
}

// annotationText is the path or the topic an annotation whose arguments
// open at open states: its first string with no name before it, or with
// one of those that say so (spotted).
func (r *reader) annotationText(open int) string {
	if !r.is(open, "(") {
		return ""
	}
	if k := firstOf(r.spotted().texts, open+1, r.t[open].pair); k >= 0 {
		return r.t[k].text
	}
	return ""
}

// prefixes is the path each class of the file states for its routes.
func (r *reader) prefixes() prefixes {
	var out prefixes
	var spans []span
	for i := range r.t {
		if !r.is(i, "@") || !r.in(i+1, "Controller", "RestController", "RequestMapping") {
			continue
		}
		if d := r.owner(i); d >= 0 && r.f.Decls[d].Kind == "class" {
			if text := r.annotationText(i + 2); text != "" {
				spans = append(spans, span{r.f.Decls[d].From, r.f.Decls[d].To, -len(spans), len(spans)})
				out.paths = append(out.paths, text)
			}
		}
	}
	out.in = newSweep(spans)
	return out
}

// alone reports whether the string at i is a statement by itself, as a
// comment on what holds it is written in Python: the first of its line, and
// after nothing that asks for a value.
func (r *reader) alone(i int) bool {
	return r.sp.lang == "py" && r.t[i].first && (r.t[i-1].kind != punct || r.in(i-1, ":", ")", "]", "}"))
}

// tables writes the tables the string at i names, where it stands as a
// value.
func (r *reader) tables(i int) {
	if i == 0 || r.t[i-1].kind == str || r.isWord(i-1) && !r.in(i-1, "return", "execute", "exec", "query") || r.alone(i) {
		return
	}
	text := r.t[i].text
	if r.t[i].fields {
		var b strings.Builder
		for _, p := range r.pieces(i) {
			if p.field {
				b.WriteByte('{') // a name a field touches is none
				continue
			}
			b.WriteString(p.text)
		}
		text = b.String()
	}
	for _, q := range pylite.SQLTables(text) {
		if slices.Contains([]string{"a", "an", "the", "this", "that", "your", "our"}, q.Name) {
			continue // a sentence that starts as a statement does
		}
		pred := graph.Reads
		if q.Write {
			pred = graph.Writes
		}
		r.contract(Contract{Kind: kindTable, Name: q.Name, Pred: pred}, i)
		r.f.Contracts[len(r.f.Contracts)-1].Line += q.Line
	}
}
