package gateinfer

import (
	"fmt"
	"strings"
	"testing"
)

const (
	ciFile  = ".github/workflows/ci.yml"
	ciSteps = "jobs:\n  t:\n    steps:\n"
	// cargoToml is the decoy every row here falls to: a row whose CI names no
	// command reads `cargo test` from it, which no CI line in this file runs.
	cargoToml = "[package]\nname = \"a\"\n"
)

// ciRow is one workflow, the command Infer names from it, the directory it
// runs in, and whether the workflow named it (else the decoy manifest did).
type ciRow struct {
	name, yml, argv, dir string
	ci                   bool
}

func checkCI(t *testing.T, rows []ciRow) {
	t.Helper()
	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Infer(project(t, map[string]string{ciFile: tc.yml, "Cargo.toml": cargoToml}))
			from := "Cargo.toml"
			if tc.ci {
				from = ciFile
			}
			if !ok || strings.Join(got.Argv, " ") != tc.argv || got.Dir != tc.dir || got.From != from {
				t.Errorf("Infer = %q in %q from %q (ok %v), want %q in %q from %q", got.Argv, got.Dir, got.From, ok, tc.argv, tc.dir, from)
			}
		})
	}
}

// TestW8_ABlockLineThatGoesOnIsOneCommand: a block line that ends in a
// backslash and the line after it are one command, with every word of both,
// and a test command's words after `echo \` are echo's arguments. Each line
// was read as a command of its own: `go test` without its flags, and a test
// run the step never made. Break: read each line of a block as it comes.
func TestW8_ABlockLineThatGoesOnIsOneCommand(t *testing.T) {
	block := ciSteps + "      - run: |\n"
	checkCI(t, []ciRow{
		{"a command over two lines", block + "          go test \\\n            -race ./...\n", "go test -race ./...", "", true},
		{"over three", block + "          go test \\\n            -race \\\n            -count=1 ./...\n", "go test -race -count=1 ./...", "", true},
		{"a word over two lines", block + "          go test -ra\\\n          ce ./...\n", "go test -race ./...", "", true},
		{"another command's arguments", block + "          echo \\\n            go test ./...\n", "cargo test", "", false},
		{"an escaped backslash ends the line", block + "          echo a\\\\\n          go test ./...\n", "go test ./...", "", true},
		{"the last line of the file goes on", block + "          go test ./... \\", "go test ./...", "", true},
		{"a blank line ends it", block + "          echo \\\n\n          go test ./...\n", "go test ./...", "", true},
		{"a command longer than a line may be", block + "          go test \\\n" + strings.Repeat("            "+strings.Repeat("x", 1000)+" \\\n", MaxLine/1000+1) + "            ./...\n",
			"cargo test", "", false},
	})
}

// TestW8_AHereDocumentsBodyIsNoCommand: the lines of a here-document are text
// a command reads, to the line that is its delimiter, and the commands after
// it are still read. Break: read a body's line as a command of the step.
func TestW8_AHereDocumentsBodyIsNoCommand(t *testing.T) {
	block := ciSteps + "      - run: |\n"
	checkCI(t, []ciRow{
		{"a body alone", block + "          cat <<EOF > run.sh\n          go test ./...\n          EOF\n", "cargo test", "", false},
		{"a command after the body", block + "          cat <<EOF > run.sh\n          go test ./...\n          EOF\n          pytest -q\n", "pytest -q", "", true},
		{"a quoted delimiter", block + "          cat <<'END' > run.sh\n          go test ./...\n          END\n          pytest -q\n", "pytest -q", "", true},
		{"a tab-stripped body", block + "          cat <<-EOF\n          go test ./...\n          EOF\n          pytest -q\n", "pytest -q", "", true},
		{"two bodies", block + "          cat <<A <<B\n          go test ./...\n          A\n          go test ./...\n          B\n          pytest -q\n", "pytest -q", "", true},
		{"a body that never ends", block + "          cat <<EOF\n          go test ./...\n", "cargo test", "", false},
		{"no delimiter", block + "          cat <<\n          go test ./...\n", "cargo test", "", false},
		{"the body ends with its block", block + "          cat <<EOF\n          x\n      - run: pytest -q\n", "pytest -q", "", true},
		{"a here-string has no body", block + "          cat <<< hello\n          pytest -q\n", "pytest -q", "", true},
		{"a quoted << opens none", block + "          echo 'a << b'\n          pytest -q\n", "pytest -q", "", true},
	})
}

