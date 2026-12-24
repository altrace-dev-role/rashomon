package lang

import "path"

// GenericProgram reports whether name, a program as a command names it (a
// path is read by its base), is an interpreter: what it does is decided by
// the script or the text it is given, so that it ran says nothing of what
// ran. A lesson keyed on one would speak of every script at once.
//
// A closed switch, not a table: it costs no init, and a caller outside this
// package can ask about a name and has no way to list one (LANG-0).
func GenericProgram(name string) bool {
	switch path.Base(name) {
	case "python", "python3", "node", "deno", "bun", "ruby", "perl", "php", "Rscript",
		"bash", "sh", "zsh", "pwsh":
		return true
	}
	return false
}
