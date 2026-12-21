package pylite

import "github.com/altrace-dev-role/rashomon/internal/graph/lang"

// testFiles is the names of the files a default pytest run collects tests
// from (its python_files, test_*.py and *_test.py) and conftest.py, which it
// reads first in each directory it enters.
var testFiles = []string{"conftest.py", "test_*.py", "*_test.py"}

// testArgv is the command the test gate reads from those names: pytest run
// as the interpreter's module, so the pytest of the environment the session
// runs in is the one that runs.
var testArgv = []string{"python3", "-m", "pytest"}

// TestNames is the test gate's rule from the names of a project's files
// (lang.TestNamer, card PYGATE1): a project is one Manifests names at the
// root, or a bare root (Bare, row 4), its test files are testFiles, a
// directory a default pytest run does not enter is one pytestSkips names or
// one holding an environment's marker (unwalkedMarkers), and the command is
// testArgv.
func (r Resolver) TestNames() lang.TestNames {
	return lang.TestNames{Manifests: r.Manifests(), Bare: true, Files: testFiles, Skips: pytestSkips, Markers: unwalkedMarkers, Argv: testArgv}
}
