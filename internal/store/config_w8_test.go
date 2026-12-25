package store

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestSTC1_AConfigOverItsSizeIsNotWritten (STORE-3): a change that would
// write a config.json over maxConfigBytes, the bound ReadConfig reads under,
// is refused with ErrConfigTooLarge and the file is left as it was and still
// reads. Before, the verb wrote it, and every hook then read the file as
// unreadable and clamped the notes until `steer on --repair` discarded every
// switch. Premise: a change one switch larger than the file is written.
func TestSTC1_AConfigOverItsSizeIsNotWritten(t *testing.T) {
	root := t.TempDir()
	if _, err := UpdateConfig(root, func(c *Config) { c.SteerProjects = map[string]string{"/p": SwitchOff} }); err != nil {
		t.Fatalf("premise: a small change = %v, want it written", err)
	}
	path := filepath.Join(root, FileConfig)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = UpdateConfig(root, func(c *Config) {
		for i := range maxConfigBytes / 16 {
			c.SteerProjects["/project/"+strconv.Itoa(i)] = SwitchOff
		}
	})
	if !errors.Is(err, ErrConfigTooLarge) {
		t.Errorf("a change over the size = %v, want ErrConfigTooLarge", err)
	}
	if after, rerr := os.ReadFile(path); rerr != nil || !bytes.Equal(before, after) {
		t.Errorf("the refused change left %d bytes (%v), want the %d before it", len(after), rerr, len(before))
	}
	if c, err := ReadConfig(root); err != nil || !c.SteerOffFor("/p") || c.SteerOffFor("/project/1") {
		t.Errorf("the config after the refused change reads %+v, %v; want the one switch and no error", c, err)
	}
}

// TestSTC1_AKeyInAnotherCaseIsNotKeptBesideItsSwitch (STORE-4):
// encoding/json matches a key to its field without regard to case, so a
// hand's "Steer_User":"off" is the user's steer switch, off. Turning the
// switch on drops that key: the next read is on. Before, the key stayed in
// the keys this build does not name and was written back beside the change,
// so `steer on` printed on over a file whose next read was off. A key no
// field matches in any case is still kept. Premise: the file reads off.
func TestSTC1_AKeyInAnotherCaseIsNotKeptBesideItsSwitch(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, FileConfig)
	if err := os.WriteFile(path, []byte(`{"Steer_User":"off","LATER":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, err := ReadConfig(root); err != nil || !c.SteerOffUser() {
		t.Fatalf("premise: the hand-written key reads %+v, %v; want the user's switch off", c, err)
	}
	if _, err := UpdateConfig(root, func(c *Config) { c.SteerUser = "" }); err != nil {
		t.Fatal(err)
	}
	c, err := ReadConfig(root)
	if err != nil || c.SteerOffUser() {
		t.Errorf("after the switch was turned on the config reads off %v, %v; want on", c.SteerOffUser(), err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(b)), "steer_user") || !strings.Contains(string(b), `"LATER":1`) {
		t.Errorf("config.json %s, want no steer_user key in any case and LATER kept", b)
	}
}
