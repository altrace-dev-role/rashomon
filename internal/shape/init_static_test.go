package shape

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The tables of this package that were map literals are constant arrays and
// slices, searched by name (RES-2: a map literal, and each slice written
// inside one, is built on the heap at every start of the binary), and the two
// regular expressions that were built by a OnceValue are built by a sync.Once.
// These tests ask that each answers as the form of 47c38977 did, against the
// oracle that init_static_oracle_test.go copies from git:
//
//   - every key of the old map is found, with the same value;
//   - a word that is no key is not found: the empty string, a word with a
//     space, a near miss, a longer word and a case variant of each key;
//   - the new table holds as many entries as the old, each a key of the old
//     map, and none twice.

// initStaticVariants are words that are no key of keys but one edit from one:
// the empty string, a space, and for each key a longer word, a shorter word, a
// word with a space and the two case variants.
func initStaticVariants(keys []string) []string {
	isKey := make(map[string]bool, len(keys))
	for _, k := range keys {
		isKey[k] = true
	}
	var out []string
	add := func(w string) {
		if !isKey[w] {
			out = append(out, w)
		}
	}
	add("")
	add(" ")
	for _, k := range keys {
		add(k + "x")
		add("x" + k)
		add(k + " ")
		add(" " + k)
		add(strings.ToUpper(k))
		add(strings.ToLower(k))
		if len(k) > 1 {
			add(k[:len(k)-1])
			add(k[1:])
		}
	}
	return out
}

// sameLookup asks of one table that lookup, the static form's search by name,
// answers as oracle, the map of 47c38977, did; names are the table's entries.
func sameLookup[V any](t *testing.T, table string, oracle map[string]V, lookup func(string) (V, bool), names []string) {
	t.Helper()
	keys := make([]string, 0, len(oracle))
	for k := range oracle {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		got, ok := lookup(k)
		if !ok {
			t.Errorf("%s: %q is a key of the 47c38977 map and the static form does not find it", table, k)
			continue
		}
		if !reflect.DeepEqual(got, oracle[k]) {
			t.Errorf("%s: %q is %#v; in the 47c38977 map it was %#v", table, k, got, oracle[k])
		}
	}
	for _, w := range initStaticVariants(keys) {
		if got, ok := lookup(w); ok {
			t.Errorf("%s: %q is no key of the 47c38977 map and the static form finds %#v", table, w, got)
		}
	}
	seen := make(map[string]bool, len(names))
	for _, n := range names {
		if seen[n] {
			t.Errorf("%s: %q is listed twice", table, n)
		}
		seen[n] = true
		if _, ok := oracle[n]; !ok {
			t.Errorf("%s: %q is an entry the 47c38977 map does not have", table, n)
		}
	}
	if len(names) != len(oracle) {
		t.Errorf("%s: %d entries; the 47c38977 map has %d", table, len(names), len(oracle))
	}
}

// programWordsLookup is a search of table by program's name that reads nil
// words as no entry, which wordsForProgram's callers do.
func programWordsLookup(table []programWords) func(string) ([]string, bool) {
	return func(name string) ([]string, bool) {
		w := wordsForProgram(table, name)
		return w, w != nil
	}
}

func programNames(table []programWords) []string {
	names := make([]string, len(table))
	for i := range table {
		names[i] = table[i].prog
	}
	return names
}

// Site 1: launchers, a constant array of launcherRow searched by launcherNamed.
func TestInitStatic_Launchers(t *testing.T) {
	names := make([]string, len(launchers))
	for i := range launchers {
		names[i] = launchers[i].name
	}
	sameLookup(t, "launchers", launchersOracle, launcherNamed, names)
}

// launcherOfOracle is launcherOf as it read at 47c38977, over the oracle's map
// and pattern: the entry of the name, or python's for a versioned
// interpreter's name.
func launcherOfOracle(prog string) (launcher, bool) {
	if l, ok := launchersOracle[prog]; ok {
		return l, true
	}
	if pythonNameOracle().MatchString(prog) {
		return launchersOracle["python"], true
	}
	return launcher{}, false
}

