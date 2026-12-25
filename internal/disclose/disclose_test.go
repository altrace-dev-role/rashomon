package disclose

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/recap"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

func jsonTags(t reflect.Type) []string {
	var out []string
	for i := 0; i < t.NumField(); i++ {
		out = append(out, strings.Split(t.Field(i).Tag.Get("json"), ",")[0])
	}
	return out
}

// The inventory's keys, a literal copy of 7.2.2.
func TestInventoryCarriesTheSpecsKeys(t *testing.T) {
	cases := map[reflect.Type][]string{
		reflect.TypeOf(Inventory{}):     {"version", "scope_version", "entries", "files", "settings_writes", "outputs", "never_emit", "never_write", "switches", "env_vars", "screen_paragraphs", "units"},
		reflect.TypeOf(HookEntry{}):     {"event", "matcher", "subcommand", "timeout_s", "why", "prints", "owner"},
		reflect.TypeOf(OutputRule{}):    {"event", "field", "audience", "mirror_verified", "mirror_source", "template_ids"},
		reflect.TypeOf(FileRule{}):      {"base", "pattern", "mode", "purpose", "holds", "never_holds", "removed_by", "owner"},
		reflect.TypeOf(SettingsWrite{}): {"file", "json_ptr", "writer"},
		reflect.TypeOf(Forbidden{}):     {"event", "field", "why", "except"},
		reflect.TypeOf(Switch{}):        {"name", "default", "command", "stored", "ratchet"},
		reflect.TypeOf(EnvVar{}):        {"name", "effect", "test_only"},
		reflect.TypeOf(Paragraph{}):     {"owner", "text", "cite"},
		reflect.TypeOf(UnitParagraph{}): {"owner", "unit", "text", "cite"},
	}
	for typ, want := range cases {
		if got := jsonTags(typ); !reflect.DeepEqual(got, want) {
			t.Errorf("%s keys = %v, want %v", typ.Name(), got, want)
		}
	}
}

func TestTRU8b_ScopeVersionIsPinned(t *testing.T) {
	if ScopeVersion != 21 {
		t.Errorf("ScopeVersion = %d; a bump re-asks consent and must be deliberate", ScopeVersion)
	}
	inv, err := Default()
	if err != nil {
		t.Errorf("Default() = %v; the file list is filled, so this build is no longer a stub", err)
	}
	if inv.ScopeVersion != ScopeVersion {
		t.Errorf("Default().ScopeVersion = %d, want %d", inv.ScopeVersion, ScopeVersion)
	}
}

// A caller that ignores the error must not see a scope version attached to
// an inventory missing either half: that reads as consent recorded for a
// build whose files, or whose screen, nobody was shown. The stub kept to
// this by returning the zero Inventory; the filled one carries its scope
// version beside its files and its paragraphs. Each half is checked on its
// own: "nothing else in it" stopped meaning "no files" once the paragraphs
// joined the inventory, and a check on the whole value passed with the files
// gone.
func TestDefaultNeverPairsAScopeVersionWithAnEmptyInventory(t *testing.T) {
	inv, _ := Default()
	if inv.ScopeVersion == 0 {
		return
	}
	if len(inv.Files) == 0 {
		t.Errorf("Default() carries scope version %d and no files", inv.ScopeVersion)
	}
	if len(inv.Paragraphs) == 0 {
		t.Errorf("Default() carries scope version %d and no screen paragraphs", inv.ScopeVersion)
	}
}

