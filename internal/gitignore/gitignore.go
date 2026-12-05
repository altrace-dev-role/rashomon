// Package gitignore decides whether git leaves an untracked path out of
// "git status" by the worktree's .gitignore files and the repository's
// info/exclude (card IGN, draft). It reads bytes only and runs nothing: the
// caller reads each file and names the folder it sat in, and asks the index
// (package gitindex) whether a path is tracked, since gitignore(5) says
// "Files already tracked by Git are not affected".
//
// The rules follow gitignore(5) of git 2.48.1, PATTERN FORMAT, read on disk.
// Where that page is silent and git's own code was not read on disk, Parse
// refuses the whole file. A refusal leaves the caller with today's answer,
// which lists the path, so a refusal can hide nothing.
//
// core.ignoreCase is not read. Where it is true (the macOS default) git folds
// ASCII case when it matches; where it is false git does not. With a negated
// pattern the two readings can disagree in either direction, so Ignored says
// true only when both say ignored: git then ignores the path whichever value
// the repository holds. core.excludesFile is not read either: a path that
// only it ignores stays listed.
//
// Cost: a pattern runs as an NFA over its tokens, at most tokens times path
// bytes, never backtracking, so no ignore file can make a hook slow. Parse
// caps a file at MaxFile bytes and a pattern line at MaxPattern bytes.
package gitignore

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// MaxFile is the largest ignore file Parse reads; a larger one is refused
// whole. It equals gateinfer's MaxRead.
const MaxFile = 256 << 10

// MaxPattern is the longest pattern line Parse accepts. git has no such
// limit; it bounds the matcher's state set (added by this draft).
const MaxPattern = 4096

// Refusal says why Parse read none of a file. Line is 1-based, 0 when the
// whole file is refused.
type Refusal struct {
	Dir    string
	Line   int
	Reason string
}

func (rf *Refusal) Error() string {
	where := rf.Dir
	if where == "" {
		where = "root"
	}
	if rf.Line == 0 {
		return fmt.Sprintf("gitignore: %s: %s", where, rf.Reason)
	}
	return fmt.Sprintf("gitignore: %s line %d: %s", where, rf.Line, rf.Reason)
}

// Rules is one ignore file's patterns in file order.
type Rules struct {
	dir      string
	patterns []pattern
}

// Dir returns the folder the file sat in, "" for the root and info/exclude.
func (rs *Rules) Dir() string { return rs.dir }

// Len returns the number of patterns read.
func (rs *Rules) Len() int { return len(rs.patterns) }

type pattern struct {
	line    int
	negate  bool
	dirOnly bool
	noDir   bool
	prog    program
}

// Parse reads one ignore file whole or not at all. dir is the file's folder
// relative to the worktree root with '/' separators: "" for the root's
// .gitignore and for info/exclude.
func Parse(dir string, data []byte) (*Rules, error) {
	if dir != "" && !validRel(dir) {
		return nil, &Refusal{Dir: dir, Reason: "folder is not a clean relative path"}
	}
	if len(data) > MaxFile {
		return nil, &Refusal{Dir: dir, Reason: fmt.Sprintf("file over %d bytes", MaxFile)}
	}
	// The page says nothing of a byte order mark; git skips one by this
	// draft's memory of dir.c, not read on disk (refused, added by this
	// draft).
	if bytes.HasPrefix(data, []byte("\xef\xbb\xbf")) {
		return nil, &Refusal{Dir: dir, Line: 1, Reason: "byte order mark"}
	}
	rs := &Rules{dir: dir}
	lineNo := 0
	for len(data) > 0 {
		lineNo++
		raw := data
		if cut := bytes.IndexByte(data, '\n'); cut >= 0 {
			raw, data = data[:cut], data[cut+1:]
		} else {
			data = nil
		}
		pt, keep, why := parseLine(raw)
		if why != "" {
			return nil, &Refusal{Dir: dir, Line: lineNo, Reason: why}
		}
		if keep {
			pt.line = lineNo
			rs.patterns = append(rs.patterns, pt)
		}
	}
	return rs, nil
}

