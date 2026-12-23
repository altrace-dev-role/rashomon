package verify

import (
	"path"
	"strings"
)

// settled is p, a slashed path as a call named it, spelled the one way the
// class rules, covers and protect_path read: with no "." or ".." left inside
// it, and, where the call ran below its project, joined to the directory it
// ran in. ClassOf's root rules read the first segment, so `docs/../main.go`
// read as docs until it was cleaned, and 001.sql written from
// /repo/migrations read as a file of the project's root until it was joined.
//
// A relative path is joined only where the target then lies under project, so
// relativise strips it to the project's own spelling. One that climbs out of
// the project, or whose directory is not known to lie at or under it (no cwd,
// or one spelled through a symlink), stays relative to its call's directory,
// cleaned, its climb in front ("../x"): covers does not place it, placer.root
// reads it against the kept cwd, and protectOver reads it undecided. Pure over
// its strings, as relativise is.
func settled(p string, project, cwd *string) string {
	if p == "" {
		return p
	}
	if isRooted(p) {
		return cleanRooted(p)
	}
	p = path.Clean(p)
	if project == nil || cwd == nil {
		return p
	}
	proj, dir := cleanRooted(slashed(*project)), cleanRooted(slashed(*cwd))
	if _, below := under(dir, proj); !below && (dir != proj || !climbs(p)) {
		return p
	}
	joined := cleanRooted(dir + "/" + p)
	if _, in := under(joined, proj); !in {
		return p
	}
	return joined
}

// isRooted reports a slashed path that starts at a root on either system: a
// "/", or a drive letter and a "/".
func isRooted(p string) bool {
	return strings.HasPrefix(p, "/") || len(p) > 2 && p[1] == ':' && p[2] == '/' && isLetter(p[0])
}

// cleanRooted is path.Clean of a rooted path, keeping what Clean reads as an
// element or folds away: a drive letter, which a ".." may not climb over, and
// a UNC path's doubled slash.
func cleanRooted(p string) string {
	switch {
	case strings.HasPrefix(p, "//"):
		return "/" + path.Clean(p[1:])
	case !strings.HasPrefix(p, "/") && isRooted(p):
		return p[:2] + path.Clean(p[2:])
	}
	return path.Clean(p)
}
