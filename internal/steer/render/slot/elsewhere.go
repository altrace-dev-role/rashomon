package slot

import (
	"fmt"
	"strings"
)

// A table line names the code that writes and reads the table, and some of
// it is another repository's of the workspace, which the index joined to the
// table. That code is an Ident of the form <repository>#<name>, Elsewhere's,
// and renders as the name and the repository, each in its own quote:
// "'app.session_expiry_override' in repo 'org/api'". The writers and the
// readers of a table line alone take the form; everywhere else an Ident is
// this repository's, and Validate refuses it.

// repoNameRE is a repository's name less its host: its last one or two
// segments.
var repoNameRE = &lazyRegexp{pattern: `^[A-Za-z0-9_][A-Za-z0-9._-]{0,63}(/[A-Za-z0-9_][A-Za-z0-9._-]{0,63})?$`}

// Elsewhere is the code name in the repository repo, for a table line's
// writers and readers. name is an identifier's, or a file's path there.
func Elsewhere(repo, name string) Ident { return Ident(repo + "#" + name) }

// elsewhere is the repository and the name i holds; false for a name of this
// repository.
func (i Ident) elsewhere() (repo, name string, ok bool) { return strings.Cut(string(i), "#") }

// validateUser is Validate for a table line's writer or reader. The
// repository's name passes the secret screens and names no host, as a
// knowledge id does; the name there, or this repository's, is an Ident or a
// Path.
func (i Ident) validateUser() error {
	repo, name, ok := i.elsewhere()
	if !ok {
		if i.Validate() == nil {
			return nil
		}
		return Path(i).Validate()
	}
	if err := charset("repository name", repo, repoNameRE); err != nil {
		return err
	}
	if err := screenRepo(repo); err != nil {
		return err
	}
	if err := RefuseHosts(repo); err != nil {
		return err
	}
	if Ident(name).Validate() == nil {
		return nil
	}
	return Path(name).Validate()
}

// screenRepo screens a repository's name (one or two '/' segments): the deny
// list over the whole name, and the entropy test over each segment that is not
// lower-case words joined by '-' or '_'. Screening "owner/repo" as one run
// joins two short names across '/' past entropyMinRun and refuses ordinary
// names such as "org/analytics-service".
func screenRepo(repo string) error {
	if err := denied("repository name", repo); err != nil {
		return err
	}
	for _, seg := range strings.Split(repo, "/") {
		if !repoWords(seg) && highEntropy(seg) {
			return fmt.Errorf("%w: repository name fails the entropy test", ErrSecretShaped)
		}
	}
	return nil
}

func repoWords(seg string) bool {
	parts := strings.FieldsFunc(seg, func(r rune) bool { return r == '-' || r == '_' })
	if len(parts) < 2 || len(strings.Join(parts, ""))+len(parts)-1 != len(seg) {
		return false
	}
	for _, p := range parts {
		if len(p) < 2 || len(p) >= entropyMinRun {
			return false
		}
		for i := 0; i < len(p); i++ {
			if p[i] < 'a' || p[i] > 'z' {
				return false
			}
		}
	}
	return true
}

// userText is Text for a table line's writer or reader.
func (i Ident) userText() string {
	if repo, name, ok := i.elsewhere(); ok {
		return quoted(name) + " in repo " + quoted(repo)
	}
	return i.Text()
}

// userTexts is each writer or reader as it renders.
func userTexts(items []Ident) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.userText()
	}
	return out
}

func validUsers(items []Ident) error {
	for _, it := range items {
		if err := it.validateUser(); err != nil {
			return err
		}
	}
	return nil
}
