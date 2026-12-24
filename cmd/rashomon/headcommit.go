package main

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// noCommit is the commit an index is keyed at where there is none to read.
const noCommit = "C1"

// headCommit is the repository's HEAD, short, read from .git without
// running git: HEAD from the git directory, a branch ref from the common
// directory's refs or packed-refs, so a worktree names its own branch's
// commit (W-M1.8); C1 when root is not a repository. A refused read of the
// .git pointer or commondir (baseline.GitDirsErr: not a regular file, over
// baseline.MaxGitFileBytes) is the error, so graph index fails loud rather
// than index a repository at the commit of none.
//
// What HEAD holds is the repository's word: a ref that is no path inside the
// git directory (one with a .., one from the root) is not followed, HEAD and
// the ref are read capped, and a text that is no commit's hash is never the
// answer, which a line to the agent carries. Each of those is C1.
func headCommit(root string) (string, error) {
	gitDir, commonDir, err := baseline.GitDirsErr(root)
	switch {
	case errors.Is(err, baseline.ErrNotRepository):
		return noCommit, nil
	case err != nil:
		return "", err
	}
	head, err := regfile.ReadCapped(filepath.Join(gitDir, "HEAD"), maxRefBytes)
	if err != nil {
		return noCommit, nil
	}
	h := strings.TrimSpace(string(head))
	if ref, ok := strings.CutPrefix(h, "ref: "); ok {
		if !fs.ValidPath(ref) || !filepath.IsLocal(filepath.FromSlash(ref)) {
			return noCommit, nil
		}
		if b, err := regfile.ReadCapped(filepath.Join(commonDir, filepath.FromSlash(ref)), maxRefBytes); err == nil {
			h = strings.TrimSpace(string(b))
		} else {
			h = packedRef(filepath.Join(commonDir, "packed-refs"), ref)
		}
	}
	if len(h) < 12 || strings.Trim(h, "0123456789abcdef") != "" {
		return noCommit, nil
	}
	return h[:12], nil
}

// The most read of HEAD or a loose ref, one line each, and of packed-refs, a
// line for every ref of the repository.
const (
	maxRefBytes    = 4 << 10
	maxPackedBytes = 64 << 20
)

// packedRef is ref's hash in packed-refs, or "".
func packedRef(path, ref string) string {
	b, err := regfile.ReadCapped(path, maxPackedBytes)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		if hash, name, ok := strings.Cut(line, " "); ok && name == ref {
			return hash
		}
	}
	return ""
}
