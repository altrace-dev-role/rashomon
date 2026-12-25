package pylite

import (
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

const (
	contractHTTP  = "http"
	contractEvent = "event"
	// contractConf is the confidence of a route, a request or an event: the
	// shape of a call says it and no type confirms it, so none is certain
	// (graph.CertainConf).
	contractConf = 0.7
	// maxContractName is the most bytes a path or a topic kept may hold.
	maxContractName = 256
)

// contractRef is one end of a contract a file holds: a route it serves or
// requests, name its canonical form, or an event it publishes or takes, name
// its topic. base is what a request's address starts with, a name or a host.
// line is the literal's 1-based line, and decorates whether it stands in a
// decorator, whose def comes after it.
type contractRef struct {
	kind, name, base string
	pred             graph.Pred
	line             int
	decorates        bool
}

// contracts is the contracts the string literals of src, a file's bytes as
// written, name: a literal counts only as the whole first argument of a call
// whose method, and for a request whose receiver, says which end it is. Any
// other spelling of an address is left out rather than guessed.
func contracts(src string) []contractRef {
	var out []contractRef
	code := blank(src)
	under := map[string]string{} // the path the routes of a router start with
	at, line := 0, 1
	for i := 0; i < len(src); {
		switch src[i] {
		case '#':
			i = lineEnd(src, i)
		case '\'', '"':
			from, to, next := quoted(src, i, 0)
			line += strings.Count(src[at:i], "\n")
			at = i
			if name := routerOf(code, i); name != "" {
				// Each route copies the prefix it is under. One cut a byte past
				// the longest path kept is refused as the whole of it is.
				under[name] = src[from:min(to, from+maxContractName+1)]
			} else if a, ok := argumentAt(code, i, next); ok {
				if c, ok := a.contract(src, i, from, to, under); ok {
					c.line, c.decorates = line, a.decorates
					out = append(out, c)
				}
			}
			i = next
		default:
			i++
		}
	}
	return out
}

// argument is where a literal stands: the call it is the first argument of,
// by its receiver's last name and its method, whether that call is a
// decorator, and the last name added before the literal, as BASE + "/x".
type argument struct {
	recv, method, base string
	decorates          bool
}

// argumentAt reads the call around the literal whose opening quote is
// code[i] and that ends before next, code being the file blanked. It is
// false where the literal is not the whole of the first argument, but for a
// name added before it.
func argumentAt(code string, i, next int) (argument, bool) {
	var a argument
	if rest := strings.TrimLeft(code[next:min(next+maxContractName, len(code))], " \t\r\n"); rest == "" || rest[0] != ',' && rest[0] != ')' {
		return a, false
	}
	before := spaceless(code[:i-prefixLen(code, i)])
	if added, ok := strings.CutSuffix(before, "+"); ok {
		added = spaceless(added)
		a.base = lastDotted(added)
		if before = spaceless(added[:len(added)-len(dottedBefore(added))]); a.base == "" {
			return a, false
		}
	}
	before, ok := strings.CutSuffix(before, "(")
	if !ok {
		return a, false
	}
	callee := dottedBefore(before)
	dot := strings.LastIndexByte(callee, '.')
	if dot <= 0 {
		return a, false
	}
	a.recv, a.method = strings.ToLower(lastDotted(callee[:dot])), callee[dot+1:]
	a.decorates = strings.HasSuffix(strings.TrimRight(before[:len(before)-len(callee)], " \t"), "@")
	return a, true
}

// contract is the contract the literal src[from:to], whose opening quote is
// src[i], names as argument a, under the paths the file's routers start with.
func (a argument) contract(src string, i, from, to int, under map[string]string) (contractRef, bool) {
	verb := httpVerb(a.method)
	switch {
	case a.decorates && verb != "" && a.base == "" && !fstring(src, i):
		path := under[a.recv] + src[from:to]
		return contractRef{kind: contractHTTP, name: routeName(verb, path), pred: graph.Exposes}, routeName(verb, path) != ""
	case !a.decorates && verb != "" && sends(a.recv):
		path, base := address(src, i, from, to)
		if a.base != "" {
			base = a.base
		}
		return contractRef{kind: contractHTTP, name: routeName(verb, path), base: base, pred: graph.Consumes}, routeName(verb, path) != ""
	}
	pred, topic := graph.Publishes, src[from:to]
	switch a.method {
	case "publish", "emit":
		if a.decorates {
			return contractRef{}, false
		}
	case "subscribe":
		pred = graph.Subscribes
	case "on":
		if pred = graph.Subscribes; !a.decorates {
			return contractRef{}, false
		}
	default:
		return contractRef{}, false
	}
	if a.base != "" || fstring(src, i) || !topicName(topic) {
		return contractRef{}, false
	}
	return contractRef{kind: contractEvent, name: strings.Clone(topic), pred: pred}, true
}

// routerOf is the name of the router whose prefix the literal at code[i] is,
// in name = Router(prefix="/x"), "" for any other literal.
func routerOf(code string, i int) string {
	before, ok := strings.CutSuffix(spaceless(code[:i-prefixLen(code, i)]), "=")
	if before = spaceless(before); !ok || lastDotted(before) != "prefix" {
		return ""
	}
	depth := 0
	for k := len(before) - 1; k >= max(0, len(before)-4*maxContractName); k-- {
		switch before[k] {
		case ')', ']', '}':
			depth++
		case '[', '{':
			depth--
		case '(':
			if depth--; depth >= 0 {
				continue
			}
			to := before[:k]
			to, ok = strings.CutSuffix(spaceless(to[:len(to)-len(dottedBefore(to))]), "=")
			if !ok {
				return ""
			}
			return strings.ToLower(lastDotted(spaceless(to)))
		}
	}
	return ""
}

// address is the path a request's literal spells and what stands before it:
// the name in the first field of an f-string, or the host of a whole
// address, never the user and password before it. Every other field is {}. A
// whole address whose user and password hold a slash of their own (Parted) is
// neither: cut at that slash, it would keep the half before it as the host.
func address(src string, i, from, to int) (path, base string) {
	path = src[from:to]
	if fstring(src, i) {
		path = fieldless(src, from, to, src[i:from])
		if strings.Contains(path, "{{") {
			return "", ""
		}
		if rest, ok := strings.CutPrefix(path, "{"); ok {
			expr := src[from+1 : max(from+1, field(src, from+1, src[i:from], 1)-1)]
			if name := lastDotted(expr); dottedBefore(expr) == expr {
				base = name
			}
			path = rest
		}
		path = strings.ReplaceAll(path, "{", "{}")
	}
	if _, rest, whole := strings.Cut(path, "://"); whole && base == "" {
		if Parted(rest) {
			return "", ""
		}
		host, _, _ := strings.Cut(rest, "/")
		path = "/" + strings.TrimPrefix(rest[len(host):], "/")
		if host = host[strings.LastIndexByte(host, '@')+1:]; !strings.ContainsAny(host, "{}?#") {
			base = host
		}
	}
	return path, strings.Clone(base)
}

// Parted reports whether rest, an address past its ://, may have a user and a
// password that a slash, a ? or a # of their own parts, as user:p/w@host. A
// program that does not escape the byte still sends them, and what stands
// before it reads as a host. It is so where what follows the host's last colon
// is no port, digits or a field in braces, and where the path holds an @: any
// for a host with a port, which a password's first digits read as, and for any
// other host one that starts no segment, as /@me and /@scope/name do. An @ in
// a query is a value of it. A reader of another language asks it too: two
// rules would keep of one address two answers.
func Parted(rest string) bool {
	host, path := rest, ""
	if k := strings.IndexAny(rest, "/?#"); k >= 0 {
		host, path = rest[:k], rest[k:]
	}
	if q := strings.IndexAny(path, "?#"); q >= 0 {
		path = path[:q]
	}
	host = host[strings.LastIndexByte(host, '@')+1:]
	if k := strings.LastIndexByte(host, ':'); k >= 0 && !strings.HasSuffix(host, "]") {
		port := host[k+1:]
		return strings.Trim(port, "0123456789") != "" && port[0] != '{' || strings.Contains(path, "@")
	}
	return strings.Contains(strings.ReplaceAll(path, "/@", "/"), "@")
}

// routeName is the canonical name of a route (graph.HTTPCanonical), its path
// up to its query, "" for a path that is none.
func routeName(verb, path string) string {
	if k := strings.IndexAny(path, "?#"); k >= 0 {
		path = path[:k]
	}
	if !strings.HasPrefix(path, "/") || len(path) > maxContractName || strings.ContainsAny(path, " \t\r\n\\") {
		return ""
	}
	return graph.HTTPCanonical(verb, path)
}

// httpVerb is the method a call of that name serves or sends, "" for none.
func httpVerb(name string) string {
	switch name {
	case "get", "post", "put", "patch", "delete":
		return strings.ToUpper(name)
	}
	return ""
}

// sends reports whether a receiver of that name is one requests are made by.
func sends(recv string) bool {
	return recv == "requests" || recv == "httpx" || strings.HasSuffix(recv, "client")
}

// topicName reports whether s may be an event's name: one ASCII word of
// letters, digits and marks.
func topicName(s string) bool {
	for k := 0; k < len(s); k++ {
		if !(wordByte(s[k]) && s[k] < 0x80 || strings.IndexByte(".:/-", s[k]) >= 0) {
			return false
		}
	}
	return s != "" && len(s) <= maxContractName
}

// prefixLen is the length of the prefix of the string whose quote is s[i].
func prefixLen(s string, i int) int {
	k := i
	for k > 0 && wordByte(s[k-1]) {
		k--
	}
	return i - k
}

// spaceless is s less the white space it ends in, line ends included.
func spaceless(s string) string { return strings.TrimRight(s, " \t\f\r\n") }

// dottedBefore is the names and dots s ends in, "" where it ends in none.
func dottedBefore(s string) string {
	k := len(s)
	for k > 0 && (wordByte(s[k-1]) || s[k-1] == '.') {
		k--
	}
	return s[k:]
}

// lastDotted is the last name of the names s ends in.
func lastDotted(s string) string {
	s = dottedBefore(s)
	return s[strings.LastIndexByte(s, '.')+1:]
}

// contractBases is what the requests of each route the files make are built
// from, "" where two are built from different ones: one node stands for them
// all, and a service map would bind them all by either.
func contractBases(files []scanned) map[string]string {
	out := map[string]string{}
	for _, s := range files {
		for _, c := range s.contracts {
			if c.pred != graph.Consumes {
				continue
			}
			if was, ok := out[c.name]; ok && was != c.base {
				c.base = ""
			}
			out[c.name] = c.base
		}
	}
	return out
}

// contractRecords is the records of the contracts of file s, each once from
// each def or file that holds it: a contract node and an edge at the literal's
// line. A route is under the unit that serves it; a request names no service
// and an event no broker, so each is under graph.UnknownScope, unresolved
// until a declared map joins it. Extract alone writes them: Overlay carries
// no contract, so an edit leaves the index's edges standing.
func contractRecords(s scanned, bases map[string]string, rev graph.Rev) []graph.Record {
	var recs []graph.Record
	prov := graph.Prov{Extractor: provExtractor, Version: provVersion}
	_, byKey := symbols(s.f.defs, s.u.Path, s.mod)
	seen := map[string]bool{}
	for _, c := range s.contracts {
		scope, status := graph.UnknownScope, graph.Unresolved
		if c.pred == graph.Exposes {
			scope, status = string(graph.CompID(s.u.Path)), ""
		}
		e := graph.Edge{Src: graph.FileID(s.rel), Pred: c.pred, Dst: graph.ContractID(c.kind, scope, c.name),
			Tier: graph.Algorithmic, Conf: contractConf, Rev: rev, Prov: prov, Attrs: map[string]string{"line": strconv.Itoa(c.line)}}
		if k := c.holder(s.f.defs); k != "" {
			e.Src = byKey[k]
		}
		if seen[e.Key()] {
			continue
		}
		seen[e.Key()] = true
		node := map[string]string{"ckind": c.kind, "name": c.name}
		if c.pred == graph.Consumes {
			if c.base != "" {
				e.Attrs[graph.ConsumerBaseAttr] = c.base
			}
			if b := bases[c.name]; b != "" {
				node[graph.ConsumerBaseAttr] = b
			}
		}
		recs = append(recs,
			graph.Record{Node: &graph.Node{ID: e.Dst, Kind: "contract", Tier: graph.Algorithmic, Conf: contractConf, Status: status, Rev: rev, Prov: prov, Attrs: node}},
			graph.Record{Edge: &e})
	}
	return recs
}

// holder is the key of the def a contract is of: the one around it, or, in a
// decorator at no def's inside, the first def after it, "" for none.
func (c contractRef) holder(defs []def) string {
	if k := enclosing(defs, c.line); k != "" || !c.decorates {
		return k
	}
	for _, d := range defs {
		if d.line > c.line {
			return d.key()
		}
	}
	return ""
}
