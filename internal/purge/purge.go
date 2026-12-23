// Package purge plans and carries out `rashomon purge`'s removal of a store
// (Technical spec 7.2.9): which roots it refuses, which paths under a root
// are rashomon's, and the order they go in so that a purge that is
// interrupted can be run again to completion.
//
// It removes nothing it did not list in a Plan first, and a Plan lists only
// names rashomon writes. A file a user put in the store root, or in runs,
// baseline, verify or bodies beside or inside what rashomon wrote, is left,
// and so is every directory that holds it.
package purge

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/fault"
	"github.com/altrace-dev-role/rashomon/internal/fold"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/recap"
	"github.com/altrace-dev-role/rashomon/internal/seed"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The two files that make a directory a store. They are removed last, so
// a purge that stops early leaves a root the next purge still accepts.
const (
	// InstallMeta is the install record, removed second to last.
	InstallMeta = store.FileInstallMeta
	// InstallKey is the per-install key, removed last.
	InstallKey = store.FileInstallKey
)

// topFiles are the files rashomon writes directly under the store root, other
// than the two anchors: the gap log, the forgotten-host digests, the pause
// marker, the size cap the last hook resolved, the consent log and its
// record-scope marker, the harness switches watch writes, the harness
// mismatch counts and their lock, recap's state and the one temporary file
// builds through v1.1.0 wrote it to, the transcript-copy switch, and the
// spec and knowledge trust bindings and their key, and the lab marker `measure --prepare`
// writes. The channel-evidence markers
// (store.IsChannelEvidenceMarker, one per event) are matched by ownName
// rather than listed. Each name is the writing package's own
// constant, so a rename there cannot strand the file here.
var topFiles = []string{store.FileGaps, store.FileForgottenHosts, store.FileRecordingPaused, store.FileResolvedCap,
	store.FileConsent, store.FileHarnesses, store.FileHarnessCounts, store.FileHarnessCountsLock,
	spec.TrustFile,
	spec.TrustKeyFile,
	knowledge.TrustFile,
	store.FileRecordScope, store.FileSteerDisclosure, store.FileSessionContent,
	store.FileLab,
	seed.KeptFile,
	recap.StateFileName, recap.StateTempName, store.FileBodies, store.FileConfig, store.FileConfigLock}

// topDirs are the directories under the store root that rashomon writes
// into. Only the entries it writes there are planned for removal (see
// ownedTree): the directory can be shared with the user's own files when
// RASHOMON_HOME names a directory they already use, and "runs", "baseline",
// "verify", "bodies", "learn", "sources", "graph" and "clear" are ordinary
// names for such a directory. "graph" holds the session log and the hook path's
// evidence files, each at its top level, and the unit briefs and the
// first-run records in its unitbrief and firstrun folders; "clear" holds
// the /clear rendezvous's folders, one per working directory.
var topDirs = []string{store.DirRuns, baseline.DirName, verify.DirName, store.DirBodies, learn.DirLearn, learn.DirSources, graph.StoreDir, store.DirClear}

// runFiles are the files rashomon writes in a run directory, runs/<session>,
// and runTempPrefixes the temporary names its atomic writes leave.
var runFiles = []string{store.FileRecords, store.FileSpill, store.FileCoverage, store.FileSteer,
	store.FileProbe, store.FileSeq, store.FileLockWait, store.FileStaleArmed, store.FileSpecNone, store.FileNoticeChannel,
	store.FileNoticeHoldout, store.FileNoticeCoverage, store.FileNoticeCoverageClear, store.FileNoticeIndexCap,
	store.FileNoticeNoStart, fold.FileName, fold.MidFileName,
	store.FileBriefingArmed, store.FileOverlayBytes, store.FileOverlayFull, store.FileNoticeOtherKinds,
	store.FileNoticeKnowWrote, store.FileFailedScripts}

var runTempPrefixes = []string{fold.TempPrefix, store.TreeStateTempPrefix, store.FailedScriptsTempPrefix}

