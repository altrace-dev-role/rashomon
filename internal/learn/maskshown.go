package learn

// What another reader of episodes prints of them (`rashomon diagnose`: its
// cluster keys, titles, lesson drafts and pack rows) goes by the same allow
// list as a statement of fact here (replaymask.go), so a word a person typed
// into a command prints in neither.

// ShownVerb is an act's verb as it may print: each word the lists know, <*>
// for every other (maskVerb). A leading flag's value is read as a verb word
// (mysql -p WORD db gives the verb "WORD db"), so a verb can be a password.
func ShownVerb(verb string) string { return maskVerb(verb) }

// ShownWords is a command's words as they may print, one for each word given
// (typed): a word the lists know, a flag's name and a word written as a file
// print as they are; any other word is <*>, whole or in the value it carries
// (--name=<*>, -x<*>), and so is the word after a flag that names a secret,
// whatever its shape. A reader that keeps a command's words (a rule drafted
// from a refused command) keeps the ones that come back unchanged.
func ShownWords(words []string) []string {
	out, _, _ := typed(words)
	return out
}

// SecretFlag is whether w is a flag that names a secret and carries no value
// of its own (--password, --api-key, -token): the next word is the value
// (secretFlag).
func SecretFlag(w string) bool { return secretFlag(w) }

// ShownTemplate is a failure's template as it may print: each word masked
// that holds what the failing command's words hide (hideCommand), and the
// word after a secret's name (hideNamed). words are the command's words as
// the episode kept them (episode.Episode.Words).
func ShownTemplate(template string, words []string) string {
	return hideNamed(hideCommand(template, words))
}
