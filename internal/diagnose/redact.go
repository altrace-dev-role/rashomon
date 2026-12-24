package diagnose

import (
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/secretshape"
)

// scrubber takes out of a report what may not leave the machine. A word shaped
// like a secret always goes. With all set, so does every absolute path, every
// path that climbs out of the project, every link and every address: a path
// under the project becomes its name in the project, any other becomes [path]
// whole, and a link becomes [url], host and all.
// It is never cut to its last names, since those can be another project's: the
// parent of a project named by its host is a list of an owner's repositories.
type scrubber struct {
	all           bool
	project, home string
}

const (
	gonePath  = "[path]"
	goneEmail = "[email]"
	goneLink  = "[url]"
)

// pathRest is the rest of a path once it has begun: every character to the
// first blank or sign no path ends inside. A blank a backslash escapes is the
// path's own (/opt/my\ tools/bin), and ended there the folders after it
// stayed.
const pathRest = "(?:\\\\[ \\t]|[^\\s\"'`)\\]>,;|])*"

var (
	// anyPath is an absolute path: after a character no relative path ends
	// with, a slash or a tilde and a name. "//" is a URL's and starts none.
	anyPath = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile("(^|[\\s\"'`=(,\\[<{|;&>@:!])(~?/[^/\\s\"'`)\\]>,;|]" + pathRest + ")")
	})
	// homePath is a path under a home folder, wherever in a word it starts:
	// "-I/Users/alice/x", "file:///home/alice/x".
	homePath = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile("(?i)(file://)?/(users|home|root|private/var|var/folders)/" + pathRest)
	})
	// dashedHome is one with its slashes made dashes, as agents name folders.
	dashedHome = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile("(?i)-(users|home)-[^\\s\"'`/)\\]>,;|]+")
	})
	drivePath = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile("\\b[A-Za-z]:\\\\[^\\s\"'`)\\]>,;|]+")
	})
	climbing = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile("(^|[\\s\"'`=(,\\[<{|;&>@:])((?:\\./)?\\.\\./" + pathRest + ")")
	})
	address = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+`)
	})
	// link is an address with a scheme (https://git.acme.example/team/repo) or
	// one written as a remote is, user@host:path: its host and its path name
	// an owner and a repository as a folder does.
	link = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile("(?i)\\b[a-z][a-z0-9+.-]*://[^\\s\"'`)\\]>,;|]+|[a-z0-9._%+-]+@[a-z0-9-]+(?:\\.[a-z0-9-]+)+:[^\\s\"'`)\\]>,;|]+")
	})
	// quotedPath is a path inside quotes, to the quote that closes it: the
	// blanks in it are its own ("/opt/acme tools/bin"), one alternative for
	// each quote since the two ends must be the same one.
	quotedPath = sync.OnceValue(func() *regexp.Regexp {
		var forms []string
		for _, q := range []string{"\"", "'", "`"} {
			forms = append(forms, q+"(?:~?/[^/\\s"+q+"]|(?:\\./)?\\.\\./|[A-Za-z]:\\\\)[^\\n"+q+"]*"+q)
		}
		return regexp.MustCompile(strings.Join(forms, "|"))
	})
	// gluedPath is an absolute path written against a flag's name with no sign
	// between (-I/opt/acme/include, -L/usr/local/acme/lib), which anyPath
	// passes over: a letter stands before its slash.
	gluedPath = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile("((?:^|[\\s\"'`=(,\\[<{|;&>:!])--?[A-Za-z][A-Za-z0-9_+.-]*?)(~?/[A-Za-z0-9._~]" + pathRest + ")")
	})
)