// parseLine reads one line. keep is false for a line that holds no pattern;
// why is set when the whole file must be refused.
func parseLine(raw []byte) (pattern, bool, string) {
	var pt pattern
	// NUL and carriage return: git's handling was not read on disk (refused,
	// added by this draft; the Q12 hardening may widen this).
	if bytes.IndexByte(raw, 0) >= 0 {
		return pt, false, "NUL byte"
	}
	if bytes.IndexByte(raw, '\r') >= 0 {
		return pt, false, "carriage return"
	}
	// "A blank line matches no files" and "A line starting with # serves as a
	// comment." Leading spaces are kept, so " #x" is a pattern.
	if len(raw) == 0 || raw[0] == '#' {
		return pt, false, ""
	}
	if len(raw) > MaxPattern {
		return pt, false, fmt.Sprintf("pattern line over %d bytes", MaxPattern)
	}
	// Case folding of bytes past ASCII depends on git's locale handling, not
	// read on disk (refused, added by this draft). Comments may hold any byte.
	for _, ch := range raw {
		if ch >= 0x80 {
			return pt, false, "byte outside ASCII in a pattern"
		}
	}
	body, ok := trimTrailingSpaces(raw)
	if !ok {
		return pt, false, "line ends in a lone backslash"
	}
	if len(body) == 0 {
		return pt, false, ""
	}
	// "An optional prefix "!" which negates the pattern"; "Put a backslash
	// ("\") in front of the first "!" for patterns that begin with a literal
	// "!"", which compile reads as an escaped byte.
	if body[0] == '!' {
		pt.negate = true
		body = body[1:]
	}
	switch {
	case len(body) == 0:
		return pt, false, "pattern is only \"!\""
	case len(body) == 1 && body[0] == '/':
		return pt, false, "pattern is only \"/\""
	case bytes.Contains(body, []byte("//")):
		return pt, false, "empty path segment \"//\""
	}
	// "If there is a separator at the end of the pattern then the pattern
	// will only match directories, otherwise the pattern can match both files
	// and directories."
	if body[len(body)-1] == '/' {
		pt.dirOnly = true
		body = body[:len(body)-1]
	}
	// "If there is a separator at the beginning or middle (or both) of the
	// pattern, then the pattern is relative to the directory level of the
	// particular .gitignore file itself. Otherwise the pattern may also match
	// at any level below the .gitignore level."
	pt.noDir = bytes.IndexByte(body, '/') < 0
	if !pt.noDir && body[0] == '/' {
		body = body[1:]
	}
	prog, why := compile(body)
	if why != "" {
		return pattern{}, false, why
	}
	pt.prog = prog
	return pt, true, ""
}

// trimTrailingSpaces applies "Trailing spaces are ignored unless they are
// quoted with backslash ("\")." The walk is git's trim as this draft
// remembers dir.c (to be checked in the Q12 hardening): a backslash keeps the
// next byte, only ' ' is trimmed, a tab stays. ok is false for a line ending
// in a lone backslash, where git keeps the line untrimmed; Parse refuses it.
func trimTrailingSpaces(line []byte) ([]byte, bool) {
	lastSpace := -1
	for idx := 0; idx < len(line); idx++ {
		switch line[idx] {
		case ' ':
			if lastSpace < 0 {
				lastSpace = idx
			}
		case '\\':
			idx++
			if idx == len(line) {
				return nil, false
			}
			lastSpace = -1
		default:
			lastSpace = -1
		}
	}
	if lastSpace >= 0 {
		return line[:lastSpace], true
	}
	return line, true
}

// Set holds the ignore files of one worktree.
type Set struct {
	exclude *Rules
	byDir   map[string]*Rules
}

// NewSet builds a Set from info/exclude, nil when that file is absent, and
// the worktree's .gitignore files, at most one per folder (Add).
func NewSet(exclude *Rules, files []*Rules) (*Set, error) {
	if exclude != nil && exclude.dir != "" {
		return nil, errors.New("gitignore: info/exclude must be parsed with folder \"\"")
	}
	st := &Set{exclude: exclude, byDir: make(map[string]*Rules, len(files))}
	for _, rs := range files {
		if err := st.Add(rs); err != nil {
			return nil, err
		}
	}
	return st, nil
}

// Add puts one folder's .gitignore into the set, so a caller can grow it as
// it reads, parents first, and ask Ignored of a folder before it reads that
// folder's file. A nil file, or a second file for one folder, is refused
// and leaves the set as it was.
func (st *Set) Add(rs *Rules) error {
	if rs == nil {
		return errors.New("gitignore: nil rules")
	}
	if _, dup := st.byDir[rs.dir]; dup {
		return fmt.Errorf("gitignore: two ignore files for folder %q", rs.dir)
	}
	st.byDir[rs.dir] = rs
	return nil
}

