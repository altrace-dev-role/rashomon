#!/bin/sh
# Renders the Homebrew formula for one release and publishes it to the public
# tap, altrace-ai/homebrew-rashomon, which `brew install
# altrace-ai/rashomon/rashomon` reads.
#
#   scripts/publish-homebrew-formula.sh TAG CHECKSUMS [--out PATH]
#
# TAG is a release tag such as v1.3.0, and CHECKSUMS the checksums.txt
# GoReleaser wrote for it. A tag with a hyphen is a SemVer prerelease: it exits
# 0 and publishes nothing, so a release candidate never reaches the people
# `brew upgrade` moves. With --out the formula is written to PATH and nothing
# is fetched or pushed. Without it, HOMEBREW_TAP_TOKEN must hold a token that
# can write to the tap and to nothing else; with none set it says so and exits 0.
set -eu

usage() {
	echo "usage: scripts/publish-homebrew-formula.sh TAG CHECKSUMS [--out PATH]" >&2
	exit 2
}
die() {
	echo "publish-homebrew-formula.sh: $*" >&2
	exit 1
}

out=
case $# in
2) ;;
4)
	[ "$3" = --out ] && [ -n "$4" ] || usage
	out=$4
	;;
*) usage ;;
esac
TAG=$1
sums=$2

case $TAG in
*-*)
	echo "$TAG is a prerelease, so the Homebrew formula stays as it is"
	exit 0
	;;
esac
# The tag is written into Ruby source, so its shape is checked first.
printf '%s\n' "$TAG" | grep -qxE 'v[0-9]+\.[0-9]+\.[0-9]+' || die "$TAG is not a vMAJOR.MINOR.PATCH tag"
VERSION=${TAG#v}
[ -f "$sums" ] || die "there is no checksums file at $sums"

# sha OS ARCH prints the archive's SHA-256. None, two, or one that is not 64
# hex digits fails: a formula with a wrong digest installs for nobody.
sha() {
	archive="rashomon_${VERSION}_$1_$2.tar.gz"
	got=$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1 }' "$sums")
	printf '%s' "$got" | grep -qxE '[0-9a-f]{64}' && [ "${#got}" -eq 64 ] ||
		die "$sums has no single SHA-256 for $archive"
	printf '%s' "$got"
}
darwin_arm64=$(sha darwin arm64)
darwin_amd64=$(sha darwin amd64)
linux_arm64=$(sha linux arm64)
linux_amd64=$(sha linux amd64)

# render prints the formula. pgraph has no version flag, so its test asks for
# its usage text.
render() {
	base="https://github.com/altrace-ai/rashomon/releases/download/${TAG}/rashomon_${VERSION}"
	cat <<EOF
# Written by scripts/publish-homebrew-formula.sh in altrace-ai/rashomon at each
# stable release. An edit made here is overwritten by the next one.
class Rashomon < Formula
  desc "Records what a coding agent ran and checks its claims against the record"
  homepage "https://github.com/altrace-ai/rashomon"
  version "${VERSION}"
  license "Apache-2.0"

  on_macos do
    on_arm do
      url "${base}_darwin_arm64.tar.gz"
      sha256 "${darwin_arm64}"
    end
    on_intel do
      url "${base}_darwin_amd64.tar.gz"
      sha256 "${darwin_amd64}"
    end
  end

  on_linux do
    on_arm do
      url "${base}_linux_arm64.tar.gz"
      sha256 "${linux_arm64}"
    end
    on_intel do
      url "${base}_linux_amd64.tar.gz"
      sha256 "${linux_amd64}"
    end
  end

  def install
    bin.install "rashomon"
    bin.install "pgraph"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/rashomon --version")
    assert_match "pgraph sync", shell_output("#{bin}/pgraph -h 2>&1")
  end
end
EOF
}

if [ -n "$out" ]; then
	render >"$out"
	echo "wrote $out"
	exit 0
fi

if [ -z "${HOMEBREW_TAP_TOKEN:-}" ]; then
	echo "HOMEBREW_TAP_TOKEN is not set, so the Homebrew formula for $TAG was not published"
	exit 0
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' INT TERM HUP
# git asks this for the password, so the token is in no command line, no URL
# and no .git/config.
cat >"$tmp/askpass" <<'EOF'
#!/bin/sh
printf '%s\n' "$HOMEBREW_TAP_TOKEN"
EOF
chmod 0700 "$tmp/askpass"
export HOMEBREW_TAP_TOKEN GIT_ASKPASS="$tmp/askpass" GIT_TERMINAL_PROMPT=0

tap=$tmp/tap
git -c credential.helper= clone -q --depth 1 https://x-access-token@github.com/altrace-ai/homebrew-rashomon.git "$tap"
mkdir -p "$tap/Formula"
render >"$tap/Formula/rashomon.rb"
git -C "$tap" add Formula/rashomon.rb
if git -C "$tap" diff --cached --quiet; then
	echo "the tap already carries the formula for $TAG"
	exit 0
fi
git -C "$tap" -c user.name="github-actions[bot]" \
	-c user.email="41898282+github-actions[bot]@users.noreply.github.com" \
	commit -q -m "rashomon $VERSION"
git -C "$tap" -c credential.helper= push -q origin HEAD
echo "published the Homebrew formula for $TAG"
