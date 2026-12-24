# HD-8 (PF-HD8; LRN-23..25): the acts a person corrects again and again draft
# a spec rule (internal/learn/corrections.go, internal/diagnose). A draft
# needs three sessions on two days, holds no word that may not print, and is
# drafted of the act itself.
C = "internal/learn/corrections.go"
LRN23 = "TestLRN23_CorrectionsStoreNoPromptText"
LRN25 = "TestLRN25_AnInterruptInThreeSessionsDraftsARule"

m("HD-8 draft: two sessions are enough", C,
  "p.Sessions >= CorrectionSessions && ", "(true || p.Sessions >= CorrectionSessions) && ", LRN23)
m("HD-8 draft: one day is enough", C,
  "p.Days >= CorrectionDays {", "(true || p.Days >= CorrectionDays) {", LRN23)
m("HD-8 draft: a rule's own refusal is a correction", C,
  " || r.Key.Detail == \"block\" {", " || false && r.Key.Detail == \"block\" {", LRN23)
m("HD-8 draft: a masked word is drafted", C,
  "\tcase p.Key != k:\n", "\tcase false && p.Key != k:\n", LRN23)
m("HD-8 draft: a folder that reads as a pattern is drafted", C,
  "!strings.ContainsAny(dir, ", "!strings.ContainsAny(dir[:0], ", LRN23)
m("HD-8 draft: a command's folder splits its count", C,
  "\t\tk.Scope = episode.Scope{}\n", "", LRN23)
m("HD-8 draft: an interrupt drafts from two sessions", "internal/diagnose/triage.go",
  "c.Sessions >= draftSessions && ", "(true || c.Sessions >= draftSessions) && ", LRN25)
m("HD-8 draft: the stopped act is not read", "internal/diagnose/cluster.go",
  "\t\t\t\tin.turned = []int{j}\n", "\t\t\t\tin.turned = nil\n", LRN25)
m("HD-8 draft: the drafts are not counted", "internal/diagnose/diagnose.go",
  "\t\t\trep.CorrectionDrafts++\n", "\t\t\trep.CorrectionDrafts += 0\n", LRN25)
