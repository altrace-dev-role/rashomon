package store

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestSS2_TheStartShownBitIsOmittedWhenFalse (rulings 129, 130 and 133):
// start_shown is absent where its fact is false, as launch and
// location_unread are, so a line whose start the hook did not see costs no
// byte, and a record before schema 12, which has no such key, reads false.
// Break: drop omitempty, rename the key, or move the version.
func TestSS2_TheStartShownBitIsOmittedWhenFalse(t *testing.T) {
	plain, err := json.Marshal(Declaration{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), "start_shown") {
		t.Errorf("a declaration whose start was not seen carries the key: %s", plain)
	}
	shown, err := json.Marshal(Declaration{StartShown: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(shown), `"start_shown":true`) != 1 {
		t.Errorf("a start the hook saw is not recorded once, as the declaration's key: %s", shown)
	}
	var back Declaration
	if err := json.Unmarshal(shown, &back); err != nil || !back.StartShown {
		t.Errorf("the bit does not read back: %v, %+v", err, back.StartShown)
	}
	if StartShownSchemaVersion != 12 {
		t.Errorf("StartShownSchemaVersion %d: the bit landed at 12", StartShownSchemaVersion)
	}
	if CallSchemaVersion < StartShownSchemaVersion {
		t.Errorf("CallSchemaVersion %d: the writer stamps the bit's version or a later one, %d", CallSchemaVersion, StartShownSchemaVersion)
	}
}