// tempPrefixes are the names of an anchor's, consent.json's, record_scope's,
// steer_disclosure's, session_content's, harnesses.json's,
// harness_counts.json's, recap.json's, bodies.json's, spec-trust.json's,
// spec-trust.key's, knowledge-trust.json's and lab's
// temporary file, left by a process that died between writing and renaming
// it.
var tempPrefixes = []string{"." + InstallMeta + ".tmp-", "." + InstallKey + ".tmp-",
	"." + store.FileConsent + ".tmp-", "." + store.FileRecordScope + ".tmp-",
	"." + store.FileSteerDisclosure + ".tmp-", "." + store.FileSessionContent + ".tmp-",
	"." + store.FileHarnesses + ".tmp-",
	"." + spec.TrustFile + ".tmp-",
	"." + spec.TrustKeyFile + ".tmp-",
	"." + knowledge.TrustFile + ".tmp-",
	"." + seed.KeptFile + ".tmp-",
	"." + store.FileHarnessCounts + ".rashomon-", recap.StateTempPrefix, "." + store.FileBodies + ".tmp-", "." + store.FileConfig + ".tmp-", "." + store.FileLab + ".tmp-"}

// ownName reports whether a name directly under the store root is one
// rashomon writes.
func ownName(name string) bool {
	if store.IsChannelEvidenceMarker(name) {
		return true
	}
	for _, n := range topFiles {
		if name == n {
			return true
		}
	}
	for _, p := range tempPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// CheckRoot refuses a root that is a filesystem root, is home, or encloses
// home. Both paths are absolute and clean. Its caller checks each spelling
// of the two it has (as given and with symlinks resolved), so a root that
// reaches home through a link is refused as home. The rule is
// baseline.WideRoot, which the check by file state's walk refuses by too.
func CheckRoot(root, home string) error {
	if why := baseline.WideRoot(root, home); why != "" {
		return fmt.Errorf("%s %s; refusing to purge it", root, why)
	}
	return nil
}

// Encloses reports whether dir is a proper ancestor of path
// (baseline.Encloses). Both are absolute and clean.
func Encloses(dir, path string) bool { return baseline.Encloses(dir, path) }

// WorkTreeTop returns the top of the git work tree dir is inside, or "" when
// it is in none. A .git entry of either kind marks a top: a directory for a
// repository, a file for a linked worktree. It walks up rather than running
// git, which this program does not do (TRU-40).
func WorkTreeTop(dir string) string {
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// FilterCreatedDirs keeps the created_dirs entries purge may remove: the
// root, an ancestor of it, the Claude configuration directory, or an
// ancestor of that -- the directories watch creates -- and never home, an
// ancestor of home or a filesystem root. install.json is a file the user (and
// the agent) can edit; what it names is not taken on trust.
func FilterCreatedDirs(dirs []string, root, configDir, home string) (keep, refused []string) {
	for _, d := range dirs {
		d = filepath.Clean(d)
		watchMade := d == root || Encloses(d, root) || d == configDir || Encloses(d, configDir)
		protected := !filepath.IsAbs(d) || filepath.Dir(d) == d || (home != "" && (d == home || Encloses(d, home)))
		if watchMade && !protected {
			keep = append(keep, d)
		} else {
			refused = append(refused, d)
		}
	}
	return keep, refused
}

// Plan is everything a purge will remove, in the order it removes it, and
// what it found and will leave.
type Plan struct {
	Root string
	// Files are rashomon's paths under Root, deepest first, with the two
	// anchors last: install.json, then install.key.
	Files []string
	// RemoveRoot is whether Root goes once it is empty: false when it
	// holds something rashomon did not write.
	RemoveRoot bool
	// Foreign are the entries directly under Root that rashomon did not
	// write. They are left, and so is Root.
	Foreign []string
	// CreatedDirs are removed once empty, deepest first, after Root.
	CreatedDirs []string
	// NotDirs are created_dirs entries that are no longer a directory --
	// a symlink the user put in its place, most often. They are left.
	NotDirs []string
	// Binary, when set, is removed last.
	Binary string
}

// Build lists what a purge of root removes. It reads root and changes
// nothing.
func Build(root string, createdDirs []string, binary string) (Plan, error) {
	p := Plan{Root: root, Binary: binary, RemoveRoot: true}
	entries, err := os.ReadDir(root)
	if err != nil {
		return p, err
	}
	var files []string
	for _, ent := range entries {
		name := ent.Name()
		path := filepath.Join(root, name)
		switch {
		case name == InstallMeta || name == InstallKey:
			// Added last, below.
		case isTopDir(name):
			sub, foreign, err := ownedTree(path, name)
			if err != nil {
				return p, err
			}
			files = append(files, sub...)
			p.Foreign = append(p.Foreign, foreign...)
		case ownName(name) && ent.Type().IsRegular():
			files = append(files, path)
		default:
			p.Foreign = append(p.Foreign, path)
		}
	}
	// Deepest first, so a directory comes after everything in it.
	sort.SliceStable(files, func(i, j int) bool { return depth(files[i]) > depth(files[j]) })
	p.Files = append(files, filepath.Join(root, InstallMeta), filepath.Join(root, InstallKey))
	p.RemoveRoot = len(p.Foreign) == 0

	for _, d := range createdDirs {
		if dir, err := realDir(d); err == nil && !dir {
			p.NotDirs = append(p.NotDirs, d)
		} else {
			p.CreatedDirs = append(p.CreatedDirs, d)
		}
	}
	sort.SliceStable(p.CreatedDirs, func(i, j int) bool { return depth(p.CreatedDirs[i]) > depth(p.CreatedDirs[j]) })
	return p, nil
}

func isTopDir(name string) bool {
	for _, d := range topDirs {
		if name == d {
			return true
		}
	}
	return false
}

// ownedTree splits what is under top, one of topDirs, into the paths
// rashomon wrote -- returned deepest first, a directory after what is in it
// -- and the paths it did not, which are left, along with every directory
// above one. name is top's own name, which says its shape:
// runs/<session>/<file>, baseline/<file>, verify/projects/<file>,
// verify/checkpoints/<file>, verify/passed/<file>, graph/<file>,
// graph/unitbrief/<session>/<file>, graph/firstrun/<file> or
// clear/<digest>/<file>. A symlink is never followed and never taken as
// rashomon's: a link, a device or a directory where only a regular file
// rashomon writes can be, is foreign, and so is a top that is not itself a
// directory.
func ownedTree(top, name string) (own, foreign []string, err error) {
	info, err := os.Lstat(top)
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() {
		return nil, []string{top}, nil
	}
	var walk func(dir string, level int) (bool, error)
	walk = func(dir string, level int) (bool, error) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return false, err
		}
		clean := true
		parent := filepath.Base(dir)
		for _, ent := range entries {
			path := filepath.Join(dir, ent.Name())
			switch {
			case ent.IsDir() && ownTreeDir(name, parent, ent.Name(), level):
				ok, err := walk(path, level+1)
				if err != nil {
					return false, err
				}
				if ok {
					own = append(own, path)
				}
				clean = clean && ok
			case ent.Type().IsRegular() && treeFile(name, parent, ent.Name(), level):
				own = append(own, path)
			default:
				foreign = append(foreign, path)
				clean = false
			}
		}
		return clean, nil
	}
	ok, err := walk(top, 0)
	if err != nil {
		return nil, nil, err
	}
	if ok {
		own = append(own, top)
	}
	return own, foreign, nil
}

