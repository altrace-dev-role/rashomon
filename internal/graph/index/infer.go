package index

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// Inferred is the configuration Infer made for a root with none: the
// configuration, the bytes of its file, each unit with its language and
// the manifest and rule it came from, and each path left out with why.
type Inferred struct {
	Config Config
	Bytes  []byte
	Units  []InferredUnit
	Left   []lang.Left
}

// InferredUnit is one inferred unit and its language.
type InferredUnit struct {
	Lang string
	lang.Unit
}

// Infer is the configuration of root inferred by each language Wire
// registers that is a lang.Inferrer, in Wire's order, over one walk of root
// that skips what Build's walk skips by name, every directory below root
// that holds a configuration of its own (another index's root), and every
// directory a language Wire registers leaves out (lang.Leaver), each of the
// last two left out and named. With no configuration there is no
// configured language to ask, so every registered rule is asked; Build
// asks only the configured ones. A rule that is a lang.InferrerAmong is
// also given the directory of each file another rule's manifests name
// (manifestDirs), so it names no directory holding another language's
// project as source in no project. Its file is encoded as the
// configuration file is read, one unit to a line. No unit is ErrNoConfig,
// the error naming the manifests looked for. A file over MaxConfigBytes
// first leaves out the units that yield (lang.Unit.Yields), from its end,
// until it fits (giveWay); one over it still is an error naming the cap.
func Infer(root string) (Inferred, error) {
	reg := Wire()
	files, left, err := walkFiles(root, reg.Leavers(), 0)
	inf := Inferred{Left: left}
	if err != nil {
		return inf, err
	}
	units, loose, manifests := unitsOf(reg, files)
	inf.Units, inf.Left = units, append(inf.Left, loose...)
	for _, u := range units {
		inf.Config.Units = append(inf.Config.Units, u.declared())
	}
	b := encodeConfig(inf.Config.Units)
	if len(b) > MaxConfigBytes {
		giveWay(&inf)
		b = encodeConfig(inf.Config.Units)
	}
	slices.SortFunc(inf.Left, func(a, b lang.Left) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Why, b.Why))
	})
	if len(inf.Units) == 0 {
		return inf, noUnit(manifests)
	}
	if len(b) > MaxConfigBytes {
		return inf, fmt.Errorf("%s: inferred %w", ConfigFile, &regfile.OverCapError{Size: int64(len(b)), Max: MaxConfigBytes})
	}
	inf.Config.ServiceMap = map[string]string{}
	inf.Config.Knowledge = []Knowledge{}
	inf.Bytes = b
	return inf, nil
}

// declared is u as a configuration declares it.
func (u InferredUnit) declared() Unit {
	return Unit{Path: u.Path, ModRoot: u.ModRoot, Modules: u.Modules, Lang: u.Lang}
}

// unitsOf is the units each inferrer of reg finds in files, in reg's order,
// each path one left out, and the manifests they looked for.
func unitsOf(reg *lang.Registry, files []string) (units []InferredUnit, left []lang.Left, manifests []string) {
	infs := reg.Inferrers()
	dirs := manifestDirs(files, infs)
	for k, i := range infs {
		l := i.(lang.Resolver).Lang()
		manifests = append(manifests, i.Manifests()...)
		var got lang.Inferred
		if a, ok := i.(lang.InferrerAmong); ok {
			got = a.InferAmong(files, othersOf(dirs, k))
		} else {
			got = i.Infer(files)
		}
		for _, u := range got.Units {
			if !nameable(u) {
				left = append(left, lang.Left{Path: u.Path, Why: "a name that is not UTF-8, which the file cannot hold"})
				continue
			}
			units = append(units, InferredUnit{Lang: l, Unit: u})
		}
		left = append(left, got.Left...)
	}
	return units, left, manifests
}

// walkFiles is every regular file under root, as sorted slash paths
// relative to it: a link is listed as no file, so no rule takes a manifest
// that is a link. It skips what Build's walk skips by name, and leaves out
// and names each directory below root holding a configuration of its own,
// then each that one of leavers leaves out, with that rule's reason. It
// goes a level at a time, and once it has seen most files and directories
// (0 is no bound) it opens no directory more, and leaves out and names each
// it did not open.
func walkFiles(root string, leavers []lang.Leaver, most int) ([]string, []lang.Left, error) {
	var files []string
	var left []lang.Left
	seen := 0
	for level := []string{"."}; len(level) > 0; {
		var next []string
		for i, dir := range level {
			if most > 0 && seen >= most {
				why := fmt.Sprintf("not looked in: the search for projects ends after %d files and directories", most)
				for _, d := range slices.Concat(level[i:], next) {
					left = append(left, lang.Left{Path: d, Why: why})
				}
				next = nil
				break
			}
			in, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
			if err != nil {
				return files, left, err
			}
			seen += len(in)
			for _, d := range in {
				rel := path.Join(dir, d.Name())
				switch {
				case !d.IsDir():
					if d.Type().IsRegular() {
						files = append(files, rel)
					}
				case skipDir(d.Name()):
				default:
					if why, ok := apart(root, rel, leavers); ok {
						left = append(left, lang.Left{Path: rel, Why: why})
						continue
					}
					next = append(next, rel)
				}
			}
		}
		level = next
	}
	slices.Sort(files)
	return files, left, nil
}

