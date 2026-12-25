# W10 (Wave IX-B and IX-C), what a shared page, the purge plan and forget's
# flags are written from.
P, PU, FG = "internal/ui/pagetext/pagetext.go", "cmd/rashomon/purge.go", "cmd/rashomon/forget.go"
SECRET = "TestCleanRedactsASecretABlankPartsFromItsName"
HIDE = "TestCleanWritesNothingThatHidesOrReordersWhatIsRead"
VOL = "TestFillWritesNoHomeDirectoryNameInAnAddressOrOnAVolume"
PS, RUNE = "TestPurge_RemoveCommandNamesOnePathInPowerShell", "TestPurge_ThePlanPrintsNoControlRune"
NEG = "TestForget_ANegativeDurationIsRefused"

# Clean: the armor's checksum line, and the blanks.
m("W10 an armor's checksum joins the key's last line", P, "(line[0] == ':' || line[0] == '=') && namesSecret(last)", "(line[0] == ':' || line[0] == '=') && last != \"\"", SECRET)
m("W10 a sign on the next line is apart from its name", P, "(line[0] == ':' || line[0] == '=')", "(line[0] == ':')", SECRET)
m("W10 only white space is folded", P, 'strings.Join(strings.FieldsFunc(line, blank), " ")', 'strings.Join(strings.Fields(line), " ")', HIDE)
m("W10 a C1 control is no blank", P, "r >= 0x7f && r <= 0x9f", "r == 0x7f", HIDE)
m("W10 a raw C1 byte joins the words around it", P, 's = strings.ToValidUTF8(s, " ")', 's = strings.ToValidUTF8(s, "")', "TestCleanWritesNoRawC1Byte")

# Fill: a home on a volume, in an address, after an escaped redirect.
m("W10 the system's own volume is no volume", P, r"`/System/Volumes/Data|/host_mnt|/Volumes/", r"`/host_mnt|/Volumes/", VOL)
m("W10 a home on a volume is written", P, r"(?:/mnt|/host_mnt)?/[a-z]|/var|` + volume + `)?/(?:Users|home)/`", r"(?:/mnt|/host_mnt)?/[a-z]|/var)?/(?:Users|home)/`", VOL)
m("W10 a volume's name takes the command's end", P, r'[^/"\\;|\s]', r'[^/"\\|\s]', VOL)
m("W10 a drive's escaped colon opens no path", P, r"(://file|%3[Aa])", r"(://file)", VOL)
m("W10 the home known exactly is written after an editor's link", P, 'bytes.HasSuffix(b, []byte("://file")) || ', "", VOL)
m("W10 the home known exactly is written on the system's volume", P, '[]string{"/System/Volumes/Data" + slashed, "/host_mnt" + slashed, home}', "[]string{home}", VOL)
m("W10 a folder name after an escaped redirect is written", P, r"(^|[^A-Za-z0-9-]|\\[nrt]|` + mark + `)-(?:Users|home)-", r"(^|[^A-Za-z0-9-]|\\[nrt])-(?:Users|home)-", VOL)
m("W10 the patterns take no escaped ampersand", P, r"mark = `\\u00(?:3[cCeE]|26)`", r"mark = `\\u00(?:3[cCeE])`", "TestFillWritesNoHomeDirectoryNameAfterARedirect")

# purge's plan and outcome, and forget's durations.
m("W10 a removal's path is a pattern to PowerShell", PU, "cmd + \"-LiteralPath '\" + path + \"'\"", "cmd + \"-Path '\" + path + \"'\"", PS)
m("W10 PowerShell's other quotes are not doubled", PU, r"""[]string{"'", "\u2018", "\u2019", "\u201a", "\u201b"}""", "[]string{\"'\"}", PS)
m("W10 a removed path is printed as it is", PU, '"rashomon: removed %s\\n", shown(p)', '"rashomon: removed %s\\n", p', RUNE)
m("W10 a file left in the store is printed as it is", PU, "shown(f), byHand(f, kind)", "f, byHand(f, kind)", RUNE)
m("W10 a command is given for a name a terminal acts on", PU, 'if shown(path) != path {\n\t\treturn "by hand;', 'if false && shown(path) != path {\n\t\treturn "by hand;', RUNE)
m("W10 a negative duration is a time to come", FG, "if d < 0 {", "if false && d < 0 {", NEG)
m("W10 a duration of zero is refused", FG, "if d < 0 {", "if d <= 0 {", NEG)

# NEW_TEST needed, so no row: the first sign, a colon (`(line[0] == ':' ||
# line[0] == '=')` to `(line[0] == '=')`). Add "password\n: " + value to SECRET.
