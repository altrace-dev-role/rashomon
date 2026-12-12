# FLOOR-1 (ruling 232 item 4(c)): the floor the gates' cut puts under the
# count of repositories not verified. NotVerified.Count says "at least" where
# the gates' cut may have taken a row that named a repository
# (gatesCutPastGreens), and the report's title for that item says so. No row
# anchored on either line before this file: the 29 rows that touch this flag
# sit in report_impact.go and previous.go, which only pass it along.
#
# Each row is judged by one test that states the floor: the verify package's
# table of stored records for the predicate, and the report's title test for
# the words. The table has a case that cuts exactly one row, so the bound
# row that moves "<= 0" to "<= 1" goes red as well: without that case it would
# survive, and a surviving row fails the whole sweep.
NV = "internal/verify/notverified.go"
OV = "internal/report/overview_repos.go"
FORMS = "TestNotVerified_FormsBySource"
TITLE = "TestRepos7c_TheTitleStatesTheFloor"

# verify: the predicate.
m("FLOOR-1 a record with no cut reads as a floor", NV,
  "\tif cp.GatesOmitted <= 0 {\n", "\tif cp.GatesOmitted < 0 {\n",
  FORMS)
m("FLOOR-1 the floor starts above a cut of one", NV,
  "\tif cp.GatesOmitted <= 0 {\n", "\tif cp.GatesOmitted <= 1 {\n",
  FORMS)
m("FLOOR-1 a kept row that is not green ends the floor", NV,
  "cp.Gates[i].State == Green", "cp.Gates[i].State != Green",
  FORMS)
m("FLOOR-1 a kept green row no longer ends the floor", NV,
  "\t\t\treturn false\n\t\t}\n\t}\n\treturn true\n}", "\t\t\tcontinue\n\t\t}\n\t}\n\treturn true\n}",
  FORMS)
m("FLOOR-1 a cut past every green row is never a floor", NV,
  "\t\t}\n\t}\n\treturn true\n}\n\n// NotVerifiedOf", "\t\t}\n\t}\n\treturn false\n}\n\n// NotVerifiedOf",
  FORMS)
m("FLOOR-1 only the first kept row is searched for a green one", NV,
  "\tfor i := range cp.Gates {\n\t\tif cp.Gates[i].State == Green {\n",
  "\tfor i := 0; i < len(cp.Gates) && i < 1; i++ {\n\t\tif cp.Gates[i].State == Green {\n",
  FORMS)

# verify: the count and the record.
m("FLOOR-1 the count never states the gates' floor", NV,
  "return c, n.Marker != \"\" && n.Marker != WrittenNoConsent || n.GatesCut\n",
  "return c, n.Marker != \"\" && n.Marker != WrittenNoConsent\n",
  FORMS)
m("FLOOR-1 the gates' floor needs a marker too", NV,
  "return c, n.Marker != \"\" && n.Marker != WrittenNoConsent || n.GatesCut\n",
  "return c, n.Marker != \"\" && (n.Marker != WrittenNoConsent || n.GatesCut)\n",
  FORMS)
m("FLOOR-1 the record never carries the gates' floor", NV,
  "Open: field.open(), GatesCut: gatesCutPastGreens(cp)}", "Open: field.open(), GatesCut: false}",
  FORMS)
m("FLOOR-1 any cut is a floor, a kept green row or not", NV,
  "Open: field.open(), GatesCut: gatesCutPastGreens(cp)}", "Open: field.open(), GatesCut: cp.GatesOmitted > 0}",
  FORMS)
m("FLOOR-1 a record written before step 1 reads the gates' floor", NV,
  "\tif cp == nil || cp.Written == nil {\n\t\treturn NotVerified{}\n\t}\n",
  "\tif cp == nil || cp.Written == nil {\n\t\treturn NotVerified{GatesCut: cp != nil && gatesCutPastGreens(cp)}\n\t}\n",
  FORMS)

# report: the title.
m("FLOOR-1 a whole list is titled as a floor", OV,
  "\tif r.AtLeast {\n", "\tif !r.AtLeast {\n",
  TITLE)
m("FLOOR-1 the title never states a floor", OV,
  "\tif r.AtLeast {\n", "\tif false && r.AtLeast {\n",
  TITLE)
m("FLOOR-1 the floor title capitalises its number", OV,
  "\"At least %s %s not verified at the last Stop\", ovWord(n), word)",
  "\"At least %s %s not verified at the last Stop\", ovCap(ovWord(n)), word)",
  TITLE)
m("FLOOR-1 the floor title counts the named repositories alone", OV,
  "\"At least %s %s not verified at the last Stop\", ovWord(n), word)",
  "\"At least %s %s not verified at the last Stop\", ovWord(len(r.List)), word)",
  TITLE)
