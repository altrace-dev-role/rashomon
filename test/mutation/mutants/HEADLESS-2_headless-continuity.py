# HEADLESS-2: a compaction's start restores the person's standing words in a
# session nobody watches too, under config.json's steer_headless. claude -p
# and an Agent SDK program write no origin key on any record, so the pass
# refused their transcripts (ErrNoMark) and nothing was restored. Under the
# opt-in, and only there, the pass reads the user records whose promptSource
# is "sdk" as the typed lines, where no record of the transcript carries an
# origin key. Each row lets the default pass read them, lets a headless pass
# miss them or read more than them, or chooses the reader by something other
# than the session's own opt-in.
T = "internal/directive/typed.go"
H = "internal/directive/headless.go"
C = "cmd/rashomon/continuity.go"

m("HEADLESS-2 ReadAt reads a caller's prompts", T,
  "\treturn readingOf(readPass(path, capBytes, nil))", "\treturn readingOf(readPass(path, capBytes, sdkPaths()))",
  "TestHEADLESS2_WithoutTheOptIn")
m("HEADLESS-2 ReadTyped reads a caller's prompts", T,
  "\tts, _, c, err := readPass(path, capBytes, nil)", "\tts, _, c, err := readPass(path, capBytes, sdkPaths())",
  "TestHEADLESS2_WithoutTheOptIn")
m("HEADLESS-2 the pass is given no headless paths", T,
  "\tp := pass{sdk: sdk}", "\tp := pass{}", "TestHEADLESS2_AHeadlessReading")
m("HEADLESS-2 a transcript with no mark is refused whatever was set aside", T,
  "p.origins == 0 && !p.promoted() {", "p.origins == 0 && !(false && p.promoted()) {", "TestHEADLESS2_AHeadlessReading")
m("HEADLESS-2 no caller's prompt is set aside", T,
  "\tcase typ == \"user\" && f.sdk:", "\tcase false && typ == \"user\" && f.sdk:", "TestHEADLESS2_ACallersPrompt")
m("HEADLESS-2 a record of any type is a caller's prompt", T,
  "\tcase typ == \"user\" && f.sdk:", "\tcase f.sdk:", "TestHEADLESS2_ACallersPrompt")
m("HEADLESS-2 a promptSource of any value is a caller's", T,
  "\t\tf.sdk = string(v) == promptSourceSDK", "\t\tf.sdk = true", "TestHEADLESS2_ACallersPrompt")
m("HEADLESS-2 the mark of one line stays on the next", T,
  "f.isMeta, f.isSidechain, f.isCompact, f.attIsMeta, f.origin, f.sdk = false, false, false, false, false, false",
  "f.isMeta, f.isSidechain, f.isCompact, f.attIsMeta, f.origin = false, false, false, false, false",
  "TestHEADLESS2_ACallersPrompt")
m("HEADLESS-2 every line is read by the table's paths", T,
  "jsonscan.StreamOne(&lr, p.paths(), p.f.take)", "jsonscan.StreamOne(&lr, typedPaths[:], p.f.take)",
  "TestHEADLESS2_AHeadlessReading")

m("HEADLESS-2 the headless reader runs the default pass", H,
  "\treturn readingOf(readPass(path, capBytes, sdkPaths()))", "\treturn readingOf(readPass(path, capBytes, nil))",
  "TestHEADLESS2_AHeadlessReading")
m("HEADLESS-2 the headless paths hold one of the table's", H,
  "\tcopy(ps, typedPaths[:])", "\tcopy(ps, typedPaths[:1])", "TestHEADLESS2_TheHeadlessPaths")
m("HEADLESS-2 the headless pass reads another key", H,
  "Elems: []string{\"promptSource\"}", "Elems: []string{\"entrypoint\"}", "TestHEADLESS2_TheHeadlessPaths")
m("HEADLESS-2 a headless pass reads by the table's paths", H,
  "\tif p.sdk != nil {", "\tif false && p.sdk != nil {", "TestHEADLESS2_AHeadlessReading")
