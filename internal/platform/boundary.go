package platform

import (
	"bytes"
	"cmp"
	"context"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/rootio"
)

// The call boundaries (PF-PL11): the two places past which the log cannot
// follow a call, so a count of none there is unknown and never a zero.
//
//   - reflect: a call package reflect makes, or finds by name. The log holds
//     the call into reflect and not the function that runs.
//   - cgo: a file that imports "C". Every sync has cgo off, so nothing such a
//     file declares or calls is in the log.
//
// Both are lower bounds, as pgraph's own are (pgraph/boundary.go): a reflect
// method taken as a value and called later is no calls fact, and a file over
// maxSourceBytes, or one that cannot be read, is passed.

// The boundary kinds, pgraph's words for them.
const (
	BoundaryReflect = "reflect"
	BoundaryCgo     = "cgo"
)

// IsReflectCallTarget reports whether id, a pgraph id, names a function of
// package reflect that calls, makes or finds a function the caller's source
// does not name: pgraph's own list (pgraph/boundary.go), which this module
// never imports, spelled again and held to pgraph's by a test. Reading a type
// or a field calls nothing and is none.
func IsReflectCallTarget(id string) bool { return isReflectTargetBytes([]byte(id)) }

// isReflectTargetBytes is IsReflectCallTarget on a record's object in place.
// The conversion a switch compares allocates nothing.
func isReflectTargetBytes(object []byte) bool {
	switch string(object) {
	case "method:reflect.Value.Call", "method:reflect.Value.CallSlice",
		"method:reflect.Value.MethodByName", "method:reflect.Value.Method",
		"method:reflect.Value.Methods", "method:reflect.Value.Seq", "method:reflect.Value.Seq2",
		"method:reflect.Type.MethodByName", "method:reflect.Type.Method", "method:reflect.Type.Methods",
		"func:reflect.MakeFunc":
		return true
	}
	return false
}

// noteBoundary counts one record where it is a call into reflect, by the
// symbol that makes it. The map is nil until the first, so a log with none
// costs a decode nothing. A model-proposed call is no evidence, as in every
// other count. A nil receiver counts none.
func (c *configCounts) noteBoundary(subject, pred, object, tier []byte, assert bool) {
	if c == nil || string(pred) != predCalls || !isReflectTargetBytes(object) || string(tier) == tierProposed {
		return
	}
	if c.reflectLive == nil {
		c.reflectLive = map[string]int{}
	}
	c.byPath = nil
	if assert {
		c.reflectLive[string(subject)]++
	} else {
		c.reflectLive[string(subject)]--
	}
}

// reflectCaller is a symbol with a live call into reflect: its id, and path,
// the id after its kind, which starts with its package's path.
type reflectCaller struct{ path, id string }

// reflectCallers is the symbols with a live call into reflect in path order, so
// a package's are together (within). They are sorted once, at the first look
// after the last record, however many packages are asked for: a log can hold
// one for each of its lines.
func (c *configCounts) reflectCallers() []reflectCaller {
	if c == nil || len(c.reflectLive) == 0 {
		return nil
	}
	if c.byPath == nil {
		c.byPath = []reflectCaller{}
		for subject := range c.reflectLive {
			if c.reflectLive[subject] > 0 {
				_, rest, _ := strings.Cut(subject, ":")
				c.byPath = append(c.byPath, reflectCaller{rest, subject})
			}
		}
		slices.SortFunc(c.byPath, func(a, b reflectCaller) int {
			return cmp.Or(cmp.Compare(a.path, b.path), cmp.Compare(a.id, b.id))
		})
	}
	return c.byPath
}

// reflectSubjects is the symbols with a live call into reflect, sorted.
func (c *configCounts) reflectSubjects() []string {
	var out []string
	for _, r := range c.reflectCallers() {
		out = append(out, r.id)
	}
	slices.Sort(out)
	return out
}

// hasReflect reports a live call into reflect anywhere in the log.
func (c *configCounts) hasReflect() bool { return len(c.reflectCallers()) > 0 }