// The names a python interpreter goes by and the near misses of them.
var initStaticPythonNames = []string{
	"python3.12", "python2", "python", "pythonx", "", "python3", "python4", "python3.", "python3.x",
	"Python", " python", "python3.12.1", "python2.7", "python.3", "python\n",
}

// launcherOf, which every program of a line goes through, answers as it did for
// each name of the map, each variant of one and each python name.
func TestInitStatic_LauncherOf(t *testing.T) {
	keys := make([]string, 0, len(launchersOracle))
	for k := range launchersOracle {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	names := slices.Concat(keys, initStaticVariants(keys), initStaticPythonNames)
	for _, n := range names {
		got, gok := launcherOf(n)
		want, wok := launcherOfOracle(n)
		if gok != wok || !reflect.DeepEqual(got, want) {
			t.Errorf("launcherOf(%q) = %#v, %v; at 47c38977 it was %#v, %v", n, got, gok, want, wok)
		}
	}
	// A control: a versioned python is python's entry, so the loop above is
	// not two empty answers that agree.
	if l, ok := launcherOf("python3.12"); !ok || l.module != "-m" || !l.must {
		t.Errorf("launcherOf(python3.12) = %#v, %v; want python's entry", l, ok)
	}
}

// Site 2 in this package: editorValues, a slice of programWords.
func TestInitStatic_EditorValues(t *testing.T) {
	sameLookup(t, "editorValues", editorValuesOracle, programWordsLookup(editorValues), programNames(editorValues))
}

// Site 3: runValueOptions, a slice that onExact searches.
func TestInitStatic_RunValueOptions(t *testing.T) {
	sameLookup(t, "runValueOptions", runValueOptionsOracle,
		func(w string) (bool, bool) { return true, onExact(w, runValueOptions) }, runValueOptions)
}

// Site 4: targetLaunchers, a slice of programWords.
func TestInitStatic_TargetLaunchers(t *testing.T) {
	sameLookup(t, "targetLaunchers", targetLaunchersOracle, programWordsLookup(targetLaunchers), programNames(targetLaunchers))
}

// Site 5: gitKeeps, a slice that onExact searches.
func TestInitStatic_GitKeeps(t *testing.T) {
	sameLookup(t, "gitKeeps", gitKeepsOracle,
		func(w string) (struct{}, bool) { return struct{}{}, onExact(w, gitKeeps) }, gitKeeps)
}

// The uses of the two programWords tables read as the map's lookup did: for
// each program, and each word of any entry and a few that are none, onExact
// and onList over the static form's words equal the same over the old map's.
func TestInitStatic_UsesOfTheWordTablesAnswerAsTheMapsDid(t *testing.T) {
	var progs, words []string
	for p, ws := range editorValuesOracle {
		progs = append(progs, p)
		words = append(words, ws...)
	}
	for p, ws := range targetLaunchersOracle {
		progs = append(progs, p)
		words = append(words, ws...)
	}
	progs = append(progs, initStaticVariants(progs)...)
	words = append(words, "", "-", "--", "-e", "-ex", "--env=py", "--envx", "-mx", "-x", "--Line-Length", "--line-length=100")
	for _, p := range progs {
		if got, want := wordsForProgram(targetLaunchers, p) != nil, targetLaunchersOracle[p] != nil; got != want {
			t.Errorf("targetLaunchers has an entry for %q = %v; at 47c38977 it was %v", p, got, want)
		}
		for _, w := range words {
			if got, want := onExact(w, wordsForProgram(editorValues, p)), onExact(w, editorValuesOracle[p]); got != want {
				t.Errorf("editorValues: %q takes %q as a value = %v; at 47c38977 it was %v", p, w, got, want)
			}
			if got, want := onList(w, wordsForProgram(targetLaunchers, p)), onList(w, targetLaunchersOracle[p]); got != want {
				t.Errorf("targetLaunchers: %q names a target by %q = %v; at 47c38977 it was %v", p, w, got, want)
			}
		}
	}
}

// launchWord, the byte scan that ranges over targetLaunchers for a program's
// name, finds each name as a word and not as a part of a longer one. The range
// reads an entry's prog, and its order cannot change the answer: it is one
// disjunction of holdsWord over the names.
func TestInitStatic_LaunchWordFindsEachTargetLauncher(t *testing.T) {
	for name := range targetLaunchersOracle {
		if !launchWord("x " + name + " y") {
			t.Errorf("launchWord does not find %q as a word", name)
		}
		if launchWord("x " + name + "x y") {
			t.Errorf("launchWord finds %q in a longer word", name)
		}
	}
}

// Site 8: pythonName and pyWriteForm. Each is compiled on first use, once, to
// the same pattern as the OnceValue of 47c38977, and matches as it did.
func TestInitStatic_PythonName(t *testing.T) {
	if got, want := pythonName().String(), pythonNameOracle().String(); got != want {
		t.Errorf("pythonName() is %q; at 47c38977 it was %q", got, want)
	}
	for _, n := range initStaticPythonNames {
		if got, want := pythonName().MatchString(n), pythonNameOracle().MatchString(n); got != want {
			t.Errorf("pythonName() matches %q = %v; at 47c38977 it was %v", n, got, want)
		}
	}
	for n, want := range map[string]bool{"python": true, "python3": true, "python3.12": true, "python2": true, "pythonx": false, "": false} {
		if got := pythonName().MatchString(n); got != want {
			t.Errorf("pythonName() matches %q = %v; want %v", n, got, want)
		}
	}
	if pythonName() != pythonName() {
		t.Error("pythonName() compiled its pattern twice: two calls gave two expressions")
	}
}

func TestInitStatic_PyWriteForm(t *testing.T) {
	if got, want := pyWriteForm().String(), pyWriteFormOracle().String(); got != want {
		t.Errorf("pyWriteForm() is\n%q;\nat 47c38977 it was\n%q", got, want)
	}
	lines := []string{
		``,
		`print("hi")`,
		`open("f")`,
		`open("f", "r")`,
		`open("f", "w")`,
		`open("f", 'wb')`,
		`open("f", mode="a")`,
		`p.open("w")`,
		`p.open(mode="x")`,
		`p.write_text("x")`,
		`p.write_bytes(b)`,
		`p.unlink()`,
		`p.touch()`,
		`shutil.copy2(a, b)`,
		`shutil.rmtree(d)`,
		`os.remove(p)`,
		`os.system("ls")`,
		`os.path.join(a, b)`,
		`subprocess.run(x)`,
		`from shutil import copy`,
		`from os import remove`,
		`from os import path`,
		`import os`,
		`x = y.replace("a", "b")`,
	}
	for _, l := range lines {
		if got, want := pyWriteForm().MatchString(l), pyWriteFormOracle().MatchString(l); got != want {
			t.Errorf("pyWriteForm() matches %q = %v; at 47c38977 it was %v", l, got, want)
		}
	}
	// Controls: a write form and a read form, so the loop above is not two
	// expressions that match nothing.
	for l, want := range map[string]bool{`open("f", "w")`: true, `os.remove(p)`: true, `p.write_text("x")`: true, `print("hi")`: false, `open("f", "r")`: false} {
		if got := pyWriteForm().MatchString(l); got != want {
			t.Errorf("pyWriteForm() matches %q = %v; want %v", l, got, want)
		}
	}
	if pyWriteForm() != pyWriteForm() {
		t.Error("pyWriteForm() compiled its pattern twice: two calls gave two expressions")
	}
}
