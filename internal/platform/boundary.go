package platform

import (
	"bytes"
	"context"
	"go/parser"
	"go/token"
	"maps"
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
// does not name: pgraph's own seven (pgraph/boundary.go), which this module
// never imports. Reading a type or a field calls nothing and is none.
func IsReflectCallTarget(id string) bool { return isReflectTargetBytes([]byte(id)) }

// isReflectTargetBytes is IsReflectCallTarget on a record's object in place.
// The conversion a switch compares allocates nothing.
func isReflectTargetBytes(object []byte) bool {
	switch string(object) {
	case "method:reflect.Value.Call", "method:reflect.Value.CallSlice",
		"method:reflect.Value.MethodByName", "method:reflect.Value.Method",
		"method:reflect.Type.MethodByName", "method:reflect.Type.Method",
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
	if assert {
		c.reflectLive[string(subject)]++
	} else {
		c.reflectLive[string(subject)]--
	}
}

// reflectSubjects is the symbols with a live call into reflect, sorted.
func (c *configCounts) reflectSubjects() []string {
	if c == nil {
		return nil
	}
	var out []string
	for _, subject := range slices.Sorted(maps.Keys(c.reflectLive)) {
		if c.reflectLive[subject] > 0 {
			out = append(out, subject)
		}
	}
	return out
}

// hasReflect reports a live call into reflect anywhere in the log.
func (c *configCounts) hasReflect() bool { return len(c.reflectSubjects()) > 0 }

// within is c's reflect calls that pkg's own code makes. A path that is
// another's prefix up to a dot (gopkg.in/yaml, gopkg.in/yaml.v3) takes the
// other's too, which reads one more package unknown and never one fewer.
func (c *configCounts) within(pkg string) *configCounts {
	out := &configCounts{}
	for _, subject := range c.reflectSubjects() {
		_, rest, _ := strings.Cut(subject, ":")
		if rest != pkg && !strings.HasPrefix(rest, pkg+".") {
			continue
		}
		if out.reflectLive == nil {
			out.reflectLive = map[string]int{}
		}
		out.reflectLive[subject] = c.reflectLive[subject]
	}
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
