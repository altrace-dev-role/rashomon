package hook

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/gitignore"
	"github.com/altrace-dev-role/rashomon/internal/gitindex"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// gitEnvNames are the git variables under which no walk sets a file aside:
// each can make git read another git folder, work tree, index or
// info/exclude than the ones gitIgnored finds from the work tree, so a path
// another index holds could read as ignored here. Only whether a name is
// present is asked; no value is read into a record, a log or an error text.
// No other GIT_ name is asked: clients set harmless ones.
var gitEnvNames = [...]string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_CEILING_DIRECTORIES"}

// gitIgnored is the one place the hook decides that git ignores a listed
// file. rels are a walk's listed files under root, the work tree's top
// folder (baseline.Key), in walk order; the answer is one value per path,
// true where all of these hold, asked in this order, the cheapest first:
//
//   - the index of root's git folder does not hold it (package gitindex),
//     since "Files already tracked by Git are not affected": a tracked file
//     under an ignored folder stays deciding, and is never matched. An
//     absent index (a fresh git init) holds nothing, inside a git folder
//     whose HEAD was read;
//   - its path is ASCII, so no Unicode form git may fold reads it otherwise;
//   - no folder between it and root holds a .git entry (a nested repository
//     or a submodule's folder);
//   - a rule of the work tree's own ignore files names it: the .gitignore of
//     root and of each folder above it, and info/exclude in the common git
//     folder, matched by package gitignore (both case readings).
//
// One file's answer depends on the other listed files only through a
// refusal: every folder above it is read, and a rule decides only paths
// under its own folder. TreeWalk asks once per walk, after the listing, and
// every reader takes the walk's answer: the before-call digest, the run
// table and the Stop's compare.
//
// by is the decision's own deadline, read on now, earlier than the walk's
// (asideReserve): it is asked before each folder's reads, before the index
// is read, inside the index's checksum and entries (gitindex.ParseBy), and
// once per 256 listed files. Past it the answer is nil, so the walk keeps
// the table it has without the decision: the decision can cost a walk its
// aside rows, never its table. The index read itself, at most
// gitindex.MaxSize bytes, is one step and is not cut.
//
// Fail closed whole: nil, which sets no file aside and is the reading before
// files were set aside, where any name of gitEnvNames is present (asked
// first, before any read); past by; where root has no git folder or
// GitDirsErr refuses it; where an ignore file, info/exclude, HEAD or the
// index is a link, is not a regular file, cannot be stat'd or read, is over
// its reader's cap, or is refused by its reader; where HEAD is absent or
// holds neither a ref nor an object name; and where a folder's .git entry
// cannot be stat'd. Whole and not per folder: a negation in one folder's
// file can re-include a file a parent's rule names. No reason is kept, so a
// walk refused here reads as every other.
//
// Read, in memory, nothing kept: info/exclude, then the .gitignore of root
// and of each folder above a listed file, parents first (a rule in a folder
// decides only paths under it, so no other ignore file can change an
// answer), each such folder's .git entry, and, where any of those holds a
// rule, HEAD and the index. A folder's .gitignore is not read where the
// files read before it ignore that folder in both case readings: git reads
// none there, and no answer here would, since Set.reading decides each
// folder above a path before it loads that folder's file and stops at an
// ignored one. So an ignore file there that is a link, over its cap or
// refused no longer refuses the walk. The root's file is always read:
// Ignored of "" is false.
// core.excludesFile and every git config are never read: a path only they
// ignore stays deciding.
func gitIgnored(root string, rels []string, by time.Time, now func() time.Time) []bool {
	for _, name := range gitEnvNames {
		if _, present := os.LookupEnv(name); present {
			return nil
		}
	}
	if len(rels) == 0 {
		return nil
	}
	past := func() bool { return now().After(by) }
	gitDir, commonDir, err := baseline.GitDirsErr(root)
	if err != nil {
		return nil
	}
	dirs := foldersAbove(rels)
	rules := 0 // patterns read, over every ignore file and info/exclude
	// info/exclude first: it can ignore a folder too.
	data, present, ok := gitFile(filepath.Join(commonDir, "info", "exclude"), gitignore.MaxFile)
	if !ok {
		return nil
	}
	var exclude *gitignore.Rules
	if present {
		if exclude, err = gitignore.Parse("", data); err != nil {
			return nil
		}
		rules += exclude.Len()
	}
	set, err := gitignore.NewSet(exclude, nil)
	if err != nil {
		return nil
	}
	// Parents first (foldersAbove), so the set asked of a folder holds each
	// file above.
	nested := map[string]bool{}
	for _, dir := range dirs {
		if past() {
			return nil
		}
		at := filepath.Join(root, filepath.FromSlash(dir))
		if !set.Ignored(dir, true) {
			data, present, ok = gitFile(filepath.Join(at, ".gitignore"), gitignore.MaxFile)
			if !ok {
				return nil
			}
			if present {
				rs, err := gitignore.Parse(dir, data)
				if err != nil || set.Add(rs) != nil {
					return nil
				}
				rules += rs.Len()
			}
		}
		if dir == "" {
			continue
		}
		switch _, err := os.Lstat(filepath.Join(at, ".git")); {
		case err == nil:
			nested[dir] = true
		case !errors.Is(err, fs.ErrNotExist):
			return nil
		}
	}
	// No pattern anywhere: nothing is aside, and HEAD and the index are not
	// read. Counted by pattern, not by file: git init writes an info/exclude
	// of comments only, and a .gitignore may hold no pattern.
	if rules == 0 {
		return nil
	}
	// HEAD and the index before the matcher: a listed path the index holds
	// is never matched, so a tracked file costs the index's look-up
	// (Index.Holds) and no pattern.
	head, present, ok := gitFile(filepath.Join(gitDir, "HEAD"), baseline.MaxGitFileBytes)
	if !ok || !present || !headForm(head) || past() {
		return nil
	}
	data, present, ok = gitFile(filepath.Join(gitDir, "index"), gitindex.MaxSize)
	if !ok {
		return nil
	}
	var idx *gitindex.Index
	if present {
		if idx, err = gitindex.ParseBy(data, past); err != nil {
			return nil
		}
	}
	aside := make([]bool, len(rels))
	some := false
	for i, rel := range rels {
		if i&255 == 0 && past() {
			return nil
		}
		if (idx != nil && idx.Holds(rel)) || !asciiPath(rel) || underNested(rel, nested) {
			continue
		}
		if set.Ignored(rel, false) {
			aside[i], some = true, true
		}
	}
	if !some {
		return nil
	}
	return aside
}