// TestTRU23_EveryWrittenPathIsInTheInventory drives the real store package,
// and the two sibling packages that write under the same store root --
// recap and baseline -- through every write each has: Open's two root
// files, a declaration, a spilled execution, a coverage record, a probe
// mark, a gap, a host-scoped forget, a machine pause, a confirmed work tree
// (and its replacement file), a recap claim and
// failure, and a baseline update. It checks every resulting path on disk
// against Default().Files. A path any of the three writes that is not
// covered here is the regression this test exists to catch: a FileRule list
// that someone forgot to extend when a new file was added.
//
// recap and baseline are driven here, not inside internal/store's own
// tests, because what this test checks is cross-package: the FileRule list
// this package renders has to cover every path ANY of the packages that
// write under a store root create, and recap.StateFileName and
// baseline.DirName are owned by packages store does not import.
func TestTRU23_EveryWrittenPathIsInTheInventory(t *testing.T) {
	root := t.TempDir()
	s, err := store.Open(root)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	const sessionID = "sess-tru23"

	if err := s.AppendDeclaration(store.Declaration{
		Type: store.TypeDeclaration, SchemaVersion: store.SchemaVersion,
		SessionID: sessionID, ToolUseID: "tu-1", ToolName: "Bash",
	}); err != nil {
		t.Fatalf("AppendDeclaration: %v", err)
	}
	if err := s.SpillExecution(store.Execution{
		Type: store.TypeExecution, SchemaVersion: store.SchemaVersion,
		SessionID: sessionID, ToolUseID: "tu-1",
	}); err != nil {
		t.Fatalf("SpillExecution: %v", err)
	}
	if err := s.AppendCoverage(store.Coverage{
		Type: store.TypeCoverage, SchemaVersion: store.SessionSchemaVersion,
		SessionID: sessionID, InstallID: s.InstallID(), Phase: "pretool",
		State: "ok", HookEntry: "PreToolUse", Probe: "fresh",
	}); err != nil {
		t.Fatalf("AppendCoverage: %v", err)
	}
	if err := s.MarkProbe(sessionID, time.Now()); err != nil {
		t.Fatalf("MarkProbe: %v", err)
	}
	if err := s.ArmStale(sessionID); err != nil {
		t.Fatalf("ArmStale: %v", err)
	}
	if err := s.ArmBriefing(sessionID); err != nil {
		t.Fatalf("ArmBriefing: %v", err)
	}
	if err := s.MarkFired(sessionID, "Stop", time.Now()); err != nil {
		t.Fatalf("MarkFired: %v", err)
	}
	// The overlay journal's two run files: the byte counter, and the marker
	// a reservation past the bound leaves (card W-M2.5c, 5c-2).
	if err := s.ReserveOverlay(sessionID, 1); err != nil {
		t.Fatalf("ReserveOverlay: %v", err)
	}
	if err := s.ReserveOverlay(sessionID, store.MaxOverlayBytes); !errors.Is(err, store.ErrOverlayFull) {
		t.Fatalf("ReserveOverlay past the bound: %v, want ErrOverlayFull", err)
	}
	if !s.TakeChannelEvidence("PostToolUse", "2.1.304") {
		t.Fatal("TakeChannelEvidence refused")
	}
	if err := s.AppendGap(store.Gap{
		Type: store.TypeGap, SchemaVersion: store.SessionSchemaVersion,
		SessionID: sessionID, Reason: store.GapForget,
	}); err != nil {
		t.Fatalf("AppendGap: %v", err)
	}
	if _, err := s.ForgetHost("example.com", time.Now()); err != nil {
		t.Fatalf("ForgetHost: %v", err)
	}
	if err := s.AppendSteer(sessionID, func(io.ReaderAt) ([]store.SteerLine, error) {
		return []store.SteerLine{tru23Steer{Type: "steer"}}, nil
	}); err != nil {
		t.Fatalf("AppendSteer: %v", err)
	}
	if !s.TakeBlastRead(sessionID, store.FileBlastReadPrefix+"0123456789abcdef") {
		t.Fatal("TakeBlastRead took no marker")
	}
	// The once-per-session notice markers: the steer router's two, the
	// Stop's coverage notice and its cleared line, and the prompt's index
	// cap notice and its no-start notice as printed (READ-SAFE1a c5).
	for _, name := range []string{store.FileNoticeChannel, store.FileNoticeHoldout, store.FileNoticeCoverage,
		store.FileNoticeCoverageClear, store.FileNoticeIndexCap, store.FileNoticeNoStart} {
		if !s.TakeNotice(sessionID, name) {
			t.Fatalf("TakeNotice took no %s marker", name)
		}
	}
	// The post's kind notice: one kind's own marker, then the marker for the
	// kinds past the limit (LANG-REG1).
	if name := s.TakeKindNotice(sessionID, ".zig"); name != store.KindNoticeName(".zig") {
		t.Fatalf("TakeKindNotice took %q, want the kind's own marker", name)
	}
	if !s.TakeNotice(sessionID, store.FileNoticeOtherKinds) {
		t.Fatal("TakeNotice took no other-kinds marker")
	}
	// The post's marker for a language the index holds no records of.
	if !s.TakeNotice(sessionID, store.UnindexedNoticeName("zz")) {
		t.Fatal("TakeNotice took no unindexed-language marker")
	}
	// The post's marker for a configuration file a reader's step refused.
	if !s.TakeNotice(sessionID, store.UnreadNoticeName("zz.cfg")) {
		t.Fatal("TakeNotice took no unread-configuration marker")
	}
	// The post's marker for a language whose reader builds no overlay.
	if !s.TakeNotice(sessionID, store.LastIndexNoticeName("zz")) {
		t.Fatal("TakeNotice took no last-index marker")
	}
	// The post's marker for a language whose reader placed an edited file
	// in no unit.
	if !s.TakeNotice(sessionID, store.OutsideNoticeName("zz")) {
		t.Fatal("TakeNotice took no outside marker")
	}
	// The prompt's markers for a knowledge row held until it is trusted,
	// one per form, repository and row, and the one for a session that
	// wrote under the store.
	if !s.TakeNotice(sessionID, store.HeldNoticeName("held", "/tru23/project", "les:B1")) {
		t.Fatal("TakeNotice took no held-row marker")
	}
	if !s.TakeNotice(sessionID, store.FileNoticeKnowWrote) {
		t.Fatal("TakeNotice took no knowledge-wrote marker")
	}
	if _, err := store.RecordHarnessMismatch(root, "claude@cursor", sessionID, []string{"cursor_version"}, time.Now()); err != nil {
		t.Fatalf("RecordHarnessMismatch: %v", err)
	}
	if err := s.RecordResolvedCap(store.CapSetting{Bytes: store.DefaultCapBytes, Raw: "lots", Invalid: true}); err != nil {
		t.Fatalf("RecordResolvedCap: %v", err)
	}
	if _, _, err := store.Pause(root, time.Now()); err != nil {
		t.Fatalf("store.Pause: %v", err)
	}
	if err := store.WriteRecordScopeMarker(root, store.RecordScopeV5); err != nil {
		t.Fatalf("store.WriteRecordScopeMarker: %v", err)
	}
	if err := store.WriteSteerDisclosureMarker(root, 2); err != nil {
		t.Fatalf("store.WriteSteerDisclosureMarker: %v", err)
	}
	if err := store.WriteSessionContentMarker(root); err != nil {
		t.Fatalf("store.WriteSessionContentMarker: %v", err)
	}
	// The session log and the evidence file at the top of the store's graph
	// directory (sessionContentFiles): the log through its writer, the
	// evidence file, which cmd/rashomon writes, by its name.
	group := graph.BuildOverlayGroup(graph.OverlayGroup{Session: sessionID, ToolUseID: "tu-1", Kind: "post",
		File: "file:a.go", Digest: "d", Commit: "c0ffee", Seq: 1})
	if err := graph.OpenSessionLog(root, "tru23-repo", graph.RevCommit("c0ffee"), true).Append(group...); err != nil {
		t.Fatalf("graph session log: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, graph.StoreDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, graph.StoreDir, graph.EvidenceFileName(sessionID, "prompt-1", time.Now())), []byte("x"), 0o600); err != nil {
		t.Fatalf("evidence file: %v", err)
	}
	if err := store.WriteLab(root); err != nil {
		t.Fatalf("store.WriteLab: %v", err)
	}
	if err := store.SetRootInWorkTree(root, root); err != nil {
		t.Fatalf("store.SetRootInWorkTree: %v", err)
	}
	// Their replacements exist only between the write and the rename; make
	// one where each would be, to check its rule.
	for _, pattern := range []string{"." + store.FileInstallMeta + ".tmp-*", "." + store.FileHarnessCounts + ".rashomon-*",
		"." + store.FileRecordScope + ".tmp-*", "." + store.FileSteerDisclosure + ".tmp-*",
		"." + store.FileSessionContent + ".tmp-*", recap.StateTempPrefix + "*",
		"." + spec.TrustFile + ".tmp-*", "." + spec.TrustKeyFile + ".tmp-*", "." + knowledge.TrustFile + ".tmp-*",
		"." + store.FileLab + ".tmp-*"} {
		tmp, err := os.CreateTemp(root, pattern)
		if err != nil {
			t.Fatal(err)
		}
		if err := tmp.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := recap.Claim(root, sessionID, "prompt-1", time.Now(), true); err != nil {
		t.Fatalf("recap.Claim: %v", err)
	}
	recap.RecordFailure(root, time.Now())
	// The one shared temp name builds through v1.1.0 left; nothing writes it
	// now, and a store one of them wrote may still hold it.
	if err := os.WriteFile(filepath.Join(root, recap.StateTempName), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if res := baseline.Update(root, "tru23-project", sessionID, time.Now(), []string{"example.org"}); res.Err != nil {
		t.Fatalf("baseline.Update: %v", res.Err)
	}
	index := verify.IndexPath(root, "/tru23/project")
	if _, err := verify.WriteIndex(index, &verify.ProjectIndex{ProjectKey: "/tru23/project"}); err != nil {
		t.Fatalf("verify.WriteIndex: %v", err)
	}
	checkpoints := verify.CheckpointsPath(root, "/tru23/project")
	if err := verify.WriteCheckpoints(checkpoints, &verify.Checkpoints{Last: &verify.LastCheckpoint{SessionID: sessionID, PointSeq: 1}}); err != nil {
		t.Fatalf("verify.WriteCheckpoints: %v", err)
	}
	for _, p := range []string{index, checkpoints} {
		if tmp, err := os.CreateTemp(filepath.Dir(p), "."+filepath.Base(p)+".tmp-*"); err != nil {
			t.Fatal(err)
		} else if err := tmp.Close(); err != nil {
			t.Fatal(err)
		}
	}
	// hook.WriteSpecBindings' two writes, which this package's tests cannot
	// import: the trust key and the encoding signed under it, each through
	// store.ReplaceFile.
	key := bytes.Repeat([]byte{1}, spec.TrustKeyBytes)
	if err := store.ReplaceFile(filepath.Join(root, spec.TrustKeyFile), key); err != nil {
		t.Fatalf("store.ReplaceFile: %v", err)
	}
	if data, err := spec.EncodeBindings(&spec.Bindings{}, key); err != nil {
		t.Fatalf("spec.EncodeBindings: %v", err)
	} else if err := store.ReplaceFile(filepath.Join(root, spec.TrustFile), data); err != nil {
		t.Fatalf("store.ReplaceFile: %v", err)
	}
	// hook.WriteKnowBindings' write, under the same key: the knowledge rows
	// a person trusted. The test names the file only; its shape is hook's.
	if err := store.ReplaceFile(filepath.Join(root, knowledge.TrustFile), []byte(`{"bindings":[],"mac":""}`+"\n")); err != nil {
		t.Fatalf("store.ReplaceFile: %v", err)
	}

	// The /clear rendezvous (x35.5): a pair in one cwd leaves its link, a lone
	// start in that cwd its arm, and a lone end in a second cwd its arm.
	clearCwd := filepath.Join(root, "w")
	if _, _, err := store.MeetClear(root, clearCwd, store.ClearEnd, "old0", time.Now()); err != nil {
		t.Fatalf("store.MeetClear: %v", err)
	}
	if l, _, err := store.MeetClear(root, clearCwd, store.ClearStart, "new0", time.Now()); err != nil || !l.Wrote {
		t.Fatalf("store.MeetClear did not link new0 to old0: %+v, %v", l, err)
	}
	if _, _, err := store.MeetClear(root, clearCwd, store.ClearStart, "new1", time.Now()); err != nil {
		t.Fatalf("store.MeetClear: %v", err)
	}
	if _, _, err := store.MeetClear(root, clearCwd+"2", store.ClearEnd, "old2", time.Now()); err != nil {
		t.Fatalf("store.MeetClear: %v", err)
	}

	inv, err := Default()
	if err != nil {
		t.Fatalf("Default: %v", err)
	}

	var created []string
	if err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		created = append(created, rel)
		return nil
	}); err != nil {
		t.Fatalf("WalkDir: %v", err)
	}
	if len(created) == 0 {
		t.Fatal("the test drove the store but no file was written; it is checking nothing")
	}
	for _, rel := range created {
		if !matchesAFileRule(rel, inv.Files) {
			t.Errorf("store wrote %q, which Default().Files does not cover", rel)
		}
	}
}

// matchesAFileRule reports whether rel, a path relative to the store root,
// is described by one of rules. <session> in a rule's Base stands for one
// path segment, matched the same way path.Match matches a "*".
func matchesAFileRule(rel string, rules []FileRule) bool {
	relSlash := filepath.ToSlash(rel)
	for _, r := range rules {
		pattern := r.Pattern
		if r.Base != "" {
			pattern = r.Base + "/" + r.Pattern
		}
		pattern = strings.ReplaceAll(pattern, "<session>", "*")
		if ok, _ := path.Match(pattern, relSlash); ok {
			return true
		}
	}
	return false
}

// writeCallSite matches a line that can create or overwrite a file: the four
// stdlib calls that put new bytes on disk, and store's own writeSmall and
// ReplaceFile, which wrap them (ReplaceFile also where another package calls
// it, as store.ReplaceFile), and rootio's CreateFile, which creates a file
// only where nothing is (SETUP1). It deliberately does not match the line
// defining writeSmall itself (TestTRU23_WriteCallSitesArePinned excludes lines that
// start the way a top-level function declaration does), so the primitive's
// one real OpenFile call is counted once, at writeSmall's definition, and
// every caller that reaches a NEW path through it is counted again at the
// call site -- which is what lets a new call site change the count at all.
var writeCallSite = regexp.MustCompile(`os\.OpenFile\(|os\.WriteFile\(|os\.Create\(|os\.CreateTemp\(|writeSmall\(|ReplaceFile\(|CreateFile\(`)

// countWriteCallSites counts writeCallSite matches in dir's non-test .go
// files, one count per line so a multi-call line is not undercounted.
func countWriteCallSites(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir %s: %v", dir, err)
	}
	total := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		body, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("ReadFile %s: %v", name, err)
		}
		for _, line := range strings.Split(string(body), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "func ") {
				// A declaration line, not a call: writeSmall's own
				// `func writeSmall(...)` must not count as a second call to
				// itself, and a line like `func flushFile(path string) error`
				// never matches writeCallSite anyway, but a future
				// `func writeSmall(...)`-shaped helper could.
				continue
			}
			total += len(writeCallSite.FindAllString(line, -1))
		}
	}
	return total
}