// ownTreeDir reports whether a directory of this name, in the folder named
// parent at this level below top (one of topDirs, by name), is one rashomon
// writes: runs/<session>, verify/projects, verify/checkpoints, verify/passed,
// bodies/<project> and learn/<project> (any name not starting with a dot),
// learn/<project>/requests and responses, sources/<project> and every folder
// in it,
// graph/unitbrief with the sessions' directories in it (graph.UnitBriefDir,
// W-M2.3 hook half, D8), graph/firstrun, which holds files only
// (graph.FirstRunRecord, FIRSTRUN1), and clear/<digest>, a folder named as
// MeetClear names one (store.IsClearDirName). parent keeps a session's
// directory to graph/unitbrief.
func ownTreeDir(top, parent, name string, level int) bool {
	switch top {
	case store.DirClear:
		return level == 0 && store.IsClearDirName(name)
	case store.DirRuns:
		return level == 0
	case verify.DirName:
		return level == 0 && (name == verify.ProjectsDir || name == verify.CheckpointsDir || name == verify.PassedDir)
	case store.DirBodies:
		return level == 0 && !strings.HasPrefix(name, ".")
	case learn.DirLearn:
		return level == 0 && !strings.HasPrefix(name, ".") || level == 1 && learn.OwnsDir(name)
	case learn.DirSources:
		return level > 0 || !strings.HasPrefix(name, ".")
	case graph.StoreDir:
		return level == 0 && (name == graph.UnitBriefSubdir || name == graph.FirstRunSubdir) ||
			level == 1 && parent == graph.UnitBriefSubdir && graph.IsUnitBriefSessionDir(name)
	}
	return false
}

