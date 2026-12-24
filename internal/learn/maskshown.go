package learn

// What another reader of episodes prints of them (`rashomon diagnose`: its
// cluster keys, titles, lesson drafts and pack rows) goes by the same allow
// list as a statement of fact here (replaymask.go), so a word a person typed
// into a command prints in neither.

// ShownVerb is an act's verb as it may print: each word the lists know, <*>
// for every other (maskVerb). A leading flag's value is read as a verb word
// (mysql -p WORD db gives the verb "WORD db"), so a verb can be a password.
func ShownVerb(verb string) string { return maskVerb(verb) }

// ShownTemplate is a failure's template as it may print: each word masked
// that holds what the failing command's words hide (hideCommand), and the
// word after a secret's name (hideNamed). words are the command's words as
// the episode kept them (episode.Episode.Words).
func ShownTemplate(template string, words []string) string {
	return hideNamed(hideCommand(template, words))
}