// text is s with what may not leave taken out.
func (r scrubber) text(s string) string {
	if s == "" {
		return s
	}
	if r.all {
		// A link goes first and whole: a root found inside one would leave
		// its host standing.
		s = link().ReplaceAllStringFunc(s, func(m string) string {
			if len(m) >= len(fileScheme) && strings.EqualFold(m[:len(fileScheme)], fileScheme) {
				return gonePath
			}
			return goneLink
		})
		s = r.under(s)
		s = quotedPath().ReplaceAllStringFunc(s, func(m string) string { return m[:1] + gonePath + m[len(m)-1:] })
		s = homePath().ReplaceAllString(s, gonePath)
		s = dashedHome().ReplaceAllString(s, gonePath)
		s = drivePath().ReplaceAllString(s, gonePath)
		s = gluedPath().ReplaceAllString(s, "${1}"+gonePath)
		s = climbing().ReplaceAllString(s, "${1}"+gonePath)
		s = anyPath().ReplaceAllString(s, "${1}"+gonePath)
		s = address().ReplaceAllString(s, goneEmail)
	}
	s, _ = secretshape.Redact(s)
	return s
}

// fileScheme opens a link that is a path on this machine.
const fileScheme = "file://"

// under is s with the project's own directory taken off the paths below it,
// and the home folder, whatever it is called, taken out. The name after it has
// to begin there: "app" is no directory of "app-private".
func (r scrubber) under(s string) string {
	for _, root := range spellings(r.project) {
		s = replaceRoot(s, root, func(rest string) string {
			if rest = strings.TrimPrefix(rest, "/"); rest == "" {
				return "."
			}
			return rest
		})
	}
	for _, home := range spellings(r.home) {
		s = replaceRoot(s, home, func(string) string { return gonePath })
	}
	return s
}

// spellings are a directory as named and as its links resolve.
func spellings(dir string) []string {
	if dir == "" || dir == string(filepath.Separator) {
		return nil
	}
	out := []string{filepath.Clean(dir)}
	if real := baseline.Resolve(dir); real != out[0] {
		out = append(out, real)
	}
	return out
}

// replaceRoot replaces each path at or below root by what to gives for the
// part below it.
func replaceRoot(s, root string, to func(rest string) string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, root)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		after := s[i+len(root):]
		var open byte
		if i > 0 {
			open = s[i-1]
		}
		end := reach(after, open)
		rest := after[:end]
		b.WriteString(s[:i])
		if rest == "" || rest[0] == '/' {
			b.WriteString(to(rest))
		} else {
			b.WriteString(gonePath) // a sibling whose name begins the same
		}
		s = after[end:]
	}
}

// reach is how far the path that after continues runs. Begun just after a
// quote (open), it runs to the quote that closes it on the same line, blanks
// and all: "/Users/alice/My Documents/acme" is one path, and cut at its first
// blank the folders after it stayed. Any other runs to the first blank no
// backslash escapes, or the first sign no path ends inside.
func reach(after string, open byte) int {
	if open == '"' || open == '\'' || open == '`' {
		if end := strings.IndexByte(after, open); end >= 0 && !strings.Contains(after[:end], "\n") {
			return end
		}
	}
	for i := 0; i < len(after); i++ {
		switch after[i] {
		case '\\':
			if i+1 < len(after) && (after[i+1] == ' ' || after[i+1] == '\t') {
				i++
			}
		case ' ', '\t', '\r', '\n', '"', '\'', '`', ')', ']', '>', ',', ';', '|', ':':
			return i
		}
	}
	return len(after)
}

// scrub is text over every string v holds, at any depth, but those a field
// marks `scrub:"-"`: digests, commit ids and the repository's own name, which
// the check for a secret would take for one and a reader of the report needs.
func scrub(v any, r scrubber) { walk(reflect.ValueOf(v), r) }

func walk(v reflect.Value, r scrubber) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			walk(v.Elem(), r)
		}
	case reflect.Slice:
		for i := range v.Len() {
			walk(v.Index(i), r)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Type().Field(i); f.IsExported() && f.Tag.Get("scrub") != "-" {
				walk(v.Field(i), r)
			}
		}
	case reflect.String:
		if v.CanSet() {
			v.SetString(r.text(v.String()))
		}
	}
}