// treeFile reports whether a regular file of this name, in the folder named
// parent at this level below top (one of topDirs, by name), is one rashomon
// writes: verify's index files in verify/projects and its checkpoint and
// passed files, named as they are, in verify/checkpoints and verify/passed, a
// project's transcript copies and the temporary files their writes leave in
// bodies/<project>, the learner's key and state (learn.Owns, card P6), the
// model step's files in learn/<project>/requests and responses (level 2), every
// file in a sources/<project> folder, at any depth (the review, ticket and wiki
// text a person places there: the consent screen names it and purge removes
// it),
// graph's session logs and evidence files at the top of graph (neither writer
// leaves a temporary file), the first-run records and their locks in
// graph/firstrun (level 1; parent keeps them out of graph/unitbrief), the
// unit briefs and their writer's temp files in a session's directory under
// graph/unitbrief (level 2, the only files ownTreeDir lets the walk reach
// there), the /clear rendezvous's arms, links and link temporaries in a
// clear/<digest> folder (store.IsClearName), and ownTreeFile's for runs and
// baseline.
func treeFile(top, parent, name string, level int) bool {
	if top == store.DirClear {
		return level == 1 && store.IsClearName(name)
	}
	if top == graph.StoreDir {
		return level == 0 && (graph.IsSessionLogName(name) || graph.IsEvidenceFileName(name)) ||
			level == 1 && parent == graph.FirstRunSubdir && graph.IsFirstRunName(name) ||
			level == 2 && (graph.IsUnitBriefFileName(name) || graph.IsUnitBriefTempName(name))
	}
	if top == verify.DirName {
		return level == 1 && verify.IsIndexFile(name)
	}
	if top == learn.DirLearn {
		return level <= 1 && learn.Owns(name, level == 1) ||
			level == 2 && learn.OwnsDir(parent) && learn.OwnsModelStep(name)
	}
	if top == learn.DirSources {
		return level > 0
	}
	if top == store.DirBodies {
		return level == 1 && (strings.HasSuffix(name, ".jsonl") || strings.HasPrefix(name, store.BodiesTempPrefix))
	}
	return ownTreeFile(name, top == store.DirRuns, level)
}

