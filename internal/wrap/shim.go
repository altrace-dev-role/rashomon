package wrap

import "strings"

// Call is one command the journal holds.
type Call struct {
	Argv []string
	Dir  string
	// Exit is nil when the call left no status: it was killed, or runs still.
	Exit *int
	At   int64 // Unix milliseconds
	seq  int64
}

// Journal is the commands run through the shims.
type Journal struct {
	Calls []Call
	// Cut is true when some could not be read.
	Cut bool
}

// line is the call as a shell line that means exactly its words.
func (c Call) line() string {
	q := make([]string, len(c.Argv))
	for i, a := range c.Argv {
		q[i] = quote(a)
	}
	return strings.Join(q, " ")
}

// quote is s as one word of a POSIX shell.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
