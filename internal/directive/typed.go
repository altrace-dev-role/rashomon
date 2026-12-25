package directive

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/jsonscan"
	"github.com/altrace-dev-role/rashomon/internal/report"
)

// ErrNoMark is the answer for a transcript that holds user records while no
// record of any type carries an origin key: a client older than the mark,
// whose typed prompts cannot be told from the rest (CTX-COMPACT1 4.7, the
// P8 line c).
var ErrNoMark = errors.New("directive: no record carries an origin key")

// maxTypedText is the most text of one typed line that is read. A longer
// text is passed over and counted (4.1).
const maxTypedText = 64 << 10

// maxTypedShort is the most bytes read of a field that is no text: a type, an
// id, a flag, a kind.
const maxTypedShort = 128

// The ways the walk of the live chain ends (4.0), and EndEmpty for a
// transcript with no kept record, where there is nothing to walk.
const (
	EndRoot     = "root"
	EndDangling = "dangling"
	EndCycle    = "cycle"
	EndCap      = "cap"
	EndEmpty    = "empty"
)

// Typed is one typed line of the person's on the live chain whose text goes
// on to the clause pass: the text, at most 64 KiB, and the number of its
// line, counted from 1 as LastBoundary counts.
type Typed struct {
	Text string
	Line int
}

// Counts is what one pass found besides the typed lines it returns. It is
// never shown to the person in this version (4.7).
type Counts struct {
	Read      int    // typed lines on the live chain whose text goes on
	OffChain  int    // typed lines not on the live chain, never read
	OverText  int    // typed lines on the chain with a text over 64 KiB
	OverLine  int    // lines over report.TranscriptMaxLine, not read
	Command   int    // typed lines opening with a command tag (P11)
	Delivered int    // typed lines that are a queued prompt delivered (4.1)
	BadLines  int    // lines that are not one JSON value
	DupUUIDs  int    // kept records whose uuid an earlier kept record holds
	End       string // how the walk ended: EndRoot, EndDangling, EndCycle, EndCap or EndEmpty
}

// ReadTyped is one forward pass over the transcript at path and one walk of
// its live chain in memory (4.0): the typed lines on the chain (4.1) in
// chain order, the reverse of the walk, so its far end comes first, with
// the counts. Chain order is line order unless a repeated uuid, whose newer
// record wins, steps the chain forward in the file (lines 3, 2, 4); a
// caller that needs line order sorts by Line, as standingOf does. Its error
// is the outcome of 4.7: nil when the file was read; ErrTooLarge over
// capBytes; ErrNoMark when user records exist and no record carries an
// origin key; any other error when the file could not be opened or a read
// failed. Each line is read through jsonscan, one line to a StreamOne, so a
// line costs the scanner's window and the capped captures whatever its
// length (RES-5: no line is decoded whole).
func ReadTyped(path string, capBytes int64) ([]Typed, Counts, error) {
	ts, _, c, err := readPass(path, capBytes, nil)
	return ts, c, err
}

// Reading is what ReadAt reads in its one pass.
type Reading struct {
	// Directives is every directive that stands at the end of the live
	// chain, in line order (4.5, 4.6).
	Directives []Directive
	// Intent is what the person first asked for (intentOf), of kind
	// KindIntent; the zero Directive when the pass found none, or when the
	// walk ended anywhere but at a root (Counts.End), where the first typed
	// line on the chain is not known to be the session's first.
	Intent Directive
	// Boundary is the last compact_boundary record in file order among the
	// records the pass keeps (4.0), its Line counted as LastBoundary counts.
	Boundary Boundary
	// Found says the pass kept a compact_boundary record.
	Found bool
	// Cut is the compaction a COMPACT start briefs (CMP1): its Line is the
	// line the directives are quoted before and its UUID the key the briefing
	// is given under. It is the end of the file and the last kept record's
	// uuid, since Claude Code writes the compaction's own row only after its
	// start hooks have run, unless the last compact_boundary has no assistant
	// record and no typed line after it, which a client that writes the row
	// first leaves: then that row is the Cut. The zero Boundary says the file
	// holds no kept record. A resume and the prompt it arms cut at Boundary.
	Cut Boundary
	// Window is the uuid of every kept record between the last
	// compact_boundary and the one before it, neither row included, in file
	// order, leaving out any uuid the file holds twice: the records the last
	// compaction removed, whose briefing a compact start keyed by one of them
	// (CMP1). Nil with no compact_boundary.
	Window []string
	// Partial says that the chain ended at a record whose parent is not in
	// the file while the file holds lines that were not read (BadLines,
	// OverLine): the parent may be one of them, and then every directive
	// typed before it is missing from Directives. It is false for a chain
	// that dangles in a file read whole, where nothing earlier is there. It is
	// true as well for a chain that went over a compact_boundary with such a
	// line right before it (kept.torn): the walk steps from the boundary to the
	// record kept before it, so it reaches the root past a line it lost.
	Partial bool
	// Counts is what the pass found besides, never shown (4.7).
	Counts Counts
}

