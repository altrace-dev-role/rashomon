package platform

import (
	"errors"
	"go/build/constraint"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// The untracked build-configuration read (PF-PL12). pgraph reads a repository
// under one build configuration at a time and stores its name on every fact.
// A written file no such configuration compiles is a file the log can say
// nothing of, and one a run of the package's tests under it never built, so
// Read says so of its package (verify.FactsUntracked).
//
// The rules are the go tool's (go/build: matchFile, goodOSArchFile, matchTag).
// Two are not read. A file that imports "C" is out of every build with cgo
// off, and is not reported here but as a call boundary (boundary.go). A go1.N release tag reads satisfied, since
// the log does not record the toolchain it was made with.

// maxHeaderBytes bounds what is read of one written file for its constraint
// lines, which stand above its package clause.
const maxHeaderBytes = 64 << 10

// configCounts counts the live facts of each build configuration a log
// names, whatever package they are of. A fact is asserted only while it is
// not live and retracted only while it is (pgraph/log.go Log), so a count is
// above zero exactly where the configuration has a live fact. over is whether
// the log named one more than maxConfigs, which decode then refuses.
// reflectLive counts the live calls into package reflect by the symbol that
// makes them, nil until there is one, and byPath is those in path order, nil
// until they are asked for (boundary.go).
type configCounts struct {
	byName      map[string]*configCount
	last        *configCount
	over        bool
	reflectLive map[string]int
	byPath      []reflectCaller
}

// maxConfigs caps the build configurations one log may name, live or not. A
// sync reads one, the host's, so a log holds as many as the platforms it was
// carried between; one with a configuration of its own on every line would have
// each kept, and each matched against every written file.
const maxConfigs = 256

// errConfigs is a log that names more than maxConfigs build configurations.
var errConfigs = errors.New("platform: the log names more build configurations than any sync writes")

type configCount struct {
	name string
	live int
}

// note counts one record. A record under the configuration of the one before
// it, or of any seen so far, allocates nothing. A nil receiver counts none.
func (c *configCounts) note(config []byte, assert bool) {
	if c == nil {
		return
	}
	if c.last == nil || c.last.name != string(config) {
		n := c.byName[string(config)]
		if n == nil {
			if len(c.byName) == maxConfigs {
				c.over = true
				return
			}
			if c.byName == nil {
				c.byName = map[string]*configCount{}
			}
			n = &configCount{name: string(config)}
			c.byName[n.name] = n
		}
		c.last = n
	}
	if assert {
		c.last.live++
	} else {
		c.last.live--
	}
}

// tracked is the configurations with a live fact, sorted by name. It is none
// where one of them is not in pgraph's spelling: that one may build any file,
// so no file can be said to be outside them all.
func (c *configCounts) tracked() []buildConfig {
	var out []buildConfig
	for name, n := range c.byName {
		if n.live <= 0 {
			continue
		}
		cfg, ok := parseConfig(name)
		if !ok {
			return nil
		}
		out = append(out, cfg)
	}
	slices.SortFunc(out, func(a, b buildConfig) int { return strings.Compare(a.name, b.name) })
	return out
}

// buildConfig is one build configuration a log names.
type buildConfig struct {
	name, goos, goarch string
	cgo                bool
	tags               map[string]bool
}

// parseConfig reads pgraph's spelling, goos/goarch/cgo=0|1/tags=a,b
// (pgraph/ingest.go Config.String). Every name in it is held to pgraph's own
// characters, so a configuration that parses is safe to print.
func parseConfig(s string) (buildConfig, bool) {
	f := strings.Split(s, "/")
	if len(f) != 4 || !isTag(f[0]) || !isTag(f[1]) || (f[2] != "cgo=0" && f[2] != "cgo=1") {
		return buildConfig{}, false
	}
	list, ok := strings.CutPrefix(f[3], "tags=")
	if !ok {
		return buildConfig{}, false
	}
	c := buildConfig{name: s, goos: f[0], goarch: f[1], cgo: f[2] == "cgo=1", tags: map[string]bool{}}
	if list == "" {
		return c, true
	}
	for _, t := range strings.Split(list, ",") {
		if !isTag(t) {
			return buildConfig{}, false
		}
		c.tags[t] = true
	}
	return c, true
}

func isTag(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' && r != '.'
	})
}

// has reports whether tag is satisfied under c (go/build matchTag).
func (c *buildConfig) has(tag string) bool {
	switch tag {
	case c.goos, c.goarch, "gc":
		return true
	case "cgo":
		return c.cgo
	case "unix":
		return isUnix(c.goos)
	case "linux":
		return c.goos == "android" || c.tags[tag]
	case "solaris":
		return c.goos == "illumos" || c.tags[tag]
	case "darwin":
		return c.goos == "ios" || c.tags[tag]
	}
	return c.tags[tag] || strings.HasPrefix(tag, "go1.")
}

