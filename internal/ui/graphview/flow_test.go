package graphview

import "testing"

func TestCommandNameIsTheFirstProgramDoingTheWork(t *testing.T) {
	for cmd, want := range map[string]string{
		"cd /x && timeout 30 make check":            "make check",
		"grep -n 'a|func b' x && make test":         "make test",
		"grep \"x; func y\" z":                      "",
		"echo \\\"; make build":                     "make build",
		"A=1 sudo ./bin/tool -v":                    "tool",
		"echo ===; grep -rn x . | head; make build": "make build",
		"grep -rn thing . | wc -l":                  "",
		"cat > a <<'EOF'\nfunc main() {}\nEOF":      "",
		"cat <<EOF > a\nalpha beta\nEOF\nmake test": "make test",
		"python3 - <<\"PY\"\nimport os\nPY":         "python3",
	} {
		if got := commandName(cmd); got != want {
			t.Errorf("commandName(%q) = %q, want %q", cmd, got, want)
		}
	}
}
