package directive

import "github.com/altrace-dev-role/rashomon/internal/jsonscan"

// pPromptSource is the one path a headless pass reads beside typedPaths: it
// is the index after the table's last, so the pass every other session runs
// never asks for the key and never pays for it.
const pPromptSource = pCount

// promptSourceSDK is what Claude Code writes as promptSource on the user
// record of a prompt its caller handed it: claude -p's argument or standard
// input, and an Agent SDK program's query. Such a session writes no origin
// key on any record (31 of 31 claude -p transcripts read on 2026-12-23), so
// the mark ReadAt reads typed lines by (4.1 a) is not there to read.
const promptSourceSDK = "sdk"

// ReadAtHeadless is ReadAt for a session nobody watches, under the person's
// opt-in to it (config.json's steer_headless): the same pass, walk and
// clause pass, where a transcript with no origin key on any record is read
// by the caller's prompts in place of the answer ErrNoMark. A caller's
// prompt is a user record whose promptSource is "sdk" and that is not
// isMeta, not a sidechain's and not a compaction's summary, so a tool
// result, a command's output and the summary are passed over as before.
//
// A transcript in which any record carries an origin key is read by that
// mark alone, exactly as ReadAt reads it: the caller's prompts stand in for
// the mark only where the client wrote none. With no origin key and no
// caller's prompt either, the answer is still ErrNoMark.
func ReadAtHeadless(path string, capBytes int64) (Reading, error) {
	return readingOf(readPass(path, capBytes, sdkPaths()))
}

// sdkPaths is typedPaths with the promptSource key after it. It is built by
// the headless pass that asks for it, once a transcript, and not at package
// init, which would cost every start of the binary its heap (RES-2).
func sdkPaths() []jsonscan.Path {
	ps := make([]jsonscan.Path, pCount+1)
	copy(ps, typedPaths[:])
	ps[pPromptSource] = jsonscan.Path{Elems: []string{"promptSource"}, Max: maxTypedShort, Mode: jsonscan.CaptureHead}
	return ps
}

// paths is what the pass reads each line by: typedPaths, or a headless
// pass's own.
func (p *pass) paths() []jsonscan.Path {
	if p.sdk != nil {
		return p.sdk
	}
	return typedPaths[:]
}

// setAside holds the line's text on k when the line is a caller's prompt,
// and marks it no typed line yet: whether it counts is known only at the
// file's end, when the pass has seen whether any record carries an origin
// key (promoted). Until then the walk and the cut pass it over.
func (p *pass) setAside(k *kept) {
	f := &p.f
	if f.isMeta || f.isSidechain || f.isCompact {
		return
	}
	if text, ok, over := f.content.result(); ok {
		k.sdk, k.text, k.over = true, text, over
	}
}

// promoted makes a typed line of every caller's prompt the pass set aside
// and reports whether there was one. readPass asks only of a transcript
// with user records and no origin key; a pass that is not headless set none
// aside, so its answer is no and the transcript is refused as it always was.
func (p *pass) promoted() bool {
	found := false
	for i := range p.kept {
		if k := &p.kept[i]; k.sdk {
			k.typed, found = typedUser, true
		}
	}
	return found
}