// foldersAbove is root's own folder, "", and each folder above a path of
// rels, slashed, sorted. A folder's name is a prefix of its children's, so
// it sorts before them: parents first.
func foldersAbove(rels []string) []string {
	folders := map[string]bool{"": true}
	for _, rel := range rels {
		for cut := strings.LastIndexByte(rel, '/'); cut > 0; cut = strings.LastIndexByte(rel[:cut], '/') {
			if folders[rel[:cut]] {
				break // its folders above are in already
			}
			folders[rel[:cut]] = true
		}
	}
	dirs := make([]string, 0, len(folders))
	for dir := range folders {
		dirs = append(dirs, dir)
	}
	slices.Sort(dirs)
	return dirs
}

// gitFile is the regular file at p, read whole up to max bytes through
// regfile.ReadNoLink. present is false, with ok, where its Lstat finds
// nothing there (fs.ErrNotExist, which only that Lstat gives); ok is false
// where p is a link or not a regular file, where it cannot be stat'd or
// read, where the name was given to another file or became a link between
// the Lstat and the open, and over max.
func gitFile(p string, max int64) (data []byte, present, ok bool) {
	b, err := regfile.ReadNoLink(p, max)
	switch {
	case err == nil:
		return b, true, true
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, true
	}
	return nil, true, false
}

// asciiPath reports whether rel holds no byte above 0x7f.
func asciiPath(rel string) bool {
	for i := 0; i < len(rel); i++ {
		if rel[i] > 0x7f {
			return false
		}
	}
	return true
}

// underNested reports whether a folder above rel holds a .git entry.
func underNested(rel string, nested map[string]bool) bool {
	if len(nested) == 0 {
		return false
	}
	for i := 0; i < len(rel); i++ {
		if rel[i] == '/' && nested[rel[:i]] {
			return true
		}
	}
	return false
}

// headForm reports whether data is a HEAD file git writes: "ref: " and a
// name, or an object name of 40 or 64 lower-case hex digits, each with one
// closing newline or none.
func headForm(data []byte) bool {
	text := strings.TrimSuffix(string(data), "\n")
	if strings.ContainsAny(text, "\n\x00") {
		return false
	}
	if ref, ok := strings.CutPrefix(text, "ref: "); ok {
		return ref != ""
	}
	if len(text) != 40 && len(text) != 64 {
		return false
	}
	for i := 0; i < len(text); i++ {
		if ch := text[i]; !('0' <= ch && ch <= '9' || 'a' <= ch && ch <= 'f') {
			return false
		}
	}
	return true
}