// apart is why the directory rel is no part of root's projects: it holds a
// configuration of its own, or one of leavers leaves it out.
func apart(root, rel string, leavers []lang.Leaver) (string, bool) {
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel), filepath.FromSlash(ConfigFile))); err == nil {
		return "holds its own " + ConfigFile + ", another index's root", true
	}
	return leftOut(leavers, root, rel)
}

// manifestDirs is, for each of infs in order, the directory of each of
// files that one of its manifests names: where that rule may find a
// project. A link is no file of the walk's, so a manifest that is a link
// marks no directory here either.
func manifestDirs(files []string, infs []lang.Inferrer) [][]string {
	names := make([][]string, len(infs))
	for k, i := range infs {
		names[k] = i.Manifests()
	}
	dirs := make([][]string, len(infs))
	for _, f := range files {
		base := path.Base(f)
		for k := range infs {
			if slices.Contains(names[k], base) {
				dirs[k] = append(dirs[k], path.Dir(f))
			}
		}
	}
	return dirs
}

// othersOf is every directory of dirs but those of the k-th rule's.
func othersOf(dirs [][]string, k int) []string {
	var out []string
	for j, d := range dirs {
		if j != k {
			out = append(out, d...)
		}
	}
	return out
}

// nameable reports whether each name of u is UTF-8, so the file, JSON,
// names it as it is on disk.
func nameable(u lang.Unit) bool {
	return utf8.ValidString(u.Path) && utf8.ValidString(u.ModRoot) && !slices.ContainsFunc(u.Modules, func(m string) bool { return !utf8.ValidString(m) })
}

// noRoomWhy is why giveWay leaves a unit out. It names the file by the
// screen's word for it and by its path, as the line is printed after the
// unit lines, which name no file. It is built where it is used, since a
// package variable built by Sprintf would allocate at every start of the
// binary (RES-2), and most runs leave no unit out.
func noRoomWhy() string {
	return fmt.Sprintf("a unit the configuration has no room for (%s, %d KiB at most)", ConfigFile, MaxConfigBytes>>10)
}

// giveWay leaves out of inf, from the end of the file's order, each unit
// that yields (lang.Unit.Yields), naming it, until the file fits
// MaxConfigBytes or none that yields is left; it never leaves the file
// with no unit. Each unit's size is counted as encodeConfig writes it: its
// line, its newline and, but for the last, its comma.
func giveWay(inf *Inferred) {
	lines := make([]int, len(inf.Config.Units))
	size := len(configHead) + len(configTail) + max(len(lines)-1, 0)
	for i, u := range inf.Config.Units {
		lines[i] = len(unitLine(u))
		size += lines[i] + 1
	}
	keep, n := make([]bool, len(lines)), len(lines)
	for i := range keep {
		keep[i] = true
	}
	var why string // built once, on the first unit left out, and shared by the rest
	for i := len(lines) - 1; i >= 0 && size > MaxConfigBytes; i-- {
		if !inf.Units[i].Yields || n == 1 {
			continue
		}
		keep[i], n = false, n-1
		size -= lines[i] + 2 // its line, its newline and one comma fewer
		if why == "" {
			why = noRoomWhy()
		}
		inf.Left = append(inf.Left, lang.Left{Path: inf.Units[i].Path, Why: why})
	}
	units, cfg := inf.Units[:0], inf.Config.Units[:0]
	for i, k := range keep {
		if k {
			units, cfg = append(units, inf.Units[i]), append(cfg, inf.Config.Units[i])
		}
	}
	inf.Units, inf.Config.Units = units, cfg
}

// The file's text before its first unit's line and after its last.
const (
	configHead = "{\n  \"units\": [\n"
	configTail = "  ],\n  \"service_map\": {},\n  \"knowledge\": []\n}\n"
)

// encodeConfig is the file of a configuration of units and nothing else, in
// the shape a person writes it: one unit to a line, then an empty service
// map and knowledge list.
func encodeConfig(us []Unit) []byte {
	var b bytes.Buffer
	b.WriteString(configHead)
	for i, u := range us {
		b.WriteString(unitLine(u))
		if i < len(us)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString(configTail)
	return b.Bytes()
}

// unitLine is a unit's line in the file, with no comma or newline.
func unitLine(u Unit) string {
	mods := make([]string, len(u.Modules))
	for j, m := range u.Modules {
		mods[j] = jsonString(m)
	}
	return fmt.Sprintf("    {\"path\": %s, \"mod_root\": %s, \"modules\": [%s], \"lang\": %s}",
		jsonString(u.Path), jsonString(u.ModRoot), strings.Join(mods, ", "), jsonString(u.Lang))
}

// jsonString is s as a JSON string; a valid UTF-8 string always encodes.
func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