// TestW8_AFoldedScalarIsOneLine: the lines of a folded scalar (`>`, `>-`) are
// one command line, joined by a space, to the next blank line, so a test
// command's words on a line after `echo` are echo's. A literal block's lines
// are each a command, as before. Break: read a folded scalar line by line.
func TestW8_AFoldedScalarIsOneLine(t *testing.T) {
	checkCI(t, []ciRow{
		{"a command over two lines", ciSteps + "      - run: >\n          go test\n          -race ./...\n", "go test -race ./...", "", true},
		{"stripped", ciSteps + "      - run: >-\n          go test\n          -race ./...\n", "go test -race ./...", "", true},
		{"another command's arguments", ciSteps + "      - run: >\n          echo\n          go test ./...\n", "cargo test", "", false},
		{"a blank line starts another", ciSteps + "      - run: >\n          echo\n          hello\n\n          go test ./...\n", "go test ./...", "", true},
		{"a deeper line stands alone", ciSteps + "      - run: >\n          echo\n            go test ./...\n", "go test ./...", "", true},
		{"a comment mark ends the folded line", ciSteps + "      - run: >\n          go test\n          # -race\n          ./...\n", "go test", "", true},
		{"control: a literal block's lines", ciSteps + "      - run: |\n          echo\n          go test ./...\n", "go test ./...", "", true},
		{"a script item that opens a block", "test:\n  script:\n    - |\n      echo \\\n        go test ./...\n", "cargo test", "", false},
	})
}

// TestW8_OnlyAScalarsQuotesAreYAMLs: a pair of quotes around a run key's
// value or a script item is YAML's, and comes off. Around a block's line it
// is the shell's, and makes the line one word, which is no test command.
// Break: take the quotes off every line read.
func TestW8_OnlyAScalarsQuotesAreYAMLs(t *testing.T) {
	checkCI(t, []ciRow{
		{"a quoted scalar", ciSteps + "      - run: \"go test ./...\"\n", "go test ./...", "", true},
		{"a single-quoted scalar", ciSteps + "      - run: 'go test ./...'\n", "go test ./...", "", true},
		{"a quoted block line", ciSteps + "      - run: |\n          'go test ./...'\n", "cargo test", "", false},
		{"a double-quoted block line", ciSteps + "      - run: |\n          \"go test ./...\"\n", "cargo test", "", false},
	})
}

// TestW8_AStepsWorkingDirectoryIsWhereItRuns: a step's working-directory is
// the directory its commands run in, before the key or after it, and a `cd`
// is read from there. One the file does not give (a matrix's ${{ }}), or out
// of the checkout, makes the step's commands unknown, and a default for every
// step, which stands in no step, makes the file unknown: none is read as the
// root. Break: read no working-directory key.
func TestW8_AStepsWorkingDirectoryIsWhereItRuns(t *testing.T) {
	checkCI(t, []ciRow{
		{"after the run", ciSteps + "      - name: Test\n        run: go test ./...\n        working-directory: backend\n", "go test ./...", "backend", true},
		{"before the run", ciSteps + "      - working-directory: ./backend\n        run: go test ./...\n", "go test ./...", "backend", true},
		{"with a cd", ciSteps + "      - run: cd api && go test ./...\n        working-directory: backend\n", "go test ./...", "backend/api", true},
		{"a block", ciSteps + "      - working-directory: backend\n        run: |\n          go vet ./...\n          go test ./...\n", "go test ./...", "backend", true},
		{"quoted, with a comment", ciSteps + "      - run: go test ./...\n        working-directory: \"backend\" # the api\n", "go test ./...", "backend", true},
		{"the root", ciSteps + "      - run: go test ./...\n        working-directory: .\n", "go test ./...", "", true},
		{"another step's", ciSteps + "      - run: npm ci\n        working-directory: web\n      - run: go test ./...\n", "go test ./...", "", true},
		{"past a nested list", ciSteps + "      - working-directory: backend\n        env:\n          A:\n            - b\n        run: go test ./...\n", "go test ./...", "backend", true},
		{"an action's input of the name", ciSteps + "      - uses: some/lint@v1\n        with:\n          working-directory: web\n      - run: go test ./...\n", "go test ./...", "", true},
		{"a matrix's", ciSteps + "      - run: go test ./...\n        working-directory: ${{ matrix.dir }}\n", "cargo test", "", false},
		{"out of the checkout", ciSteps + "      - working-directory: ../other\n        run: go test ./...\n", "cargo test", "", false},
		{"absolute", ciSteps + "      - run: go test ./...\n        working-directory: /srv/app\n", "cargo test", "", false},
		{"the step after an unknown one", ciSteps + "      - run: go test ./...\n        working-directory: ${{ matrix.dir }}\n      - run: pytest -q\n", "pytest -q", "", true},
		{"a job's default", "jobs:\n  t:\n    defaults:\n      run:\n        working-directory: backend\n    steps:\n      - run: go test ./...\n", "cargo test", "", false},
		{"a default after the steps", ciSteps + "      - run: go test ./...\ndefaults:\n  run:\n    working-directory: backend\n", "cargo test", "", false},
	})
}

