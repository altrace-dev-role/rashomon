package compiler

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// This is a structural check of Cedar's policy syntax: effect, scope and the
// shape of each condition. It is not a Cedar engine. It reads no schema, so it
// does not know whether an entity, an attribute or a type exists.

// ErrCedar is text that does not parse as a policy.
var ErrCedar = errors.New("compiler: not a Cedar policy")

var cedarToken = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^(?:\s+|//[^\n]*|"(?:[^"\\\n]|\\.)*"|[A-Za-z_][A-Za-z0-9_]*|[0-9]+|::|==|!=|<=|>=|&&|\|\||[()\[\]{},;.<>!+\-*@:])`)
})

// cedarDepth bounds how far one expression nests.
const cedarDepth = 200

type cedar struct {
	toks     []string
	i, depth int
	err      error
}

// ValidCedar reports the first place text stops being a list of policies.
func ValidCedar(text string) error {
	p := &cedar{}
	for text != "" {
		t := cedarToken().FindString(text)
		if t == "" {
			return fmt.Errorf("%w: cannot read %.20q", ErrCedar, text)
		}
		text = text[len(t):]
		if !strings.HasPrefix(t, "//") && strings.TrimSpace(t) != "" {
			p.toks = append(p.toks, t)
		}
	}
	if len(p.toks) == 0 {
		return fmt.Errorf("%w: it holds no policy", ErrCedar)
	}
	for p.err == nil && p.i < len(p.toks) {
		p.policy()
	}
	return p.err
}

func (p *cedar) peek() string {
	if p.err != nil || p.i >= len(p.toks) {
		return ""
	}
	return p.toks[p.i]
}

func (p *cedar) fail(want string) {
	if p.err == nil {
		p.err = fmt.Errorf("%w: want %s at word %d, found %q", ErrCedar, want, p.i+1, p.peek())
	}
}

// is takes the next word when it is one of words.
func (p *cedar) is(words ...string) bool {
	if t := p.peek(); t != "" && slices.Contains(words, t) {
		p.i++
		return true
	}
	return false
}

func (p *cedar) want(word string) {
	if !p.is(word) {
		p.fail(word)
	}
}

func isName(t string) bool {
	if t == "" || slices.Contains([]string{"if", "then", "else", "in", "is", "has", "like"}, t) {
		return false
	}
	c := t[0]
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func (p *cedar) name() {
	if !isName(p.peek()) {
		p.fail("a name")
		return
	}
	p.i++
}

func (p *cedar) str() {
	if !strings.HasPrefix(p.peek(), `"`) {
		p.fail("a string")
		return
	}
	p.i++
}

// path reads Name::Name, and the "id" that makes it an entity when present.
func (p *cedar) path() (entity bool) {
	p.name()
	for p.is("::") {
		if strings.HasPrefix(p.peek(), `"`) {
			p.i++
			return true
		}
		p.name()
	}
	return false
}

func (p *cedar) entity() {
	if !p.path() {
		p.fail(`an entity, as Type::"id"`)
	}
}

func (p *cedar) policy() {
	for p.is("@") {
		p.name()
		if p.is("(") {
			p.str()
			p.want(")")
		}
	}
	if !p.is("permit", "forbid") {
		p.fail("permit or forbid")
		return
	}
	p.want("(")
	p.scope("principal")
	p.want(",")
	p.scope("action")
	p.want(",")
	p.scope("resource")
	p.want(")")
	for p.is("when", "unless") {
		p.want("{")
		p.expr()
		p.want("}")
	}
	p.want(";")
}

func (p *cedar) scope(part string) {
	p.want(part)
	switch {
	case p.is("=="):
		p.entity()
	case p.is("in"):
		if part == "action" && p.is("[") {
			for p.entity(); p.is(","); p.entity() {
			}
			p.want("]")
			return
		}
		p.entity()
	case part != "action" && p.is("is"):
		p.path()
		if p.is("in") {
			p.entity()
		}
	}
}

func (p *cedar) expr() {
	if p.depth++; p.depth > cedarDepth {
		p.fail("a shallower expression")
	}
	defer func() { p.depth-- }()
	if p.err != nil {
		return
	}
	if p.is("if") {
		p.expr()
		p.want("then")
		p.expr()
		p.want("else")
		p.expr()
		return
	}
	for p.and(); p.is("||"); p.and() {
	}
}

func (p *cedar) and() {
	for p.relation(); p.is("&&"); p.relation() {
	}
}

func (p *cedar) relation() {
	p.sum()
	switch {
	case p.is("==", "!=", "<", "<=", ">", ">=", "in"):
		p.sum()
	case p.is("has"):
		if strings.HasPrefix(p.peek(), `"`) {
			p.i++
		} else {
			p.name()
		}
	case p.is("like"):
		p.str()
	case p.is("is"):
		p.path()
		if p.is("in") {
			p.sum()
		}
	}
}

func (p *cedar) sum() {
	for p.product(); p.is("+", "-"); p.product() {
	}
}

func (p *cedar) product() {
	for p.unary(); p.is("*"); p.unary() {
	}
}

func (p *cedar) unary() {
	for p.is("!", "-") {
	}
	p.primary()
	for p.err == nil {
		switch {
		case p.is("."):
			p.name()
			if p.is("(") {
				p.list(")")
			}
		case p.is("["):
			p.expr()
			p.want("]")
		default:
			return
		}
	}
}

// list reads expressions separated by commas, up to end.
func (p *cedar) list(end string) {
	if p.is(end) {
		return
	}
	for p.expr(); p.is(","); p.expr() {
	}
	p.want(end)
}

func (p *cedar) record() {
	if p.is("}") {
		return
	}
	for {
		if strings.HasPrefix(p.peek(), `"`) {
			p.i++
		} else {
			p.name()
		}
		p.want(":")
		p.expr()
		if !p.is(",") {
			break
		}
	}
	p.want("}")
}

func (p *cedar) primary() {
	switch t := p.peek(); {
	case p.is("("):
		p.expr()
		p.want(")")
	case p.is("["):
		p.list("]")
	case p.is("{"):
		p.record()
	case strings.HasPrefix(t, `"`) || t != "" && t[0] >= '0' && t[0] <= '9':
		p.i++
	case isName(t):
		if !p.path() && p.is("(") {
			p.list(")")
		}
	default:
		p.fail("a value")
	}
}
