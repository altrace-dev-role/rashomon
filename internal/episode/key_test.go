package episode

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

func TestCommandSig(t *testing.T) {
	for cmd, want := range map[string][2]string{
		"pytest tests/test_api.py":           {"pytest", ""},
		"python -m pytest -q tests/":         {"python", "pytest"},
		"cd web && npx jest src/a.test.ts":   {"npx", "jest"},
		"npm run build":                      {"npm", "run build"},
		"FOO=1 CI=true go test ./...":        {"go", "test"},
		"timeout 30 cargo test --release":    {"cargo", "test"},
		"terraform plan -out=plan.bin":       {"terraform", "plan"},
		"/usr/local/bin/bazel build //app:x": {"bazel", "build"},
		"export X=1; make check | tail -20":  {"make", "check"},
		"sudo -E env PATH=/x mvn -q verify":  {"mvn", "verify"},
		`bash -c "echo hi"`:                  {"bash", ""},
		"tool one two three":                 {"tool", "one two"},
		"sudo -u deploy make install":        {"make", "install"},
		"timeout 30 ssh host make":           {"ssh", "host make"},
		"timeout -s KILL 2m tool run":        {"tool", "run"},
		"sudo --user deploy make install":    {"make", "install"},
		"(cd web && npm test)":               {"npm", "test"},
		"( make check )":                     {"make", "check"},
		"for f in *.py; do pytest $f; done":  {"pytest", ""},
		"if make check; then echo ok; fi":    {"make", "check"},
		"":                                   {"", ""},
		// A flag after a verb word ends the verb: its value is no verb.
		"go test -run TestFoo ./pkg/a":    {"go", "test"},
		"cargo test --package core_lib":   {"cargo", "test"},
		"docker run --rm -it ubuntu bash": {"docker", "run"},
		// A number after a flag in front of the verb is the flag's value.
		"make -j 8 test": {"make", "test"},
		// Known imperfect: a leading flag's word value reads as a verb word.
		"kubectl -n prod get pods": {"kubectl", "prod get"},
		"pytest -k login tests/":   {"pytest", "login"},
	} {
		p, v := commandSig(cmd)
		if p != want[0] || v != want[1] {
			t.Errorf("commandSig(%q) = %q, %q; want %q, %q", cmd, p, v, want[0], want[1])
		}
	}
}

func TestIsNumber(t *testing.T) {
	for w, want := range map[string]bool{
		"30": true, "1.5": true, "10s": true, "2m": true,
		"ssh": false, "s": false, ".": false, "host": false, "10sm": false, "": false,
	} {
		if got := isNumber(w); got != want {
			t.Errorf("isNumber(%q) = %v, want %v", w, got, want)
		}
	}
}

func TestScopeOf(t *testing.T) {
	for _, c := range []struct {
		paths []string
		want  Scope
	}{
		{nil, Scope{}},
		{[]string{"a.go"}, Scope{Ext: ".go"}},
		{[]string{"src/api/client.ts", "src/api/client.test.ts"}, Scope{Dir: "src/api", Ext: ".ts"}},
		{[]string{"a/b/c/d/e/f.py"}, Scope{Dir: "a/b/c", Ext: ".py"}},
		{[]string{"a/b/c/d/f.py"}, Scope{Dir: "a/b/c", Ext: ".py"}},
		{[]string{"src/x.ts", "lib/y.ts"}, Scope{Ext: ".ts"}},
		{[]string{"tests"}, Scope{Dir: "tests"}},
	} {
		if got := scopeOf(c.paths); got != c.want {
			t.Errorf("scopeOf(%q) = %+v, want %+v", c.paths, got, c.want)
		}
	}
}

