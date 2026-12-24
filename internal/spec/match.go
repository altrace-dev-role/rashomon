package spec

import (
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MatchPath reports whether pattern covers rel, a project-relative,
// slash-separated, cleaned path: the one matcher for Rule.Paths,
// Gate.AppliesTo and Rule.InvalidatedBy, and, as MatchExclude, for
// Rule.ExcludePaths.
//
//   - `*` matches any run within one segment, `?` one character, and a
//     segment that is `**` zero or more whole segments; `**` inside a
//     segment is two stars. There are no character classes and no negation:
//     `[`, `]` and `!` are plain characters. Matching is case-sensitive,
//     except where foldCase holds.
//   - A pattern matches a path when it matches the path or one of its parent
//     directories, gitignore's rule: a pattern that names a directory covers
//     what is under it.
//   - A pattern with no slash, or whose only slash is trailing, matches any
//     one segment: the basename or any parent directory ("docs" and "docs/"
//     cover x/docs/b.md, "*.md" covers it by its basename).
//   - A leading slash, or a slash inside the pattern, anchors it to the
//     project root ("internal/*.go" does not cover x/internal/a.go).
//
// An empty pattern, a pattern with an empty, "." or ".." segment, and a rel
// that is empty, absolute or not cleaned match nothing.
//
// The cost is bounded by the segments of the pattern times the segments of
// the path, whatever the pattern (W7-Audit-3 M1: a recursion over each `**`
// once took time that grew as the binomial of the two), and Parse caps a
// spec file's patterns besides (MaxPatternBytes, MaxGlobstars).
func MatchPath(pattern, rel string) bool { return matchPath(pattern, rel, foldCase) }

// MatchExclude is MatchPath for one of a rule's ExcludePaths: the same
// patterns, with case told apart on every system (W7C-Diff-1 #4). A pattern
// that takes a path out of a rule is the one place where matching more
// protects less: on a volume that tells case apart, `secrets/README.md`
// folded took `secrets/readme.md`, another file, out of the rule over
// `secrets/**`. Read in its exact case, an exclusion written in another case
// than the file's is not honoured, and the file stays under its rule.
func MatchExclude(pattern, rel string) bool { return matchPath(pattern, rel, false) }

func matchPath(pattern, rel string, fold bool) bool {
	if !cleanSegments(rel) {
		return false
	}
	anchored := strings.HasPrefix(pattern, "/")
	pat := strings.TrimSuffix(strings.TrimPrefix(pattern, "/"), "/")
	if !cleanSegments(pat) {
		return false
	}
	if !anchored && !strings.Contains(pat, "/") {
		for rest, more := rel, true; more; {
			var seg string
			seg, rest, more = strings.Cut(rest, "/")
			if matchSegment(pat, seg, fold) {
				return true
			}
		}
		return false
	}
	return matchSegments(pat, rel, fold)
}

// foldCase is whether two paths that differ only in case name one file: true
// on the systems whose default filesystem folds case, darwin and windows
// (W7-Audit-3 M4). There a pattern covers a path written in another case, so
// a protect_path rule over `secrets/**` is not passed by writing `Secrets/x`,
// which is the same file on that disk. It is simple case folding, rune by
// rune; a volume formatted case-sensitive on those systems is matched too
// widely, which protects more and never less, since what a rule leaves out is
// never folded (MatchExclude), and Unicode normalization is not folded (a
// known limit).
var foldCase = runtime.GOOS == "darwin" || runtime.GOOS == "windows"

// MaxGlobstars caps the `**` segments of one path pattern in a spec file;
// its bytes are capped by MaxPatternBytes, as a regular expression's are.
const MaxGlobstars = 16

// globs reads a list of path patterns (paths, exclude_paths, invalidated_by,
// a gate's applies_to): plain text within the two caps. MatchPath's cost no
// longer depends on them; they bound what one untrusted file can ask of it.
func (r *reader) globs(n *node) []string {
	return list(r, n, func(n *node) string {
		s := r.plain(n)
		switch {
		case r.err != nil:
		case len(s) > MaxPatternBytes:
			r.fail(ReasonPatternLong, MaxPatternBytes)
		case globstars(s) > MaxGlobstars:
			r.fail(ReasonPatternComplex, MaxGlobstars)
		default:
			return s
		}
		return ""
	})
}

// globstars counts the segments of pattern that are `**`.
func globstars(pattern string) (n int) {
	for rest, more := pattern, true; more; {
		var seg string
		if seg, rest, more = strings.Cut(rest, "/"); seg == "**" {
			n++
		}
	}
	return n
}

// Covers reports whether one of the rule's Paths covers path and none of its
// ExcludePaths does, in its exact case (MatchExclude); a rule with no Paths
// covers no path.
func (r Rule) Covers(path string) bool {
	for _, p := range r.ExcludePaths {
		if MatchExclude(p, path) {
			return false
		}
	}
	for _, p := range r.Paths {
		if MatchPath(p, path) {
			return true
		}
	}
	return false
}

// cleanSegments reports whether p is a non-empty, relative path whose every
// segment is non-empty and neither "." nor ".."; it walks p with
// strings.Cut and allocates nothing (card SPEC-RULES1, D210).
func cleanSegments(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") {
		return false
	}
	for rest, more := p, true; more; {
		var seg string
		seg, rest, more = strings.Cut(rest, "/")
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// matchSegments reports whether pat matches segs or a leading run of its
// whole segments (the path or one of its parent directories), `**` taking
// zero or more segments. Both arguments are slash-joined clean segment
// strings, walked with strings.Cut. It is matchSegment's walk one level up:
// it backtracks only to the last `**`, which then takes one segment more, so
// it tries each pattern segment against each path segment once per place the
// last `**` can end, and holds nothing but the two places.
func matchSegments(pat, segs string, fold bool) bool {
	held, star, mark := false, "", ""
	for pat != "" && segs != "" {
		head, rest, _ := strings.Cut(pat, "/")
		seg, segRest, _ := strings.Cut(segs, "/")
		if head != "**" {
			switch {
			case matchSegment(head, seg, fold):
				pat, segs = rest, segRest
			case !held:
				return false
			default:
				_, mark, _ = strings.Cut(mark, "/")
				pat, segs = star, mark
			}
			continue
		}
		held, star, mark = true, rest, segs
		pat = rest
	}
	// The path ran out first: what is left of the pattern may take nothing.
	for pat != "" {
		h, r, _ := strings.Cut(pat, "/")
		if h != "**" {
			return false
		}
		pat = r
	}
	return true
}

// matchSegment matches one segment against one pattern segment: `*` any run
// of characters, `?` exactly one, every other character itself, or itself in
// another case under fold. It is the linear wildcard match, backtracking only
// to the last star.
func matchSegment(pat, seg string, fold bool) bool {
	p, s := 0, 0
	star, mark := -1, 0
	for s < len(seg) {
		r, n := utf8.DecodeRuneInString(seg[s:])
		switch {
		case p < len(pat) && pat[p] == '*':
			star, mark = p, s
			p++
			continue
		case p < len(pat) && pat[p] == '?':
			p, s = p+1, s+n
			continue
		}
		if w := literal(pat[p:], r, fold); w > 0 {
			p, s = p+w, s+n
			continue
		}
		if star < 0 {
			return false
		}
		_, m := utf8.DecodeRuneInString(seg[mark:])
		mark += m
		p, s = star+1, mark
	}
	for p < len(pat) && pat[p] == '*' {
		p++
	}
	return p == len(pat)
}

// literal is the width of pat's first rune when it is r, or r in another
// case under fold; 0 when it is neither, or pat is empty.
func literal(pat string, r rune, fold bool) int {
	if strings.HasPrefix(pat, string(r)) {
		return utf8.RuneLen(r)
	}
	if !fold {
		return 0
	}
	first, n := utf8.DecodeRuneInString(pat)
	if first == utf8.RuneError {
		return 0
	}
	for c := unicode.SimpleFold(first); c != first; c = unicode.SimpleFold(c) {
		if c == r {
			return n
		}
	}
	return 0
}