// ownTreeFile reports whether a regular file of this name, at this level
// below runs or baseline, is one rashomon writes.
func ownTreeFile(name string, isRuns bool, level int) bool {
	if !isRuns {
		return baseline.IsFileName(name) || name == baseline.LockName || strings.HasPrefix(name, baseline.TempPrefix)
	}
	if level != 1 {
		return false
	}
	if slices.Contains(runFiles, name) || store.IsFiredFile(name) || store.IsBlastReadFile(name) || store.IsTreeStateFile(name) {
		return true
	}
	if store.IsKindNoticeFile(name) || store.IsUnindexedNoticeFile(name) || store.IsUnreadNoticeFile(name) ||
		store.IsLastIndexNoticeFile(name) {
		return true
	}
	if store.IsOutsideNoticeFile(name) || store.IsHeldNoticeFile(name) {
		return true
	}
	for _, p := range runTempPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

func depth(p string) int { return strings.Count(p, string(filepath.Separator)) }

// realDir reports whether path is a directory itself, not a symlink to one
// or a file. A path that does not exist is not one, and is not an error.
func realDir(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.Mode().IsDir(), nil
}

// Outcome is what Execute did.
type Outcome struct {
	// Removed are the paths that went, or were already gone.
	Removed []string
	// Remaining are planned paths still there while install.json and
	// install.key are: a rerun of purge accepts the root and finishes them.
	Remaining []string
	// Stranded are planned paths still there once the anchors have gone. A
	// rerun refuses a root without them, so each has to be removed by hand.
	Stranded []string
	// Left are created directories left because something is in them.
	Left []string
	// NotDir are created directories that had become something else -- a
	// symlink, most often -- by the time purge reached them. They are left.
	NotDir []string
}

// Execute removes the plan, and only the plan. A path that is already gone
// counts as removed, which is what makes a rerun of an interrupted purge
// finish instead of failing.
//
// When any file before the anchors cannot be removed -- a directory a live
// hook has written into since the plan was made is the usual one -- the
// anchors are kept, and so is the root: install.json and install.key are
// what lets the next purge accept this root, so they go only once
// everything else has, and install.key stays while install.json does.
// Whatever fails after install.json has gone is Stranded.
func (p Plan) Execute() Outcome {
	var o Outcome
	anchors := p.Files[len(p.Files)-2:]
	for _, path := range p.Files[:len(p.Files)-2] {
		if remove(path, &o.Removed) != nil {
			o.Remaining = append(o.Remaining, path)
		}
	}
	kept := anchors
	if len(o.Remaining) == 0 {
		fault.Inject(fault.PointPurgeBeforeAnchors)
		if remove(anchors[0], &o.Removed) == nil {
			kept = nil
		}
	}
	if kept != nil {
		o.Remaining = append(o.Remaining, kept...)
		if p.RemoveRoot {
			o.Remaining = append(o.Remaining, p.Root)
		}
		if p.Binary != "" {
			o.Remaining = append(o.Remaining, p.Binary)
		}
		return o
	}

	// install.json is gone: from here a rerun refuses the root.
	strand := func(path string) {
		if remove(path, &o.Removed) != nil {
			o.Stranded = append(o.Stranded, path)
		}
	}
	strand(anchors[1])
	if p.RemoveRoot && len(o.Stranded) == 0 {
		strand(p.Root)
	}
	for _, d := range p.CreatedDirs {
		p.removeCreatedDir(d, &o)
	}
	if p.Binary != "" {
		strand(p.Binary)
	}
	return o
}

// removeCreatedDir removes one created directory if it is still a directory
// and is empty. A symlink in its place is left: os.Remove would unlink it
// whatever it points at.
func (p Plan) removeCreatedDir(d string, o *Outcome) {
	dir, err := realDir(d)
	switch {
	case err != nil:
		o.Stranded = append(o.Stranded, d)
		return
	case !dir:
		if _, err := os.Lstat(d); err == nil {
			o.NotDir = append(o.NotDir, d)
		}
		return
	}
	err = os.Remove(d)
	switch {
	case err == nil || errors.Is(err, fs.ErrNotExist):
		o.Removed = append(o.Removed, d)
	case notEmpty(d):
		o.Left = append(o.Left, d)
	default:
		o.Stranded = append(o.Stranded, d)
	}
}

// notEmpty reports whether dir can be read and holds an entry: the one
// reason a created directory is left without its being a failure.
func notEmpty(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}

// remove removes one planned path and adds it to removed when it went or
// was already gone.
func remove(path string, removed *[]string) error {
	err := os.Remove(path)
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		*removed = append(*removed, path)
		return nil
	}
	return err
}