// TestPathWords: words with a path's shape that name no file are passed over
// (a URL, an address, a redirection's target, a here-document's body), and a
// cd moves the directory the later words are read in.
func TestPathWords(t *testing.T) {
	for _, c := range []struct {
		cmd  string
		want []cmdPath
	}{
		{"curl -s https://api.example.com/v1/users", nil},
		{"npm install @types/node", nil},
		{"ssh deploy@build.example.com uptime", nil},
		{"make test > out/build.log", nil},
		{"make test >out/build.log", nil},
		{"make test 2> out/err.log", nil},
		{"sort < in/data.txt", nil},
		{"python3 - <<'EOF'\nimport os.path\nprint(cfg.value)\nEOF\nls src/a.py", nil},
		{"cat <<< note.txt", nil},
		{"pytest tests/a.py", []cmdPath{{"tests/a.py", "/w"}}},
		{"cd web && npx jest src/a.test.ts", []cmdPath{{"src/a.test.ts", "/w/web"}}},
		{"pushd web && npx jest src/a.test.ts", []cmdPath{{"src/a.test.ts", "/w/web"}}},
		{"cd /w/api; go test ./x/...", []cmdPath{{"./x", "/w/api"}}},
		{"cd -P web/app && ls a/b", []cmdPath{{"a/b", "/w/web/app"}}},
		{"cd ~ && ls src/a.py", nil},
		{"ls a/b; cd $DIR && ls src/a.py", []cmdPath{{"a/b", "/w"}}},
	} {
		if got := pathWords(c.cmd, "/w"); !reflect.DeepEqual(got, c.want) {
			t.Errorf("pathWords(%q) = %v, want %v", c.cmd, got, c.want)
		}
	}
}

// TestCommandPaths: a command word is a path when it is anchored or the
// session names its first directory (or, for a bare file name, the file)
// elsewhere; a relative path is read where the step ran and where a cd
// before it went.
func TestCommandPaths(t *testing.T) {
	type step struct {
		cwd  string
		read string // a read of this path, or
		cmd  string // this command
	}
	for _, c := range []struct {
		steps []step
		want  []string // the paths of the last act
	}{
		{[]step{{cmd: "git push origin feature/login-fix"}}, nil},
		{[]step{{cmd: "git diff origin/main"}}, nil},
		{[]step{{cmd: "java -cp build com.example.Main"}}, nil},
		{[]step{{read: "/w/config.yaml"}, {cmd: "sed -i s/foo/bar/ config.yaml"}}, []string{"config.yaml"}},
		{[]step{{read: "/w/a/config.yaml"}, {cmd: "cat config.yaml"}}, nil},
		{[]step{{read: "/w/tests/a.py"}, {cmd: "pytest tests/b.py"}}, []string{"tests/b.py"}},
		{[]step{{cmd: "pytest ./tests/a.py"}}, []string{"tests/a.py"}},
		{[]step{{cmd: "pytest ./tests/a.py"}, {cmd: "pytest tests/b.py"}}, []string{"tests/b.py"}},
		{[]step{{read: "/w/web/src/a.ts"}, {cmd: "cd web && npx jest src/a.test.ts"}}, []string{"web/src/a.test.ts"}},
		{[]step{{read: "/w/web/src/a.ts"}, {cwd: "/w/web", cmd: "npx jest src/a.test.ts"}}, []string{"web/src/a.test.ts"}},
		{[]step{{cwd: "/w/web", read: "src/a.ts"}}, []string{"web/src/a.ts"}},
		{[]step{{read: "/w/src/a.ts"}, {cmd: "cd /elsewhere && ls src/a.ts"}}, nil},
		{[]step{{cmd: "make test 2>&1 | tee build.log"}}, nil},
		{[]step{{read: "/w"}, {cmd: "ls ./"}}, nil}, // the root itself is no scope
		// Known gap: a file the session names is a path wherever it is
		// written, the output file of a tee included.
		{[]step{{read: "/w/build.log"}, {cmd: "make test 2>&1 | tee build.log"}}, []string{"build.log"}},
	} {
		s := newSession("/w")
		var label []string
		for _, st := range c.steps {
			if st.read != "" {
				s.read(st.read)
				label = append(label, "read "+st.read)
			} else {
				s.exec(st.cmd, "ok", true)
				label = append(label, st.cmd)
			}
			s.steps[len(s.steps)-2].Cwd = st.cwd
		}
		v := view(s.steps, "")
		if got := v.acts[len(v.acts)-1].paths; !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: paths %q, want %q", label, got, c.want)
		}
	}
}

