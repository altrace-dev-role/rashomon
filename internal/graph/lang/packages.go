package lang

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/altrace-ai/rashomon/internal/jsonscan"
	"github.com/altrace-ai/rashomon/internal/regfile"
)

// Packages is what the manifests at a repository's root say it is and what
// it needs, each as its ecosystem and name ("npm @org/ui"), so a Go module
// and a Python package of one name are two. Any is whether one was there.
// What package.json needs is not listed but asked of it by name (Requires).
type Packages struct {
	Any     bool
	Is      map[string]bool
	needs   map[string]bool
	npmDeps []byte
}

// ReadPackages reads the four manifests at the root of the repository at
// dir: go.mod, package.json, pyproject.toml and requirements.txt. A
// manifest below the root is not looked for, and one that is a link, is over
// limit bytes or does not parse says nothing.
func ReadPackages(dir string, limit int64) Packages {
	p := Packages{Is: map[string]bool{}, needs: map[string]bool{}}
	for _, m := range []struct {
		file string
		read func(*Packages, []byte)
	}{
		{"go.mod", (*Packages).goMod},
		{"package.json", (*Packages).npm},
		{"pyproject.toml", (*Packages).pyproject},
		{"requirements.txt", (*Packages).requirements},
	} {
		b, err := regfile.ReadNoLink(filepath.Join(dir, m.file), limit)
		if err != nil {
			continue
		}
		p.Any = true
		m.read(&p, b)
	}
	return p
}

// lines is a manifest's lines with what mark opens cut off, and no blank.
func lines(b []byte, mark string) []string {
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		l, _, _ = strings.Cut(l, mark)
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func (p *Packages) goMod(b []byte) {
	block := false
	for _, l := range lines(b, "//") {
		f := strings.Fields(l)
		switch {
		case block && f[0] == ")":
			block = false
		case block:
			p.needs["go "+strings.Trim(f[0], `"`)] = true
		case f[0] == "module" && len(f) > 1:
			p.Is["go "+strings.Trim(f[1], `"`)] = true
		case f[0] == "require" && len(f) > 1 && f[1] == "(":
			block = true
		case f[0] == "require" && len(f) > 1:
			p.needs["go "+strings.Trim(f[1], `"`)] = true
		}
	}
}

func (p *Packages) npm(b []byte) {
	if !json.Valid(b) {
		return
	}
	p.npmDeps = b
	name, err := jsonscan.Lookup(b, jsonscan.ValueSpan(b), "name")
	if err != nil {
		return
	}
	if s, err := jsonscan.DecodeString(b, name); err == nil && s != "" {
		p.Is["npm "+s] = true
	}
}

// Requires is whether the repository needs the package n names, "npm @org/ui".
// package.json is read by span and never decoded (RES-5).
func (p Packages) Requires(n string) bool {
	npm, ok := strings.CutPrefix(n, "npm ")
	if !ok || p.npmDeps == nil {
		return p.needs[n]
	}
	for _, k := range []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies"} {
		deps, err := jsonscan.Lookup(p.npmDeps, jsonscan.ValueSpan(p.npmDeps), k)
		if err != nil {
			return false
		}
		if v, err := jsonscan.Lookup(p.npmDeps, deps, npm); err == nil && v.Present() {
			return true
		}
	}
	return false
}

// pyproject reads the two forms a project is written in: [project] with its
// name and its dependencies, a list of requirements, and Poetry's table of
// names. It reads lines and not TOML: a form it does not know adds nothing.
func (p *Packages) pyproject(b []byte) {
	table, list := "", false
	for _, l := range lines(b, "#") {
		if !list && strings.HasPrefix(l, "[") {
			table = strings.Trim(l, "[] ")
			continue
		}
		key, value, isKey := strings.Cut(l, "=")
		key = strings.Trim(key, `" `)
		switch {
		case list:
			value = l
		case isKey && key == "name" && (table == "project" || table == "tool.poetry"):
			p.addPy(p.Is, strings.Trim(value, `"' `))
			continue
		case isKey && key == "dependencies" && table == "project":
			list = true
		case isKey && table == "tool.poetry.dependencies":
			p.addPy(p.needs, key)
			continue
		default:
			continue
		}
		for _, q := range quoted.get().FindAllStringSubmatch(value, -1) {
			p.addPy(p.needs, q[1])
		}
		// The list ends at a bracket no quote holds: "pkg[extra]" has one.
		list = !strings.Contains(quoted.get().ReplaceAllString(value, ""), "]")
	}
}

func (p *Packages) requirements(b []byte) {
	for _, l := range lines(b, "#") {
		if !strings.HasPrefix(l, "-") {
			p.addPy(p.needs, l)
		}
	}
}

// addPy adds the package a Python requirement names, in the one spelling
// PEP 503 gives a name: lower case, with a run of - _ and . as one hyphen.
func (Packages) addPy(to map[string]bool, req string) {
	end := strings.IndexFunc(req, func(r rune) bool {
		return !strings.ContainsRune("-_.", r) && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
	})
	if end >= 0 {
		req = req[:end]
	}
	name := strings.FieldsFunc(strings.ToLower(req), func(r rune) bool { return strings.ContainsRune("-_.", r) })
	if len(name) > 0 {
		to["py "+strings.Join(name, "-")] = true
	}
}

// quoted matches a TOML string of either quote, its text the first group. It
// is compiled at its first use and never at init (RES-2).
var quoted lazyRegexp

type lazyRegexp struct {
	once sync.Once
	re   *regexp.Regexp
}

func (l *lazyRegexp) get() *regexp.Regexp {
	l.once.Do(func() { l.re = regexp.MustCompile(`["']([^"']*)["']`) })
	return l.re
}
