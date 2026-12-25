# W8-C (review 3), internal/ui/pagetext: two ways a word reached a shared page
# or a terminal past the one door.
#
# A path's start. The encoder writes "<", ">" and "&" as six bytes each
# (\u003c, \u003e, \u0026) whose last is a letter or a digit, so the path
# after a redirect (echo x >/Users/ada/out.txt, cat </root/in, a&/root/b)
# read as the rest of a file's name and its home directory was written. The
# patterns of homes take the escape as what may stand before a path (lead,
# driveLead), and so does pathStarts, for the home known exactly (afterMark).
#
# Bytes that are no UTF-8. A C1 control written as one raw byte (0x9b) decodes
# as no character, so Clean's tests of a character passed it to the terminal.
# Clean makes such bytes space before it tests anything.
P = "internal/ui/pagetext/pagetext.go"
FILL = "^TestFillWritesNoHomeDirectoryNameAfterARedirect$"
NAME = "^TestReplaceNameAfterAnEscapedMark$"
CASE = 'case "3c", "3C", "3e", "3E", "26":'

m("W8C a path after an escaped redirect is no path's start for the patterns", P,
  "\t\tlead = " + r"`(^|[^A-Za-z0-9._]|\\[nrt]|` + mark + `|-[A-Za-z])`",
  "\t\tlead = " + r"`(^|[^A-Za-z0-9._]|\\[nrt]|-[A-Za-z])`",
  FILL)
m("W8C a drive after an escaped redirect is no drive", P,
  "\t\tdriveLead = " + r"`(^|[^A-Za-z0-9._/\\]|\\[nrt]|` + mark + `|-[A-Za-z])`",
  "\t\tdriveLead = " + r"`(^|[^A-Za-z0-9._/\\]|\\[nrt]|-[A-Za-z])`",
  FILL)
m("W8C the patterns take an escape in lower case only", P,
  r"mark = `\\u00(?:3[cCeE]|26)`", r"mark = `\\u00(?:3[ce]|26)`", FILL)
m("W8C the home known exactly is written after an escaped redirect", P,
  " || afterMark(b[:i])\n", "\n", NAME)
m("W8C any escape that ends as a mark's does is a mark", P,
  r"if len(b) < 6 || string(b[len(b)-6:len(b)-2]) != `\u00` {", "if len(b) < 6 {", NAME)
m("W8C an escaped ampersand is no mark", P, CASE, 'case "3c", "3C", "3e", "3E":', NAME)
m("W8C a mark is one in lower case only", P, CASE, 'case "3c", "3e", "26":', NAME)
m("W8C a raw C1 byte that is no UTF-8 is written as it is", P,
  '\ts = strings.ToValidUTF8(s, " ")\n', "", "^TestCleanWritesNoRawC1Byte$")
