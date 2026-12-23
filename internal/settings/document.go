// Package settings reads and edits Claude Code settings files.
//
// The user's settings.json is written by Claude Code itself during normal use:
// every "always allow" the user accepts appends to permissions.allow. It is
// also where other tools install their hooks. This package therefore never
// round-trips the file through a generic JSON encoder, which would reorder
// keys, restyle whitespace and drop nothing while changing everything. It holds
// every value it does not own as the raw bytes it was read as, and re-encodes
// only the levels it edits: hooks, one event under it, and that event's array.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"unicode/utf8"

	"github.com/altrace-dev-role/rashomon/internal/fault"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// member is one key of a JSON object, with its value held raw.
type member struct {
	key string
	raw json.RawMessage
	// at is where raw starts in the document's source, for an error about
	// it; nowhere for a value this package wrote (set).
	at pos
}

// set replaces a member's value. The new bytes are not in the source, so the
// member no longer has a place there.
func (m *member) set(raw json.RawMessage) { m.raw, m.at = raw, 0 }

// Document is a settings file as ordered raw members.
type Document struct {
	members []member
	// path and src are what an error names: the file, and the bytes a line
	// and column are counted in.
	path string
	src  []byte
	// buf is src with the edits made so far spliced in, so the bytes of
	// everything not edited, and the layout around it, are the file's own.
	// It is nil until the first edit. canonical is set when an edit could not
	// be spliced; the document is then rendered from its members.
	buf       []byte
	canonical bool
}

// maxFileBytes bounds the settings file Load reads: eight times the largest
// found on the reference machine when it was set (5719 bytes), rounded up to
// a power of two.
const maxFileBytes = 64 << 10

// Load reads a settings file. An absent file and an empty one are both an
// empty document, because a machine that has never run Claude Code has
// neither, and refusing to install on such a machine would be refusing the
// first user.
func Load(path string) (*Document, error) {
	data, err := readSettings(path)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return &Document{}, nil
	}
	// data is the read's own buffer, which nothing else holds, so the
	// document takes it rather than copying it: ParseNamed's copy was the
	// size of the settings file again.
	return parseOwned(path, data)
}

