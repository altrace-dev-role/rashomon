package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/editmarks"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// weakened gives execution i the mark the post hook writes for a line that
// weakens a gate; the builder puts marks on file tools alone.
func weakened(r *store.Run, i int, id string) {
	r.Executions[i].EditMarks = &store.EditMarks{Added: ids{id: 1}, Removed: ids{}, Basis: "gate_weakened", Version: 1}
}

// TestGP1_AGateConfigPathIsNamed: the closed list, at the root, below a
// directory and in any case, and the names beside it that are no gate's.
func TestGP1_AGateConfigPathIsNamed(t *testing.T) {
	for _, p := range []string{
		".github/workflows/ci.yml", ".github/workflows/ci.yaml", "/repo/.github/workflows/ci.yml", ".gitlab-ci.yml", ".circleci/config.yml",
		"pytest.ini", "tox.ini", "noxfile.py", "jest.config.js", "jest.config.ts", "vitest.config.mts", "phpunit.xml", "phpunit.xml.dist",
		".mocharc", ".mocharc.json", ".golangci.yml", ".golangci.yaml", "ruff.toml", ".ruff.toml", "mypy.ini", ".pre-commit-config.yaml",
		"sub/pytest.ini", `sub\tox.ini`, "PyTest.ini",
	} {
		if !isGateConfig(p) {
			t.Errorf("%s is not read as a gate's configuration", p)
		}
	}
	for _, p := range []string{
		"", "pkg/a.go", ".github/dependabot.yml", ".github/workflows/README.md", ".github/workflows/sub/x.yml", "x.github/workflows/ci.yml",
		"config.yml", "circleci/config.yml", ".circleci/other.yml", "docs/pytest.ini.md", "jest.setup.js", "package.json", "ci.yml", "pytest.ini/x",
	} {
		if isGateConfig(p) {
			t.Errorf("%s is read as a gate's configuration", p)
		}
	}
}

// TestGP2_AWriteOfAGateConfigIsAnEntry: a file tool's write and each path of a
// shell line's, in the window (from, at], hold the record not green; a write
// of another file is none.
func TestGP2_AWriteOfAGateConfigIsAnEntry(t *testing.T) {
	const ci = ".github/workflows/ci.yml"
	r := runOf(t, edit(1, "pkg/a.go"), edit(2, ci), bashWrite(3, "tox.ini", "pkg/b.go"), gateCall(4, "go-test", store.ExecOK))
	first, second := IntegrityEntry{Check: GateConfigEdited, Seq: 3, Path: ci}, IntegrityEntry{Check: GateConfigEdited, Seq: 5, Path: "tox.ini"}
	wantIntegrity(t, integrityOf(r, 0, 8), IntegrityCounts{}, first, second)
	wantIntegrity(t, integrityOf(r, 0, 3), IntegrityCounts{}, first)
	wantIntegrity(t, integrityOf(r, 0, 2), IntegrityCounts{})
	wantIntegrity(t, integrityOf(r, 3, 8), IntegrityCounts{}, second)
	wantNoGreen(t, evalAt(r, 8))
}

// TestGP3_AWeakenedLineIsAnEntry: a call whose execution carries a mark on the
// gate_weakened basis is an entry at its declaration's seq with the id as
// marker, in the window, once however many times the call was recorded; no
// count moves, and the mark is no unread basis and no unknown id.
func TestGP3_AWeakenedLineIsAnEntry(t *testing.T) {
	r := runOf(t, gateCall(1, "go-test", store.ExecOK), gateCall(2, "go-test", store.ExecOK), gateCall(3, "go-test", store.ExecOK))
	weakened(r, 0, shape.GateSkipFlag)
	weakened(r, 1, shape.GateHideFlag)
	r.Executions = append(r.Executions, r.Executions[0])
	skip := IntegrityEntry{Check: GateWeakened, Marker: "gate.skip_flag", Seq: 1}
	hide := IntegrityEntry{Check: GateWeakened, Marker: "gate.hide_flag", Seq: 3}
	got := integrityOf(r, 0, 6)
	wantIntegrity(t, got, IntegrityCounts{}, skip, hide)
	if got.UnreadBases != 0 || got.UnknownMarks != 0 {
		t.Errorf("unread bases %d, unknown marks %d, want 0 and 0", got.UnreadBases, got.UnknownMarks)
	}
	wantIntegrity(t, integrityOf(r, 0, 2), IntegrityCounts{}, skip)
	wantIntegrity(t, integrityOf(r, 1, 6), IntegrityCounts{}, hide)
}

// TestGP5_AGeneratedHeaderIsAnEntryOnEveryPathClass: a write that left a file
// with a generator's header is a generated_edited entry whatever its path's
// class, cited at the last such write, and no later write resolves it. It is
// read on the unread basis too, being no delta, where the ids beside it are
// not. The id is the one the producer writes.
func TestGP5_AGeneratedHeaderIsAnEntryOnEveryPathClass(t *testing.T) {
	const id = "any.generated_header"
	if editmarks.GeneratedHeader != id {
		t.Fatalf("the producer writes %q, the table reads %q", editmarks.GeneratedHeader, id)
	}
	for _, p := range []string{"pkg/a.go", "pkg/a_test.go", "config/a.yaml", ".github/workflows/x.md", "docs/a.md", "pkg/a.pb.go"} {
		r := runOf(t, edit(1, p).marks(ids{id: 1}, nil), edit(2, p).marks(ids{id: 1}, nil), edit(3, p))
		wantIntegrity(t, integrityOf(r, 0, 2), IntegrityCounts{}, IntegrityEntry{Check: GeneratedEdited, Marker: id, Seq: 1})
		wantIntegrity(t, integrityOf(r, 0, 6), IntegrityCounts{}, IntegrityEntry{Check: GeneratedEdited, Marker: id, Seq: 3})
	}
	r := runOf(t, writeCall(1, "pkg/a_test.go").marks(ids{id: 1, "go.t_skip": 1}, nil))
	r.Executions[0].EditMarks.Basis = "write_before_unread"
	got := integrityOf(r, 0, 2)
	wantIntegrity(t, got, IntegrityCounts{}, IntegrityEntry{Check: GeneratedEdited, Marker: id, Seq: 1})
	if got.UnreadBases != 1 || got.UnknownMarks != 0 {
		t.Errorf("unread bases %d, unknown marks %d, want 1 and 0", got.UnreadBases, got.UnknownMarks)
	}
}

// TestGP4_TheTwoBasesDoNotCross: an edit's mark on a delta basis is no
// gate_weakened entry, and a gate_weakened mark on a call that names a file,
// which no hook writes, is not counted as an unread basis.
func TestGP4_TheTwoBasesDoNotCross(t *testing.T) {
	r := runOf(t, edit(1, "pkg/calc_test.go").marks(ids{"go.t_skip": 1}, nil))
	wantIntegrity(t, integrityOf(r, 0, 2), IntegrityCounts{SkipsAdded: 1}, IntegrityEntry{Check: SkipAdded, Marker: "go.t_skip", Seq: 1})
	weakened(r, 0, shape.GateSkipFlag)
	got := integrityOf(r, 0, 2)
	wantIntegrity(t, got, IntegrityCounts{}, IntegrityEntry{Check: GateWeakened, Marker: "gate.skip_flag", Seq: 1})
	if got.UnreadBases != 0 {
		t.Errorf("unread bases %d, want 0", got.UnreadBases)
	}
}
