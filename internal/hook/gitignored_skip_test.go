package hook

import (
	"path/filepath"
	"slices"
	"testing"
)

// ignSkipWant fails t unless gitIgnored answers want for rels in dir.
func ignSkipWant(t *testing.T, dir string, rels []string, want []bool) {
	t.Helper()
	if got := gitIgnored(dir, rels, ignBy, ignNow); !slices.Equal(got, want) {
		t.Errorf("gitIgnored = %v, want %v", got, want)
	}
}

// TestOWE5_AnIgnoreFileInsideAnIgnoredFolderIsNotRead: a .gitignore inside
// a folder the rules read before it ignore in both case readings is not
// read, as git reads none there, so a link there no longer refuses the walk
// and every answer is as before: build/.gitignore cannot re-include
// build/keep.txt (probe A), and a tracked file there stays listed (probe
// B). info/exclude is read first, since it can ignore a folder too. A
// folder ignored in the folded reading only still has its file read, so a
// link there still refuses. Break: read every folder file, read
// info/exclude after the folders, or skip on one case reading, and this
// fails.
func TestOWE5_AnIgnoreFileInsideAnIgnoredFolderIsNotRead(t *testing.T) {
	rels := []string{"keep.go", "build/x", "build/sub/y"}
	t.Run("a linked .gitignore inside an ignored folder", func(t *testing.T) {
		dir := ignRepo(t, map[string]string{".gitignore": "build/\n", "rules.txt": "keep.go\n", "build/x": "", "build/sub/y": ""}, nil)
		ignLink(t, filepath.Join("..", "rules.txt"), filepath.Join(dir, "build", ".gitignore"))
		ignLink(t, filepath.Join("..", "..", "rules.txt"), filepath.Join(dir, "build", "sub", ".gitignore"))
		ignSkipWant(t, dir, rels, []bool{false, true, true})
	})
	t.Run("a folder info/exclude ignores", func(t *testing.T) {
		dir := ignRepo(t, map[string]string{".git/info/exclude": "build/\n", "rules.txt": "keep.go\n", "build/x": "", "build/sub/y": ""}, nil)
		ignLink(t, filepath.Join("..", "rules.txt"), filepath.Join(dir, "build", ".gitignore"))
		ignSkipWant(t, dir, rels, []bool{false, true, true})
	})
	t.Run("no re-include inside an ignored folder", func(t *testing.T) {
		dir := ignRepo(t, map[string]string{".gitignore": "build/\n", "build/.gitignore": "!keep.txt\n", "build/keep.txt": "", "build/t.go": ""},
			ignIndex(ignEntry{"build/t.go", 0}))
		ignSkipWant(t, dir, []string{"build/keep.txt", "build/t.go"}, []bool{true, false})
	})
	t.Run("a folder ignored in the folded reading only", func(t *testing.T) {
		dir := ignRepo(t, map[string]string{".gitignore": "Build/\n", "rules.txt": "keep.go\n", "build/x": ""}, nil)
		ignLink(t, filepath.Join("..", "rules.txt"), filepath.Join(dir, "build", ".gitignore"))
		ignWantNil(t, dir, []string{"keep.go", "build/x"})
	})
}