// nameFits reports whether a file's name lets c build it: the _GOOS, _GOARCH
// and _GOOS_GOARCH suffixes, read after the name's first underscore, so
// linux.go carries none (go/build goodOSArchFile).
func (c *buildConfig) nameFits(name string) bool {
	name, _, _ = strings.Cut(name, ".")
	_, rest, ok := strings.Cut(name, "_")
	if !ok {
		return true
	}
	l := strings.Split(rest, "_")
	n := len(l)
	if n >= 2 && isOS(l[n-2]) && isArch(l[n-1]) {
		return c.has(l[n-2]) && c.has(l[n-1])
	}
	if isOS(l[n-1]) || isArch(l[n-1]) {
		return c.has(l[n-1])
	}
	return true
}

// builds reports whether c compiles the file r is the rule of.
func (c *buildConfig) builds(r *fileRule) bool {
	return !r.never && c.nameFits(r.name) &&
		!slices.ContainsFunc(r.exprs, func(x constraint.Expr) bool { return !x.Eval(c.has) })
}

// fileRule is what one file says of the builds it is in: its name's suffixes
// and its constraint lines, every one of which must hold. never is a file
// the go tool puts in no build: a name starting with . or _, or a //go:build
// line it cannot read.
type fileRule struct {
	name  string
	exprs []constraint.Expr
	never bool
}

// ruleOf is the rule of the file at rel under root. A file that is gone or
// cannot be read is judged by its name alone.
func ruleOf(root, rel string) fileRule {
	r := fileRule{name: path.Base(rel)}
	r.never = r.name[0] == '.' || r.name[0] == '_'
	f, err := regfile.Open(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return r
	}
	defer f.Close()
	head, err := io.ReadAll(io.LimitReader(f, maxHeaderBytes))
	if err != nil {
		return r
	}
	exprs, ok := constraints(string(head))
	r.exprs, r.never = exprs, r.never || !ok
	return r
}

// constraints is the build constraints of a file that starts with text, false
// for a //go:build line that does not parse or a second one. They are read
// as go/build's parseFileHeader reads them: above the first line of code,
// outside block comments; a // +build line counts only with a blank line
// after it, and not at all beside a //go:build line.
func constraints(text string) ([]constraint.Expr, bool) {
	text = strings.TrimPrefix(text, "\ufeff")
	var plus, pending []constraint.Expr
	goBuild, block, ended := "", false, false
	for code := false; text != "" && !code; {
		var line string
		line, text, _ = strings.Cut(text, "\n")
		line = strings.TrimSpace(line)
		if line == "" && !ended {
			plus, pending = append(plus, pending...), nil
			continue
		}
		ended = ended || !strings.HasPrefix(line, "//")
		if !block && constraint.IsGoBuild(line) {
			if goBuild != "" {
				return nil, false
			}
			goBuild = line
		}
		if !ended && constraint.IsPlusBuild(line) {
			if x, err := constraint.Parse(line); err == nil {
				pending = append(pending, x)
			}
		}
		block, code = pastComments(line, block)
	}
	if goBuild == "" {
		return plus, true
	}
	x, err := constraint.Parse(goBuild)
	if err != nil {
		return nil, false
	}
	return []constraint.Expr{x}, true
}

// pastComments reads line, which starts inside a block comment where block is
// set: whether the next line does, and whether this one holds code.
func pastComments(line string, block bool) (still, code bool) {
	for line != "" {
		if block {
			_, rest, ok := strings.Cut(line, "*/")
			if !ok {
				return true, false
			}
			block, line = false, strings.TrimSpace(rest)
			continue
		}
		if strings.HasPrefix(line, "//") {
			return false, false
		}
		rest, ok := strings.CutPrefix(line, "/*")
		if !ok {
			return false, true
		}
		block, line = true, rest
	}
	return block, false
}

// untracked is the files of written, relative to root and sorted, that no
// configuration of cfgs builds: none where cfgs is empty, since a log that
// names no configuration says nothing of which files are outside it. A
// _test.go file is passed over, as no sync reads one.
func untracked(root string, written []string, cfgs []buildConfig) []string {
	if len(cfgs) == 0 {
		return nil
	}
	var out []string
	for _, p := range written {
		rel, ok := relUnder(root, p)
		if !ok || strings.HasSuffix(rel, "_test.go") {
			continue
		}
		r := ruleOf(root, rel)
		if !slices.ContainsFunc(cfgs, func(c buildConfig) bool { return c.builds(&r) }) {
			out = append(out, rel)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
