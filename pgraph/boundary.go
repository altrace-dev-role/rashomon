package pgraph

import (
	"go/parser"
	"go/token"
	"io"
	"path/filepath"
	"sort"
	"strings"
)

// BoundaryKind says why the graph cannot follow a call past a CallBoundary.
type BoundaryKind string

const (
	// BoundaryReflect is a call package reflect makes, or finds by name: which
	// function runs is a value of the running program.
	BoundaryReflect BoundaryKind = "reflect"
	// BoundaryCgo is a file that imports "C". Every load has cgo off (Config),
	// so nothing the file declares or calls is in the graph.
	BoundaryCgo BoundaryKind = "cgo"
)

// CallBoundary is one place past which calls are unknown, never none
// (PF-PL11). For a reflect boundary, Subject is the caller's id and Target the
// reflect function's, as the calls fact holds them, and File is empty, since a
// fact names no file. For a cgo one, Subject is the package's id, Target is
// "C", and File is the file's slash path under the scan root.
type CallBoundary struct {
	Kind                       BoundaryKind
	Pkg, Subject, Target, File string
}

// IsReflectCallTarget reports whether id names a function of package reflect
// that calls, makes or finds a function the caller's source does not name.
// Reading a type or a field (reflect.TypeOf, Value.Field) calls nothing and is
// no boundary. Value.Seq and Value.Seq2 call the iterator function a value
// holds, and the two Methods yield methods the source does not name.
// internal/platform spells the same list over, and a test there holds the two
// to each other.
func IsReflectCallTarget(id string) bool {
	switch id {
	case "method:reflect.Value.Call", "method:reflect.Value.CallSlice",
		"method:reflect.Value.MethodByName", "method:reflect.Value.Method",
		"method:reflect.Value.Methods", "method:reflect.Value.Seq", "method:reflect.Value.Seq2",
		"method:reflect.Type.MethodByName", "method:reflect.Type.Method", "method:reflect.Type.Methods",
		"func:reflect.MakeFunc":
		return true
	}
	return false
}

// CallBoundaries returns the call boundaries of p's own packages, sorted and
// without duplicates. They are no facts and enter no log.
//
// It is a lower bound. A reflect method taken as a value and called later is
// not a calls fact, so it is not here. Nor is a package whose every file
// imports "C": with cgo off, ./... does not match it. A file that cannot be
// read, or is over MaxSourceFileBytes, is passed.
//
// Time is Extract's, plus one read of each non-test Go file.
func CallBoundaries(p *Program) []CallBoundary {
	var out []CallBoundary
	for _, t := range Extract(p) {
		if t.Predicate == Calls && IsReflectCallTarget(t.Object) {
			out = append(out, CallBoundary{Kind: BoundaryReflect, Pkg: packageOf(t.Subject), Subject: t.Subject, Target: t.Object})
		}
	}
	for _, pkg := range p.pkgs {
		for _, files := range [][]string{pkg.IgnoredFiles, pkg.CompiledGoFiles} {
			for _, f := range files {
				if !strings.HasSuffix(f, ".go") || strings.HasSuffix(f, "_test.go") {
					continue
				}
				rel, err := normaliseUnder(p.root, f)
				if err != nil || !importsC(f) {
					continue
				}
				out = append(out, CallBoundary{Kind: BoundaryCgo, Pkg: pkg.PkgPath, Subject: "pkg:" + pkg.PkgPath, Target: "C", File: rel})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return boundaryLess(out[i], out[j]) })
	uniq := out[:0]
	for i, b := range out {
		if i == 0 || b != out[i-1] {
			uniq = append(uniq, b)
		}
	}
	return uniq
}

func boundaryLess(a, b CallBoundary) bool {
	x := [...]string{string(a.Kind), a.Pkg, a.Subject, a.Target, a.File}
	y := [...]string{string(b.Kind), b.Pkg, b.Subject, b.Target, b.File}
	for i := range x {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return false
}

// packageOf is the import path in the id of a caller: pkg:PKG, func:PKG.Name
// or method:PKG.Type.Name (identity.go). No name, and no fingerprint after
// one, holds a dot, so the path is what stands before the last one or two.
func packageOf(id string) string {
	kind, s, _ := strings.Cut(id, ":")
	for n := map[string]int{"func": 1, "method": 2}[kind]; n > 0; n-- {
		s = s[:max(strings.LastIndexByte(s, '.'), 0)]
	}
	return s
}

// importsC reports whether the Go file at path imports "C", under any name. A
// file that does not parse past its imports is judged by those it has.
func importsC(path string) bool {
	f, err := openRegular(path)
	if err != nil {
		return false
	}
	defer f.Close() //nolint:errcheck // read-only
	b, err := io.ReadAll(io.LimitReader(f, MaxSourceFileBytes+1))
	if err != nil || len(b) > MaxSourceFileBytes {
		return false
	}
	file, _ := parser.ParseFile(token.NewFileSet(), filepath.Base(path), b, parser.ImportsOnly|parser.SkipObjectResolution)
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
