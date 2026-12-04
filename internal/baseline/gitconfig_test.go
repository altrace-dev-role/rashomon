package baseline

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestOriginURL_ReadsTheConfigAsGitDoes: the origin's url is the value
// `git config --file <config> --get remote.origin.url` prints for the same
// file, each want below taken from git 2.43 and written down here, since
// this package runs no git (TestKey_FindsTheGitRootByWalkingUp). Section and
// variable names fold case and the subsection keeps it; an unquoted ; or #
// starts a comment; quotes go and \" \\ \n \t \b are read; unquoted
// whitespace around the value goes; a trailing \ joins the next line; the
// last of several values wins. A file git refuses to parse (an unknown
// escape, an open quote, a bad header) gives no origin.
func TestOriginURL_ReadsTheConfigAsGitDoes(t *testing.T) {
	const scp = "git@github.com:org/repo.git"
	cases := []struct {
		name, config, want string
		ok                 bool
	}{
		{"a ; comment after the value", "[remote \"origin\"]\n\turl = git@github.com:org/repo.git ; my fork\n", scp, true},
		{"a # comment after the value", "[remote \"origin\"]\n\turl = git@github.com:org/repo.git # mine\n", scp, true},
		{"a quoted value", "[remote \"origin\"]\n\turl = \"git@github.com:org/repo.git\"\n", scp, true},
		{"the section name in another case", "[Remote \"origin\"]\n\turl = git@github.com:org/repo.git\n", scp, true},
		{"the variable name in another case", "[remote \"origin\"]\n\tURL = git@github.com:org/repo.git\n", scp, true},
		{"the subsection in another case", "[remote \"Origin\"]\n\turl = git@github.com:org/repo.git\n", "", false},
		{"tabs around the = and the value", "[remote \"origin\"]\n\turl\t=\tgit@github.com:org/repo.git\t\n", scp, true},
		{"a quoted ; and spaces", "[remote \"origin\"]\n\turl = \"/srv/a ; b.git\"\n", "/srv/a ; b.git", true},
		{"an escaped quote", "[remote \"origin\"]\n\turl = /srv/a\\\"b.git\n", "/srv/a\"b.git", true},
		{"an escaped quote inside quotes", "[remote \"origin\"]\n\turl = \"/srv/a\\\"b.git\"\n", "/srv/a\"b.git", true},
		{"the escapes git reads", "[remote \"origin\"]\n\turl = /a\\tb\\nc\\bd\\\\e\n", "/a\tb\nc\bd\\e", true},
		{"quotes inside the value", "[remote \"origin\"]\n\turl = /a  \"b  c\"  d  \n", "/a  b  c  d", true},
		{"a continued line", "[remote \"origin\"]\n\turl = git@github.com:org/\\\nrepo.git\n", scp, true},
		{"a continued line keeps its spaces", "[remote \"origin\"]\n\turl = /a \\\n b\n", "/a  b", true},
		{"a comment ends the line, a \\ in it too", "[remote \"origin\"]\n\turl = https://a/x ;c \\\n\turl = https://b/y\n", "https://b/y", true},
		{"two url lines", "[remote \"origin\"]\n\turl = https://a/x\n\turl = https://b/y\n", "https://b/y", true},
		{"the section twice", "[remote \"origin\"]\n\turl = https://a/x\n[remote \"origin\"]\n\turl = https://c/z\n", "https://c/z", true},
		{"a bare url after a value", "[remote \"origin\"]\n\turl = https://a/x\n\turl\n", "", true},
		{"another remote after", "[remote \"origin\"]\n\turl = https://a/x\n[remote \"upstream\"]\n\turl = https://b/y\n", "https://a/x", true},
		{"a remote section with no subsection after", "[remote \"origin\"]\n\turl = https://a/x\n[remote]\n\turl = https://b/y\n", "https://a/x", true},
		{"only a pushurl", "[remote \"origin\"]\n\tpushurl = https://a/x\n", "", false},
		{"a longer variable name first", "[remote \"origin\"]\n\turl-x = /x\n\turl=/y\n", "/y", true},
		{"the dotted section form", "[remote.origin]\n\turl = https://a/x\n", "https://a/x", true},
		{"the dotted section form in another case", "[Remote.ORIGIN]\n\turl = https://a/x\n", "https://a/x", true},
		{"a longer dotted section", "[remote.origin.x]\n\turl = /x\n", "", false},
		{"the variable on the header's line", "[remote \"origin\"] url = https://a/x\n", "https://a/x", true},
		{"a comment on the header's line", "[remote \"origin\"] # c\n\turl = https://a/x\n", "https://a/x", true},
		{"spaces before the subsection", "[remote   \"origin\"]\n\turl = https://a/x\n", "https://a/x", true},
		{"a comment line", "[remote \"origin\"]\n  ; comment line\n\turl = /x\n", "/x", true},
		{"CRLF line ends", "[remote \"origin\"]\r\n\turl = /x\r\n", "/x", true},
		{"a line continued before a CRLF", "[remote \"origin\"]\n\turl = /a\\\r\nb\n", "/ab", true},
		{"a byte order mark", "\xef\xbb\xbf[remote \"origin\"]\n\turl = https://a/x\n", "https://a/x", true},
		{"an unknown escape", "[remote \"origin\"]\n\turl = /a\\qb\n", "", false},
		{"an open quote", "[remote \"origin\"]\n\turl = \"/a\n", "", false},
		{"a space before the header's ]", "[remote \"origin\" ]\n\turl = https://a/x\n", "", false},
		{"a header with no ]", "[remote \"origin\"\n\turl = https://a/x\n", "", false},
		{"a variable name that starts with a digit", "[remote \"origin\"]\n\turl = /x\n\t1url = /y\n", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			put(t, filepath.Join(dir, ".git", "config"), c.config)
			got, ok, err := originURL(dir)
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want || ok != c.ok {
				t.Errorf("originURL over %q = %q, %v; git reads %q, %v", c.config, got, ok, c.want, c.ok)
			}
		})
	}
}

