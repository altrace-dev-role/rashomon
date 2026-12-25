# W10 (Wave IX-C), the platform reader's deadline, its walk file first, and a
# file that two packages share.
B, PR, D = "internal/platform/boundary.go", "internal/platform/read.go", "internal/platform/digests.go"
CGO, HASH = "TestW9C_L3_TheLookForCgoEndsAtTheDeadline", "TestW9C_L3_HashingEndsAtTheDeadline"

m("W10 the look for cgo asks no deadline", B, "\t\tif err := ctx.Err(); err != nil {\n\t\t\treturn nil, err\n\t\t}\n", "", CGO)
m("W10 a look for cgo cut short says what it found", B, "if err := ctx.Err(); err != nil {\n\t\t\treturn nil, err", "if err := ctx.Err(); err != nil {\n\t\t\treturn out, nil", CGO)
m("W10 the packages are looked at past the deadline", PR, "\t\tuntil = ctx\n", "\t\tuntil = context.Background()\n", CGO)
m("W10 a log is opened that nothing vouches for", PR, "if verr != nil {", "if false && verr != nil {", "TestW9C_L11_NoLogIsOpenedThatNothingVouchesFor|TestW11_H2_")
m("W10 a hash cut short reads stale", PR, "if dg.timedOut() {", "if false && dg.timedOut() {", HASH)
m("W10 the digests forget their deadline came", D, "\tu.d.cut = true\n", "", HASH)
m("W10 a file two packages share refuses the digests", D, "again || had && sum != f[2]", "again || had && (true || sum != f[2])", "TestW9C_M2_AFileLinkedIntoTwoPackagesIsVouchedForBoth")
m("W10 a package's directory is the first that fits", D, "if n > longest {", "if longest < 0 {", "TestW9C_M2_APackagesOwnDirectoryComesFirst")
