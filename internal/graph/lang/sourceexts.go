package lang

import "slices"

// sourceExts are the file extensions that Day-0 source scanning counts when
// a repository has no index yet. Kept here under internal/graph/lang so
// LANG-0 has a single place for language extension lists.
var sourceExts = [...]string{
	".c", ".cc", ".cpp", ".cs", ".ex", ".go", ".java", ".js", ".jsx", ".kt",
	".php", ".py", ".rb", ".rs", ".scala", ".sh", ".sql", ".swift", ".ts", ".tsx",
}

// IsSourceExt reports whether ext (lowercase, with leading dot) names a
// source file counted by Day-0 repository scanning.
func IsSourceExt(ext string) bool {
	return slices.Contains(sourceExts[:], ext)
}