// TestRel: a path is outside the root only when it climbs out of it; a name
// that starts with two dots is inside.
func TestRel(t *testing.T) {
	for _, c := range []struct {
		p, want string
		ok      bool
	}{
		{"/w/..env", "..env", true},
		{"..env", "..env", true},
		{"/w/a/../b", "b", true},
		{"/x/a", "", false},
		{"../a", "../a", false},
		{"..", "..", false},
	} {
		if got, ok := rel("/w", c.p); got != c.want || ok != c.ok {
			t.Errorf("rel(%q) = %q, %v; want %q, %v", c.p, got, ok, c.want, c.ok)
		}
	}
}

// TestFingerprint_StableAcrossWhatVaries: the same failure with other
// numbers, paths, quoted names and ids keys alike; another failure does not;
// the digest is pinned, so a change to the rule shows here and needs a new
// FingerprintVersion.
func TestFingerprint_StableAcrossWhatVaries(t *testing.T) {
	sig := ActSig{Class: trace.ActExec, Program: "tool"}
	fp := func(out string) string {
		f, _ := Fingerprint(sig, &trace.ResultStep{Failed: true, Output: out}, nil)
		return f
	}
	a := fp("ERROR at /src/a/b.py:12: cannot open 'config.yaml' (id deadbeefcafe)")
	b := fp("ERROR at /lib/zz.py:340: cannot open 'other.yml' (id facefeedbead)")
	c := fp("ERROR at /src/a/b.py:12: permission denied for 'config.yaml'")
	if a != b || a == c || a == "" {
		t.Errorf("fingerprints %q %q %q", a, b, c)
	}
	if a != "ef6dac778ea7c5fa" {
		t.Errorf("pinned digest moved: %q; bump FingerprintVersion if the rule changed", a)
	}
}

// TestFingerprint_BaselineAndTies: a line a passing run also prints is never
// picked; among the rest the most fixed words wins, ties to the later line;
// a named tool error is keyed by its name; an output with no candidate line
// has no fingerprint.
func TestFingerprint_BaselineAndTies(t *testing.T) {
	sig := ActSig{Class: trace.ActExec, Program: "tool"}
	b := Baseline{}
	b.AddPassing(sig, "running all the checks now\nall checks passed")
	_, tmpl := Fingerprint(sig, &trace.ResultStep{Failed: true, Output: "running all the checks now\nfirst bad thing\nsecond bad thing"}, b)
	if tmpl != "second bad thing" {
		t.Errorf("template %q", tmpl)
	}
	_, tmpl = Fingerprint(sig, &trace.ResultStep{Failed: true, Output: "running all the checks now\nfirst bad thing"}, nil)
	if tmpl != "running all the checks now" {
		t.Errorf("first-run template %q", tmpl)
	}
	if fp, tmpl := Fingerprint(sig, &trace.ResultStep{Failed: true, Error: trace.ErrorStaleWrite, Output: "anything"}, b); fp == "" || tmpl != "tool error stale-write" {
		t.Errorf("tool error %q %q", fp, tmpl)
	}
	if _, tmpl := Fingerprint(sig, &trace.ResultStep{Failed: true, Output: "FAIL\nbad thing\n42"}, nil); tmpl != "bad thing" {
		t.Errorf("a two-word line is a candidate: template %q", tmpl)
	}
	if fp, _ := Fingerprint(sig, &trace.ResultStep{Failed: true, Output: "FAIL\n42\n"}, nil); fp != "" {
		t.Errorf("fingerprint of no candidate %q", fp)
	}
}

