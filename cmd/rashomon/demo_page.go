package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/xray"
)

// demoArgs parses `rashomon demo [--full | --page DIR]`. It resolves --page's
// directory before sealDemoEnv changes the working directory.
func demoArgs(args []string) (full bool, pageDir string, err error) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--full":
			full = true
		case "--page":
			if i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "-") {
				return false, "", errors.New("--page needs a directory")
			}
			pageDir = args[i+1]
			i++
		default:
			return false, "", fmt.Errorf("unknown argument %q", args[i])
		}
	}
	if full && pageDir != "" {
		return false, "", errors.New("--full and --page cannot be combined")
	}
	if pageDir != "" {
		abs, err := filepath.Abs(pageDir)
		if err != nil {
			return false, "", err
		}
		for _, name := range []string{"rashomon-xray.html", "rashomon-graph.html"} {
			if _, err := os.Lstat(filepath.Join(abs, name)); err == nil {
				return false, "", fmt.Errorf("demo: %s already exists; choose an empty directory", filepath.Join(abs, name))
			}
		}
		pageDir = abs
	}
	return full, pageDir, nil
}

// seedDemoProject writes the minimal Go example project into proj so
// xray.LoadGraph builds a real structure graph beside the example session's
// process graph (PF-PL14).
func seedDemoProject(proj string, ex demoWords) error {
	files := map[string]string{
		ex.manifest: ex.manifestBody,
		ex.fileA:    ex.bodyA,
		ex.fileB:    ex.bodyB,
	}
	for rel, body := range files {
		if err := os.WriteFile(filepath.Join(proj, rel), []byte(body), 0o600); err != nil {
			return fmt.Errorf("demo: %w", err)
		}
	}
	return nil
}

// writeDemoPages writes rashomon-xray.html and rashomon-graph.html for the
// sealed example session into pageDir (PF-PL14). Nothing of the caller's is
// read; the output files are created exclusively inside pageDir.
func writeDemoPages(root, pageDir string) (string, error) {
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		return "", fmt.Errorf("demo: %w", err)
	}
	xrayOut := filepath.Join(pageDir, "rashomon-xray.html")
	var buf bytes.Buffer
	err := xray.Run([]string{
		"--root", filepath.Join(root, "proj"),
		"--transcripts", filepath.Join(root, "transcripts"),
		"--sample",
		"--out", xrayOut,
		"--explorer", "rashomon-graph.html",
	}, &buf, io.Discard)
	if err != nil {
		return "", fmt.Errorf("demo: %w", err)
	}
	graphOut := filepath.Join(pageDir, "rashomon-graph.html")
	var out strings.Builder
	fmt.Fprintf(&out, "Wrote example X-Ray and graph pages (sample data, offline):\n  %s\n  %s\n", xrayOut, graphOut)
	return out.String(), nil
}
