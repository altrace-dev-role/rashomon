# The line that a session's start was not seen (cmd/rashomon/nostart_notice.go):
# on a machine with no agreement to notes on file, the plugin's prompt says once
# per session, to the person alone, that notes to the agent are off, and only
# at a prompt that prints nothing else. Each mutant below breaks one condition
# of that rule, one of the layers that carry the marker, or the words that name
# the reason; the named tests must see it.
#
# The conditions of noStartDue and of printTurn are each held apart by a test
# of its own: the acceptance rows run the plugin's binary, and the rows of
# nostart_notice_test.go call printTurn with one thing that must hold the line
# back set at a time.
NS = "TestNoStart_"
NSL = "TestNoStartLine_"

# noStartDue's three conditions.
m("no-start  an agreement on file does not hold the line back", "cmd/rashomon/nostart_notice.go",
  "n >= steer.DisclosureVersion {",
  "false && n >= steer.DisclosureVersion {", NS + "ASessionOnAMachineThatAgreedHasNoLineToSay")
m("no-start  a session whose start ran still gets the line", "cmd/rashomon/nostart_notice.go",
  "err != nil || fired {",
  "err != nil || false && fired {", NS + "ASessionWhoseStartWasSeenHasNoLineToSay")
m("no-start  a settings entry gets the line", "cmd/rashomon/brief.go",
  'if installArg(args) != "" {',
  'if installArg(args) != "" && false {', NS + "ASettingsEntryHasNoLineToSay")

# The off arm withholds the line and takes no marker.
m("no-start  the off arm does not withhold the line", "cmd/rashomon/preflight.go",
  "t.noStart = noStartDue(st, root, p.SessionID, args) && !armOff(root)",
  "t.noStart = noStartDue(st, root, p.SessionID, args)", NS + "TheOffArmPrintsNothingAndTakesNoMarker")

# Once per session, and only where nothing else prints.
m("no-start  the line prints again at every prompt", "cmd/rashomon/preflight.go",
  "return t.noStart && t.st.TakeNotice(t.session, store.FileNoticeNoStart)",
  "return t.noStart", NSL + "PrintsAloneOnceAndTakesItsMarker")
m("no-start  the line joins a catch-up line", "cmd/rashomon/preflight.go",
  'if notices == "" && line == "" && note == (steer.Output{}) && tn.takeNoStart() {',
  'if notices == "" && note == (steer.Output{}) && tn.takeNoStart() {', NSL + "WaitsOutACatchUpLine")
m("no-start  the line takes the place of a note", "cmd/rashomon/preflight.go",
  'if notices == "" && line == "" && note == (steer.Output{}) && tn.takeNoStart() {',
  'if notices == "" && line == "" && tn.takeNoStart() {', NSL + "WaitsOutANote")
m("no-start  the line takes the place of a joined notice", "cmd/rashomon/preflight.go",
  'if notices == "" && line == "" && note == (steer.Output{}) && tn.takeNoStart() {',
  'if line == "" && note == (steer.Output{}) && tn.takeNoStart() {', NSL + "WaitsOutAJoinedNotice")

# The catch-up path asks for the print where its line is empty.
m("no-start  a new turn whose catch-up is silent never asks for the line", "cmd/rashomon/recap_turn.go",
  "notes.wants(line)", "notes.due()", NS + "SaysSoAtANewTurnWhoseCatchUpHasNothingToSay")

# The store's read of the start marker.
m("no-start  a start marker that is there reads as absent", "internal/store/fired.go",
  "\tcase err == nil:\n\t\treturn true, nil",
  "\tcase err == nil:\n\t\treturn false, nil", "TestSV1h_FiredReadsTheMarkerAndWritesNothing")
m("no-start  a state that cannot be read reads as absent", "internal/store/fired.go",
  "\t\treturn false, nil\n\t}\n\treturn false, err\n}",
  "\t\treturn false, nil\n\t}\n\treturn false, nil\n}", "TestSV1h_FiredReadsTheMarkerAndWritesNothing")
m("no-start  a name that is no event is read as a marker", "internal/store/fired.go",
  "return false, ErrFiredEvent", "return false, nil", "TestSV1h_FiredReadsTheMarkerAndWritesNothing")

# The marker's place in the inventory, the update table and purge.
m("no-start  the marker is not in the inventory", "internal/disclose/noticefiles.go",
  "Pattern:    store.FileNoticeNoStart,",
  'Pattern:    "notice-no-start-unlisted",', "TestTRU23_EveryWrittenPathIsInTheInventory")
m("no-start  the update table has no entry for the marker", "internal/disclose/updateblock.go",
  '\t{Kind: KindFile, Key: "runs/<session>/notice-no-start", First: 21, Class: UpdateOwnState, Cite: "ruling 56\'s class: a marker that a line printed, holding nothing"},\n',
  "", "TestUPD5_EachItemNewSinceScreen9HasAnEntry")
m("no-start  purge leaves the marker", "internal/purge/purge.go",
  "store.FileNoticeNoStart, fold.FileName, fold.MidFileName,",
  "fold.FileName, fold.MidFileName,", NS + "PurgeTakesTheNoStartMarker")

# The words that name why a note was held, without a consent screen.
m("no-start  the clause names a consent screen again", "internal/steer/decide.go",
  'return "no agreement to notes is on file. "',
  'return "notes were not agreed to on this build\'s consent screen. "', "TestST_ClampsRecordTheirReason")
m("no-start  steer's reason names a consent screen again", "cmd/rashomon/verbs_steer.go",
  '"no agreement to notes was on file for this version"',
  '"the notes were not agreed to on this build\'s consent screen"', "TestSteerMeaning_NoAgreementIsNamedWithoutAConsentScreen")
