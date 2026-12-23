package learn

import (
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// The replay masks a key's template with the words of every one of its
// episodes' commands (Replay), since a later episode's command may have typed
// a word of the line the first one printed. The miner cannot: an episode's
// words are never written, so by the time a key's rows make a candidate only
// the rows are left. Each row is kept with its own command's words masked
// (newEpisodeRow), and the rows of one key are the same line, so the template
// a key may print is the first row's with every word masked that some other
// row of the key does not hold. hideCommand masks every template word that
// holds a hidden part, so a word one row masked is in that row nowhere.

// sharedTemplates is, for each key of rows, the template its lesson may
// print: the words every row of the key prints.
func sharedTemplates(rows []episodeRow) map[episode.Key]string {
	out := make(map[episode.Key]string, len(rows))
	for _, r := range rows {
		if have, ok := out[r.Key]; ok {
			out[r.Key] = keepShared(have, r.Template)
		} else {
			out[r.Key] = r.Template
		}
	}
	return out
}

// keepShared is template a with each word masked that template b does not
// hold, folded as a mask folds.
func keepShared(a, b string) string {
	if a == b {
		return a
	}
	in, ws := strings.Fields(b), strings.Fields(a)
	changed := false
	for i, w := range ws {
		if w != hiddenWord && !slices.Contains(in, w) {
			ws[i], changed = hiddenWord, true
		}
	}
	if !changed {
		return a
	}
	return strings.Join(fold(ws), " ")
}

// lessonID names a mined lesson: mined-, the words of its key that print, a
// dot, and five letters of the key's digest (sum).
//
// The words are the key's program and verb as the lesson's text prints them
// (maskProgram, maskVerb). An id is listed at a terminal and travels in a
// shared lessons file, and commandSig reads a word typed after the program as
// a verb word, so a masked word leaves nothing in the id. A key with no word
// that prints is named by its kind.
//
// An id is checked for the shape of a secret (slot.LessonID), which reads a
// run of 20 characters or more for its entropy and splits a run at a dot. The
// digest is letters, since a run of hex digits fails that check, and it
// stands after a dot, since five letters drawn evenly lift the entropy of a
// run they end: with a dash there, most ids named by a kind, and some named
// by a command, read as a secret and were never proposed. The id is the
// longest one of these words that passes every check an id runs, so a word
// the checks refuse costs the id its last words and never the lesson.
func lessonID(k episode.Key, sum []byte) string {
	notWord := func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') }
	words := strings.FieldsFunc(strings.ToLower(maskProgram(k.Act.Program)+" "+maskVerb(k.Act.Verb)), notWord)
	if len(words) == 0 {
		words = strings.FieldsFunc(strings.ToLower(string(k.Kind)), notWord)
	}
	letters := make([]byte, 5)
	for i := range letters {
		letters[i] = 'a' + sum[i]%26
	}
	for n := len(words); n > 0; n-- {
		name := strings.Join(words[:n], "-")
		if len(name) > 40 {
			name = strings.TrimRight(name[:40], "-")
		}
		if id := "mined-" + name + "." + string(letters); slot.LessonID(id).Validate() == nil {
			return id
		}
	}
	return "mined-" + string(letters)
}