// ReadAt is the reader whole in one pass over the transcript at path
// (CTX-COMPACT1 4.0 to 4.7, addendum 3): ReadTyped's pass and walk, the
// clause pass over the typed lines it returns (standingOf), the person's
// intent among them (intentOf), and the last
// compact_boundary, the compact start's cut and the last compaction's window
// from the same pass, so no start and no prompt reads a transcript twice. Its
// error is ReadTyped's. With ErrNoMark the Reading holds the boundary and the
// counts and no directive; with any other error it holds the counts read
// before it, and no boundary.
func ReadAt(path string, capBytes int64) (Reading, error) {
	return readingOf(readPass(path, capBytes, nil))
}

// readingOf is the Reading of one pass's results: ReadAt's, and
// ReadAtHeadless's (headless.go).
func readingOf(ts []Typed, e passEnd, c Counts, err error) (Reading, error) {
	r := Reading{Boundary: e.last, Found: e.last.UUID != "", Cut: e.cut, Window: e.window, Counts: c}
	if err != nil {
		return r, err
	}
	r.Partial = c.End == EndDangling && c.BadLines+c.OverLine > 0 || e.lost > 0
	r.Directives = standingOf(ts)
	if c.End == EndRoot {
		// With a line lost before the first one typed, which was first is not known.
		if first, ok := intentOf(ts); ok && (e.lost == 0 || first.Line < e.lost) {
			r.Intent = first
		}
	}
	return r, nil
}

// readPass is ReadTyped's pass and walk, with the last compact_boundary the
// pass kept and the cut and window that follow from where the file ends
// (passEnd). sdk is nil, or the paths of a headless pass (sdkPaths), which
// alone may read a transcript with no origin key (promoted).
func readPass(path string, capBytes int64, sdk []jsonscan.Path) ([]Typed, passEnd, Counts, error) {
	var c Counts
	f, err := openCapped(path, capBytes)
	if err != nil {
		return nil, passEnd{}, c, err
	}
	defer f.Close()
	p := pass{sdk: sdk}
	br := bufio.NewReaderSize(f, 64<<10)
	var end int // one past the last line read, counted as every line is
	for n := 1; ; n++ {
		b, err := br.Peek(1)
		if err == io.EOF {
			end = n
			break
		}
		if err != nil {
			return nil, passEnd{}, c, err
		}
		if b[0] == '\n' {
			_, _ = br.Discard(1)
			continue
		}
		if err := p.line(br, n, &c); err != nil {
			return nil, passEnd{}, c, err
		}
	}
	if p.users > 0 && p.origins == 0 && !p.promoted() {
		return nil, passEnd{last: p.last}, c, ErrNoMark
	}
	ts := p.walk(&c)
	return ts, p.endOf(end), c, nil
}

// kept is one record of type user, assistant, system or attachment that has
// a uuid (4.0), with its text when it is a typed line.
type kept struct {
	uuid, parent string
	line         int
	boundary     bool // a compact_boundary record
	torn         bool // a boundary, with a line not read between it and the kept record before it
	agent        bool // an assistant record, for the delivered-copy guard
	typed        byte // 0, or typedUser (4.1 a) or typedQueued (4.1 b)
	sdk          bool // a caller's prompt a headless pass set aside (headless.go)
	over         bool // the typed text ran past maxTypedText and is not held
	dup          bool // a uuid the file holds twice, marked by walk
	text         string
}

