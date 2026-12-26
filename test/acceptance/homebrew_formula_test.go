package acceptance

// scripts/publish-homebrew-formula.sh renders the Homebrew formula from a
// release's checksums.txt, and is the release job's last step. These tests run
// it offline: with --out, with no token, and against a tap kept in a local
// repository, which a git setting puts in place of the real one.

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const formulaScript = "scripts/publish-homebrew-formula.sh"

// formulaPairs are the archives the formula names, each with a digest of its
// own, so a digest under the wrong archive shows.
var formulaPairs = []struct{ pair, sum string }{
	{"darwin_arm64", strings.Repeat("a1", 32)},
	{"darwin_amd64", strings.Repeat("b2", 32)},
	{"linux_arm64", strings.Repeat("c3", 32)},
	{"linux_amd64", strings.Repeat("d4", 32)},
}

// formulaSums writes a checksums.txt for version, without the pair named skip.
func formulaSums(t *testing.T, version, skip string) string {
	t.Helper()
	var b strings.Builder
	for _, p := range formulaPairs {
		if p.pair != skip {
			b.WriteString(p.sum + "  rashomon_" + version + "_" + p.pair + ".tar.gz\n")
		}
	}
	b.WriteString(strings.Repeat("e5", 32) + "  rashomon_" + version + "_windows_amd64.zip\n")
	path := filepath.Join(t.TempDir(), "checksums.txt")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// runFormula runs the script with env added to a bare environment, and
// returns its exit code and output.
func runFormula(t *testing.T, env []string, args ...string) (int, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the script is POSIX sh, run by the release job on linux")
	}
	cmd := exec.Command("sh", append([]string{filepath.Join(moduleRoot, formulaScript)}, args...)...)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "GIT_CONFIG_NOSYSTEM=1"}, env...)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("%s did not run: %v", formulaScript, err)
	}
	return cmd.ProcessState.ExitCode(), string(out)
}