// TestFingerprint_AsTheTerminalShowsIt: escape sequences are dropped, so a
// coloured line keys as the plain one; a line redrawn with carriage returns
// is its last drawing; a line ending in \r\n is kept; past rankCap words a
// longer line ranks no higher, so an error's sentence after a traceback's
// echoed source line is picked.
func TestFingerprint_AsTheTerminalShowsIt(t *testing.T) {
	sig := ActSig{Class: trace.ActExec, Program: "tool"}
	fp := func(out string) (string, string) {
		return Fingerprint(sig, &trace.ResultStep{Failed: true, Output: out}, nil)
	}
	plain, tmpl := fp("Error: Cannot find module 'left-pad'")
	if tmpl != "Error Cannot find module <*>" {
		t.Errorf("plain template %q", tmpl)
	}
	for _, out := range []string{
		"\x1b[31mError:\x1b[39m Cannot find module 'left-pad'",
		"\x1b]0;build 42\x07Error: Cannot find module 'left-pad'",
		"\x1b]0;build 42\x1b\\Error: Cannot find module 'left-pad'",
	} {
		if f, tmpl := fp(out); f != plain {
			t.Errorf("%q: template %q, want the plain line's", out, tmpl)
		}
	}
	for out, want := range map[string]string{
		"error: linker failed with exit code 1\nDownloading deps 10%\rDownloading deps 20%\rDownloading deps 30%\rDownloading deps 40%\rDownloading deps 100%":                                                                                             "error linker failed with exit code <*>",
		"Traceback (most recent call last):\r\nerror: linker failed with exit code 1\r\n":                                                                                                                                                                  "error linker failed with exit code <*>",
		"Traceback (most recent call last):\n  File \"/app/main.py\", line 12, in <module>\n    result = compute_total(orders, taxes, shipping, discounts, coupons, region, currency)\nTypeError: unsupported operand type(s) for +: 'int' and 'NoneType'": "TypeError unsupported operand type(s for <*> and <*>",
		// Known gap: an error's sentence shorter than the cap loses to a
		// longer line before it.
		"Traceback (most recent call last):\n  File \"app.py\", line 3, in <module>\n    result = compute_total(orders, taxes, shipping, discounts)\nTypeError: unsupported operand type": "result compute_total(orders taxes shipping discounts",
		// Known gap: a long notice after the error, at the cap, is picked.
		"FAILED tests/test_a.py::test_x - assert left == right\nnpm notice New major version of npm available! 10.2.4 -> 11.0.0": "npm notice New major version of npm available <*>",
	} {
		if _, tmpl := fp(out); tmpl != want {
			t.Errorf("%q: template %q, want %q", out, tmpl, want)
		}
	}
}

// ecosystemWords are tools and languages this package must never name
// outside its tests: what it matches is read from the session.
var ecosystemWords = []string{"pytest", "jest", "terraform", "npm", "cargo", "go test", "python", "node", "mvn",
	"gradle", "bazel", "make", "rspec", "phpunit", "dotnet", ".py", ".go", ".ts", ".tf", "Claude", "Bash"}

// TestNoEcosystemWords: no string in the package's non-test source holds a
// tool's, a language's or an agent's name.
func TestNoEcosystemWords(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			v, _ := strconv.Unquote(lit.Value)
			for _, w := range ecosystemWords {
				if strings.Contains(strings.ToLower(v), strings.ToLower(w)) {
					t.Errorf("%s:%d names %q in %s", name, fset.Position(lit.Pos()).Line, w, lit.Value)
				}
			}
			return true
		})
	}
	if checked < 4 {
		t.Fatalf("checked %d files", checked)
	}
}

// TestNothingImportsEpisode: no package's non-test code imports this one
// yet, so it reaches no hook (learning PR 2's promise; the miner is the first
// importer, in its own pull request).
func TestNothingImportsEpisode(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if n := d.Name(); n == ".git" || n == "testdata" || n == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.ImportsOnly)
		if err != nil {
			return nil
		}
		for _, im := range f.Imports {
			if path, _ := strconv.Unquote(im.Path.Value); strings.HasSuffix(path, "/internal/episode") {
				rel, _ := filepath.Rel(root, p)
				t.Errorf("%s imports %s", rel, path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
