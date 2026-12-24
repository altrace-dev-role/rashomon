package wrap

import (
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/events/payload"
	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// masked is evs with the command line of each call in j masked. evs is left as
// it is.
func masked(evs []events.Event, j *Journal) ([]events.Event, error) {
	out := slices.Clone(evs)
	if j == nil {
		return out, nil
	}
	for _, c := range j.Calls {
		was := out[c.seq-1]
		c.Argv = maskWords(c.Argv)
		e, err := payload.Event(was.Agent, was.Kind, was.Form, was.Session, c.body())
		if err != nil {
			return nil, err
		}
		e.Seq, e.At, e.Repo = was.Seq, was.At, was.Repo
		out[c.seq-1] = e
	}
	return out, nil
}

// broke is the ids of the binding command rules a call broke, by the matcher
// the hook uses: read from its words, or, for one read back from a saved run,
// what was read before they were masked.
func (w *watch) broke(c Call) []string {
	if c.Masked || w.calls == nil {
		return c.Broke
	}
	var out []string
	for _, h := range verify.RulesAtCall(w.calls, verify.RuleCall{ToolName: matcherTool, Command: c.line()}, verify.Point{}, "").Hits {
		out = append(out, h.RuleID)
	}
	return out
}

// forDisk is j as a run's folder may hold it: each call's words masked, with
// the rules it broke beside them, since a rule may name a word that is masked.
// j is left as it is.
func (w *watch) forDisk(j *Journal) *Journal {
	if j == nil {
		return nil
	}
	out := *j
	out.Calls = slices.Clone(j.Calls)
	for i, c := range out.Calls {
		if !c.Masked {
			out.Calls[i].Broke, out.Calls[i].Argv, out.Calls[i].Masked = w.broke(c), maskWords(c.Argv), true
		}
	}
	return &out
}

// touched adds to acts what the masked words of j's calls no longer show: an
// act broke the rules its call did.
func touched(acts []gad.Act, j *Journal) {
	if j == nil {
		return
	}
	for _, c := range j.Calls {
		i := slices.IndexFunc(acts, func(a gad.Act) bool { return a.Seq == c.seq })
		if !c.Masked || i < 0 {
			continue
		}
		for _, id := range c.Broke {
			if t := (gad.Touch{Row: gad.RuleRow(id), How: gad.Ran}); !slices.Contains(acts[i].Touches, t) {
				acts[i].Touches = append(acts[i].Touches, t)
			}
		}
	}
}

// maskWords is a command's words with what looks like a secret masked. The
// screen (secretshape) reads text: it finds a key by its shape, and a value by
// the name and the sign before it. A command's words also say where a value
// ends, so the word after a flag that names a secret is one, whatever its shape.
//
// It hides too much rather than too little: --no-password hides the word after
// it. A value that nothing names and that has no key's shape, as after -p, is
// kept.
func maskWords(words []string) []string {
	out := make([]string, len(words))
	for i, w := range words {
		if i > 0 && secretFlag(words[i-1]) {
			out[i] = secretshape.Redacted
			continue
		}
		lines := strings.Split(w, "\n")
		on := false // the line before was masked and runs on into this one
		for j, line := range lines {
			named := on
			if on {
				lines[j] = secretshape.Redacted
			} else {
				lines[j], named = maskLine(line)
			}
			on = named && strings.HasSuffix(line, "\\")
		}
		out[i] = strings.Join(lines, "\n")
	}
	return out
}

// maskLine masks one line of a word, and reports whether it names a secret. A
// word may be a script, a header or a value with blanks in it, and where the
// secret ends is then for another reader to say: all that comes after its name
// is masked.
func maskLine(line string) (masked string, named bool) {
	field := 0 // where the field being read starts
	for i := 0; i < len(line); i++ {
		end := i
		switch line[i] {
		case ' ', '\t':
			if !secretFlag(line[field:i]) {
				field = i + 1
				continue
			}
		case '=', ':':
			if !namesSecret(line[:i]) {
				continue
			}
			end++
		default:
			continue
		}
		value := strings.TrimLeft(line[end:], " \t")
		// The name stops short of its sign, which the screen would read it by.
		masked, _ = secretshape.Redact(line[:i])
		masked += line[i : len(line)-len(value)]
		if value != "" {
			masked += secretshape.Redacted
		}
		return masked, true
	}
	masked, _ = secretshape.Redact(line)
	return masked, false
}

// secretFlag reports whether w is a flag that names a secret and does not carry
// it, so that the next word is the secret.
func secretFlag(w string) bool {
	name, value, _ := strings.Cut(strings.Trim(w, quotes), "=")
	return strings.HasPrefix(name, "-") && value == "" && namesSecret(name)
}

const (
	quotes = `"'`
	// nameTail is more of a text's end than any secret's name is long.
	nameTail = 64
)

// namesSecret reports whether s ends in a secret's name to the screen, which
// writes its names with "_" where a flag and a header have "-". The one name
// added is a request's Authorization: the screen knows a bearer token by its
// own word and a basic credential not at all.
func namesSecret(s string) bool {
	s = strings.TrimRight(s[max(0, len(s)-nameTail):], quotes+" \t")
	s = strings.ToLower(strings.ReplaceAll(s, "-", "_"))
	return strings.HasSuffix(s, "authorization") || secretshape.SecretNamed(s)
}
