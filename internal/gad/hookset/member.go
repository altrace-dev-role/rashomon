package hookset

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

// Edits of one top-level key of a JSON object, made on the bytes the person
// wrote. settings.Document edits what is under "hooks"; an agent whose file
// keeps each tool's hooks under the tool's own key, or that needs a version
// beside them, is edited here. A key set where there was none and then removed
// leaves the bytes the file started as.

// ErrObject reports data that is not one JSON object with each key once.
var ErrObject = errors.New("hookset: not a JSON object this can edit")

// span is one member: where its key starts, and where its value starts and
// ends.
type span struct {
	key               string
	start, value, end int
}

// spans splits the object data into its members and says where its braces are.
func spans(data []byte) (ms []span, open, shut int, err error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, 0, 0, fmt.Errorf("%w: %v", ErrObject, err)
	}
	if tok != json.Delim('{') {
		return nil, 0, 0, ErrObject
	}
	prev := int(dec.InputOffset())
	open = prev - 1
	for dec.More() {
		start := prev + bytes.IndexByte(data[prev:], '"')
		tok, err := dec.Token()
		if err != nil {
			return nil, 0, 0, fmt.Errorf("%w: %v", ErrObject, err)
		}
		key, _ := tok.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, 0, 0, fmt.Errorf("%w: %v", ErrObject, err)
		}
		if slices.ContainsFunc(ms, func(m span) bool { return m.key == key }) {
			return nil, 0, 0, fmt.Errorf("%w: key %q is there twice", ErrObject, key)
		}
		prev = int(dec.InputOffset())
		ms = append(ms, span{key, start, prev - len(v), prev})
	}
	if _, err := dec.Token(); err != nil {
		return nil, 0, 0, fmt.Errorf("%w: %v", ErrObject, err)
	}
	shut = int(dec.InputOffset())
	if _, err := dec.Token(); err != io.EOF {
		return nil, 0, 0, fmt.Errorf("%w: something follows it", ErrObject)
	}
	return ms, open, shut, nil
}

func blank(data []byte) bool { return len(bytes.TrimSpace(data)) == 0 }

func find(ms []span, key string) int {
	return slices.IndexFunc(ms, func(m span) bool { return m.key == key })
}

// Member is the raw value of a top-level key of the object data; an empty file
// has none.
func Member(data []byte, key string) (json.RawMessage, bool, error) {
	if blank(data) {
		return nil, false, nil
	}
	ms, _, _, err := spans(data)
	if err != nil {
		return nil, false, err
	}
	i := find(ms, key)
	if i < 0 {
		return nil, false, nil
	}
	return bytes.Clone(data[ms[i].value:ms[i].end]), true, nil
}

// SetMember is data with one top-level key set to value, in place when the key
// is there and after the last member when it is not. value is written as it is
// given, but for an object kept on one line, which stays on one.
func SetMember(data []byte, key string, value json.RawMessage) ([]byte, error) {
	if !json.Valid(value) {
		return nil, fmt.Errorf("hookset: the value for %q is not JSON", key)
	}
	k, err := json.Marshal(key)
	if err != nil {
		return nil, err
	}
	if blank(data) {
		return slices.Concat([]byte("{\n  "), k, []byte(": "), value, []byte("\n}\n")), nil
	}
	ms, open, shut, err := spans(data)
	if err != nil {
		return nil, err
	}
	if len(ms) == 0 {
		return slices.Concat(data[:open], []byte("{\n  "), k, []byte(": "), value, []byte("\n}"), data[shut:]), nil
	}
	if i := find(ms, key); i >= 0 {
		return slices.Concat(data[:ms[i].value], value, data[ms[i].end:]), nil
	}
	sep := separator(data, open, ms)
	if !bytes.ContainsRune(sep, '\n') {
		var b bytes.Buffer
		if json.Compact(&b, value) == nil {
			value = b.Bytes()
		}
	}
	at := ms[len(ms)-1].end
	return slices.Concat(data[:at], sep, k, []byte(": "), value, data[at:]), nil
}

// separator is what the object puts between members: what stands between its
// last two, or for a single member a comma and the break its own line has.
func separator(data []byte, open int, ms []span) []byte {
	if n := len(ms); n >= 2 {
		return data[ms[n-2].end:ms[n-1].start]
	}
	gap := data[open+1 : ms[0].start]
	if i := bytes.LastIndexByte(gap, '\n'); i >= 0 {
		return slices.Concat([]byte(","), gap[i:])
	}
	return []byte(", ")
}

// RemoveMember is data without one top-level key; data that has no such key is
// returned as it is.
func RemoveMember(data []byte, key string) ([]byte, error) {
	if blank(data) {
		return data, nil
	}
	ms, open, shut, err := spans(data)
	if err != nil {
		return nil, err
	}
	i := find(ms, key)
	switch {
	case i < 0:
		return data, nil
	case len(ms) == 1:
		return slices.Concat(data[:open], []byte("{}"), data[shut:]), nil
	case i == 0:
		return slices.Concat(data[:ms[0].start], data[ms[1].start:]), nil
	}
	return slices.Concat(data[:ms[i-1].end], data[ms[i].end:]), nil
}
