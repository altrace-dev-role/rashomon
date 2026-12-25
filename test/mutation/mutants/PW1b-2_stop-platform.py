# PW1b-ON-230 step 2: the Stop reads the platform graph (PF-PL8 on the Stop).
# It names, to the person only, each changed package whose go test has not
# run since the edit, at most two and then a pointer to the ledger, on the
# value line and the done flag alike; it reads the log and the digests only
# where the walk file vouches for both, under its own 2 s guard; and the
# full screen says so.
R = "internal/platform/read.go"
PL = "internal/recap/platform.go"

m("PW1b-2 the Stop reads no graph", "cmd/rashomon/recap_stop.go",
  "\t\tin.Platform = stopPlatformRead", "\t\t_ = stopPlatformRead", "TestPW1b2_TheStopNames")
m("PW1b-2 met rows print too", PL,
  "if o.State == verify.ObligationOpen || o.State == verify.ObligationUnmet {",
  "if o.State == verify.ObligationOpen || o.State == verify.ObligationUnmet || o.State == verify.ObligationMet {",
  "TestPW1b2_ATestRunAfter")
m("PW1b-2 no cap", PL,
  "const maxPlatformLines = 2", "const maxPlatformLines = 64", "TestPW1b2_TheStopNamesTwo")
# One row where there were two. Since 79b2db5c (ENDLINE1) the Stop's value line
# and its done flag are one end line with one platform write, in compose
# (internal/recap/endline.go). The two rows that stood here cut that write out
# of ValueLine and out of DoneFlagWith, which no product path reaches; this row
# cuts the write the Stop does reach. STP-1's first row makes the same edit and
# is judged by its own test.
m("PW1b-2 the Stop drops the platform line", "internal/recap/endline.go",
  "\tb.WriteString(platformLines(v, fromPlugin))\n", "",
  "TestPW1b2_TheStopNamesAChanged|TestPW1b2_TheStopNamesTwo|TestPW1b2_TheDoneFlag")
m("PW1b-2 the log is not checked", "internal/platform/platform.go",
  '\tif want != "" && hex.EncodeToString(h.Sum(nil)) != want {',
  '\tif false && want != "" && hex.EncodeToString(h.Sum(nil)) != want {', "TestPW1b2_ATornPair")
m("PW1b-2 the digests are not checked", R,
  "\t\t\tif err != nil || dg.sum != vouched.digests {",
  "\t\t\tif false && (err != nil || dg.sum != vouched.digests) {", "TestPW1b2_ATornPair")
# A refused walk file is the sync's form with its log line replaced (the
# test's "refused" case), which since W-M1.1's symbols line is five lines, a
# count the reader admits; so the break keys on the missing log line, not on
# a count (the former `len(lines) == 4` matched nothing and survived, W-M1.9).
# Since W11-A3-H2 a log with no walk file is unreadable as well, so this row and
# the next show only where there is no log either, a case of TestW11_H2_.
m("PW1b-2 a refused walk reads as none", "internal/platform/walk.go",
  "\tif (len(lines) != 5 && len(lines) != 6) || lines[0] != walkHeader",
  "\tif len(lines) > 2 && !strings.HasPrefix(lines[2], \"log\\t\") {\n\t\treturn vouch{}, nil\n\t}\n\tif (len(lines) != 5 && len(lines) != 6) || lines[0] != walkHeader", "TestW11_H2_")
m("PW1b-2 a bad walk file is ignored", R,
  "\t\tif verr != nil {\n", "\t\tif errors.Is(verr, fs.ErrClosed) {\n", "TestW11_H2_")
m("PW1b-2 the Stop's guard is ignored", R,
  "\t\tguard = run.Deadline", "\t\t_ = run.Deadline", "TestPW1b2_TheStopsGuard")
m("PW1b-2 the screen keeps quiet", "internal/disclose/paragraphs.go",
  "At the end of each reply rashomon reads .pgraph", "At times rashomon reads .pgraph", "TestPW1b2_TheReadIsDisclosed")
