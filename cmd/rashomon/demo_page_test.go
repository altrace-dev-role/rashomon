package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPL14_DemoPageWritesStructureAndProcessGraphOffline(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "rashomon")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build rashomon: %v\n%s", err, out)
	}
	outDir := filepath.Join(t.TempDir(), "pages")
	stdout, err := exec.Command(bin, "demo", "--page", outDir).CombinedOutput()
	if err != nil {
		t.Fatalf("rashomon demo --page: %v\n%s", err, stdout)
	}
	if !strings.Contains(string(stdout), "rashomon-xray.html") || !strings.Contains(string(stdout), "rashomon-graph.html") {
		t.Errorf("stdout missing generated file names:\n%s", stdout)
	}

	xrayHTML, err := os.ReadFile(filepath.Join(outDir, "rashomon-xray.html"))
	if err != nil {
		t.Fatalf("read xray html: %v", err)
	}
	graphHTML, err := os.ReadFile(filepath.Join(outDir, "rashomon-graph.html"))
	if err != nil {
		t.Fatalf("read graph html: %v", err)
	}
	for name, body := range map[string]string{"xray": string(xrayHTML), "graph": string(graphHTML)} {
		cleaned := strings.ReplaceAll(body, "http://www.w3.org/2000/svg", "")
		if strings.Contains(cleaned, "https://") || strings.Contains(cleaned, "http://") {
			t.Errorf("%s page contains external URL", name)
		}
	}
	if !strings.Contains(string(xrayHTML), `"sample":true`) {
		t.Errorf("xray page missing sample flag")
	}
	if !strings.Contains(string(graphHTML), `"flow":`) || !strings.Contains(string(graphHTML), `"units":`) {
		t.Errorf("graph page missing structure units or process flow")
	}

	// Refuse to overwrite existing files and reject combining --full with --page.
	if out, err := exec.Command(bin, "demo", "--page", outDir).CombinedOutput(); err == nil {
		t.Errorf("demo --page overwrote existing files:\n%s", out)
	}
	if out, err := exec.Command(bin, "demo", "--full", "--page", t.TempDir()).CombinedOutput(); err == nil {
		t.Errorf("demo allowed --full with --page:\n%s", out)
	}
	if out, err := exec.Command(bin, "demo", "--page").CombinedOutput(); err == nil {
		t.Errorf("demo allowed missing --page directory:\n%s", out)
	}
}
