# CRIT-4: a file that comes with a clone names no place outside it. One break
# per reader: HEAD and its ref, the digests, the index an impact answer rests
# on, and the .git and commondir pointers.
G = "cmd/rashomon/headcommit.go"
HEAD = "TestCRIT4_HeadIsACommitOfThisRepository"
m("CRIT-4 a ref is followed out of the git directory", G,
  "\t\tif !fs.ValidPath(ref) || !filepath.IsLocal(filepath.FromSlash(ref)) {\n",
  "\t\tif false && (!fs.ValidPath(ref) || !filepath.IsLocal(filepath.FromSlash(ref))) {\n", HEAD)
m("CRIT-4 a text that is no hash is a commit", G,
  "\tif len(h) < 12 || strings.Trim(h, \"0123456789abcdef\") != \"\" {\n", "\tif len(h) < 12 {\n", HEAD)
m("CRIT-4 HEAD is read whatever its size", G,
  "\"HEAD\"), maxRefBytes)\n", "\"HEAD\"), maxRefBytes<<10)\n", HEAD)
m("CRIT-4 a ref is read whatever its size", G,
  "filepath.FromSlash(ref)), maxRefBytes); err == nil {\n", "filepath.FromSlash(ref)), maxRefBytes<<10); err == nil {\n", HEAD)
m("CRIT-4 an impact answer reads outside the root", "cmd/rashomon/mcp_impact.go",
  "|| !fs.ValidPath(f) || !filepath.IsLocal(filepath.FromSlash(f)) {\n", "|| false && !filepath.IsLocal(f) {\n",
  "TestCRIT4_ImpactReadsNoFileOutsideTheRoot")
m("CRIT-4 the digests vouch for a file outside the root", "internal/platform/digests.go",
  "\t\tif !fs.ValidPath(rel) || !filepath.IsLocal(filepath.FromSlash(rel)) {\n",
  "\t\tif false && !fs.ValidPath(rel) {\n", "TestCRIT4_ADigestOutsideTheRootVouchesForNothing")
B = "internal/baseline/repoid.go"
PTR = "TestCRIT4_APointerNamesAGitDirectory"
m("CRIT-4 a .git file names a network share", B,
  "\t\tif networkPath(rest) || climbsAstray(rest) {\n", "\t\tif climbsAstray(rest) {\n", PTR)
m("CRIT-4 a .git file climbs to any directory", B,
  "\t\tif networkPath(rest) || climbsAstray(rest) {\n", "\t\tif false && climbsAstray(rest) || networkPath(rest) {\n", PTR)
m("CRIT-4 a commondir file names a network share", B,
  "\t\tif networkPath(common) {\n", "\t\tif false && networkPath(common) {\n", PTR)
m("CRIT-4 a worktree of a bare repository is refused", B,
  "|| e == \"worktrees\" || ", "|| ", PTR)