const (
	typedUser   = 'u'
	typedQueued = 'q'
)

// pass is the forward pass's state: the kept records in file order and the
// per-line facts, reused from line to line.
type pass struct {
	kept    []kept
	users   int // user records, for ErrNoMark
	origins int // records with a top-level origin key
	f       facts
	// last is the last kept compact_boundary record in file order, the
	// boundary ReadAt returns from the same pass.
	last Boundary
	// bounds is the index in kept of every compact_boundary record, in file
	// order, for the cut and the window (CMP1).
	bounds []int
	// unread is the last line that was not read, 0 for none, and lost the first
	// boundary of the chain that is torn, both by the number of their line.
	unread, lost int
	// sdk is nil, or the paths a headless pass reads each line by (sdkPaths).
	sdk []jsonscan.Path
}

// line reads line n, whose first byte br holds, through one StreamOne over a
// reader that ends at the line's line feed, then reads past whatever of the
// line is left. Only a failed read is returned; a line that is not one JSON
// value, or is over the line cap, is counted and passed over.
func (p *pass) line(br *bufio.Reader, n int, c *Counts) error {
	p.f.reset()
	lr := lineReader{br: br, max: report.TranscriptMaxLine}
	_, serr := jsonscan.StreamOne(&lr, p.paths(), p.f.take)
	if lr.err != nil && lr.err != io.EOF {
		return lr.err
	}
	if !lr.atEnd {
		if err := skipRest(br); err != nil && err != io.EOF {
			return err
		}
	}
	switch {
	case lr.over:
		c.OverLine++
		p.unread = n
	case serr != nil:
		c.BadLines++
		p.unread = n
	default:
		p.keep(n)
	}
	return nil
}

// keep adds line n's record to the kept records when it is one (4.0), and
// marks it a typed line when it is one by 4.1 a or b.
func (p *pass) keep(n int) {
	f := &p.f
	typ := string(f.typ)
	if typ == "user" {
		p.users++
	}
	if f.origin {
		p.origins++
	}
	switch typ {
	case "user", "assistant", "system", "attachment":
	default:
		return
	}
	if len(f.uuid) == 0 {
		return
	}
	k := kept{uuid: string(f.uuid), parent: string(f.parent), line: n,
		boundary: typ == "system" && string(f.subtype) == "compact_boundary",
		agent:    typ == "assistant"}
	if k.boundary {
		before := 0
		if len(p.kept) > 0 {
			before = p.kept[len(p.kept)-1].line
		}
		k.torn = p.unread > before
		p.last = Boundary{UUID: k.uuid, Line: n}
		p.bounds = append(p.bounds, len(p.kept))
	}
	switch {
	case typ == "user" && string(f.originKind) == "human" && !f.isMeta && !f.isSidechain && !f.isCompact:
		if text, ok, over := f.content.result(); ok {
			k.typed, k.text, k.over = typedUser, text, over
		}
	case typ == "attachment" && string(f.attType) == "queued_command" && !f.attIsMeta && string(f.attOriginKind) == "human":
		if text, ok, over := f.prompt.result(); ok {
			k.typed, k.text, k.over = typedQueued, text, over
		}
	case typ == "user" && f.sdk:
		p.setAside(&k)
	}
	p.kept = append(p.kept, k)
}

