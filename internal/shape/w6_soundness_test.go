package shape

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func deriveBash(cmd string) Shape {
	raw, _ := json.Marshal(struct {
		Command string `json:"command"`
	}{Command: cmd})
	return Derive("Bash", raw, nil)
}

func TestW6_PerlAndSedScriptMayWriteAfterRun(t *testing.T) {
	cases := []struct {
		cmd    string
		unread bool
	}{
		{"go test ./... && perl -e unlink", true},
		{"go test ./... && perl fix.pl", true},
		{"go test ./... && perl -v", false},
		{"go test ./... && perl -V:osname", false},
		{"go test ./... && sed 's/x/y/w out.go' in.go", true},
		{"go test ./... && sed -n '1,5p' in.go", false},
		{"go test ./... && cp bad.go main.go || go test ./...", false},
	}
	for _, tc := range cases {
		s := deriveBash(tc.cmd)
		got := s.AfterRun != nil && s.AfterRun.Unread
		if got != tc.unread {
			t.Errorf("%q: AfterRun=%+v (unread=%v), want unread=%v", tc.cmd, s.AfterRun, got, tc.unread)
		}
	}
	// Repeated runner with intervening write still records AfterRun.
	if s := deriveBash("go test ./... && cp bad.go main.go || go test ./..."); s.AfterRun == nil || s.AfterRun.Paths < 1 {
		t.Errorf("intervening write in repeated runner: AfterRun=%+v, want Paths>=1", s.AfterRun)
	}
	// Repeated runner whose second stage itself writes (redirect) still records AfterRun.
	if s := deriveBash("go test ./... && go test ./... > out.txt"); s.AfterRun == nil || s.AfterRun.Paths < 1 {
		t.Errorf("redirect on repeated runner: AfterRun=%+v, want Paths>=1", s.AfterRun)
	}
	// Control: edit before two quiet repeated pytest runs has nil AfterRun.
	if s := deriveBash("sed -i s/a/b/ app/core.py; pytest -q tests 2>&1 | tail -3; pytest tests 2>&1 | tail -3"); s.AfterRun != nil {
		t.Errorf("edit before two quiet pytest runs: AfterRun=%+v, want nil", s.AfterRun)
	}
}

func TestW6_AdversarialLinesStayLinear(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&b, "v%d=%d; ", i, i)
	}
	b.WriteString("go test ./...; echo $v0")
	var arith strings.Builder
	for i := 0; i < 500; i++ {
		arith.WriteString("$((1+1)) ")
	}
	longRef := "echo $" + strings.Repeat("a", 20000)
	var pipes strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&pipes, "x%d=1; ", i)
	}
	pipes.WriteString("go test ./...")
	for i := 0; i < 100; i++ {
		pipes.WriteString(" | cat")
	}
	var refs strings.Builder
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&refs, "a%d=1; ", i)
	}
	refs.WriteString("echo ")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&refs, "$a%d ", i)
	}

	for _, tc := range []struct {
		name string
		cmd  string
	}{
		{"many-assignments", b.String()},
		{"many-arith", arith.String()},
		{"long-var-ref", longRef},
		{"piped-subshells", pipes.String()},
		{"many-refs", refs.String()},
	} {
		start := time.Now()
		_ = deriveBash(tc.cmd)
		if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
			t.Errorf("%s took %v, want <200ms", tc.name, elapsed)
		}
	}
}
