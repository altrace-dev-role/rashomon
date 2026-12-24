package consent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// SDK surface recording states harnesses.json carries (Technical spec 6.2,
// TD-15): the Agent SDK surface is paused until the consent screen's second
// question gets y.
const (
	SDKRecordPaused = "paused"
	SDKRecordOn     = "on"
)

// HarnessesPath is harnesses.json under a store root.
func HarnessesPath(root string) string { return filepath.Join(root, store.FileHarnesses) }

// WriteSDKAnswer records the answer to the consent screen's second question
// in root's harnesses.json as surfaces.sdk.record: "on" for y, "paused" for
// anything else. Every other key in the file is kept as it was read, and a
// surface's steer state is set to "off" only where none is recorded yet. The
// file is replaced by temporary file, sync and rename, at mode 0600.
//
// It records the answer only; the hook paths read it through SDKRecording
// (SDK-GATE1).
func WriteSDKAnswer(root string, record bool) error {
	h, err := readHarnesses(root)
	if err != nil {
		return err
	}
	state := SDKRecordPaused
	if record {
		state = SDKRecordOn
	}
	return h.write(state)
}

// WriteSDKDefault is WriteSDKAnswer for a consent where the second question
// was not asked (--yes): it records the default, "paused", only where
// harnesses.json records no answer yet, and otherwise writes nothing, so an
// earlier y stays as it is.
func WriteSDKDefault(root string) error {
	h, err := readHarnesses(root)
	if err != nil {
		return err
	}
	if _, ok := h.sdk["record"]; ok {
		return nil
	}
	return h.write(SDKRecordPaused)
}

// SDKRecording is whether root's harnesses.json says to record Agent SDK
// programs: true only for surfaces.sdk.record "on", which a y to the consent
// screen's second question writes. No file, no answer, any other answer, or
// a file that does not read is false: no answer is not a y (SDK-GATE1,
// B309). It reads one small file, and only for a call an SDK program made.
func SDKRecording(root string) bool {
	h, err := readHarnesses(root)
	if err != nil {
		return false
	}
	var state string
	return json.Unmarshal(h.sdk["record"], &state) == nil && state == SDKRecordOn
}

// harnesses is harnesses.json as read, down to surfaces.sdk, each level kept
// as raw JSON so a write changes only the keys it sets.
type harnesses struct {
	path               string
	doc, surfaces, sdk map[string]json.RawMessage
}

// maxHarnessesBytes bounds the read of harnesses.json, a few keys a command
// writes: consent.json's cap, since the file has none of its own.
const maxHarnessesBytes = CapBytes

// readHarnesses reads root's harnesses.json, a missing one as a new document.
// The read is regfile.ReadCapped's, since SDKRecording reads it on a hook's
// path: a named pipe or a device at its name is refused at the open and never
// waited on, and a file over maxHarnessesBytes is refused unread. Both are
// errors, so the file is left as it is and SDKRecording reads false.
func readHarnesses(root string) (*harnesses, error) {
	h := &harnesses{
		path:     HarnessesPath(root),
		doc:      map[string]json.RawMessage{},
		surfaces: map[string]json.RawMessage{},
		sdk:      map[string]json.RawMessage{},
	}
	b, err := regfile.ReadCapped(h.path, maxHarnessesBytes)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		h.doc["version"] = json.RawMessage("1")
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(b, &h.doc); err != nil || h.doc == nil {
			return nil, fmt.Errorf("consent: %s is not a JSON object; leaving it as it is", store.FileHarnesses)
		}
	}
	if raw, ok := h.doc["surfaces"]; ok {
		if err := json.Unmarshal(raw, &h.surfaces); err != nil || h.surfaces == nil {
			return nil, fmt.Errorf("consent: %s surfaces is not a JSON object; leaving it as it is", store.FileHarnesses)
		}
	}
	if raw, ok := h.surfaces["sdk"]; ok {
		if err := json.Unmarshal(raw, &h.sdk); err != nil || h.sdk == nil {
			return nil, fmt.Errorf("consent: %s surfaces.sdk is not a JSON object; leaving it as it is", store.FileHarnesses)
		}
	}
	return h, nil
}

// write sets surfaces.sdk.record to state, and surfaces.sdk.steer to "off"
// where none is recorded, and replaces the file.
func (h *harnesses) write(state string) error {
	var err error
	if h.sdk["record"], err = json.Marshal(state); err != nil {
		return err
	}
	if _, ok := h.sdk["steer"]; !ok {
		h.sdk["steer"] = json.RawMessage(`"off"`)
	}
	if h.surfaces["sdk"], err = json.Marshal(h.sdk); err != nil {
		return err
	}
	if h.doc["surfaces"], err = json.Marshal(h.surfaces); err != nil {
		return err
	}
	out, err := json.Marshal(h.doc)
	if err != nil {
		return err
	}
	return replace(h.path, append(out, '\n'))
}
