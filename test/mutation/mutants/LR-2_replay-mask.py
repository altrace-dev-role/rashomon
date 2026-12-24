# LR-2: learn replay prints what the person typed only through an allow
# list (internal/learn/replaymask.go). Each break opens one route a typed
# password took to the report in 1.2, or one the review of the first
# commit found (a value after a flag that names a secret, a user's word
# shaped like a file, a password whose parts are all short), and is killed
# by that route's row of TestEpisodeText_FiveRoutes or by the rows of
# replaymask_test.go that put a password in every place the route reaches.

K = "internal/learn/replaymask.go"
R = "internal/learn/replay.go"
D = "internal/episode/detect.go"
E = "internal/episode/episode.go"
P = "^(TestEpisodeText_|TestReplay_PrintsNoTypedRoute|TestReplay_CandidateHidesALaterEpisodesWord|TestReplayWrite_KeepsTheClosingQuote|TestMaskWord|TestWordParts|TestSecretFlag|TestMaskAdded_|TestHideCommand_)"
W = "^TestActFailure_CommandWords$"

m("LR-2 the program prints as typed", K,
  "\tif p == \"\" || knownWord(p) || pathWord(p) {\n",
  "\tif true || p == \"\" || knownWord(p) || pathWord(p) {\n", P)
m("LR-2 the verb prints as typed", K,
  "\t\tif !knownWord(w) {\n\t\t\tws[i] = hiddenWord\n",
  "\t\tif false && !knownWord(w) {\n\t\t\tws[i] = hiddenWord\n", P)
m("LR-2 the added words print as typed", K,
  "\tout, _, _ := typed(words)\n\treturn fold(out)\n",
  "\treturn words\n", P)
m("LR-2 the word after a secret's name prints", K,
  "\t\tif namesSecret(strings.TrimRight(ws[i-1], \":=\")) {\n",
  "\t\tif false && namesSecret(strings.TrimRight(ws[i-1], \":=\")) {\n", P)
m("LR-2 the template keeps what the command typed", K,
  "\tif len(parts)+len(whole) == 0 {\n",
  "\tif len(parts)+len(whole) >= 0 {\n", P)
m("LR-2 a known word of the command hides the error's words", K,
  "\t\t\tif !spared || (alnumCount(p) >= 4 && !knownWord(p)) {\n",
  "\t\t\tif !spared || (alnumCount(p) >= 4 && true) {\n", P)
m("LR-2 a glued short flag hides its value only", K,
  "\t\t\treturn w[:1+n] + hiddenWord, []string{w[1+n:], w}\n",
  "\t\t\treturn w[:1+n] + hiddenWord, []string{w[1+n:]}\n", P)
m("LR-2 a part keeps the dashes at its ends", K,
  "\t\tif p = strings.Trim(p, \"-_\"); p != \"\" {\n",
  "\t\tif p != \"\" {\n", P)
m("LR-2 the word after a secret flag prints by its own shape", K,
  "\t\tif i > 0 && secretFlag(words[i-1]) {\n",
  "\t\tif false && i > 0 && secretFlag(words[i-1]) {\n", P)
# The screen reads '-' as '_' itself since W7C-Diff-1 #5, so the break is
# there, and this package's rows still judge it.
m("LR-2 a secret's name is read without '-' as '_'", "internal/secretshape/redact.go",
  "\treturn len(keySpans(strings.ReplaceAll(asciiLower(key), \"-\", \"_\")+\"=\")) > 0\n",
  "\treturn len(keySpans(asciiLower(key)+\"=\")) > 0\n", P)
m("LR-2 a bare word names a secret as a flag does", K,
  "\treturn strings.HasPrefix(name, \"-\") && value == \"\" && namesSecret(name)\n",
  "\treturn value == \"\" && namesSecret(name)\n", P)
m("LR-2 a listed word after a secret flag hides nothing", K,
  "\t\tspared := i < len(hidden)\n",
  "\t\tspared := i >= 0\n", P)
m("LR-2 a short part of the value after a secret flag hides nothing", K,
  "\t\t\tif !spared || (alnumCount(p) >= 4 && !knownWord(p)) {\n",
  "\t\t\tif alnumCount(p) >= 4 && (!spared || !knownWord(p)) {\n", P)
m("LR-2 a path may hold an '@'", K,
  "\tif strings.Contains(w, \"@\") || strings.Contains(strings.TrimSuffix(w, path.Ext(w)), \":\") {\n",
  "\tif strings.Contains(strings.TrimSuffix(w, path.Ext(w)), \":\") {\n", P)
m("LR-2 a path may hold a ':' before its extension", K,
  "\tif strings.Contains(w, \"@\") || strings.Contains(strings.TrimSuffix(w, path.Ext(w)), \":\") {\n",
  "\tif strings.Contains(w, \"@\") {\n", P)
m("LR-2 a hidden string is never looked for whole", K,
  "\t\t\twhole = append(whole, t)\n",
  "", P)
m("LR-2 a string with no sign inside is looked for whole", K,
  "alnumCount(t) >= 4 && strings.ContainsFunc(t, breaksPart) {\n",
  "alnumCount(t) >= 4 {\n", P)
m("LR-2 the key's template keeps a later episode's typed word", R,
  "\t\t\tg.tmpl = hideCommand(g.tmpl, e.Words)\n",
  "", P)
m("LR-2 the screen runs over the closing quote", R,
  "\tparts := strings.Split(s, `\"`)\n\tfor i, p := range parts {\n\t\tparts[i], _ = secretshape.Redact(p)\n\t}\n\treturn strings.Join(parts, `\"`)\n",
  "\tout, _ := secretshape.Redact(s)\n\treturn out\n", P)
m("LR-2 an episode holds no command words", D,
  "\t\tWords: commandWords(a.call.Command)}\n",
  "\t\tWords: nil}\n", W)
m("LR-2 an episode writes its command words", E,
  "\tWords []string `json:\"-\"`\n",
  "\tWords []string\n", W)