// TestTRU23_WriteCallSitesArePinned is TRU-23's trip-wire for the gap
// TestTRU23_EveryWrittenPathIsInTheInventory cannot close by itself: that
// test only sees a write that the lines it drives actually reach, so a new
// write added to a code path it does not call (a new verb, a new error
// branch) would write a file with nobody checking it against Default().Files.
//
// It is deliberately a blunt instrument, not a semantic one: it counts
// textual call sites of the four file-creating stdlib functions plus
// writeSmall and ReplaceFile across store's, recap's, baseline's, consent's and verify's own non-test source, and
// fails the moment that count moves, in either direction. It cannot tell a
// new call site that writes an already-covered path from one that writes an
// uncovered one -- that distinction needs a human, which is the point. A
// failure here means: find the new or removed call site (`git diff` against
// these three packages), decide whether it reaches a path Default().Files
// does not already describe, update defaultFiles and drive the new path
// through TestTRU23_EveryWrittenPathIsInTheInventory if so, and only then
// move this count.
func TestTRU23_WriteCallSitesArePinned(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller(0) failed")
	}
	disclosureDir := filepath.Dir(thisFile)
	internalDir := filepath.Dir(disclosureDir)

	cases := []struct {
		pkg   string
		count int
	}{
		// Pinned 2026-10-22: internal/store/store.go (writeSmall's own
		// OpenFile, MarkProbe, two append opens, writeSmall x2,
		// createExclusive's CreateTemp and its no-link fallback OpenFile) +
		// pause.go (one writeSmall) + gaps.go (three append/rewrite opens) +
		// evict.go (the gap log's open) + install_record.go (replaceFile's
		// CreateTemp, which rewrites install.json in place) + capbytes.go
		// (RecordResolvedCap's writeSmall, resolved-cap) + lockwait.go
		// (noteLockWait's open, runs/<session>/lockwait, written only after a
		// contended lock, so the inventory test does not reach it) +
		// lockpath.go (LockPath's open, baseline/.lock) + steerlog.go
		// (AppendSteer's append open, runs/<session>/steer.ndjson) +
		// harnesscounts.go (the lock sidecar's open, harness_counts.lock,
		// and the replacement's CreateTemp, harness_counts.json).
		// Moved 2026-10-27 (1.2q) to 22: replaceFile joined the pattern, so
		// install_record.go's one call to it counts, and scope.go's
		// WriteRecordScopeMarker (replaceFile, record_scope) is the new site.
		// Moved 2026-10-27 (2.2c) to 23: WriteSteerDisclosureMarker's
		// ReplaceFile, steer_disclosure, the second view of consent.json.
		// Moved 2026-10-28 (4.1) to 25: bodies.go's copyBody CreateTemp
		// (bodies/<project>/.body.tmp-*, renamed over <session>.jsonl) and
		// WriteBodies' ReplaceFile (bodies.json, the transcript-copy switch).
		// Moved 2026-10-29 (STALE-NUDGE1) to 26: stalearm.go's ArmStale open,
		// runs/<session>/stale-armed, the stale trigger's empty hint.
		// Moved 2026-10-30 (VERSION-GATE1) to 27: notice.go's TakeNotice
		// open, runs/<session>/notice-channel and notice-holdout, the steer
		// router's once-per-session notice markers.
		// Moved 2026-10-30 (STATUS-VERBS1a) to 28: fired.go's MarkFired
		// create (runs/<session>/fired-<Event>, the hook entries' fired
		// markers status counts), a new write kind; fired-* in the inventory.
		// Moved 2026-10-30 (REPORT1a) to 29: config.go's writeConfig
		// ReplaceFile (config.json, the person's switches; `rashomon summary
		// on|off` and `rashomon steer` write it through UpdateConfig and
		// RepairConfig), configFiles in the inventory, purge's
		// topFiles and temp prefix.
		// Moved 2026-10-31 (CHANNEL-EVIDENCE1) to 30: evidence.go's
		// TakeChannelEvidence open, <root>/channel-evidence-<event>, the
		// marker that shadows an event whose delivered note the transcript
		// did not show (evidenceFiles in the inventory, ownName in purge).
		// Moved 2026-10-30 (STEER-CLI1) to 31: config.go's UpdateConfig open
		// of config.lock, the sidecar its writers (`summary`, `steer off|on`)
		// lock; configFiles' lock row, purge's topFiles. The ReplaceFile of
		// config.json is the same one call, now behind writeConfig.
		// Moved 2026-10-31 (SPEC-RULES1, D210) to 32: specnone.go's
		// NoteNoSpec WriteFile, runs/<session>/spec-none, the prompt
		// preflight's note that a turn found no spec (specNoneFiles in the
		// inventory, FileSpecNone in purge's run files).
		// Moved 2026-10-31 (MEASURE1) to 33: lab.go's WriteLab ReplaceFile,
		// the lab marker `measure --prepare` writes.
		// Moved 2026-11-02 (COMPACT-SLOT1, D-c) to 34: briefingarm.go's
		// ArmBriefing open, runs/<session>/briefing-armed, the continuity
		// briefing's empty resume marker (continuityFiles in the inventory,
		// FileBriefingArmed in purge's run files).
		// Moved 2026-11-02 (ARCH-INLINE1) to 35: blastread.go's
		// TakeBlastRead open, runs/<session>/blast-read-<16 hex>, the
		// blast-radius read's marker per package and log (blastReadFiles in
		// the inventory, IsBlastReadFile in purge's run files).
		// Raised 35 to 38 for the overlay journal (card W-M2.5c, 5c-2;
		// overlayRunFiles in the inventory, purge's run files):
		// overlayreserve.go:65, the OpenFile of records.ndjson that takes its
		// lock (writes nothing), :100 the writeSmall of overlay-bytes, and
		// :107 the O_EXCL OpenFile of overlay-full.
		// Moved 2026-11-12 (W-M2.11 1d) to 39: sessioncontent.go's
		// WriteSessionContentMarker ReplaceFile, session_content, the third
		// view of consent.json (sessionContentFiles in the inventory, its
		// temp prefix in purge).
		// Moved 2026-11-19 (M4-PR1) to 40: clearlink.go's meetClear OpenFile
		// of an arm, clear/<digest>/end-<id> or start-<id>, the /clear
		// rendezvous (clearFiles in the inventory, purge's clear tree); its
		// link is createExclusive's, already counted.
		// Moved 2026-11-26 (rule 9, a022871a) to 41: treestate.go's
		// WriteTreeState CreateTemp (treestate.go:53),
		// runs/<session>/tree-state-*, the table of the project's files a
		// foreground test or build line leaves (tree-state-* in the
		// inventory; purge's run files and run temp prefixes, purge.go:81
		// and :364).
		{"store", 41},
		// Pinned 2026-08: internal/recap/state.go's writeState, one
		// os.WriteFile.
		{"recap", 1},
		// Pinned 2026-08: internal/baseline/baseline.go's save, one
		// os.CreateTemp.
		{"baseline", 1},
		// Pinned 2026-10: internal/consent/record.go's Append, one
		// os.OpenFile, and replace, one os.CreateTemp.
		{"consent", 2},
		// Pinned 2026-10-27 (1.6): internal/verify/index.go's WriteIndex, one
		// store.ReplaceFile, verify/projects/<name>.json, the project index
		// the Stop hook's recap reads and writes since 2.4 (indexFiles in the
		// inventory, verify's tree in purge's plan). store's 22 was unchanged
		// by the export, since the pattern follows replaceFile to ReplaceFile.
		// Moved 2026-10-31 (INDEX-POINTER-FILE1) to 2: index_pointer.go's
		// WriteCheckpoints, one store.ReplaceFile, verify/checkpoints/<name>.json,
		// the project's last two checkpoints, which left the index so alpha.1's
		// strict reader still reads it (indexFiles in the inventory, verify's
		// tree in purge's plan).
		// Moved 2026-11-28 (PYGATE1, 492e1176) to 3: passed.go's
		// WritePassed, one store.ReplaceFile, verify/passed/<project>, the
		// time the Stop writes at the first pass of the inferred command
		// (the passed file in the inventory, verify's tree in purge's plan,
		// purge.go:314).
		{"verify", 3},
		// Pinned 2026-10-29 (P6): internal/learn/ledger.go's AppendLabel
		// open (labels.ndjson), Save's two store.ReplaceFile calls
		// (lessons.json and active.json in one loop, state.sum) and
		// ensureKey's (learn/key); learnFiles in the inventory, learn's
		// tree in purge's plan, TestTRU23_LearnPathsAreInTheInventory.
		// Moved 2026-12-18 (consent 21) to 5: kept.go's AppendRow open (the
		// one way a row is appended to labels.ndjson and episodes.ndjson,
		// which replaced AppendLabel's own open) and ReplaceKept's
		// store.ReplaceFile (effects.json, marks.json, requests/ and
		// responses/); learnFiles in the inventory, purge's learn tree.
		// Moved 2026-12-18 (consent 21) back to 4: AppendRow's open went to
		// regfile.OpenAppend, which refuses a named pipe at the open.
		// Moved 2026-12-23 (pull request 415, with no screen) to 5:
		// rankfile.go's replaceRank, a rootio.ReplaceFile of the brief
		// ranker's five numbers, <repo>/.rashomon/rank.json or the path the
		// person names with --weights, which only `rashomon learn brief-fit`
		// writes. A repository file, as graph/lexicon's is: nothing under the
		// store, so no inventory row and nothing for purge
		// (TestRank12_TheStoreKeepsNoWeights).
		// Moved 2026-12-23 (CRIT-2.3) to 4: ensureKey makes learn/key through
		// store.SecretKey, whose create is createExclusive's, already counted
		// under store. The same file, never replaced.
		{"learn", 4},
		// Pinned 2026-10-29 (SPEC-TRUST1): spec writes no file (VER-37f,
		// the standard library alone), and internal/hook/specdiscover.go's
		// WriteSpecBindings is hook's one, a store.ReplaceFile of
		// spec-trust.json, the trust bindings `rashomon spec trust` writes
		// (specFiles in the inventory, topFiles in purge's plan).
		// Moved 2026-10-29 (D173) to 2: specTrustKey's store.ReplaceFile of
		// spec-trust.key, the 32-byte key the bindings are signed under,
		// made on the first trust (specFiles, topFiles).
		{"spec", 0},
		// Moved 2026-12-05 (trust step, rulings 48 and 49) to 3:
		// knowtrust.go's WriteKnowBindings, a store.ReplaceFile of
		// knowledge-trust.json, the knowledge rows `rashomon graph knowledge
		// trust` binds, signed under spec-trust.key (knowTrustFiles in the
		// inventory, topFiles and its temp prefix in purge's plan).
		// Moved 2026-12-23 (CRIT-2.3) to 2: specTrustKey makes spec-trust.key
		// through store.SecretKey, as learn's ensureKey does.
		{"hook", 2},
		// Pinned 2026-10-31 (STORE-READ-REGULAR1, #179 F2): regfile.go's
		// Open, one os.OpenFile, the O_RDONLY|O_NONBLOCK read moved out of
		// internal/store so store's count stays a count of writes. regfile
		// writes no file: a second site here is a write with no inventory
		// row.
		// Moved 2026-12-18 (consent 21) to 2: OpenAppend's open, learn's row
		// files (labels.ndjson, episodes.ndjson; learnFiles in the inventory).
		{"regfile", 2},
		// Pinned 2026-11-11 (W-M2.11 1d, store-writer-inventory.txt): the
		// packages whose writes were outside this count, each recounted
		// with this counter at the pinning head. cmd/rashomon: graph.go's
		// writeGraphEvidence os.WriteFile (<store>/graph/<session>-<prompt>.txt,
		// purge's graph tree), purge.go's two console and tty opens (no
		// file), share.go's writeShareFile (the user's own path), watch.go's
		// tty open and restorable's undo (the old bytes of install.json).
		// Moved 2026-11-12 (W-M2.3 hook half, D2) to 7: graph_unitbrief.go's
		// writeUnitBrief CreateTemp (<store>/graph/unitbrief/<session>/
		// .unitbrief-*.tmp, renamed over x-<32 hex>.json, purge's graph
		// tree), the unit brief the post hook of a unit's first edit reads.
		// Moved 2026-11-19 (SETUP1) to 8: CreateFile joined the pattern, and
		// graph_setup.go's graphConfig is its one caller, the inferred
		// <repo>/.rashomon/graph.json `rashomon graph index` creates where
		// none is (a repository file, as graph's index save is; its words go
		// with card CONSENT-V8).
		// Moved 2026-11-29 (FIRSTRUN1) to 11: graph_sync.go's firstRunLock
		// O_EXCL open (<store>/graph/firstrun/<64 hex>.lock) and the record's
		// two os.WriteFile (<store>/graph/firstrun/<64 hex>, new and shown),
		// firstRunFiles in the inventory, purge's graph tree. syncRoot reaches
		// graph_setup.go's CreateFile through graphIndex, which adds no site.
		// Moved 2026-12-02 (3b-0, rulings 93 and 101) to 12: graph_sync.go's
		// graphOff os.WriteFile of the record as shown (<store>/graph/firstrun/
		// <64 hex>, firstRunFiles in the inventory, purge's graph tree) where
		// a root's index has no .rashomon/graph.json beside it; its os.Remove
		// of <repo>/.rashomon/graph.jsonl is no write site.
		// Moved 2026-12-18 (learning PR 3) to 13: learn_replay.go's O_EXCL
		// OpenFile of the file `learn replay --label` writes, at the path the
		// person names (the user's own path, as share.go's is; nothing under
		// the store, so no inventory row and nothing for purge).
		// Moved 2026-12-21 (the demo verb) to 15: demo_replay.go's os.WriteFile
		// of the replay's stand-in transcript (replayDemo, which makes it empty)
		// and demo_session.go's O_APPEND OpenFile of the same file (tx, one line
		// per beat), transcripts/demo-1.jsonl under the root the verb makes with
		// os.MkdirTemp and removes before it returns (nothing under the store,
		// so no inventory row and nothing for purge;
		// TestDEMO2_TouchesNothingOfTheirs holds it).
		// Moved 2026-12-22 (wave 2) to 17: graph_enrich.go's O_EXCL OpenFile of
		// the request `graph enrich --request` writes, and wrap_commit.go's
		// rootio.ReplaceFile of the git hook `wrap pre-commit --hook --enforce`
		// adds a check to and --remove takes it out of. Each is the path the
		// person names, as learn_replay.go's is (nothing under the store, so no
		// inventory row and nothing for purge).
		// Moved 2026-12-24 (wave 6, PF-PL14) to 20: demo_page.go's three
		// os.WriteFile calls (seedDemoProject, nameDemoProject,
		// writeDemoSessions), all inside demo's os.MkdirTemp scratch root
		// (proj/ and transcripts/), which sealDemo removes before returning
		// (nothing under the store, so no inventory row and nothing for purge;
		// TestDEMO2_TouchesNothingOfTheirs holds it; xray.Run writes --page's
		// two HTML files at the user-named --page dir through internal/xray's
		// already-pinned 2 sites).
		// Moved 2026-12-24 (wave 9, W9-3 L7) to 19: watch.go's restorable puts
		// the old bytes back through share.go's writeShareFile, already counted,
		// so a watch undone part way tears no file. Its temporary name beside
		// install.json, harnesses.json or consent.json is one the inventory's
		// rows and purge's temp prefixes already name.
		{"../cmd/rashomon", 19},
		// Pinned 2026-12-22 (wave 2), each with nothing under the store.
		// xray: command.go's two writes, the page at the path the person
		// names or the default where they run it, and its explorer beside it;
		// since 2026-12-24 (RT6-5) each is a rootio.ReplaceFile under a root
		// opened on the page's directory, so a link at the name is replaced
		// and not written through, and the count is still 2. wrap: run.go's ReplaceFile of
		// a run's state and shim.go's os.WriteFile of its command shims, in the
		// temporary folder `wrap begin` makes and `wrap end` removes.
		// graph/lexicon: lexicon.go's ReplaceFile of <repo>/.rashomon/
		// lexicon.json, which only `graph enrich --answer` writes.
		{"xray", 2},
		{"wrap", 2},
		{"graph/lexicon", 1},
		// graph: persist.go's index save (<repo>/.rashomon/graph.jsonl) and
		// sessionlog.go's append open (<store>/graph/<16 hex>.jsonl).
		// Moved 2026-12-05 (screen 20, rulings 53, 77 and 217 item 6) to 3:
		// ignore.go's ensureIgnore, rootio's CreateFile of
		// <repo>/.rashomon/.gitignore where nothing is at that name, a
		// repository file named in the graph paragraph, as the index and the
		// rows are; graph_setup.go's graphConfig, SaveFile and knowledge's
		// WriteFile reach it through EnsureIgnore and EnsureIgnoreBeside,
		// which add no site.
		{"graph", 3},
		// graph/knowledge: schema.go's WriteFile (<repo>/.rashomon/knowledge).
		{"graph/knowledge", 1},
		// graph/graphtest: graphtest.go's write, test support with no
		// non-test importer.
		{"graph/graphtest", 1},
		// seed: kept.go's WriteKept ReplaceFile (<store>/seed.json).
		{"seed", 1},
		// fold: write.go's Write, to the path its caller names.
		{"fold", 1},
		// settings: write.go's WriteFile of Claude Code's settings.json.
		{"settings", 1},
		// brief: brief.go's O_RDONLY OpenFile, a read.
		{"brief", 1},
		// fault: fault_on.go's two writes, built under rashomonfault only.
		{"fault", 2},
	}
	for _, c := range cases {
		got := countWriteCallSites(t, filepath.Join(internalDir, c.pkg))
		if got != c.count {
			t.Errorf("internal/%s: %d write call site(s), want %d (pinned) -- see this test's doc comment", c.pkg, got, c.count)
		}
	}
}

