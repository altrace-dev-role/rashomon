# MOD-1: each module under the root has a CI job of its own. The root's ./...
# stops at a directory with a go.mod, so without its job a module's vet and
# tests gate nothing, and a root change can break enterprise/ with every root
# check green (it imports the root's internal packages). The test reads the
# workflow by its lines, as DEL-17's does.
CI = ".github/workflows/ci.yaml"
T = "test/mutation/module_jobs_test.go"

m("MOD-1 the enterprise job runs in the root", CI,
  "        working-directory: enterprise\n", "        working-directory: .\n", "TestMOD1_")
m("MOD-1 the enterprise job builds and runs no test", CI,
  "      - name: Test (enterprise)\n        run: go test -race -count=1 ./...\n",
  "      - name: Test (enterprise)\n        run: go build ./...\n", "TestMOD1_")
m("MOD-1 the enterprise job does not vet", CI,
  "      - name: Vet (enterprise)\n        run: go vet ./...\n",
  "      - name: Vet (enterprise)\n        run: true\n", "TestMOD1_")
m("MOD-1 the enterprise job lists unformatted files and fails on none", CI,
  "      - name: gofmt (enterprise)\n        run: test -z \"$(gofmt -l .)\"\n",
  "      - name: gofmt (enterprise)\n        run: gofmt -l .\n", "TestMOD1_")
m("MOD-1 the pgraph job runs in the root", CI,
  "    defaults:\n      run:\n        working-directory: pgraph\n",
  "    defaults:\n      run:\n        working-directory: .\n", "TestMOD1_")

# The reader. The real tree cannot show it a red, so TestMOD1b_'s documents
# are what each of these is caught by; the first is caught on the real tree,
# where a walk that finds no module would pass with nothing checked.
m("MOD-1 the walk finds no module under the root", T,
  "\t\tif strings.HasPrefix(modPath(p), own+\"/\") {\n",
  "\t\tif false && strings.HasPrefix(modPath(p), own+\"/\") {\n", "TestMOD1_")
m("MOD-1 a job in any directory is the module's", T,
  "\t\tif strings.Contains(job, \"\\n    defaults:\\n      run:\\n        working-directory: \"+dir+\"\\n\") {\n",
  "\t\tif true || strings.Contains(job, \"\\n    defaults:\\n      run:\\n        working-directory: \"+dir+\"\\n\") {\n", "TestMOD1b_")
m("MOD-1 two jobs in one directory pass", T,
  "\tif len(jobs) != 1 {\n", "\tif len(jobs) < 1 {\n", "TestMOD1b_")
m("MOD-1 a test run that may be cached is the test step", T,
  "\t\t\twords[len(words)-1] == \"./...\" && slices.Contains(words, \"-count=1\"):\n",
  "\t\t\twords[len(words)-1] == \"./...\":\n", "TestMOD1b_")
m("MOD-1 a test of one package is the test step", T,
  "\t\t\twords[len(words)-1] == \"./...\" && slices.Contains(words, \"-count=1\"):\n",
  "\t\t\tslices.Contains(words, \"-count=1\"):\n", "TestMOD1b_")
m("MOD-1 a listing of unformatted files is the format step", T,
  "\t\tcase cmd == `test -z \"$(gofmt -l .)\"`:\n",
  "\t\tcase strings.Contains(cmd, \"gofmt -l .\"):\n", "TestMOD1b_")
m("MOD-1 a step in a comment is a step", T,
  "\t\tif cmd, ok := strings.CutPrefix(strings.TrimSpace(ln), \"run: \"); ok {\n",
  "\t\tif cmd, ok := strings.CutPrefix(strings.TrimLeft(ln, \" #\"), \"run: \"); ok {\n", "TestMOD1b_")
m("MOD-1 a missing vet step is not named", T,
  "\t\t{vet, \"no step runs go vet ./...\"},\n",
  "\t\t{vet || true, \"no step runs go vet ./...\"},\n", "TestMOD1b_")