// within is c's reflect calls that pkg's own code makes. A path that is
// another's prefix up to a dot (gopkg.in/yaml, gopkg.in/yaml.v3) takes the
// other's too, which reads one more package unknown and never one fewer.
func (c *configCounts) within(pkg string) *configCounts {
	out := &configCounts{}
	all := c.reflectCallers()
	take := func(from string, is func(path string) bool) {
		i, _ := slices.BinarySearchFunc(all, from, func(r reflectCaller, at string) int { return cmp.Compare(r.path, at) })
		for ; i < len(all) && is(all[i].path); i++ {
			if out.reflectLive == nil {
				out.reflectLive = map[string]int{}
			}
			out.reflectLive[all[i].id] = c.reflectLive[all[i].id]
		}
	}
	take(pkg, func(path string) bool { return path == pkg })
	take(pkg+".", func(path string) bool { return strings.HasPrefix(path, pkg+".") })
	return out
}

// hasCgoImport reports whether the Go file at rel under rt imports "C". A
// file that does not parse past its imports is judged by those it has, and
// one that does not hold the quoted name is not parsed. The read is the
// root's (rootio), so a link that leaves the root is no file of it.
func hasCgoImport(rt *os.Root, rel string) bool {
	b, err := rootio.ReadRegular(rt, filepath.FromSlash(rel), maxSourceBytes)
	if err != nil || !bytes.Contains(b, []byte(`"C"`)) && !bytes.Contains(b, []byte("`C`")) {
		return false
	}
	file, _ := parser.ParseFile(token.NewFileSet(), path.Base(rel), b, parser.ImportsOnly|parser.SkipObjectResolution)
	if file == nil {
		return false
	}
	for _, im := range file.Imports {
		if im.Path.Value == `"C"` || im.Path.Value == "`C`" {
			return true
		}
	}
	return false
}

// dirHasCgo is the Go files of the directory dir under root that import "C",
// relative to root and sorted, among its first maxDirEntries entries. A
// _test.go file, and one the go tool puts in no build by its name, is passed.
// dir is a path the digests name, and one that leaves the root is listed
// nowhere (inTree); nor is one a link carries out of it, as a committed
// a -> ../sibling would: the directory and each file are opened under the
// root (openIn), which follows no link out. ctx is looked at before each file
// is read, and once it is done its error is the answer, with no file: a listing
// cut short would say that a package has no such file when one was not read.
func dirHasCgo(ctx context.Context, root, dir string) ([]string, error) {
	if !inTree(dir) {
		return nil, nil
	}
	rt, err := os.OpenRoot(root)
	if err != nil {
		return nil, nil
	}
	defer rt.Close() //nolint:errcheck // read-only
	d, fi, err := openIn(rt, dir)
	if err != nil {
		return nil, nil
	}
	defer d.Close() //nolint:errcheck // read-only
	if !fi.IsDir() {
		return nil, nil
	}
	es, _ := d.ReadDir(maxDirEntries)
	var out []string
	for _, e := range es {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name[0] == '_' || name[0] == '.' {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if rel := path.Join(dir, name); hasCgoImport(rt, rel) {
			out = append(out, rel)
		}
	}
	slices.Sort(out)
	return out, nil
}

// CgoFiles is dirHasCgo for the producer of the repository graph, which marks
// the same boundary on its own records (internal/graph/lang/gopg) and has no
// deadline to keep.
func CgoFiles(root, dir string) []string {
	files, _ := dirHasCgo(context.Background(), root, dir) // its one error is the context's
	return files
}

// packageBoundary is the kinds of boundary the package in dir has, joined by
// a comma and "" for none, and the files that make the cgo one; a fact names
// no file, so the reflect one has none. seen is whose reflect calls count:
// the whole log's for a figure of a symbol, since a reflect call anywhere can
// run it, and the package's own (within) for the row the package owes. Its error
// is ctx's, where that ended the look at the files, and no kind is known then.
func packageBoundary(ctx context.Context, root, dir string, seen *configCounts) (kind string, files []string, err error) {
	var kinds []string
	if seen.hasReflect() {
		kinds = append(kinds, BoundaryReflect)
	}
	if files, err = dirHasCgo(ctx, root, dir); err != nil {
		return "", nil, err
	}
	if len(files) > 0 {
		kinds = append(kinds, BoundaryCgo)
	}
	return strings.Join(kinds, ","), files, nil
}
