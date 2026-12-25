package wrap

import (
	"cmp"
	"path"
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
// act broke the rules its call did. acts are in the order of their seqs, as a
// stream gives them (join.Graph.Stream).
func touched(acts []gad.Act, j *Journal) {
	if j == nil {
		return
	}
	for _, c := range j.Calls {
		if !c.Masked {
			continue
		}
		i, found := slices.BinarySearchFunc(acts, c.seq, func(a gad.Act, seq int64) int { return cmp.Compare(a.Seq, seq) })
		if !found {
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
// it. A value that nothing names and that has no key's shape is kept, but for
// the short flags of the programs known to take a secret by one (shorts).
func maskWords(words []string) []string {
	out := make([]string, len(words))
	var sh shorts
	for i, w := range words {
		if i > 0 && secretFlag(words[i-1]) {
			out[i], sh.next = secretshape.Redacted, nil
			continue
		}
		if name, value := sh.word(w); name >= 0 {
			// What stands before the secret may name one of its own.
			out[i] = maskText(w[:name]) + cut(w[name:], 0, value-name)
			continue
		}
		out[i] = maskText(w)
	}
	return out
}

// maskText masks a word that no word before it says is a secret, a line at a
// time.
func maskText(w string) string {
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
	return strings.Join(lines, "\n")
}

// maskLine masks one line of a word, and reports whether it names a secret. A
// word may be a script, a header or a value with blanks in it, and where the
// secret ends is then for another reader to say: all that comes after its name
// is masked.
func maskLine(line string) (masked string, named bool) {
	name, value := namedAt(line)
	// Of a name and a short flag, the one whose secret starts first.
	if n, v := shortAt(line); n >= 0 && (name < 0 || v < value) {
		name, value = n, v
	}
	if name < 0 {
		masked, _ = secretshape.Redact(line)
		return masked, false
	}
	return cut(line, name, value), true
}

// namedAt is where a line names a secret: line[:name] is its name, and all
// from line[value] on is the secret. name is -1 for a line that names none.
func namedAt(line string) (name, value int) {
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
		return i, len(line) - len(strings.TrimLeft(line[end:], " \t"))
	}
	return -1, -1
}

// cut is s with the secret that starts at value masked. What names it, s to
// name, stops short of its sign, which the screen would read it by.
func cut(s string, name, value int) string {
	masked, _ := secretshape.Redact(s[:name])
	masked += s[name:value]
	if value < len(s) {
		masked += secretshape.Redacted
	}
	return masked
}

// shortFlag is a flag of one program whose value is a secret that no name
// beside it says (W7-Audit M9). after is the sign the secret comes after in
// the value, 0 where all of the value is one: a request's user is
// user:password, and who asked is kept.
type shortFlag struct {
	flag  string
	after byte
}

// shortFlags are those flags, by the program's name. A flag's value is the
// next word, or is in the flag's own word: after a short flag's letter, or
// after a long one's "=".
//
// The word after -p is the database to mysql and no password. It is masked
// all the same, since that is where a person who takes it for one puts it.
var shortFlags = map[string][]shortFlag{
	"curl":       {{"-u", ':'}, {"--user", ':'}, {"-U", ':'}, {"--proxy-user", ':'}},
	"mysql":      {{"-p", 0}},
	"mysqldump":  {{"-p", 0}},
	"mysqladmin": {{"-p", 0}},
	"mariadb":    {{"-p", 0}},
	"sshpass":    {{"-p", 0}},
	"redis-cli":  {{"-a", 0}, {"--pass", 0}},
}

// shorts reads a command's words in turn for the secrets its short flags
// carry. A program is known by its name wherever it stands, since one may be
// started by another (sudo, env, a shell), and its flags are read to the end
// of the words: the port after ssh's -p is hidden with sshpass's password.
type shorts struct {
	prog string     // the program read last, "" before any
	next *shortFlag // the flag the next word is the value of
}

// word reads the next word and says where in it a secret is, as namedAt does
// of a line.
func (s *shorts) word(w string) (name, value int) {
	if f := s.next; f != nil {
		s.next = nil
		return f.secret(w, 0)
	}
	bare := strings.Trim(w, quotes)
	lead := len(w) - len(strings.TrimLeft(w, quotes))
	if _, ok := shortFlags[path.Base(bare)]; ok {
		s.prog = path.Base(bare)
		return -1, -1
	}
	for i := range shortFlags[s.prog] {
		f := &shortFlags[s.prog][i]
		switch rest, ok := strings.CutPrefix(bare, f.flag); {
		case !ok:
		case rest == "":
			s.next = f
			return -1, -1
		case len(f.flag) == 2:
			return f.secret(w, lead+len(f.flag))
		case rest[0] == '=':
			sign := lead + len(f.flag)
			name, value = f.secret(w, sign+1)
			if name == sign+1 {
				name = sign // the screen would read a name by the sign after it
			}
			return name, value
		}
	}
	if s.prog == "curl" {
		switch f, at := clustered(bare); {
		case f == nil:
		case at == len(bare):
			s.next = f
		default:
			return f.secret(w, lead+at)
		}
	}
	return -1, -1
}

// curlValued is the letters of curl's short flags that take a value, the ones
// of shortFlags among them.
const curlValued = "AbcCdDeEFHKmoPQrtTuUwxXyYz"

// clustered is the flag of curl's that a word of several short flags carries
// (-sSu), and where in the word its value starts, nil for none. The first letter
// that takes a value ends the flags: what follows it is that value, so the u of
// -Hu:1 is a header's.
func clustered(word string) (f *shortFlag, value int) {
	if len(word) < 3 || word[0] != '-' || word[1] == '-' {
		return nil, 0
	}
	i := strings.IndexAny(word[1:], curlValued) + 1
	if i == 0 {
		return nil, 0
	}
	for k := range shortFlags["curl"] {
		if f := &shortFlags["curl"][k]; f.flag == "-"+word[i:i+1] {
			return f, i + 1
		}
	}
	return nil, 0
}

// secret is where the secret is in the flag's value, which is w from from on.
func (f *shortFlag) secret(w string, from int) (name, value int) {
	if f.after == 0 {
		return from, from
	}
	k := strings.IndexByte(w[from:], f.after)
	if k < 0 {
		return -1, -1
	}
	return from + k, from + k + 1
}

// shortAt is shorts.word over the fields of one line.
func shortAt(line string) (name, value int) {
	var s shorts
	for i := 0; i < len(line); {
		n := strings.IndexAny(line[i:], " \t")
		if n < 0 {
			n = len(line) - i
		}
		if n > 0 { // a blank after a blank is no word, and no flag's value
			if name, value := s.word(line[i : i+n]); name >= 0 {
				return i + name, i + value
			}
		}
		i += n + 1
	}
	return -1, -1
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
// reads a flag's and a header's "-" as the "_" it writes its names with
// (secretshape.SecretNamed). The one name added is a request's Authorization:
// the screen knows a bearer token by its own word and a basic credential not
// at all.
func namesSecret(s string) bool {
	s = strings.ToLower(strings.TrimRight(s[max(0, len(s)-nameTail):], quotes+" \t"))
	return strings.HasSuffix(s, "authorization") || secretshape.SecretNamed(s)
}