// gitWrites is v as `git config` writes it into a config file (git 2.43):
// in double quotes when it holds a ; or a # or starts or ends with a space,
// with " and \ escaped and a tab and a newline written as \t and \n.
func gitWrites(v string) string {
	var b strings.Builder
	for _, c := range []byte(v) {
		switch c {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteByte(c)
		}
	}
	if strings.ContainsAny(v, ";#") || strings.HasPrefix(v, " ") || strings.HasSuffix(v, " ") {
		return `"` + b.String() + `"`
	}
	return b.String()
}

// TestOriginURL_ReadsWhatGitWrites: a value written as git writes it reads
// back whole, the gitWrites forms each checked against git 2.43's output.
func TestOriginURL_ReadsWhatGitWrites(t *testing.T) {
	for _, c := range []struct{ value, written string }{
		{"https://u:a#b@h/x", `"https://u:a#b@h/x"`},
		{"https://u:a;b@h/x", `"https://u:a;b@h/x"`},
		{"https://u:a b@h/x", `https://u:a b@h/x`},
		{" lead", `" lead"`},
		{"trail ", `"trail "`},
		{`q"b\c`, `q\"b\\c`},
		{"t\tn\nx", `t\tn\nx`},
	} {
		if w := gitWrites(c.value); w != c.written {
			t.Errorf("gitWrites(%q) = %s; git writes %s", c.value, w, c.written)
		}
		dir := t.TempDir()
		put(t, filepath.Join(dir, ".git", "config"), "[remote \"origin\"]\n\turl = "+c.written+"\n")
		if got, ok, err := originURL(dir); err != nil || !ok || got != c.value {
			t.Errorf("originURL over url = %s: %q, %v, %v; want %q", c.written, got, ok, err, c.value)
		}
	}
}

// TestRepoID_ACutCommentWithAnAtIsNoOrigin: a hand-written url whose ; or #
// sits inside a user name or password reads, as git reads it, up to that
// byte, which would leave the secret's first part in the id. A comment cut
// from the value's line that holds an @ is so no origin, and the id is the
// path form; a comment with no @ is cut and the url read, and an @ in the
// comment of a value an origin's later value replaced refuses nothing.
func TestRepoID_ACutCommentWithAnAtIsNoOrigin(t *testing.T) {
	for _, url := range []string{
		"https://user:pw#x@github.com/org/repo.git",
		"https://tok3n;x@github.com/org/repo",
		"https://user:pw #x@github.com/org/repo.git",
		"https://tok3n ;x@github.com/org/repo",
	} {
		dir := t.TempDir()
		put(t, filepath.Join(dir, ".git", "config"), "[remote \"origin\"]\n\turl = "+url+"\n")
		rid, eph := RepoID(dir)
		if !eph || !strings.HasPrefix(rid, "path:") {
			t.Errorf("RepoID over url = %q = %q, %v; want the path form", url, rid, eph)
		}
		for _, secret := range []string{"user", "pw", "tok3n"} {
			if strings.Contains(rid, secret) {
				t.Errorf("RepoID over url = %q = %q holds %q", url, rid, secret)
			}
		}
	}
	for config, want := range map[string]string{
		"[remote \"origin\"]\n\turl = git@github.com:org/repo.git ; my fork\n":         "github.com/org/repo",
		"[remote \"origin\"]\n\turl = https://h/x # a@b\n\turl = https://h/y # mine\n": "h/y",
		"[remote \"origin\"]\n\turl = https://h/x # a@b\n\turl\n\turl = https://h/y\n": "h/y",
	} {
		dir := t.TempDir()
		put(t, filepath.Join(dir, ".git", "config"), config)
		if rid, eph := RepoID(dir); rid != want || eph {
			t.Errorf("RepoID over %q = %q, %v; want %q, false", config, rid, eph, want)
		}
	}
}

// TestRepoID_ACommentOrQuoteIsNoPartOfTheID: an origin's url written with a
// comment after it, in quotes, under a section or variable name in another
// case is the id of the same url written plainly, not a different id and
// not the path form.
func TestRepoID_ACommentOrQuoteIsNoPartOfTheID(t *testing.T) {
	for _, config := range []string{
		"[remote \"origin\"]\n\turl = git@github.com:org/repo.git ; my fork\n",
		"[remote \"origin\"]\n\turl = \"git@github.com:org/repo.git\"\n",
		"[Remote \"origin\"]\n\turl = git@github.com:org/repo.git\n",
		"[remote \"origin\"]\n\tURL = git@github.com:org/repo.git\n",
	} {
		dir := t.TempDir()
		put(t, filepath.Join(dir, ".git", "config"), config)
		if rid, eph := RepoID(dir); rid != "github.com/org/repo" || eph {
			t.Errorf("RepoID over %q = %q, %v; want github.com/org/repo, false", config, rid, eph)
		}
	}
}
