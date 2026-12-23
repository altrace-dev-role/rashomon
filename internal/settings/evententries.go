package settings

import (
	"bytes"
	"encoding/json"
)

// This file is the read a hook makes on every tool call: the entries of one
// event, without a Document. A Document copies every top-level value and
// every event it holds, so what a call cost grew with each entry installed
// for any other event; this read allocates the file's own buffer and the
// slice it returns.

// LoadHookEntries is the entries under hooks.<event> of the settings file at
// path: what Load and then HookEntries give, with the same errors. The
// entries are parts of the one buffer the file was read into.
func LoadHookEntries(path, event string) ([]json.RawMessage, error) {
	data, err := readSettings(path)
	if err != nil {
		return nil, err
	}
	return eventEntries(path, data, event)
}

// eventEntries is LoadHookEntries over the file's bytes. The walk answers
// only for a file whose shape leaves no question; every other one, a file
// that is not JSON included, goes to the Document, so there is one place
// that refuses and one that says why.
func eventEntries(path string, data []byte, event string) ([]json.RawMessage, error) {
	if json.Valid(data) {
		if entries, ok := walkEntries(data, event); ok {
			return entries, nil
		}
	}
	doc, err := parseOwned(path, data)
	if err != nil {
		return nil, err
	}
	return doc.HookEntries(event)
}

// walkEntries finds hooks.<event> in valid JSON. ok is false for whatever
// the Document would refuse or read by a rule of its own: a level that is
// not the kind it should be, and the keys memberOf leaves.
func walkEntries(data []byte, event string) (entries []json.RawMessage, ok bool) {
	hooks, ok := memberOf(data, hooksKey)
	if !ok || hooks == nil || isNull(hooks) {
		return nil, ok
	}
	list, ok := memberOf(hooks, event)
	if !ok || list == nil || isNull(list) {
		return nil, ok
	}
	if list[0] != '[' {
		return nil, false
	}
	for i := skipSpace(list, 1); list[i] != ']'; {
		end := skipValue(list, i)
		entries = append(entries, json.RawMessage(list[i:end:end]))
		if i = skipSpace(list, end); list[i] == ',' {
			i = skipSpace(list, i+1)
		}
	}
	return entries, true
}

// maxWalkedKeys is how many keys of one object memberOf holds to tell a
// duplicate by, which it does by comparing each with those before it.
const maxWalkedKeys = 48

// memberOf is the value of key in obj, valid JSON, or nil where obj has no
// such key. ok is false where obj is not an object, holds more keys than
// maxWalkedKeys, or holds one twice, and for a key with an escape or a byte
// outside ASCII, whose spelling is not its name.
func memberOf(obj []byte, key string) (value []byte, ok bool) {
	i := skipSpace(obj, 0)
	if obj[i] != '{' {
		return nil, false
	}
	var seen [maxWalkedKeys][]byte
	n := 0
	for i = skipSpace(obj, i+1); obj[i] != '}'; n++ {
		end := skipString(obj, i)
		name := obj[i+1 : end-1]
		if n == maxWalkedKeys || !plainKey(name) {
			return nil, false
		}
		for _, s := range seen[:n] {
			if bytes.Equal(s, name) {
				return nil, false
			}
		}
		seen[n] = name
		i = skipSpace(obj, skipSpace(obj, end)+1) // past the colon
		end = skipValue(obj, i)
		if string(name) == key {
			value = obj[i:end:end]
		}
		if i = skipSpace(obj, end); obj[i] == ',' {
			i = skipSpace(obj, i+1)
		}
	}
	return value, true
}

// plainKey reports whether a key's bytes between its quotes are its name.
func plainKey(name []byte) bool {
	for _, c := range name {
		if c == '\\' || c >= 0x80 {
			return false
		}
	}
	return true
}

// The three skips read valid JSON only, so each stops inside b, or for a
// top-level scalar at its end.

func skipSpace(b []byte, i int) int {
	for i < len(b) && (b[i] == ' ' || b[i] == '\t' || b[i] == '\n' || b[i] == '\r') {
		i++
	}
	return i
}

// skipString is the index after the closing quote of the string at i.
func skipString(b []byte, i int) int {
	for i++; b[i] != '"'; i++ {
		if b[i] == '\\' {
			i++
		}
	}
	return i + 1
}

// skipValue is the index after the value at i.
func skipValue(b []byte, i int) int {
	switch b[i] {
	case '"':
		return skipString(b, i)
	case '{', '[':
		for depth := 0; ; {
			switch b[i] {
			case '"':
				i = skipString(b, i)
				continue
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			}
			if i++; depth == 0 {
				return i
			}
		}
	}
	for i < len(b) && bytes.IndexByte([]byte(",]} \t\n\r"), b[i]) < 0 {
		i++
	}
	return i
}
