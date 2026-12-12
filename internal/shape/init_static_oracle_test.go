package shape

// The oracle of init_static_test.go: the declarations of 47c38977, before they
// were made static (RES-2), copied from git with git show and sed -n and
// renamed with the suffix Oracle. Each block names its path and lines. A test
// against these asks that the static form answers as the old form did; it
// costs the init gate nothing, which runs the rashomon binary, not this file.

import (
	"regexp"
	"strings"
	"sync"
)

// 47c38977:internal/shape/unwrap.go lines 54-84: launchers, renamed launchersOracle.
var launchersOracle = map[string]launcher{
	"uv": {sub: "run", module: "-m",
		flags: []string{"--all-extras", "--no-dev", "--no-default-groups", "--all-groups", "--only-dev",
			"--no-editable", "--exact", "--no-env-file", "--isolated", "--active", "--no-sync", "--locked",
			"--frozen", "--no-project", "--all-packages", "--no-index", "--no-sources", "--reinstall",
			"--compile-bytecode", "--no-build-isolation", "--no-build", "--no-binary", "--no-cache", "-n",
			"--refresh", "--managed-python", "--no-managed-python", "--no-python-downloads", "--offline",
			"--native-tls", "--no-progress", "-q", "--quiet", "-v", "--verbose", "--dev",
			"--extra=", "--group=", "--only-group=", "--no-group=", "--with=", "--with-editable=",
			"--python=", "--index=", "--default-index=", "--index-url=", "--extra-index-url=",
			"--resolution=", "--prerelease="},
		values: []string{"--extra", "--group", "--only-group", "--no-group", "--with", "-w", "--with-editable",
			"--python", "-p", "--index", "--default-index", "--index-url", "-i", "--extra-index-url",
			"--resolution", "--prerelease"}},
	"uvx": {
		flags: []string{"--isolated", "--no-env-file", "--no-index", "--no-sources", "--reinstall",
			"--compile-bytecode", "--no-build-isolation", "--no-build", "--no-binary", "--no-cache", "-n",
			"--refresh", "--managed-python", "--no-managed-python", "--no-python-downloads", "--offline",
			"--native-tls", "--no-progress", "-q", "--quiet", "-v", "--verbose",
			"--with=", "--with-editable=", "--python=", "--index=", "--default-index=", "--index-url=",
			"--extra-index-url=", "--resolution=", "--prerelease="},
		values: []string{"--with", "-w", "--with-editable", "--python", "-p", "--index", "--default-index",
			"--index-url", "-i", "--extra-index-url", "--resolution", "--prerelease"}},
	"poetry":  {sub: "run", flags: []string{"-q", "--quiet", "-v", "--verbose", "-n", "--no-interaction", "--no-ansi"}},
	"hatch":   {sub: "run"},
	"pdm":     {sub: "run"},
	"pipx":    {sub: "run"},
	"python":  {module: "-m", must: true, flags: pythonLeadingFlags},
	"python3": {module: "-m", must: true, flags: pythonLeadingFlags},
	"npx":     {flags: []string{"--yes", "-y", "--no"}},
}

// 47c38977:internal/shape/writetargets.go lines 465-476: editorValues, renamed editorValuesOracle.
var editorValuesOracle = map[string][]string{
	"ruff": {"--line-length", "--config", "--target-version", "--exclude", "--extend-exclude", "--extension",
		"--stdin-filename", "--cache-dir", "--range", "--output-format", "--select", "--ignore", "--extend-select",
		"--per-file-ignores", "--extend-per-file-ignores", "--fixable", "--unfixable", "--extend-fixable"},
	"black": {"-l", "--line-length", "-t", "--target-version", "--config", "--include", "--exclude",
		"--extend-exclude", "--force-exclude", "--stdin-filename", "-W", "--workers", "--python-cell-magics",
		"--required-version"},
	"isort":    {"-l", "--line-length", "--line-width", "--profile", "--settings-path", "--sp", "--skip", "-s"},
	"prettier": {"--config", "--print-width", "--tab-width", "--parser", "--ignore-path", "--plugin", "--stdin-filepath"},
	"eslint": {"-c", "--config", "--ext", "--rule", "--parser", "--parser-options", "--plugin", "--rulesdir",
		"-f", "--format", "--ignore-path", "--ignore-pattern", "--max-warnings"},
}

// 47c38977:internal/shape/pybody.go lines 206-211: runValueOptions, renamed runValueOptionsOracle.
var runValueOptionsOracle = map[string]bool{
	"--with": true, "--with-editable": true, "--with-requirements": true, "--python": true, "-p": true,
	"--extra": true, "--group": true, "--only-group": true, "--no-group": true, "--project": true,
	"--directory": true, "--package": true, "--env-file": true, "--index": true, "--index-url": true,
	"--default-index": true, "--extra-index-url": true, "--find-links": true, "-f": true, "--script": true,
}

// 47c38977:internal/shape/launch.go lines 203-206: targetLaunchers, renamed targetLaunchersOracle.
var targetLaunchersOracle = map[string][]string{
	"tox": {"-e*", "--env*", "-m", "-f"},
	"nox": {"-s*", "--session*", "-e*", "-k*", "--keywords*", "-t*", "--tags*"},
}

// 47c38977:internal/shape/afterrun.go lines 345-347: gitKeeps, renamed gitKeepsOracle.
var gitKeepsOracle = map[string]struct{}{
	"add": {}, "commit": {}, "push": {}, "diff": {}, "status": {}, "log": {}, "show": {},
}

// 47c38977:internal/shape/pybody.go lines 216-218: pythonName, renamed pythonNameOracle.
var pythonNameOracle = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^python(?:[23](?:\.[0-9]+)?)?$`)
})

// 47c38977:internal/shape/pybody.go lines 227-239: pyWriteForm, renamed pyWriteFormOracle.
var pyWriteFormOracle = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(strings.Join([]string{
		`\bopen\s*\((?:[^()]|\([^()]*\))*,\s*(?:mode\s*=\s*)?['"][rbt]*[wax+][rbt+]*['"]`,
		`\.open\s*\(\s*(?:mode\s*=\s*)?['"][rbt]*[wax+][rbt+]*['"]`,
		`\.write_(?:text|bytes)\s*\(`,
		`\.(?:unlink|rename|rmdir|mkdir|touch|symlink_to|hardlink_to|chmod)\s*\(`,
		`\bshutil\.(?:copy\w*|move|rmtree|make_archive|unpack_archive|chown)\s*\(`,
		`\bos\.(?:remove|unlink|rename|renames|replace|rmdir|removedirs|mkdir|makedirs|symlink|link|truncate|ftruncate|chmod|chown|lchown|utime|write|open|system|popen|exec\w*|spawn\w*|posix_spawn\w*)\s*\(`,
		`\bsubprocess\.\w+\s*\(`,
		`\bfrom\s+(?:shutil|subprocess)\s+import\b`,
		`\bfrom\s+os\s+import\b[^\n;]*\b(?:remove|unlink|rename|renames|replace|rmdir|removedirs|mkdir|makedirs|symlink|link|truncate|chmod|chown|utime|write|system|popen|exec\w*|spawn\w*)\b`,
	}, "|"))
})
