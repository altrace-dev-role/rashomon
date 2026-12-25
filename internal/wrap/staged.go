package wrap

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// ErrDiff reports a staged diff that is not in the form StagedDiff asks for.
var ErrDiff = errors.New("wrap: staged diff")

// StagedDiff is git's arguments for the staged change in the form
// PreCommitCheck reads: a raw record of each path, then the patches in the same
// order. Every setting that changes how a diff prints is overridden, the
// person's and the repository's: one line of a .gitmodules leaves a submodule's
// change out of a diff, and nothing then says that it was staged.
func StagedDiff() []string {
	return []string{"diff", "--cached", "--raw", "--patch", "-z", "-U0", "--no-renames", "--no-ext-diff", "--no-textconv",
		"--no-color", "--full-index", "--submodule=short", "--ignore-submodules=none"}
}

// diffFailed is what a hook prints after the output of a git that failed
// (AddPreCommit). git ends every line of a patch, so a diff with this at its
// end is not one of git's, wherever git stopped.
const diffFailed = "x"

// gitLink and gitModule are the modes git gives an entry that is not a file:
// its patch holds a link's target or a commit's name, which no code rule reads.
const (
	gitLink   = "120000"
	gitModule = "160000"
)

// staged reads the output of git with StagedDiff's arguments.
func (w *watch) staged(data []byte) ([]Change, error) {
	bad := func(format string, a ...any) ([]Change, error) {
		return nil, fmt.Errorf("%w: "+format, append([]any{ErrDiff}, a...)...)
	}
	var cs []Change
	// owner is the record each patch is of. A path that turned from a file to a
	// link is one record and two patches: git splits it into a deletion and a
	// creation.
	var owner []int
	var code [][2]bool // by record, whether each side is a file with content
	hits := func(c int, text string) map[string]int {
		n := w.hits(cs[c].Path, []byte(text))
		cs[c].unread = cs[c].unread || uncounted(n)
		return n
	}
	for len(data) > 0 && data[0] == ':' {
		h, rest, ok := bytes.Cut(data, []byte{0})
		p, rest, named := bytes.Cut(rest, []byte{0})
		f := strings.Fields(string(h[1:]))
		if !ok || !named || len(f) != 5 || !within(string(p)) {
			return bad("record %d is not one path's", len(cs)+1)
		}
		op, n := Modified, 1
		switch f[4] {
		case "A":
			op = Created
		case "D":
			op = Deleted
		case "M":
		case "T":
			n = 2
		default:
			return bad("record %d has status %q", len(cs)+1, f[4])
		}
		for range n {
			owner = append(owner, len(cs))
		}
		file := func(mode string) bool { return mode != gitLink && mode != gitModule }
		cs, code, data = append(cs, Change{Path: string(p), Op: op}), append(code, [2]bool{file(f[0]), file(f[1])}), rest
	}
	if len(data) == 0 && len(cs) == 0 {
		return nil, nil
	}
	if len(cs) == 0 || len(data) == 0 || data[0] != 0 {
		return bad("no list of paths before the patches")
	}
	if data[len(data)-1] != '\n' {
		return bad("the last patch stops short of its line's end")
	}
	ps, ok := patches(string(data[1:]))
	if !ok || len(ps) != len(owner) {
		return bad("%d patches for %d paths", len(ps), len(cs))
	}
	net := make([]map[string]int, len(cs))
	for i, p := range ps {
		c := owner[i]
		if !code[c][1] {
			// It is a link or a module now, which no code rule reads, whatever
			// the file it took the place of held.
			continue
		}
		cs[c].unread = cs[c].unread || p.binary && cs[c].Op != Deleted
		for _, h := range p.hunks {
			if code[c][0] {
				net[c] = tally(net[c], hits(c, h.removed), -1)
			}
			net[c] = tally(net[c], hits(c, h.added), 1)
		}
	}
	for i := range cs {
		cs[i].added = more(nil, net[i])
	}
	return cs, nil
}

func tally(sum, n map[string]int, sign int) map[string]int {
	for r, k := range n {
		if sum == nil {
			sum = map[string]int{}
		}
		sum[r] += sign * k
	}
	return sum
}

// patch is one file's part of a diff.
type patch struct {
	binary bool
	hunks  []hunk
}

// hunk is the lines one hunk takes out and puts in.
type hunk struct{ removed, added string }

// patches splits a diff into its files' parts, false when a line comes before
// the first header. A line of a hunk opens with one of "+-\ ", so no content is
// taken for a header.
func patches(text string) (out []patch, ok bool) {
	// The two sides of the hunk being read, kept at its end: a string grown by
	// += is copied for every line, so one staged file of a few megabytes would
	// hold the commit for minutes.
	inHunk := false
	var removed, added strings.Builder
	end := func() {
		if !inHunk {
			return
		}
		p := &out[len(out)-1]
		p.hunks = append(p.hunks, hunk{removed: removed.String(), added: added.String()})
		removed.Reset()
		added.Reset()
		inHunk = false
	}
	for l := range strings.Lines(text) {
		if strings.HasPrefix(l, "diff --git ") {
			end()
			out = append(out, patch{})
			continue
		}
		if len(out) == 0 {
			return nil, false
		}
		p := &out[len(out)-1]
		switch {
		case strings.HasPrefix(l, "@@ "):
			end()
			inHunk = true
		case !inHunk:
			p.binary = p.binary || strings.HasPrefix(l, "Binary files ")
		case l[0] == '+':
			added.WriteString(l[1:])
		case l[0] == '-':
			removed.WriteString(l[1:])
		}
	}
	end()
	return out, true
}