// TestW8_ACIStepThatRunsNoTestNamesNoGate: a line a runner's list reads as no
// test run (shape.RefusesRun: collecting, listing, a version) is no test
// command, and the command after it still is. Break: match the command table
// by its leading words alone.
func TestW8_ACIStepThatRunsNoTestNamesNoGate(t *testing.T) {
	for _, tc := range []struct {
		line string
		argv string // "" for unknown
	}{
		{"pytest --collect-only", ""},
		{"python -m pytest --co -q", ""},
		{"go test -list . ./...", ""},
		{"go test -c ./pkg", ""},
		{"cargo test --no-run", ""},
		{"npm test -- --listTests", ""},
		{"ctest -N", ""},
		{"dotnet test --list-tests", ""},
		{"./mvnw test -version", ""},
		{"vendor/bin/pest --init", ""},
		{"jest --watch", ""},
		{"pytest --collect-only && pytest -q", "pytest -q"},
		{"go test -list . ./...; go test ./...", "go test ./..."},
		// Controls: a flag spelled like the start of one, and a row shape has none for.
		{"go test -count=1 ./...", "go test -count=1 ./..."},
		{"pytest -v", "pytest -v"},
		{"flutter test --help", "flutter test --help"},
	} {
		got, ok := command(tc.line)
		if ok != (tc.argv != "") || strings.Join(got.argv, " ") != tc.argv {
			t.Errorf("%q names %q (ok %v), want %q", tc.line, got.argv, ok, tc.argv)
		}
	}
}

// TestW8_ADirectoryChangeTheLineDoesNotGiveIsUnknown: only `cd DIR` and `cd
// -- DIR`, and pushd the same, say where the commands after them run. Home
// (`cd`, `cd ~`, `cd ~/x`), the directory before (`cd -`), an option and a
// popd are not on the line, and a test command after one is unknown: each was
// read as a directory in the checkout, or passed over as no cd at all. Break:
// read any second word of a cd as a directory.
func TestW8_ADirectoryChangeTheLineDoesNotGiveIsUnknown(t *testing.T) {
	for _, tc := range []struct {
		line string
		ok   bool
		dir  string
	}{
		{"cd sub && go test ./...", true, "sub"},
		{"cd -- sub && go test ./...", true, "sub"},
		{"cd -- -sub && go test ./...", true, "-sub"},
		{"pushd sub && go test ./...", true, "sub"},
		{"cd a && pushd b && go test ./...", true, "a/b"},
		{"cd ~ && go test ./...", false, ""},
		{"cd ~/src && go test ./...", false, ""},
		{"cd - && go test ./...", false, ""},
		{"cd && go test ./...", false, ""},
		{"cd -P sub && go test ./...", false, ""},
		{"cd a b && go test ./...", false, ""},
		{"cd '' && go test ./...", false, ""},
		{"pushd +1 && go test ./...", false, ""},
		{"pushd && go test ./...", false, ""},
		{"pushd sub && popd && go test ./...", false, ""},
		{"cd -- .. && go test ./...", false, ""},
	} {
		got, ok := command(tc.line)
		if ok != tc.ok || got.dir != tc.dir {
			t.Errorf("%q: dir %q, ok %v; want %q, %v", tc.line, got.dir, ok, tc.dir, tc.ok)
		}
	}
}

