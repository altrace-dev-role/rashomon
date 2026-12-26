package xray

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/altrace-ai/rashomon/internal/gad"
	"github.com/altrace-ai/rashomon/internal/gateinfer"
	"github.com/altrace-ai/rashomon/internal/graph/index"
	"github.com/altrace-ai/rashomon/internal/ui/graphview"
	"github.com/altrace-ai/rashomon/internal/ui/pagetext"
)

// day0Setup is what the page of a project with no session offers to copy: the
// hooks of every agent on this machine, and the index they steer by.
const day0Setup = "rashomon watch --agent all --index"

// The most the page of no session lists of each kind.
const (
	day0Symbols   = 6
	day0Contracts = 8
	day0Folders   = 6
	// day0Walk bounds the entries scan reads in a project with no index.
	day0Walk = 4096
)

// Day0 is what a project's code says before any agent has worked in it.
type Day0 struct {
	GAD gad.Kind `json:"gad"`
	// Summary is what the index holds, nil with no index, where Folders are
	// what a look at the file names gives in its place.
	Summary *graphview.Summary `json:"summary,omitempty"`
	Folders []Folder           `json:"folders,omitempty"`
	Symbols []graphview.Symbol `json:"symbols,omitempty"`
	Routes  []string           `json:"routes,omitempty"`
	Tables  []string           `json:"tables,omitempty"`
	Gates   []graphview.Gate   `json:"gates,omitempty"`
	Setup   string             `json:"setup"`
}

// Folder is a directory and how many files of source it holds.
type Folder struct {
	Path  string `json:"path"`
	Files int    `json:"files"`
}

// BuildDay0 reads what the code at root says by itself: from g where there is
// an index, else from the names of its files. It is nil where root is no
// directory on this machine, as the root of made-up sessions is not.
func BuildDay0(root string, g Graph) *Day0 {
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		return nil
	}
	d := &Day0{GAD: gad.KindG, Setup: day0Setup, Gates: gatesOf(root)}
	if g.Store == nil {
		d.Folders = scan(root)
		return d
	}
	f := graphview.FactsOf(g.Store, g.Rev, graphview.DepsOf(g.Store, g.Rev))
	d.Summary, d.Symbols = f.Summary(), f.TopSymbols(day0Symbols)
	routes, tables := f.Contracts("route"), f.Contracts("table")
	d.Routes, d.Tables = routes[:min(len(routes), day0Contracts)], tables[:min(len(tables), day0Contracts)]
	return d
}

// gatesOf is the command that tests the project at root, read from its own
// files (gateinfer.Infer), none where they name none. Nothing is run.
func gatesOf(root string) []graphview.Gate {
	in, ok := gateinfer.Infer(root, index.Wire().TestNames()...)
	if !ok {
		return nil
	}
	command := strings.Join(in.Argv, " ")
	if in.Dir != "" {
		command = "cd " + in.Dir + " && " + command
	}
	return []graphview.Gate{{Command: pagetext.Clean(command, 120), From: pagetext.Clean(in.From, 80), Declared: in.Declared, Dir: in.Dir}}
}

// sourceExts are the endings of the files scan counts.
var sourceExts = [...]string{".c", ".cc", ".cpp", ".cs", ".ex", ".go", ".java", ".js", ".jsx", ".kt", ".php", ".py", ".rb", ".rs",
	".scala", ".sh", ".sql", ".swift", ".ts", ".tsx"}

// scan is the folders under root, two levels deep, that hold the most source,
// by the names of the files alone. It reads day0Walk entries at most, so of a
// large tree it is a part, and it goes through no link and into no folder of
// what the project did not write.
func scan(root string) []Folder {
	count, left := map[string]int{}, day0Walk
	_ = filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error { // what cannot be read is not counted
		if left--; left < 0 {
			return fs.SkipAll
		}
		if err != nil {
			return nil
		}
		if e.IsDir() {
			if n := e.Name(); p != root && (strings.HasPrefix(n, ".") || n == "node_modules" || n == "vendor" || n == "dist" || n == "build") {
				return fs.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil || !e.Type().IsRegular() || !slices.Contains(sourceExts[:], strings.ToLower(filepath.Ext(p))) {
			return nil
		}
		parts := strings.Split(filepath.ToSlash(path.Dir(filepath.ToSlash(rel))), "/")
		count[strings.Join(parts[:min(len(parts), 2)], "/")]++
		return nil
	})
	var out []Folder
	for p, n := range count {
		out = append(out, Folder{Path: pagetext.Clean(p, 80), Files: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Files != out[j].Files {
			return out[i].Files > out[j].Files
		}
		return out[i].Path < out[j].Path
	})
	return out[:min(len(out), day0Folders)]
}
