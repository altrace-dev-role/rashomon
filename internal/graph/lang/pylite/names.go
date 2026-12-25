package pylite

import (
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// symbols are the ids of defs, the defs of a file in unit whose module is
// mod. local maps each module def's name to its func symbol: the names a
// bare call resolves to. byKey maps every def's key to its symbol, a method
// being a method symbol of its class path, so a method shares no id with a
// module def of its name and is never a bare name's callee.
func symbols(defs []def, unit, mod string) (local, byKey map[string]graph.ID) {
	local, byKey = map[string]graph.ID{}, map[string]graph.ID{}
	for _, d := range defs {
		if d.class != "" {
			byKey[d.key()] = graph.SymID(Lang, unit, "method", mod+"."+d.key())
			continue
		}
		local[d.name] = graph.SymID(Lang, unit, "func", mod+"."+d.name)
		byKey[d.name] = local[d.name]
	}
	return local, byKey
}

// calleeOf is the symbols call c, in a file of unit from, resolves to, none
// when it does not resolve, and whether they are uncertain: a call that may
// reach any of several methods, or whose method is defined past the class
// the call names, in its method order (order.go), where a subclass may
// define it again. A self.name or cls.name call in a method is the method
// name of the caller's own class when that class defines it; else it is
// the method of the first class past it in its order that defines it,
// uncertain, and the module's def of the name is never taken for it. A
// super().name call in a method is that method too. Any other call resolves
// as callee does, so a bare name in a method reaches a module def and never
// a method (a class body is no enclosing scope of its methods). A caller
// key with a dot is a method's, since a module def's name holds none.
//
// Past its name a call is followed through x in two more forms. In a
// method, self.a.m is method m by the order of each class attribute a may
// be an instance of (attrClasses), and no symbol otherwise. In any def, x.m
// with x no self or cls is method m by the order of each class local x may
// be an instance of (localClasses), or, for a parameter x, of the class its
// annotation names (paramClass); when none defines m it resolves as callee
// does, where no scope around the call binds x (shadows). Either is uncertain
// when there are several such classes, when m is defined past one of them
// (each), or when a is bound past the caller's class in its order. A class
// read from an annotation, of a parameter or of a class body's field, or
// from what the constructor calls pass for a parameter of __init__
// (inject), is uncertain too: an annotation is not checked when the
// program runs, and a call no file holds may pass any value. So is one read
// from what a def says it returns, or bound by a with statement (boundTo).
// In a def nested in the caller, x is the innermost def's that binds it
// (holder).
func (r Resolver) calleeOf(from Unit, c call, local, byKey map[string]graph.ID, imports map[string]importRef, x *reach) ([]graph.ID, bool) {
	if dot := strings.LastIndex(c.caller, "."); dot >= 0 {
		cls := c.caller[:dot]
		if name, ok := selfName(c.name); ok {
			if id, found := byKey[cls+"."+name]; found {
				return []graph.ID{id}, false
			}
			return x.past(cls, name)
		}
		if m, ok := strings.CutPrefix(c.name, "super()."); ok {
			return x.past(cls, m)
		}
		if attr, m, ok := selfAttr(c.name); ok {
			keys, unsureKeys := x.t.attrClasses(x.classOf(cls), attr)
			ids, unsure := x.each(keys, m)
			return ids, unsure || unsureKeys
		}
	}
	if head, m, ok := strings.Cut(c.name, "."); ok && head != "self" && head != "cls" && !strings.Contains(m, ".") {
		keys, guess := x.localClasses(c.caller, c.lexScope, head)
		if ids, unsure := x.each(keys, m); len(ids) > 0 {
			return ids, unsure || guess
		}
		if ids, _ := x.each(x.paramClass(c.caller, c.lexScope, head), m); len(ids) > 0 {
			return ids, true
		}
	}
	if head, _, _ := strings.Cut(c.name, "."); head != "self" && head != "cls" {
		// A name a scope around the call binds, a parameter or a local, is
		// that scope's, called itself or by an attribute: it hides the
		// module's def and import of the name, and what it holds no scan
		// reads, so the call follows nowhere. A name a statement only reads
		// where a binding stands hides nothing.
		if x.shadows(c.caller, c.lexScope, head) {
			return nil, false
		}
	}
	if id, ok := r.callee(from, c.name, local, imports); ok {
		return []graph.ID{id}, false
	}
	return nil, false
}

// selfAttr is the attribute and the method a self.a.m call names: exactly
// two names after self.
func selfAttr(name string) (attr, m string, ok bool) {
	rest, ok := strings.CutPrefix(name, "self.")
	if !ok {
		return "", "", false
	}
	attr, m, ok = strings.Cut(rest, ".")
	if !ok || attr == "" || m == "" || strings.Contains(m, ".") {
		return "", "", false
	}
	return attr, m, true
}

// selfName is the name a self. or cls. call names when it is one attribute
// deep, as load in self.load; self.store.load names no method of the class.
func selfName(name string) (string, bool) {
	for _, p := range []string{"self.", "cls."} {
		if rest, ok := strings.CutPrefix(name, p); ok && !strings.Contains(rest, ".") {
			return rest, true
		}
	}
	return "", false
}

// capWords is true for a CapWords name, the case PEP 8 gives a class: an
// upper-case first letter, and not all upper case, which names a constant.
func capWords(s string) bool {
	return s != "" && s[0] >= 'A' && s[0] <= 'Z' && strings.ToUpper(s) != s
}