// TestW8_ALineTheBoundCutIsNotRead: in a file longer than MaxRead the bytes
// after the last newline within the bound are the start of a line, and a
// command read from them is one the file does not run: `cargo test --all`
// torn from a line that pipes it. Control: the same file with the line whole
// inside the bound reads it. Break: feed the scanner's last token whatever
// the bound left of its line.
func TestW8_ALineTheBoundCutIsNotRead(t *testing.T) {
	const head, tail = "      - run: cargo test --all", " | tee log\n"
	pad := padLines
	torn := ciSteps + pad(MaxRead+1-len(ciSteps)-len(head)) + head + tail
	if cut := torn[:MaxRead+1]; !strings.HasSuffix(cut, head) {
		t.Fatalf("the bound cuts the file at %q, want it at the end of %q", cut[len(cut)-40:], head)
	}
	if got, ok := Infer(project(t, map[string]string{ciFile: torn, "go.mod": goMod})); !ok || got.From != "go.mod" {
		t.Errorf("a line the bound cut: Infer = %+v, %v; want go.mod's command", got, ok)
	}
	whole := ciSteps + pad(MaxRead-len(ciSteps)-len(head)-1) + head + "\n" + "      - run: go vet ./...\n"
	if got, ok := Infer(project(t, map[string]string{ciFile: whole, "go.mod": goMod})); !ok || got.From != ciFile || strings.Join(got.Argv, " ") != "cargo test --all" {
		t.Errorf("control, the line whole inside the bound: Infer = %+v, %v; want the workflow's cargo test --all", got, ok)
	}
	// A file that ends at the bound with no newline is whole.
	exact := ciSteps + pad(MaxRead-len(ciSteps)-len(head)) + head
	if got, ok := Infer(project(t, map[string]string{ciFile: exact, "go.mod": goMod})); len(exact) != MaxRead || !ok || got.From != ciFile {
		t.Errorf("a file of %d bytes that ends at the bound: Infer = %+v, %v; want the workflow's command", len(exact), got, ok)
	}
}

// padLines is n bytes of comment lines, each well under MaxLine.
func padLines(n int) string {
	var b strings.Builder
	for n > 0 {
		k := min(n, 1000)
		if n-k == 1 {
			k-- // leave room for a last line of two bytes
		}
		b.WriteString("#" + strings.Repeat("x", k-2) + "\n")
		n -= k
	}
	return b.String()
}

// TestW8_ACommandTheBoundCutIsNotRead: a command that goes on over lines, by
// a backslash or in a folded scalar, whose next line lies past MaxRead is the
// start of a command and not the command: `cargo test` gathered before a
// `--no-run` the bound cut off is a test run the file does not make. The
// bound may fall inside the next line or right after the newline before it.
// Control: the same step whole inside the bound reads its command. Break:
// flush what was gathered when the file's read ends at the bound.
func TestW8_ACommandTheBoundCutIsNotRead(t *testing.T) {
	const rest = "            --no-run\n"
	for _, tc := range []struct{ name, head string }{
		{"a backslash, the bound inside the next line", "      - run: |\n          cargo test \\\n            --no"},
		{"a backslash, the bound after its newline", "      - run: |\n          cargo test \\\n"},
		{"a folded scalar, the bound inside the next line", "      - run: >\n          cargo test\n          --no"},
		{"a folded scalar, the bound after its newline", "      - run: >\n          cargo test\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			torn := ciSteps + padLines(MaxRead+1-len(ciSteps)-len(tc.head)) + tc.head + rest
			if cut := torn[:MaxRead+1]; !strings.HasSuffix(cut, tc.head) {
				t.Fatalf("the bound cuts the file at %q, want it at the end of %q", cut[len(cut)-40:], tc.head)
			}
			if got, ok := Infer(project(t, map[string]string{ciFile: torn, "go.mod": goMod})); !ok || got.From != "go.mod" {
				t.Errorf("a command the bound cut: Infer = %+v, %v; want go.mod's command", got, ok)
			}
		})
	}
	whole := ciSteps + "      - run: |\n          cargo test \\\n            --all\n" + padLines(MaxRead)
	if got, ok := Infer(project(t, map[string]string{ciFile: whole, "go.mod": goMod})); !ok || got.From != ciFile || strings.Join(got.Argv, " ") != "cargo test --all" {
		t.Errorf("control, the command whole inside the bound of a longer file: Infer = %+v, %v; want the workflow's cargo test --all", got, ok)
	}
}