m("HEADLESS-2 an isMeta record is a caller's prompt", H,
  "\tif f.isMeta || f.isSidechain || f.isCompact {", "\tif false && f.isMeta || f.isSidechain || f.isCompact {",
  "TestHEADLESS2_ACallersPrompt")
m("HEADLESS-2 a sidechain's record is a caller's prompt", H,
  "\tif f.isMeta || f.isSidechain || f.isCompact {", "\tif f.isMeta || false && f.isSidechain || f.isCompact {",
  "TestHEADLESS2_ACallersPrompt")
m("HEADLESS-2 a compaction's summary is a caller's prompt", H,
  "\tif f.isMeta || f.isSidechain || f.isCompact {", "\tif f.isMeta || f.isSidechain || false && f.isCompact {",
  "TestHEADLESS2_ACallersPrompt")
m("HEADLESS-2 a prompt over the cap is read as an empty line", H,
  "\t\tk.sdk, k.text, k.over = true, text, over", "\t\tk.sdk, k.text, k.over = true, text, over && false",
  "TestHEADLESS2_ACallersPrompt")
m("HEADLESS-2 every kept record is promoted", H,
  "\t\tif k := &p.kept[i]; k.sdk {", "\t\tif k := &p.kept[i]; true || k.sdk {", "TestHEADLESS2_AHeadlessReading")
m("HEADLESS-2 a promoted prompt is a queued line", H,
  "\t\t\tk.typed, found = typedUser, true", "\t\t\tk.typed, found = typedQueued, true", "TestHEADLESS2_AHeadlessReading")
m("HEADLESS-2 a promoted prompt is no typed line", H,
  "\t\t\tk.typed, found = typedUser, true", "\t\t\tk.typed, found = 0, true", "TestHEADLESS2_AHeadlessReading")
m("HEADLESS-2 a promotion is reported as none", H,
  "\t\t\tk.typed, found = typedUser, true", "\t\t\tk.typed, found = typedUser, false", "TestHEADLESS2_AHeadlessReading")
m("HEADLESS-2 a pass that promoted nothing says it did", H,
  "\treturn found\n", "\treturn found || true\n", "TestHEADLESS2_WithoutTheOptIn")

m("HEADLESS-2 the opt-in chooses no reader", C,
  "\tif headlessOptIn(id, st.Root()) {\n\t\treturn directive.ReadAtHeadless",
  "\tif false && headlessOptIn(id, st.Root()) {\n\t\treturn directive.ReadAtHeadless",
  "TestHEADLESS2_ACompactStartBriefs")
m("HEADLESS-2 every session is read by its caller's prompts", C,
  "\tif headlessOptIn(id, st.Root()) {\n\t\treturn directive.ReadAtHeadless",
  "\tif true || headlessOptIn(id, st.Root()) {\n\t\treturn directive.ReadAtHeadless",
  "TestHEADLESS2_ASessionAtAPrompt")
m("HEADLESS-2 a compact start reads by the default pass alone", C,
  "\trd, err := readerFor(id, st)(transcript, continuityCap)\n\tif err != nil {",
  "\trd, err := readAt(transcript, continuityCap)\n\tif err != nil {",
  "TestHEADLESS2_ACompactStartBriefs")
m("HEADLESS-2 an armed prompt reads by the default pass alone", C,
  "\trd, err := readerFor(id, st)(transcript, continuityCap)\n\tds := rd.Quotable()",
  "\trd, err := readAt(transcript, continuityCap)\n\tds := rd.Quotable()",
  "TestHEADLESS2_AResumedClaudePSession")
m("HEADLESS-2 an armed prompt is read as no session's", "cmd/rashomon/preflight.go",
  "resumeBriefing(st, run, id, p.SessionID, p.Harness.TranscriptPath)",
  "resumeBriefing(st, run, harness.Identity{}, p.SessionID, p.Harness.TranscriptPath)",
  "TestHEADLESS2_AResumedClaudePSession")