// TestHomebrew_AStableTagRendersTheFormula: v1.3.0 renders Ruby that names the
// version, each platform's archive followed by that archive's own digest, both
// binaries, and a test that runs both. ruby -c reads it where ruby is here.
// Break: swap two digests, or leave pgraph out.
func TestHomebrew_AStableTagRendersTheFormula(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rashomon.rb")
	code, out := runFormula(t, nil, "v1.3.0", formulaSums(t, "1.3.0", ""), "--out", path)
	if code != 0 {
		t.Fatalf("exit %d, want 0:\n%s", code, out)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	formula := string(b)
	want := []string{"class Rashomon < Formula\n", "  version \"1.3.0\"\n", "bin.install \"rashomon\"\n", "bin.install \"pgraph\"\n",
		"#{bin}/rashomon --version", "#{bin}/pgraph -h"}
	for _, p := range formulaPairs {
		want = append(want, "      url \"https://github.com/altrace-ai/rashomon/releases/download/v1.3.0/rashomon_1.3.0_"+
			p.pair+".tar.gz\"\n      sha256 \""+p.sum+"\"\n")
	}
	for _, w := range want {
		if strings.Count(formula, w) != 1 {
			t.Errorf("the formula does not carry %q once:\n%s", w, formula)
		}
	}
	if ruby, err := exec.LookPath("ruby"); err == nil {
		if out, err := exec.Command(ruby, "-c", path).CombinedOutput(); err != nil {
			t.Errorf("ruby -c refuses the formula: %v\n%s", err, out)
		}
	}
}

// TestHomebrew_WhatIsNotPublished: a prerelease tag exits 0 and writes nothing;
// a tag of another shape, and checksums without one of the four archives, exit
// 1 and write nothing. With no token, a stable tag exits 0 and says so. Break:
// drop the hyphen case.
func TestHomebrew_WhatIsNotPublished(t *testing.T) {
	for _, c := range []struct {
		tag, version, skip string
		code               int
		says               string
	}{
		{"v1.3.0-rc.1", "1.3.0-rc.1", "", 0, "is a prerelease"},
		{"v1.3.0-alpha.1", "1.3.0-alpha.1", "", 0, "is a prerelease"},
		{"v1.3", "1.3", "", 1, "is not a vMAJOR.MINOR.PATCH tag"},
		{"v1.3.0\"", "1.3.0\"", "", 1, "is not a vMAJOR.MINOR.PATCH tag"},
		{"v1.3.0", "1.3.0", "linux_arm64", 1, "no single SHA-256 for rashomon_1.3.0_linux_arm64.tar.gz"},
	} {
		path := filepath.Join(t.TempDir(), "rashomon.rb")
		code, out := runFormula(t, nil, c.tag, formulaSums(t, c.version, c.skip), "--out", path)
		if code != c.code || !strings.Contains(out, c.says) {
			t.Errorf("%s without %q: exit %d, want %d and %q:\n%s", c.tag, c.skip, code, c.code, c.says, out)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s without %q wrote a formula", c.tag, c.skip)
		}
	}
	code, out := runFormula(t, nil, "v1.3.0", formulaSums(t, "1.3.0", ""))
	if code != 0 || !strings.Contains(out, "HOMEBREW_TAP_TOKEN is not set") {
		t.Errorf("no token: exit %d, want 0 and a notice:\n%s", code, out)
	}
}

// TestHomebrew_PublishesOneCommitToTheTap: with a token the script clones the
// tap, commits Formula/rashomon.rb and pushes it; a second run for the same tag
// adds no commit; and the token is in neither the output nor the tap. A git
// setting sends the tap's URL to a local repository. Break: push nothing.
func TestHomebrew_PublishesOneCommitToTheTap(t *testing.T) {
	tap := filepath.Join(t.TempDir(), "tap.git")
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	git("init", "-q", "--bare", "--initial-branch=main", tap)
	const token = "not-a-real-token"
	env := []string{"HOMEBREW_TAP_TOKEN=" + token, "GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=url.file://" + tap + ".insteadOf",
		"GIT_CONFIG_VALUE_0=https://x-access-token@github.com/altrace-ai/homebrew-rashomon.git"}
	sums := formulaSums(t, "1.3.0", "")
	for run, says := range []string{"published the Homebrew formula for v1.3.0", "already carries the formula for v1.3.0"} {
		code, out := runFormula(t, env, "v1.3.0", sums)
		if code != 0 || !strings.Contains(out, says) || strings.Contains(out, token) {
			t.Fatalf("run %d: exit %d, want 0 and %q with no token:\n%s", run+1, code, says, out)
		}
	}
	if n := strings.TrimSpace(git("--git-dir", tap, "rev-list", "--count", "main")); n != "1" {
		t.Errorf("the tap has %s commits after two runs, want 1", n)
	}
	if f := git("--git-dir", tap, "show", "main:Formula/rashomon.rb"); !strings.Contains(f, "version \"1.3.0\"") || strings.Contains(f, token) {
		t.Errorf("the tap's formula is not the one for 1.3.0:\n%s", f)
	}
}

// TestHomebrew_IsTheReleaseJobsLastStep: the formula names archives that must
// already be public, so release.yaml publishes it after everything else, and
// the token is given to that step alone. The script runs by its path, so it is
// executable. Break: move the step above the publishing one.
func TestHomebrew_IsTheReleaseJobsLastStep(t *testing.T) {
	lines := releaseYAMLLines(t, ".github/workflows/release.yaml")
	last, tokens := "", []int{}
	for i, l := range lines {
		if strings.HasPrefix(l, "      - ") {
			last = l
		}
		if strings.Contains(l, "HOMEBREW_TAP_TOKEN") {
			tokens = append(tokens, i)
		}
	}
	step := slices.Index(lines, "      - name: Publish Homebrew formula")
	if last != "      - name: Publish Homebrew formula" || !slices.Contains(lines[step+1:], "        run: "+formulaScript+" \"$GITHUB_REF_NAME\" dist/checksums.txt") {
		t.Errorf("release.yaml's last step is %q, want the one that runs %s", last, formulaScript)
	}
	if len(tokens) != 1 || tokens[0] < step {
		t.Errorf("release.yaml names HOMEBREW_TAP_TOKEN on lines %v, want once, in the last step", tokens)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(moduleRoot, formulaScript))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode()&0o100 == 0 {
			t.Errorf("%s is not executable, and release.yaml runs it by its path", formulaScript)
		}
	}
}
