package learn

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
)

// ProjectDir is the name of the directory under DirLearn that holds the
// ledger of cwd's project: the one path element Open, OpenReadOnly and
// ReadActive take, already hashed (baseline.FileName), so no caller hashes it
// again.
//
// It names the repository and not the checkout (PF-HD11): two clones, or a
// clone and its worktrees, whose remote named origin is one repository
// (baseline.RepoID, read from .git/config with no git run, H-17) share one
// ledger, so a lesson approved in one is given in the other. A project with
// no such origin, or whose git files are refused, is named by its checkout,
// as every project was before.
//
// A ledger a build before this one wrote is under the checkout's name. It is
// still the one read and written while the origin has no directory of its
// own: nothing is moved, and no second ledger is started beside it. Once the
// origin's directory is there, made from another clone, it is the ledger of
// every clone, and the checkout's stays on disk unread (BypassedLegacyDir).
//
// It writes nothing. It reads the git config, so a hook calls it only where
// DirLearn is there.
func ProjectDir(storeRoot, cwd string) string {
	return scopeDir(filepath.Join(storeRoot, DirLearn), cwd)
}

// ProjectDirForKey is ProjectDir when the caller already ran baseline.Key(cwd),
// skipping the redundant parent walk.
func ProjectDirForKey(storeRoot, worktree string) string {
	return scopeDirForKey(filepath.Join(storeRoot, DirLearn), worktree)
}

// SourcesDir is ProjectDir for DirSources, what ReadSources takes. It looks
// for the older name under sources/ itself: a person places those files, with
// or without a ledger beside them.
func SourcesDir(storeRoot, cwd string) string {
	return scopeDir(filepath.Join(storeRoot, DirSources), cwd)
}

// scopeDir is the project's directory name under top: the origin's, or the
// checkout's where there is no origin or only the checkout's is there.
func scopeDir(top, cwd string) string {
	return scopeDirForKey(top, baseline.Key(cwd))
}

// scopeDirForKey is scopeDir given worktree, cwd's project key
// (baseline.Key): the id is read at the key as it stands
// (baseline.RepoIDOfKey), with no second walk from it.
func scopeDirForKey(top, worktree string) string {
	legacy := dirName(worktree)
	rid, ephemeral := baseline.RepoIDOfKey(worktree)
	if ephemeral || rid == "" {
		return legacy
	}
	origin := dirName(rid)
	if !present(top, origin) && present(top, legacy) {
		return legacy
	}
	return origin
}

// BypassedLegacyDir is the path of the ledger directory under the checkout's
// name that ProjectDir passes over for the origin's, where it holds a lessons
// file that is not empty, and "" where there is none: the lessons a person
// kept there are given to no session. It reads what ProjectDir reads and that
// file's size, and writes nothing.
func BypassedLegacyDir(storeRoot, cwd string) string {
	legacy := dirName(baseline.Key(cwd))
	if ProjectDir(storeRoot, cwd) == legacy {
		return ""
	}
	dir := filepath.Join(storeRoot, DirLearn, legacy)
	if fi, err := os.Lstat(filepath.Join(dir, FileLessons)); err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
		return ""
	}
	return dir
}

// dirName is a key as one path element: baseline.FileName less its extension.
func dirName(key string) string {
	return strings.TrimSuffix(baseline.FileName(key), baseline.FileExt)
}

func present(top, name string) bool {
	_, err := os.Lstat(filepath.Join(top, name))
	return err == nil
}

// Project is the ledger's directory name under DirLearn, as it was opened.
func (l *Ledger) Project() string { return l.project }