// walk follows the live chain from the last kept record (4.0) and returns
// the typed lines on it in chain order, its far end first, which is not
// always line order (see ReadTyped). At a compact_boundary it steps to the
// kept record just before the boundary in file order; elsewhere it follows
// parentUuid, never logicalParentUuid. It ends at a root, a dangling parent,
// a uuid met twice, or the step cap, and nothing else is tried after.
func (p *pass) walk(c *Counts) []Typed {
	if len(p.kept) == 0 {
		c.End = EndEmpty
		return nil
	}
	at := make(map[string]int, len(p.kept))
	for i, k := range p.kept {
		if j, dup := at[k.uuid]; dup {
			c.DupUUIDs++
			p.kept[i].dup, p.kept[j].dup = true, true
		}
		at[k.uuid] = i // the newer record of a repeated uuid wins
	}
	on := make([]bool, len(p.kept))
	var chain []int
	// The seen-set ends any loop within len(p.kept) steps; the cap of one
	// step more is the design's guard should that ever stop holding.
	for i, steps := len(p.kept)-1, 0; ; steps++ {
		if steps > len(p.kept) {
			c.End = EndCap
			break
		}
		if on[i] {
			c.End = EndCycle
			break
		}
		on[i] = true
		chain = append(chain, i)
		k := &p.kept[i]
		if k.boundary {
			if k.torn {
				p.lost = k.line // the walk goes back, so the last one set is the first of the chain
			}
			if i == 0 {
				c.End = EndRoot
				break
			}
			i--
			continue
		}
		if k.parent == "" {
			c.End = EndRoot
			break
		}
		j, ok := at[k.parent]
		if !ok {
			c.End = EndDangling
			break
		}
		i = j
	}
	for i := range p.kept {
		if p.kept[i].typed != 0 && !on[i] {
			c.OffChain++
		}
	}
	var out []Typed
	lastQueued, haveQueued := "", false
	for x := len(chain) - 1; x >= 0; x-- {
		k := &p.kept[chain[x]]
		if k.agent {
			haveQueued = false
			continue
		}
		if k.typed == 0 {
			continue
		}
		switch {
		case k.over:
			c.OverText++
		case haveQueued && k.text == lastQueued:
			c.Delivered++
		case isCommand(k.text):
			c.Command++
		default:
			c.Read++
			out = append(out, Typed{Text: k.text, Line: k.line})
		}
		if k.typed == typedQueued {
			lastQueued, haveQueued = k.text, !k.over
		}
	}
	return out
}

// isCommand is P11 as ruled: a text that opens, after white space, with a
// command tag is passed over. Every other text goes on.
func isCommand(text string) bool {
	t := strings.TrimLeft(text, " \t\r\n")
	return strings.HasPrefix(t, "<command-message") || strings.HasPrefix(t, "<command-name")
}

// The paths a line is read by, one StreamOne per line.
const (
	pType = iota
	pSubtype
	pUUID
	pParent
	pIsMeta
	pSidechain
	pCompactSummary
	pOrigin
	pOriginKind
	pContent
	pContentPart
	pContentPartType
	pContentPartText
	pAttType
	pAttIsMeta
	pAttOriginKind
	pPrompt
	pPromptPart
	pPromptPartType
	pPromptPartText
	pCount
)

// typedPaths is the closed list of what a line is read for. A string is
// captured decoded and a list raw, and the scan does not say which, so a
// presence path on each list's elements tells a list from a string. It is a
// constant array, indexed by the p constants above and laid out by the
// linker: a function that built it at package init would cost heap at every
// start of the binary (RES-2). A key left out leaves a zero path, which
// StreamOne refuses (no mode), so the table's test names each one.
var typedPaths = [pCount]jsonscan.Path{
	pType:            {Elems: []string{"type"}, Max: maxTypedShort, Mode: jsonscan.CaptureHead},
	pSubtype:         {Elems: []string{"subtype"}, Max: maxTypedShort, Mode: jsonscan.CaptureHead},
	pUUID:            {Elems: []string{"uuid"}, Max: maxTypedShort, Mode: jsonscan.CaptureHead},
	pParent:          {Elems: []string{"parentUuid"}, Max: maxTypedShort, Mode: jsonscan.CaptureHead},
	pIsMeta:          {Elems: []string{"isMeta"}, Max: maxTypedShort, Mode: jsonscan.CaptureHead},
	pSidechain:       {Elems: []string{"isSidechain"}, Max: maxTypedShort, Mode: jsonscan.CaptureHead},
	pCompactSummary:  {Elems: []string{"isCompactSummary"}, Max: maxTypedShort, Mode: jsonscan.CaptureHead},
	pOrigin:          {Elems: []string{"origin"}, Mode: jsonscan.CapturePresence},
	pOriginKind:      {Elems: []string{"origin", "kind"}, Max: maxTypedShort, Mode: jsonscan.CaptureHead},
	pContent:         {Elems: []string{"message", "content"}, Max: maxTypedText, Mode: jsonscan.CaptureHead},
	pContentPart:     {Elems: []string{"message", "content", "[]"}, Mode: jsonscan.CapturePresence},
	pContentPartType: {Elems: []string{"message", "content", "[]", "type"}, Max: maxTypedShort, Mode: jsonscan.CaptureHead},
	pContentPartText: {Elems: []string{"message", "content", "[]", "text"}, Max: maxTypedText, Mode: jsonscan.CaptureHead},
	pAttType:         {Elems: []string{"attachment", "type"}, Max: maxTypedShort, Mode: jsonscan.CaptureHead},
	pAttIsMeta:       {Elems: []string{"attachment", "isMeta"}, Max: maxTypedShort, Mode: jsonscan.CaptureHead},
	pAttOriginKind:   {Elems: []string{"attachment", "origin", "kind"}, Max: maxTypedShort, Mode: jsonscan.CaptureHead},
	pPrompt:          {Elems: []string{"attachment", "prompt"}, Max: maxTypedText, Mode: jsonscan.CaptureHead},
	pPromptPart:      {Elems: []string{"attachment", "prompt", "[]"}, Mode: jsonscan.CapturePresence},
	pPromptPartType:  {Elems: []string{"attachment", "prompt", "[]", "type"}, Max: maxTypedShort, Mode: jsonscan.CaptureHead},
	pPromptPartText:  {Elems: []string{"attachment", "prompt", "[]", "text"}, Max: maxTypedText, Mode: jsonscan.CaptureHead},
}