// TestW8_ASiblingKeyEndsADashLedRunBlock: the block a `- run: |` or `- run: >`
// opens ends at the first line indented no further than the run key, which
// stands past its dash, so the step's next key is a key and no line of the
// script. Read from the dash's column, `env:` and its values were folded
// into the command as its words, and a `working-directory:` after the block
// was a line of the script that set no directory. Control: the same steps
// with the key before the run. Break: end a run key's block by the indent of
// its line.
func TestW8_ASiblingKeyEndsADashLedRunBlock(t *testing.T) {
	checkCI(t, []ciRow{
		{"folded, then env", ciSteps + "      - run: >\n          go test\n          ./...\n        env:\n          CI: true\n", "go test ./...", "", true},
		{"folded and stripped, then env", ciSteps + "      - run: >-\n          go test\n          ./...\n        env:\n          CI: true\n", "go test ./...", "", true},
		{"literal, then working-directory", ciSteps + "      - run: |\n          go test ./...\n        working-directory: backend\n", "go test ./...", "backend", true},
		{"literal, then a directory out of the checkout", ciSteps + "      - run: |\n          go test ./...\n        working-directory: ../other\n", "cargo test", "", false},
		{"a wide dash", ciSteps + "      -   run: |\n            go test ./...\n          working-directory: backend\n", "go test ./...", "backend", true},
		{"control: the key before the run", ciSteps + "      - working-directory: backend\n        run: |\n          go test ./...\n", "go test ./...", "backend", true},
		{"control: a script item's block", "test:\n  script:\n    - |\n      go test ./...\n", "go test ./...", "", true},
	})
}

// TestW8_DirectoriesAreListedWithinTheirBound: the workflows and the root are
// listed through the bounded reader. Only the first MaxWorkflows workflows in
// name order are read, so a directory of them costs a bounded read, and a
// directory of more than MaxWalk entries is not listed: what it holds is
// unknown, and the manifest names the command. Break: list either with
// os.ReadDir, or read every workflow.
func TestW8_DirectoriesAreListedWithinTheirBound(t *testing.T) {
	const test = "steps:\n  - run: go test -race ./...\n"
	many := func(n int, last string) map[string]string {
		files := map[string]string{"Cargo.toml": cargoToml}
		for i := range n {
			files[fmt.Sprintf(".github/workflows/a%04d.yml", i)] = "on: push\n"
		}
		files[".github/workflows/"+last] = test
		return files
	}
	for _, tc := range []struct {
		name  string
		files map[string]string
		from  string
	}{
		{"the last workflow read", many(MaxWorkflows-1, "z.yml"), ".github/workflows/z.yml"},
		{"a workflow past the count", many(MaxWorkflows, "z.yml"), "Cargo.toml"},
		{"a file that is no workflow is not counted", func() map[string]string {
			files := many(MaxWorkflows-1, "z.yml")
			files[".github/workflows/README.md"] = "x\n"
			return files
		}(), ".github/workflows/z.yml"},
		{"more entries than a walk lists", many(MaxWalk, "a0000.yaml"), "Cargo.toml"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, ok := Infer(project(t, tc.files)); !ok || got.From != tc.from {
				t.Errorf("Infer = %+v, %v; want the command from %s", got, ok, tc.from)
			}
		})
	}
	// The root: a project file among more entries than a walk lists is not found.
	root := map[string]string{"App.csproj": "<Project/>\n"}
	if got, ok := Infer(project(t, root)); !ok || got.From != "App.csproj" {
		t.Fatalf("control: Infer = %+v, %v; want dotnet test from App.csproj", got, ok)
	}
	for i := range MaxWalk {
		root[fmt.Sprintf("f%04d.txt", i)] = ""
	}
	if got, ok := Infer(project(t, root)); ok {
		t.Errorf("a root of %d entries: Infer = %+v, want none", len(root), got)
	}
}

// TestW8_MixProjectsNameMixTest: a Mix project's manifest names `mix test`, a
// convention as go.mod's is, and a CI step that runs it names it word for
// word. Break: drop mix test from the command table, or the manifest's row.
func TestW8_MixProjectsNameMixTest(t *testing.T) {
	got, ok := Infer(project(t, map[string]string{"mix.exs": "defmodule A.MixProject do\nend\n"}))
	if !ok || strings.Join(got.Argv, " ") != "mix test" || got.From != "mix.exs" || got.Declared {
		t.Errorf("Infer = %+v, %v; want mix test from mix.exs, a convention", got, ok)
	}
	got, ok = Infer(project(t, map[string]string{ciFile: ciSteps + "      - run: mix test --cover\n", "mix.exs": "x\n"}))
	if !ok || strings.Join(got.Argv, " ") != "mix test --cover" || got.From != ciFile || !got.Declared {
		t.Errorf("Infer = %+v, %v; want mix test --cover from the workflow, declared", got, ok)
	}
}