// Ignored reports whether git leaves the untracked path rel out of
// "git status" by these files: true only when the case-kept and the ASCII
// case-folded readings both say so. isDir tells whether rel is a folder, from
// Lstat, so a symlink is never a folder. rel must be clean and relative; any
// other value returns false, which lists the path.
func (st *Set) Ignored(rel string, isDir bool) bool {
	if !validRel(rel) {
		return false
	}
	return st.reading(rel, rel, isDir, false) && st.reading(rel, lowerASCII(rel), isDir, true)
}

// reading answers for one case reading. rel names the folders, so each
// folder's file is found by its name on disk; name is what is matched, rel
// itself or rel in ASCII lower case, of the same length. "It is not possible
// to re-include a file if a parent directory of that file is excluded.":
// each folder above rel is decided first, with the files loaded so far, and
// an ignored folder ends the walk, as git's prep_exclude does by this draft's
// memory of dir.c (to be checked in the Q12 hardening).
func (st *Set) reading(rel, name string, isDir, fold bool) bool {
	loaded := make([]*Rules, 0, 8)
	if root := st.byDir[""]; root != nil {
		loaded = append(loaded, root)
	}
	for idx := 0; idx < len(rel); idx++ {
		if rel[idx] != '/' {
			continue
		}
		if st.decide(loaded, name[:idx], true, fold) {
			return true
		}
		if rs := st.byDir[rel[:idx]]; rs != nil {
			loaded = append(loaded, rs)
		}
	}
	return st.decide(loaded, name, isDir, fold)
}

// decide applies the order of precedence: "within one level of precedence,
// the last matching pattern decides the outcome"; .gitignore files come
// "with patterns in the higher level files being overridden by those in lower
// level files down to the directory containing the file", so the deepest file
// is asked first; "Patterns read from $GIT_DIR/info/exclude" come after them.
// The first pattern found decides: a negated one means not ignored.
func (st *Set) decide(loaded []*Rules, name string, isDir, fold bool) bool {
	base := name[strings.LastIndexByte(name, '/')+1:]
	for idx := len(loaded) - 1; idx >= 0; idx-- {
		rs := loaded[idx]
		// "These patterns match relative to the location of the .gitignore
		// file." Every loaded file sits in a folder above name.
		under := name
		if rs.dir != "" {
			under = name[len(rs.dir)+1:]
		}
		if hit, negate := rs.last(under, base, isDir, fold); hit {
			return !negate
		}
	}
	if st.exclude != nil {
		if hit, negate := st.exclude.last(name, base, isDir, fold); hit {
			return !negate
		}
	}
	return false
}

// last returns whether a pattern of the file matches, and whether the last
// one that does is negated.
func (rs *Rules) last(under, base string, isDir, fold bool) (bool, bool) {
	for idx := len(rs.patterns) - 1; idx >= 0; idx-- {
		pt := &rs.patterns[idx]
		if pt.dirOnly && !isDir {
			continue
		}
		subject := under
		if pt.noDir {
			subject = base
		}
		if pt.prog.matches(subject, fold) {
			return true, pt.negate
		}
	}
	return false, false
}

// validRel reports whether rel is a clean path relative to the worktree root:
// '/' separators, no empty, "." or ".." segment, no NUL.
func validRel(rel string) bool {
	if rel == "" || strings.IndexByte(rel, 0) >= 0 {
		return false
	}
	for _, seg := range strings.Split(rel, "/") {
		switch seg {
		case "", ".", "..":
			return false
		}
	}
	return true
}

// lowerASCII folds 'A' to 'Z' only, as git's ASCII case folding does.
func lowerASCII(text string) string {
	for idx := 0; idx < len(text); idx++ {
		if ch := text[idx]; 'A' <= ch && ch <= 'Z' {
			buf := []byte(text)
			for pos := idx; pos < len(buf); pos++ {
				buf[pos] = lowerByte(buf[pos])
			}
			return string(buf)
		}
	}
	return text
}

func lowerByte(ch byte) byte {
	if 'A' <= ch && ch <= 'Z' {
		return ch + ('a' - 'A')
	}
	return ch
}