// readSettings is the bytes of the settings file at path, nil for an absent
// one: the read Load and LoadHookEntries share.
func readSettings(path string) ([]byte, error) {
	fault.Inject(fault.PointSettingsLoad)
	// Fail is the one injection that returns instead of panicking: what it
	// exercises is the caller's retry, which a panic would never let run.
	if err := fault.Fail(fault.PointSettingsLoad); err != nil {
		return nil, err
	}

	// regfile's read: a named pipe or a device at path is refused at once
	// rather than waited on (a hook would wait every turn), and a target over
	// maxFileBytes is refused before a byte of it is read. It follows a link,
	// as writeTarget does when it writes.
	data, err := regfile.ReadCapped(path, maxFileBytes)
	var oc *regfile.OverCapError
	if errors.As(err, &oc) {
		return nil, &Error{Path: path, Err: oc}
	}
	if errors.Is(err, fs.ErrNotExist) {
		// A dangling symlink's open fails with the same ErrNotExist a path
		// with nothing at it gives, and the two are not the same fact: one
		// has nothing to read, the other names a target that is not there to
		// read. writeTarget already draws the line Write and ReadOriginal hold
		// to; Load asking it means a settings file that is a broken link
		// reads as unreadable, not as an absent one watch would then install
		// straight over, and status would then report as "not installed"
		// rather than the link it could not resolve. It is asked only once
		// the read has failed: a file that reads has resolved, and resolving
		// it again on every Load walked each element of the path, about 42
		// of a hook call's allocations (BenchmarkRunHook).
		if _, err := writeTarget(path); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}

// Parse builds a Document from bytes that have no file name. Its errors say
// "settings" where a named document's say the path.
func Parse(data []byte) (*Document, error) {
	return ParseNamed("", data)
}

// ParseNamed builds a Document from the bytes of the file at path. Every error
// the document raises, now or from a later edit, is an *Error naming path.
// The document keeps its own copy of data: every value it carries, and every
// position a later error reports, is in those bytes, so a caller that reuses
// its buffer changes neither.
func ParseNamed(path string, data []byte) (*Document, error) {
	return parseOwned(path, bytes.Clone(data))
}

// parseOwned is ParseNamed over bytes the document may keep as they are:
// nothing else holds them, or will write into them.
func parseOwned(path string, data []byte) (*Document, error) {
	d := &Document{path: path, src: data}
	if len(bytes.TrimSpace(data)) == 0 {
		return d, nil
	}
	members, err := parseObject(data, wholeDocument)
	if err != nil {
		return nil, d.fail(posAt(0), err)
	}
	d.members = members
	return d, nil
}

// Get returns a copy of a top-level value's raw bytes. A copy, because the
// document renders those bytes again in Bytes, and a caller that wrote into
// them would change a file it never asked to edit (lld-8).
func (d *Document) Get(key string) (json.RawMessage, bool) {
	if m := d.find(key); m != nil {
		return bytes.Clone(m.raw), true
	}
	return nil, false
}

// Empty reports whether the document holds no member at all, which is what a
// file watch created is left as once its entries are removed.
func (d *Document) Empty() bool { return len(d.members) == 0 }

// Bytes renders the document. Values not edited are emitted as they were read.
func (d *Document) Bytes() []byte {
	if d.buf != nil {
		return bytes.Clone(d.buf)
	}
	return append(writeObject(d.members, 0), '\n')
}

const hooksKey = "hooks"

// ErrEventNotUTF8 is a hook event name that is not valid UTF-8, refused by
// SetHookEntries and RemoveHookEvent. JSON cannot carry such a key: written,
// it would read back as U+FFFD, a different event.
var ErrEventNotUTF8 = errors.New("hook event name is not valid UTF-8")

// HookEntries returns the raw matcher groups under hooks.<event>, in order.
func (d *Document) HookEntries(event string) ([]json.RawMessage, error) {
	events, err := d.hookEvents()
	if err != nil {
		return nil, err
	}
	for _, e := range events {
		if e.key == event {
			entries, err := parseArray(event, e.raw)
			if err != nil {
				return nil, d.fail(e.at, err)
			}
			return entries, nil
		}
	}
	return nil, nil
}

// SetHookEntries replaces hooks.<event> with entries. Every other event under
// hooks, and every other top-level key, is carried over byte for byte.
//
// event is a name Claude Code defines. One that is not valid UTF-8 is refused
// with ErrEventNotUTF8 and the document left as it was. A key read from a file
// always is valid.
func (d *Document) SetHookEntries(event string, entries []json.RawMessage) error {
	if err := d.checkEvent(event); err != nil {
		return err
	}
	events, err := d.hookEvents()
	if err != nil {
		return err
	}

	h := d.find(hooksKey)
	ei := -1
	for i := range events {
		if events[i].key == event {
			ei = i
			break
		}
	}
	if ei < 0 {
		arr := writeArray(entries, 2)
		key, _ := json.Marshal(event)
		if h != nil && len(events) == 0 && !isNull(h.raw) {
			// A hooks object the user left empty: only its {} is replaced, the
			// entries indented to the column it sits at.
			col := d.memberIndent(hooksKey)
			obj := []byte("{\n" + col + "  " + string(key) + ": " + string(renderArrayAt(entries, col+"  ")) + "\n" + col + "}")
			d.setHooks(obj)
			return nil
		}
		if h != nil && !isNull(h.raw) {
			if obj, ok := spliceAppend(h.raw, true, key, arr); ok {
				d.setHooks(obj)
				return nil
			}
		}
		d.setHooks(writeObject(append(events, member{key: event, raw: arr}), 1))
		return nil
	}

	var arr []byte
	if old, _ := parseArray(event, events[ei].raw); len(old) == 0 && len(entries) > 0 {
		// An event the user left as an empty array: only its [] is replaced.
		arr = renderArrayAt(entries, d.eventIndent(h.raw, ei))
	} else {
		arr = spliceEntries(events[ei].raw, entries)
	}
	if obj, ok := spliceReplace(h.raw, ei, arr); ok {
		d.setHooks(obj)
		return nil
	}
	events[ei].raw = arr
	d.setHooks(writeObject(events, 1))
	return nil
}

// spliceEntries is the array old with its entries changed to entries, by
// taking out the old ones entries lacks and putting the ones it adds after the
// last, so the bytes of every entry that stays, and the layout between them,
// are the ones the file had. An array that cannot be spliced that way is
// rendered whole.
func spliceEntries(old []byte, entries []json.RawMessage) []byte {
	oldEntries, err := parseArray("", old)
	if err != nil || len(oldEntries) == 0 {
		return writeArray(entries, 2)
	}
	var removed []int
	j := 0
	for i, o := range oldEntries {
		if j < len(entries) && bytes.Equal(o, entries[j]) {
			j++
		} else {
			removed = append(removed, i)
		}
	}
	out := old
	for _, e := range entries[j:] {
		var ok bool
		if out, ok = spliceAppend(out, false, nil, e); !ok {
			return writeArray(entries, 2)
		}
	}
	for k := len(removed) - 1; k >= 0; k-- {
		var ok bool
		if out, ok = spliceRemove(out, false, removed[k]); !ok {
			return writeArray(entries, 2)
		}
	}
	return out
}

// setHooks replaces the value of the top-level hooks member, or adds the
// member when the document has none, in the document's own bytes when it can.
func (d *Document) setHooks(obj []byte) {
	for i := range d.members {
		if d.members[i].key == hooksKey {
			d.members[i].set(obj)
			d.edit(func(buf []byte) ([]byte, bool) { return spliceReplace(buf, i, obj) })
			return
		}
	}
	d.members = append(d.members, member{key: hooksKey, raw: obj})
	d.edit(func(buf []byte) ([]byte, bool) { return spliceAppend(buf, true, []byte(`"hooks"`), obj) })
}

// edit applies a splice to the document's own bytes, which a document starts
// editing as a copy of what it was read as. When there is nothing to splice
// into, or the splice cannot be made, the document is from then on rendered
// from its members.
func (d *Document) edit(splice func(buf []byte) ([]byte, bool)) {
	if d.canonical {
		return
	}
	if d.buf == nil {
		d.buf = bytes.Clone(d.src)
	}
	out, ok := splice(d.buf)
	if !ok {
		d.canonical, d.buf = true, nil
		return
	}
	d.buf = out
}

// RemoveHookEvent deletes one event key from the hooks object, and the hooks
// object itself when that leaves it empty.
//
// Writing an empty array instead parses identically and READS differently, and
// the difference is the whole promise detach makes. watch creates the hooks
// object and one key per event it installs; a detach that only emptied them
// left a hooks object and four event keys in a file that had none before, and
// the file had to be repaired by hand. A user checks "as found" by looking at
// the file, or at git diff on a dotfiles repository.
//
// Only a key emptied by the caller is removed. An event another tool owns keeps
// its entries and its key, and an events object that still holds anything keeps
// both -- tidying those would be editing settings nobody asked us to touch.
//
// An event name that is not valid UTF-8 is refused as SetHookEntries refuses
// it: no key in the file can be that name.
func (d *Document) RemoveHookEvent(event string) error {
	if err := d.checkEvent(event); err != nil {
		return err
	}
	events, err := d.hookEvents()
	if err != nil {
		return err
	}
	kept := make([]member, 0, len(events))
	for _, m := range events {
		if m.key == event {
			continue
		}
		kept = append(kept, m)
	}
	if len(kept) == len(events) {
		// Not present. Nothing to remove, and nothing to rewrite: an
		// unconditional rewrite here would reformat a hooks object this call was
		// not asked to change.
		return nil
	}
	h := d.find(hooksKey)
	if h == nil {
		return nil
	}
	if len(kept) == 0 {
		d.removeMember(hooksKey)
		return nil
	}
	for i := range events {
		if events[i].key == event {
			if obj, ok := spliceRemove(h.raw, true, i); ok {
				d.setHooks(obj)
				return nil
			}
		}
	}
	d.setHooks(writeObject(kept, 1))
	return nil
}

// checkEvent refuses an event name JSON cannot carry (ErrEventNotUTF8).
func (d *Document) checkEvent(event string) error {
	if utf8.ValidString(event) {
		return nil
	}
	return &Error{Path: d.path, Err: fmt.Errorf("%w: %q", ErrEventNotUTF8, event)}
}

func (d *Document) removeMember(key string) {
	for i := range d.members {
		if d.members[i].key == key {
			d.members = append(d.members[:i], d.members[i+1:]...)
			d.edit(func(buf []byte) ([]byte, bool) { return spliceRemove(buf, true, i) })
			return
		}
	}
}

func (d *Document) hookEvents() ([]member, error) {
	h := d.find(hooksKey)
	if h == nil || isNull(h.raw) {
		return nil, nil
	}
	events, err := parseObject(h.raw, valueOnly)
	if err != nil {
		return nil, d.fail(h.at, fmt.Errorf("hooks: %w", err))
	}
	for i := range events {
		events[i].at = events[i].at.in(h.at)
	}
	return events, nil
}

func (d *Document) find(key string) *member {
	for i := range d.members {
		if d.members[i].key == key {
			return &d.members[i]
		}
	}
	return nil
}

func isNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

// objectExtent says whether parseObject's input is a whole document, where
// anything after the closing brace is an error, or one value inside one.
type objectExtent bool

const (
	wholeDocument objectExtent = true
	valueOnly     objectExtent = false
)

// parseObject splits an object into ordered members with raw values. For a
// wholeDocument, anything after the closing brace is an error. Duplicate keys
// are refused: an encoder would silently keep one of them, and editing a
// document whose meaning depends on which is not editing, it is guessing.
//
// Every error comes back as an offsetError holding where in data the decoder
// stopped, and every member holds where in data its value starts.
func parseObject(data []byte, extent objectExtent) (_ []member, err error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	closed := false
	defer func() {
		if err != nil {
			err = refusal(data, dec.InputOffset(), closed, err)
		}
	}()

	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, errors.New("not a JSON object")
	}

	var members []member
	seen := map[string]bool{}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, errors.New("object key is not a string")
		}
		if seen[key] {
			return nil, fmt.Errorf("duplicate key %q", key)
		}
		seen[key] = true

		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		// The decoder stands at the end of the value it just returned.
		members = append(members, member{key: key, raw: raw, at: posAt(int(dec.InputOffset()) - len(raw))})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	closed = true
	if extent == wholeDocument {
		if _, err := dec.Token(); err != io.EOF {
			return nil, errors.New("trailing data after the top-level object")
		}
	}
	return members, nil
}