// tru23Steer is the least steer line AppendSteer writes: the store names only
// CapText of steer.Line, so the inventory test needs nothing more to reach
// the steer log's path.
type tru23Steer struct {
	Type string `json:"type"`
}

func (tru23Steer) CapText() bool { return false }

// PREFLIGHT1b: at record scope v4 a request's preflight steer line stores a
// count and keyed digests, not the note's text, so both places that say the
// notes are stored as shown carry the exception (TRU-PF1b). The continuity
// briefing's exception follows it in both; TestCSL1_TheScreenAndTheRowSay...
// pins the whole of each.
func TestTRU_PF1b_NoteTextClaimsNameTheV4Exception(t *testing.T) {
	inv, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	const except = "except a request's preflight note at record scope v4, which keeps a count of the paths it named and keyed digests of them"
	var stored string
	for _, p := range inv.Paragraphs {
		if strings.HasPrefix(p.Text, StoredHeading+" for each tool call") {
			stored = p.Text
		}
	}
	if !strings.Contains(stored, "Each note it adds, word for word, "+except) {
		t.Errorf("the STORED paragraph's note claim lacks the v4 exception: %q", stored)
	}
	for _, f := range inv.Files {
		if f.Pattern == "steer.ndjson" {
			if !strings.Contains(f.Holds, "the message text shown ("+except) {
				t.Errorf("steer.ndjson's Holds lacks the v4 exception: %q", f.Holds)
			}
			return
		}
	}
	t.Error("no steer.ndjson row in the inventory")
}

