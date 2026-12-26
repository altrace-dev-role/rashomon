# DIST-1: the plugin's MCP server, the Homebrew formula and what the installer
# offers after watch. Each row breaks one and names the test that must go red.
# DIST-1 is this file's own identity; it claims no PRD row.
F = "scripts/publish-homebrew-formula.sh"
m("DIST-1 a release candidate is published to Homebrew", F,
  "*-*)\n", "*-never)\n", "TestHomebrew_WhatIsNotPublished")
m("DIST-1 the formula installs no pgraph", F,
  '    bin.install "pgraph"\n', "", "TestHomebrew_AStableTagRendersTheFormula")
m("DIST-1 two platforms swap digests", F,
  "darwin_arm64=$(sha darwin arm64)\n", "darwin_arm64=$(sha darwin amd64)\n", "TestHomebrew_AStableTagRendersTheFormula")
m("DIST-1 the formula is never pushed", F,
  'git -C "$tap" -c credential.helper= push -q origin HEAD\n', "", "TestHomebrew_PublishesOneCommitToTheTap")
m("DIST-1 the formula step is not in the release job", ".github/workflows/release.yaml",
  '        run: scripts/publish-homebrew-formula.sh "$GITHUB_REF_NAME" dist/checksums.txt\n', "        run: true\n",
  "TestHomebrew_IsTheReleaseJobsLastStep")
m("DIST-1 the plugin's server is a program on PATH", "plugin/.mcp.json",
  "${CLAUDE_PLUGIN_ROOT}/bin/rashomon", "rashomon", "TestPluginMCP_StartsTheRecorderAlone")
m("DIST-1 the archive check does not look for .mcp.json", "scripts/check-release-archives.sh",
  '\tneed "$list" .mcp.json "$name"\n', "", "TestReleaseArchives_CheckScriptRefusesAMissingMember")
m("DIST-1 the installer offers other agents without asking", "install.sh",
  "AGENTS=no\n", "AGENTS=yes\n", "TestInstall_OffersOtherAgentsAndTheGoSync")
m("DIST-1 the installer offers a sync with no pgraph", "install.sh",
  '    if [ "$PGRAPH" = yes ]; then\n      say "    pgraph sync', '    if true; then\n      say "    pgraph sync',
  "TestInstall_OffersOtherAgentsAndTheGoSync")
