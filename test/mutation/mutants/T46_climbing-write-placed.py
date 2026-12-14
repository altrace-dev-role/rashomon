# T46 case 1 (internal/verify/written.go, design B3): a relative write that
# climbs out of its call's folder ("../") is placed where the call's kept
# working directory lands it, in the deepest key of the session, and only where
# that directory lies at or under a key. One break per predicate: what the path
# is joined to, the guard on the kept directory (as a whole, and each of its two
# halves: at a key, and under one), how a key is read (its trailing slash), when
# the keys are read, that the placement runs at all, that each of the two
# readers (writtenOf's add, and placed, which countIn reads) is handed the call,
# and the call that keeps no directory.
#
# written.go had no row before this file, so entryRoot, sessionKeys and the rest
# of the placer are still unmeasured by any mutant; only T46's own lines are
# measured here. Not a row: the `path == ".."` arm of climbs and its IsAbs arm,
# since a write named exactly ".." is no file and an absolute path never starts
# "../", so each break reads the same answer on every input a write can carry.
#
# The killers are the TestT46_ table of internal/verify/t46_climb_test.go: each
# case names the root writtenOf makes of one climbing path and what placed says.
# The guard rows' replacements keep `in` used or blanked, so every break builds.
W = "internal/verify/written.go"

m("T46 a climbing write is joined against the project, not the kept directory", W,
  '\tcwd := slashed(*d.CWD)\n', '\tcwd := slashed(*d.Project)\n', "TestT46_")
m("T46 the kept directory is placed whether or not it lies under a key", W,
  '\t\tif _, in := under(cwd, k); in || cwd == k {\n', '\t\tif _, in := under(cwd, k); in || cwd == k || true {\n', "TestT46_")
m("T46 the session's keys are read only for an absolute path", W,
  '\tif !pl.keysRead && (filepath.IsAbs(path) || climbs(path)) {\n', '\tif !pl.keysRead && filepath.IsAbs(path) {\n', "TestT46_")
m("T46 a climbing write is never read against the kept directory", W,
  '\tif abs, ok := climbed(path, d, pl.keys); ok {\n', '\tif abs, ok := climbed(path, d, pl.keys); false && ok {\n', "TestT46_")
m("T46 placed is not handed the write's call", W,
  '\t_, ok := pl.root(*w.Path, *p, w.decl)\n', '\t_, ok := pl.root(*w.Path, *p, nil)\n', "TestT46_")
m("T46 a call that keeps no working directory is read as if it kept one", W,
  '\tif d == nil || d.CWD == nil || !climbs(path) {\n', '\tif d == nil || !climbs(path) {\n', "TestT46_")
m("T46 writtenOf is not handed the write's call", W,
  '\t\t\tif root, ok = pl.root(*path, root, d); !ok {\n', '\t\t\tif root, ok = pl.root(*path, root, nil); !ok {\n', "TestT46_")
m("T46 a kept directory that is a key itself is not at the key", W,
  '\t\tif _, in := under(cwd, k); in || cwd == k {\n', '\t\tif _, in := under(cwd, k); in {\n', "TestT46_")
m("T46 a kept directory below a key is not under the key", W,
  '\t\tif _, in := under(cwd, k); in || cwd == k {\n', '\t\tif _, _ = under(cwd, k); cwd == k {\n', "TestT46_")
m("T46 a key's trailing slash is read as part of the key", W,
  '\t\tk = strings.TrimRight(slashed(k), "/")\n', '\t\tk = slashed(k)\n', "TestT46_")
