# W10 (Wave IX-C), pgraph's own module: the digests' lines, a link in the tree,
# and a state directory that is none. The pgraph module's tests judge these.
MODULE = "pgraph"
S, WK = "pgraph/syncroot.go", "pgraph/walk.go"
MA, H, CM = "pgraph/cmd/pgraph/main.go", "pgraph/cmd/pgraph/hook.go", "pgraph/cmd/pgraph/compact.go"
ONE, LINKED = "TestW9C_M2_AFileLinkedInItsOwnPackageHasOneLine", "TestW9C_L2_ALinkedStateDirCostsNoLoadTwice"
NOPIPE = "TestW9C_L2_AStateDirThatIsANamedPipeHoldsNoSync"
GONE = "TestW9C_C2_ATreeRefusedForALinkIsAnotherTreeOnceItIsGone"

m("W10 a digest line given twice is written twice", S, "slices.Compact(lines)", "slices.Clip(lines)", ONE)
m("W10 two sums of one path are written as one", S, "slices.Compact(lines)", "slices.CompactFunc(lines, func(a, b digestLine) bool { return a.path == b.path && a.pkg == b.pkg })", ONE)
m("W10 a file of two packages has either order", S, "return lines[i].pkg < lines[j].pkg", "return false", "TestW9C_M2_AFileOfTwoPackagesHasOneOrder")
m("W10 a linked go.mod is the machine's failure", S, '&LoadError{[]string{gomod + " is not a regular file, so its module cannot be synced"}}', 'errors.New(gomod + " is not a regular file, so its module cannot be synced")', GONE)
m("W10 a file in a link's place is the same tree", WK, "if d.Type()&fs.ModeSymlink != 0 {", "if false && d.Type()&fs.ModeSymlink != 0 {", GONE)
m("W10 a state directory's open waits on a pipe", MA, "if !fi.IsDir() {", "if false && !fi.IsDir() {", NOPIPE)
m("W10 a state directory that is none reads as not there", MA, 'return nil, fmt.Errorf("%s is not a directory", pgraph.StateDir)', "return nil, fs.ErrNotExist", NOPIPE)
m("W10 a state directory linked out costs a load", MA, "} else if !errors.Is(err, fs.ErrNotExist) {", "} else if false && !errors.Is(err, fs.ErrNotExist) {", LINKED)
m("W10 a refusal is not remembered through a link", H, "if sd, serr := stateDir(root, false); serr == nil {", "if fi, lerr := os.Lstat(dir); lerr != nil || !fi.IsDir() {\n\t\t} else if sd, serr := stateDir(root, false); serr == nil {", LINKED)
m("W10 a compaction of no log succeeds", CM, 'return 0, 0, fmt.Errorf("there is no %s here, so nothing to compact; pgraph sync <root> writes one", name)', "return 0, 0, nil", "TestW9C_L13_ACompactionOfNoLogSaysSo")