// TestCW1_TheScreenNamesTheCountWords: the records file's entry and the
// STORED paragraph name, beside "each of the words", every word gate_counts
// keeps a number for and no other, in the record's order, and those words
// are gate_counts' keys (STORE-SCHEMA11). The list is joined here, apart
// from the screen's own join. Break: give GateCounts a field CountWords
// does not name, or print the words from a copy of the list.
func TestCW1_TheScreenNamesTheCountWords(t *testing.T) {
	words := store.CountWords()
	if keys := jsonTags(reflect.TypeOf(store.GateCounts{})); !reflect.DeepEqual(keys, words) {
		t.Fatalf("gate_counts keys %v, CountWords %v", keys, words)
	}
	list := words[0]
	for i := 1; i < len(words); i++ {
		sep := ", "
		if i == len(words)-1 {
			sep = " and "
		}
		list += sep + words[i]
	}
	inv, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	stored, records := 0, 0
	for _, p := range inv.Paragraphs {
		if strings.HasPrefix(p.Text, StoredHeading+" for each tool call") {
			stored++
			if !strings.Contains(p.Text, "beside each of the words "+list+", and no other part of the output") {
				t.Errorf("the STORED paragraph does not name the words %q", list)
			}
		}
	}
	for _, f := range inv.Files {
		if f.Pattern == store.FileRecords {
			records++
			if !strings.Contains(f.Holds, "beside each of the words "+list+", 0 for a word it did not print") {
				t.Errorf("records.ndjson's Holds does not name the words %q", list)
			}
		}
	}
	if stored != 1 || records != 1 {
		t.Errorf("found %d STORED paragraphs and %d records rows, want 1 each", stored, records)
	}
}