// parseArray splits the value of hooks.<event> into its entries.
func parseArray(event string, data []byte) ([]json.RawMessage, error) {
	if isNull(data) {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))

	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '[' {
		return nil, fmt.Errorf("hook event %q is not an array", event)
	}

	var items []json.RawMessage
	for dec.More() {
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		items = append(items, raw)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	return items, nil
}

// Rendering uses two-space indentation, which is what Claude Code itself
// writes, so a file this program has touched looks like one Claude Code has.

func writeObject(members []member, depth int) []byte {
	if len(members) == 0 {
		return []byte("{}")
	}
	var b bytes.Buffer
	b.WriteString("{\n")
	for i, m := range members {
		b.WriteString(indent(depth + 1))
		// Marshalling a string cannot fail: invalid UTF-8 is replaced, not refused.
		key, _ := json.Marshal(m.key)
		b.Write(key)
		b.WriteString(": ")
		b.Write(m.raw)
		if i < len(members)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString(indent(depth))
	b.WriteByte('}')
	return b.Bytes()
}

func writeArray(items []json.RawMessage, depth int) []byte {
	if len(items) == 0 {
		return []byte("[]")
	}
	var b bytes.Buffer
	b.WriteString("[\n")
	for i, item := range items {
		b.WriteString(indent(depth + 1))
		b.Write(item)
		if i < len(items)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString(indent(depth))
	b.WriteByte(']')
	return b.Bytes()
}

// Indent returns the indentation for one nesting depth.
func Indent(depth int) string { return indent(depth) }

func indent(depth int) string { return strings.Repeat("  ", depth) }

// memberIndent is the indentation of the line the top-level member key starts
// on in the document as it stands, or the editor's own for a document with no
// bytes to ask.
func (d *Document) memberIndent(key string) string {
	cur := d.src
	if d.buf != nil {
		cur = d.buf
	}
	for i := range d.members {
		if d.members[i].key != key {
			continue
		}
		if spans, ok := spansOf(cur, true); ok && i < len(spans) {
			return lineIndent(cur, spans[i].start)
		}
	}
	return indent(1)
}

// eventIndent is the indentation of the line event ei starts on in the hooks
// object raw, or that of the hooks member when raw is written on one line.
func (d *Document) eventIndent(raw []byte, ei int) string {
	spans, ok := spansOf(raw, true)
	if ok && ei < len(spans) && bytes.IndexByte(raw[:spans[ei].start], '\n') >= 0 {
		return lineIndent(raw, spans[ei].start)
	}
	return d.memberIndent(hooksKey)
}

// lineIndent is the run of spaces and tabs at the start of the line that holds
// offset at.
func lineIndent(b []byte, at int) string {
	start := bytes.LastIndexByte(b[:at], '\n') + 1
	end := start
	for end < at && (b[end] == ' ' || b[end] == '\t') {
		end++
	}
	return string(b[start:end])
}

// renderArrayAt renders entries as a multi-line array whose closing bracket is
// at base.
func renderArrayAt(entries []json.RawMessage, base string) []byte {
	var b bytes.Buffer
	b.WriteString("[\n")
	for i, e := range entries {
		b.WriteString(base + "  ")
		b.Write(e)
		if i < len(entries)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString(base + "]")
	return b.Bytes()
}
