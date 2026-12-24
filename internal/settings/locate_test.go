package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestW8A4_WindowsManagedPathIsUnderProgramFiles (W8-A4 M3): Claude Code
// reads its managed settings on Windows under Program Files and no longer
// reads C:\ProgramData\ClaudeCode, the path this package named, so a managed
// disableAllHooks was never seen there. The path follows %ProgramFiles%, and
// is C:\Program Files where the variable is empty. Break: return the
// ProgramData path.
func TestW8A4_WindowsManagedPathIsUnderProgramFiles(t *testing.T) {
	rows := []struct{ programFiles, want string }{
		{"", `C:\Program Files\ClaudeCode\managed-settings.json`},
		{`C:\Program Files`, `C:\Program Files\ClaudeCode\managed-settings.json`},
		{`D:\Programs`, `D:\Programs\ClaudeCode\managed-settings.json`},
		{`D:\Programs\`, `D:\Programs\ClaudeCode\managed-settings.json`},
		{`\`, `C:\Program Files\ClaudeCode\managed-settings.json`},
	}
	for _, row := range rows {
		if got := windowsManagedPath(row.programFiles); got != row.want {
			t.Errorf("windowsManagedPath(%q) = %q, want %q", row.programFiles, got, row.want)
		}
	}
	if runtime.GOOS != "windows" {
		return
	}
	t.Setenv("RASHOMON_MANAGED_SETTINGS_PATH", "")
	t.Setenv("ProgramFiles", `E:\PF`)
	if got, want := managedPath(), `E:\PF\ClaudeCode\managed-settings.json`; got != want {
		t.Errorf("managedPath() = %q, want %q", got, want)
	}
}

// TestW8A4_ANullDisableAllHooksSetsNothing (W8-A4): a layer whose
// disableAllHooks is null does not set the key. It decoded as an explicit
// false, so a local null above a user true read as hooks enabled by the
// local layer, and watch installed an entry that never fired. The twin holds
// that an explicit false in the same place still decides. Break: drop the
// null test in HooksDisabled.
func TestW8A4_ANullDisableAllHooksSetsNothing(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	user := write("user.json", `{"disableAllHooks": true}`)
	rows := []struct {
		label, local string
		want         Decision
	}{
		{"null", `{"disableAllHooks": null}`, Decision{Disabled: true, Layer: LayerUser}},
		{"null with space around it", "{\"disableAllHooks\" :\n null \n}", Decision{Disabled: true, Layer: LayerUser}},
		{"false", `{"disableAllHooks": false}`, Decision{Disabled: false, Layer: LayerLocal}},
		{"absent", `{}`, Decision{Disabled: true, Layer: LayerUser}},
	}
	for _, row := range rows {
		loc := Locations{Local: write("local.json", row.local), User: user}
		got, err := HooksDisabled(loc)
		if err != nil || got != row.want {
			t.Errorf("local %s over user true: %+v, %v; want %+v", row.label, got, err, row.want)
		}
	}
	// null in every layer that holds the key: no layer sets it, so hooks run.
	loc := Locations{Local: write("local.json", `{"disableAllHooks": null}`), User: write("user.json", `{"disableAllHooks": null}`)}
	if got, err := HooksDisabled(loc); err != nil || got != (Decision{}) {
		t.Errorf("null in both layers: %+v, %v; want no layer deciding", got, err)
	}
	// What is neither a boolean nor null is still refused.
	loc = Locations{Local: write("local.json", `{"disableAllHooks": "null"}`)}
	if _, err := HooksDisabled(loc); err == nil {
		t.Error(`disableAllHooks: "null" (a string) was read as a boolean`)
	}
}