// facts is one line's captures. Every slice is a copy, since a capture
// aliases the scanner's buffers only during the call.
type facts struct {
	typ, subtype, uuid, parent         []byte
	originKind, attType, attOriginKind []byte
	isMeta, isSidechain, isCompact     bool
	attIsMeta, origin, sdk             bool
	content, prompt                    body
}

func (f *facts) reset() {
	f.typ, f.subtype, f.uuid, f.parent = f.typ[:0], f.subtype[:0], f.uuid[:0], f.parent[:0]
	f.originKind, f.attType, f.attOriginKind = f.originKind[:0], f.attType[:0], f.attOriginKind[:0]
	f.isMeta, f.isSidechain, f.isCompact, f.attIsMeta, f.origin, f.sdk = false, false, false, false, false, false
	f.content.reset()
	f.prompt.reset()
}

// take is StreamOne's callback. A key that repeats is passed each time, so
// the last one wins, as in the scan.
func (f *facts) take(path int, v []byte, truncated bool) bool {
	switch path {
	case pType:
		f.typ = append(f.typ[:0], v...)
	case pSubtype:
		f.subtype = append(f.subtype[:0], v...)
	case pUUID:
		// A uuid past maxTypedShort is none, as it is to boundaryUUID: its
		// first bytes alone are another uuid, which another record may hold.
		// One that is no string is kept as its JSON text, and there is none.
		if f.uuid = append(f.uuid[:0], v...); truncated {
			f.uuid = f.uuid[:0]
		}
	case pParent:
		// A parent past it names no kept record, and is no missing one: made
		// longer than any uuid kept, by maxTypedShort zero bytes, it dangles.
		if f.parent = append(f.parent[:0], v...); truncated {
			f.parent = append(f.parent, make([]byte, maxTypedShort)...)
		}
	case pIsMeta:
		f.isMeta = string(v) == "true"
	case pSidechain:
		f.isSidechain = string(v) == "true"
	case pCompactSummary:
		f.isCompact = string(v) == "true"
	case pOrigin:
		f.origin = true
	case pOriginKind:
		f.originKind = append(f.originKind[:0], v...)
	case pContent:
		f.content.whole(v, truncated)
	case pContentPart:
		f.content.startPart()
	case pContentPartType:
		f.content.partType = append(f.content.partType[:0], v...)
	case pContentPartText:
		f.content.partText = append(f.content.partText[:0], v...)
		f.content.partOver = truncated
	case pAttType:
		f.attType = append(f.attType[:0], v...)
	case pAttIsMeta:
		f.attIsMeta = string(v) == "true"
	case pAttOriginKind:
		f.attOriginKind = append(f.attOriginKind[:0], v...)
	case pPrompt:
		f.prompt.whole(v, truncated)
	case pPromptPart:
		f.prompt.startPart()
	case pPromptPartType:
		f.prompt.partType = append(f.prompt.partType[:0], v...)
	case pPromptPartText:
		f.prompt.partText = append(f.prompt.partText[:0], v...)
		f.prompt.partOver = truncated
	case pPromptSource:
		f.sdk = string(v) == promptSourceSDK
	}
	return true
}

