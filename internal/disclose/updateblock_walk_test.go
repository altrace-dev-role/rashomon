package disclose_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/disclose"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The walk of the update block's table (rulings 51 and 52). Its screen-9 side
// is frozen in testdata from the 1.0 tag's source, a401a808, by a scratch
// test that ran the walker below, byte for byte, in an export of that tree:
// inventory-screen9.json is disclose.Default() there, and records-screen9.txt
// is recordPaths over the record types that tree writes.

// screen9Inventory reads the 1.0 tag's inventory from testdata.
func screen9Inventory(t *testing.T) disclose.Inventory {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "inventory-screen9.json"))
	if err != nil {
		t.Fatal(err)
	}
	var inv disclose.Inventory
	if err := json.Unmarshal(b, &inv); err != nil {
		t.Fatal(err)
	}
	if inv.ScopeVersion != 9 {
		t.Fatalf("testdata/inventory-screen9.json holds scope_version %d, want 9", inv.ScopeVersion)
	}
	return inv
}

// inventoryKeys keys each row of inv that names a thing kept, read, run or
// written, by kind; the screen's paragraphs and the never-lists name none.
func inventoryKeys(inv disclose.Inventory) map[string]disclose.UpdateKind {
	keys := map[string]disclose.UpdateKind{}
	for _, f := range inv.Files {
		keys[f.Base+"/"+f.Pattern] = disclose.KindFile
	}
	for _, e := range inv.Entries {
		keys[e.Event+"/"+e.Matcher+"/"+e.Subcommand] = disclose.KindHook
	}
	for _, s := range inv.SettingsKeys {
		keys[s.File+"#"+s.JSONPtr] = disclose.KindSettings
	}
	for _, o := range inv.Outputs {
		keys[o.Event+"/"+o.Field] = disclose.KindOutput
	}
	for _, s := range inv.Switches {
		keys[s.Name] = disclose.KindSwitch
	}
	for _, e := range inv.EnvVars {
		keys[e.Name] = disclose.KindEnv
	}
	return keys
}

// headRecordPaths is recordPaths over the record types this tree writes: the
// seven of the 1.0 tag, then those added since.
func headRecordPaths() []string {
	return recordPaths(map[string]any{
		"Declaration":  store.Declaration{},
		"Terminal":     store.Terminal{},
		"Coverage":     store.Coverage{},
		"Gap":          store.Gap{},
		"Config":       store.Config{},
		"Checkpoint":   verify.Checkpoint{},
		"ProjectIndex": verify.ProjectIndex{},
		"Passed":       verify.Passed{},
		"KnowBinding":  hook.KnowBinding{},
	})
}

func screen9RecordPaths(t *testing.T) map[string]bool {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "records-screen9.txt"))
	if err != nil {
		t.Fatal(err)
	}
	set := map[string]bool{}
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		set[l] = true
	}
	return set
}

// coveredBy reports whether key is path or a parent of it.
func coveredBy(key, path string) bool {
	return path == key || strings.HasPrefix(path, key+".")
}

func TestUPD5_EachItemNewSinceScreen9HasAnEntry(t *testing.T) {
	inv, err := disclose.Default()
	if err != nil {
		t.Fatal(err)
	}
	head, old := inventoryKeys(inv), inventoryKeys(screen9Inventory(t))
	headPaths, oldPaths := headRecordPaths(), screen9RecordPaths(t)
	headPathSet := map[string]bool{}
	for _, p := range headPaths {
		headPathSet[p] = true
	}
	entries := disclose.UpdateEntries()
	entered := map[string]bool{}
	var fields []disclose.UpdateEntry
	for _, e := range entries {
		entered[string(e.Kind)+":"+e.Key] = true
		if e.Kind == disclose.KindField && !e.Gap {
			fields = append(fields, e)
		}
	}
	var missing []string
	for k, kind := range head {
		if _, was := old[k]; !was && !entered[string(kind)+":"+k] {
			missing = append(missing, string(kind)+":"+k)
		}
	}
	for _, p := range headPaths {
		if oldPaths[p] {
			continue
		}
		hit := false
		for _, e := range fields {
			hit = hit || coveredBy(e.Key, p)
		}
		if !hit {
			missing = append(missing, "field:"+p)
		}
	}
	sort.Strings(missing)
	for _, m := range missing {
		t.Errorf("new since screen 9 with no entry in the update block's table: %s", m)
	}
	// Each entry names what it says: a new item, or for a 1.0 wording gap one
	// the 1.0 tag had.
	for _, e := range entries {
		id := string(e.Kind) + ":" + e.Key
		switch e.Kind {
		case disclose.KindAct:
			continue
		case disclose.KindField:
			atHead := false
			for _, p := range headPaths {
				atHead = atHead || coveredBy(e.Key, p)
			}
			if !atHead {
				t.Errorf("%s: no record path at this tree is it or under it", id)
			}
			if oldPaths[e.Key] != e.Gap {
				t.Errorf("%s: on the screen-9 side %v, but gap %v", id, oldPaths[e.Key], e.Gap)
			}
		default:
			if head[e.Key] != e.Kind {
				t.Errorf("%s: not a %s row of this tree's inventory", id, e.Kind)
			}
			if _, was := old[e.Key]; was != e.Gap {
				t.Errorf("%s: on the screen-9 side %v, but gap %v", id, was, e.Gap)
			}
		}
	}
}

// recordPaths is the JSON path of each field encoding/json writes for each
// root, named by the root's key: a struct field by its json name (its Go name
// where the tag gives none), a map's values under ".*", a slice, array or
// pointer by its element, and an embedded struct with no name flattened into
// its parent. A type already on the path is not entered again.
func recordPaths(roots map[string]any) []string {
	set := map[string]bool{}
	for name, v := range roots {
		walkJSON(name, reflect.TypeOf(v), map[reflect.Type]bool{}, set)
	}
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func walkJSON(path string, t reflect.Type, onPath map[reflect.Type]bool, set map[string]bool) {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
		if t.Kind() != reflect.Pointer && t.Elem().Kind() == reflect.Uint8 {
			return
		}
		t = t.Elem()
	}
	if t.Kind() == reflect.Map {
		walkJSON(path+".*", t.Elem(), onPath, set)
		return
	}
	if t.Kind() != reflect.Struct || onPath[t] {
		return
	}
	onPath[t] = true
	defer delete(onPath, t)
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		tag := field.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if field.Anonymous && name == "" {
			inner := field.Type
			if inner.Kind() == reflect.Pointer {
				inner = inner.Elem()
			}
			if inner.Kind() == reflect.Struct {
				walkJSON(path, field.Type, onPath, set)
				continue
			}
		}
		if !field.IsExported() {
			continue
		}
		if name == "" {
			name = field.Name
		}
		set[path+"."+name] = true
		walkJSON(path+"."+name, field.Type, onPath, set)
	}
}