// body is a message's content or an attachment's prompt as the scan saw it:
// a string, or a list of parts, each with a type and maybe a text. A part's
// start is seen before the list's own capture is passed, since the list's
// capture ends only when the list closes.
type body struct {
	raw           []byte // a string's text; a list's own capture is not kept
	rawOver, seen bool
	list, inPart  bool
	partType      []byte
	partText      []byte
	partOver      bool
	text          []byte // the text parts so far, joined by a line end
	texts         int
	over, bad     bool
}

func (b *body) reset() {
	b.raw, b.partType, b.partText, b.text = b.raw[:0], b.partType[:0], b.partText[:0], b.text[:0]
	b.rawOver, b.seen, b.list, b.inPart, b.partOver, b.over, b.bad = false, false, false, false, false, false, false
	b.texts = 0
}

// whole takes the value's own capture. A list's parts were all seen before
// it, so a list's raw bytes are not copied.
func (b *body) whole(v []byte, truncated bool) {
	b.seen = true
	if !b.list {
		b.raw, b.rawOver = append(b.raw[:0], v...), truncated
	}
}

func (b *body) startPart() {
	b.endPart()
	b.list, b.inPart = true, true
	b.partType, b.partText, b.partOver = b.partType[:0], b.partText[:0], false
}

// endPart closes the part being read: a text part's text joins the text, an
// image part adds none, and any other part (a tool_result among them) means
// the value is not a typed line's body.
func (b *body) endPart() {
	if !b.inPart {
		return
	}
	b.inPart = false
	switch string(b.partType) {
	case "text":
		if b.texts > 0 {
			b.text = append(b.text, '\n')
		}
		b.texts++
		if b.partOver || len(b.text)+len(b.partText) > maxTypedText {
			b.over = true
		} else {
			b.text = append(b.text, b.partText...)
		}
	case "image":
	default:
		b.bad = true
	}
}

// result is the body's text, whether the value is a typed line's body (a
// string, or a list of text and image parts only), and whether the text ran
// past maxTypedText. A value with no part seen is read as a string: an empty
// list then reads as the text "[]", which, like the string "[]", holds no
// clause, so the two cannot differ in what the clause pass finds.
func (b *body) result() (text string, ok, over bool) {
	b.endPart()
	if b.list {
		if b.bad {
			return "", false, false
		}
		if b.over {
			return "", true, true
		}
		return string(b.text), true, false
	}
	if !b.seen {
		return "", false, false
	}
	if b.rawOver {
		return "", true, true
	}
	return string(b.raw), true, false
}

// lineReader yields the current line of br, its line feed included, and no
// byte past it, so one StreamOne reads one record. It copies out of br's own
// buffer, so the line is never held whole. Past max bytes it stops with
// errLineCap.
type lineReader struct {
	br    *bufio.Reader
	n     int64
	max   int64
	atEnd bool  // the line feed, or the end of the file, was reached
	over  bool  // the line ran past max
	err   error // br's own error, io.EOF included
}

var errLineCap = errors.New("directive: line over the transcript line cap")

func (l *lineReader) Read(p []byte) (int, error) {
	if l.atEnd || l.over {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	if l.br.Buffered() == 0 {
		if _, err := l.br.Peek(1); err != nil {
			l.atEnd, l.err = true, err
			return 0, err
		}
	}
	b, _ := l.br.Peek(min(l.br.Buffered(), len(p)))
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		b, l.atEnd = b[:i+1], true
	}
	k := copy(p, b)
	_, _ = l.br.Discard(k)
	if l.n += int64(k); l.n > l.max {
		l.over = true
		return k, errLineCap
	}
	return k, nil
}

// skipRest reads past the rest of the current line, keeping none of it.
func skipRest(br *bufio.Reader) error {
	for {
		_, err := br.ReadSlice('\n')
		if err != bufio.ErrBufferFull {
			return err
		}
	}
}
