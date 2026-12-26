#!/bin/sh
# rashomon installer.
#
#   curl -fsSL https://raw.githubusercontent.com/altrace-ai/rashomon/main/install.sh | sh
#
# What this script will and will not do, stated up front because a script you
# pipe into a shell deserves to say so:
#
#   IT WILL   download a released archive, verify its SHA-256 against the
#             release's own checksums file, and place the binaries it holds in
#             a directory you own: rashomon, and pgraph from a release that
#             carries it.
#   IT WILL   refuse to install anything it could not verify. There is no
#             --skip-checksum and no fallback path that installs unverified
#             bytes. A tool whose product is "say what you actually observed"
#             does not get to guess about its own payload.
#   IT WILL   run the rashomon it placed once, with --help, to see whether that
#             release has `rashomon demo`, `edit-marks`, `graph index` and
#             `watch --agent`; that prints the usage text and writes nothing.
#             A command the release lacks is not printed.
#   IT WILL NOT use sudo, write outside the install directory, edit your shell
#             profile, or touch your Claude Code configuration. Installing
#             rashomon records nothing; only running `rashomon watch` yourself
#             installs the recorders. When the install directory is not on your
#             PATH, it prints the lines that put it there and leaves them to you.
#   IT WILL NOT contact anything except the release host.
#
# Knobs, all optional:
#   RASHOMON_VERSION      tag to install, e.g. v0.1.0   (default: latest release)
#   RASHOMON_INSTALL_DIR  where to put the binary       (default: ~/.local/bin)
#   RASHOMON_REPO         owner/name of the release repo
#   RASHOMON_BASE_URL     full base URL for release downloads

set -eu

REPO="${RASHOMON_REPO:-altrace-ai/rashomon}"
BASE_URL="${RASHOMON_BASE_URL:-https://github.com/${REPO}/releases/download}"
LATEST_SUMS_URL="https://github.com/${REPO}/releases/latest/download/checksums.txt"
INSTALL_DIR="${RASHOMON_INSTALL_DIR:-${HOME}/.local/bin}"

say()  { printf '%s\n' "$*"; }
die()  { printf 'install: %s\n' "$*" >&2; exit 1; }

# ---------------------------------------------------------------- preflight --

need() { command -v "$1" >/dev/null 2>&1; }

if need curl; then
  fetch()      { curl -fsSL --proto '=https' --tlsv1.2 -o "$2" "$1"; }
  fetch_out()  { curl -fsSL --proto '=https' --tlsv1.2 "$1"; }
elif need wget; then
  fetch()      { wget -qO "$2" "$1"; }
  fetch_out()  { wget -qO- "$1"; }
else
  die "needs curl or wget on PATH"
fi

# Checksum verification is not optional, so the absence of a checksum tool is a
# hard stop rather than a warning that gets scrolled past.
if need shasum;      then sha256() { shasum -a 256 "$1" | cut -d' ' -f1; }
elif need sha256sum; then sha256() { sha256sum "$1" | cut -d' ' -f1; }
else die "needs shasum or sha256sum to verify the download; refusing to install unverified bytes"
fi

need tar || die "needs tar on PATH"

# ------------------------------------------------------------ os and arch ----

os=$(uname -s)
case "$os" in
  Darwin) OS=darwin ;;
  Linux)  OS=linux  ;;
  MINGW*|MSYS*|CYGWIN*|Windows_NT)
     die "Windows is not supported yet: no hook path is tested there.
  Under WSL, run this installer inside your WSL shell." ;;
  *) die "unsupported operating system: $os (macOS and Linux are supported)" ;;
esac

arch=$(uname -m)
case "$arch" in
  x86_64|amd64)  ARCH=amd64 ;;
  arm64|aarch64) ARCH=arm64 ;;
  *) die "unsupported architecture: $arch (this release ships amd64 and arm64)" ;;
esac

# -------------------------------------------------------------- version ------

if [ -n "${RASHOMON_VERSION:-}" ]; then
  TAG="$RASHOMON_VERSION"
else
  # The latest release's checksums file names its archives, and so its
  # version. It comes from the release host, not from api.github.com, which
  # allows 60 unauthenticated requests an hour per address.
  LATEST=$(fetch_out "$LATEST_SUMS_URL" 2>/dev/null \
        | sed -n "s/^[0-9a-f]\{64\}[[:space:]]\{1,\}\*\{0,1\}rashomon_\(.*\)_${OS}_${ARCH}\.tar\.gz\$/\1/p" \
        | head -n 1) || true
  [ -n "${LATEST:-}" ] || die "could not read the latest release of ${REPO}.
  Pick a tag from https://github.com/${REPO}/releases
  and run this installer again with RASHOMON_VERSION=<tag> set."
  TAG="v${LATEST}"
fi

# goreleaser's archive names carry the version WITHOUT the leading v.
VERSION=${TAG#v}

ARCHIVE="rashomon_${VERSION}_${OS}_${ARCH}.tar.gz"
ARCHIVE_URL="${BASE_URL}/${TAG}/${ARCHIVE}"
SUMS_URL="${BASE_URL}/${TAG}/checksums.txt"

say "rashomon ${TAG}  ${OS}/${ARCH}"
say "  from ${ARCHIVE_URL}"

# ----------------------------------------------------------------- fetch -----

TMP=$(mktemp -d 2>/dev/null || mktemp -d -t rashomon)
# Clean up on every exit path, including an interrupt part-way through a
# download, so a failed install never leaves a half-written archive behind,
# nor a staged binary under a temporary name in the install directory. After
# a rename the temporary name no longer exists and rm -f passes over it.
trap 'rm -rf "$TMP"; rm -f "$INSTALL_DIR/.rashomon.incoming" "$INSTALL_DIR/.pgraph.incoming"' EXIT INT TERM HUP

fetch "$ARCHIVE_URL" "$TMP/$ARCHIVE" || die "download failed: $ARCHIVE_URL"
fetch "$SUMS_URL"    "$TMP/checksums.txt" || die "could not fetch checksums.txt; refusing to install unverified bytes"

# --------------------------------------------------------------- verify -----

want=$(grep -E "[[:space:]]\*?${ARCHIVE}\$" "$TMP/checksums.txt" | cut -d' ' -f1 | head -n 1) || true
[ -n "${want:-}" ] || die "checksums.txt names no entry for ${ARCHIVE}; refusing to install"

got=$(sha256 "$TMP/$ARCHIVE")

if [ "$want" != "$got" ]; then
  die "CHECKSUM MISMATCH for ${ARCHIVE}
  expected ${want}
  got      ${got}
  Nothing was installed. Treat this as a compromised or corrupted download."
fi

say "  sha256 verified (${got})"

# -------------------------------------------------------------- install -----

tar -xzf "$TMP/$ARCHIVE" -C "$TMP" || die "could not extract $ARCHIVE"
[ -f "$TMP/rashomon" ] || die "archive did not contain a rashomon binary"
# A release before pgraph joined the archive carries rashomon alone. That is
# not an error: rashomon is placed, and the note below says how to get pgraph.
if [ -f "$TMP/pgraph" ]; then PGRAPH=yes; else PGRAPH=no; fi

mkdir -p "$INSTALL_DIR" || die "could not create $INSTALL_DIR"

# Install via temporary names and renames, so an interrupted copy cannot leave
# a truncated binary at a path Claude Code may already be configured to
# execute. Both copies are made before either rename, so a failed copy leaves
# the directory as it was.
cp "$TMP/rashomon" "$INSTALL_DIR/.rashomon.incoming" || die "could not write to $INSTALL_DIR"
chmod 0755 "$INSTALL_DIR/.rashomon.incoming"
if [ "$PGRAPH" = yes ]; then
  cp "$TMP/pgraph" "$INSTALL_DIR/.pgraph.incoming" || die "could not write to $INSTALL_DIR"
  chmod 0755 "$INSTALL_DIR/.pgraph.incoming"
fi
mv "$INSTALL_DIR/.rashomon.incoming" "$INSTALL_DIR/rashomon"

say "  installed ${INSTALL_DIR}/rashomon"
if [ "$PGRAPH" = yes ]; then
  mv "$INSTALL_DIR/.pgraph.incoming" "$INSTALL_DIR/pgraph" \
    || die "rashomon was placed but pgraph could not be.
  The pgraph beside it, if any, is the older one."
  say "  installed ${INSTALL_DIR}/pgraph"
else
  say "  this release carries no pgraph; a Go repository needs it (Go 1.26 or later):"
  say "    go install github.com/altrace-ai/rashomon/pgraph/cmd/pgraph@main"
fi

# The binaries the verified archive holds, and nothing else. Nothing here
# fetches a second program: a release asset this script does not know about is
# not one it installs, so what gets placed on this machine is decided by this
# file and not by what happens to be attached to a tag. pgraph runs nothing
# until you run it; `pgraph sync` then runs your go tool over your module with
# GOPROXY=off, GOTOOLCHAIN=local and GOSUMDB=off, so it fetches no module,
# toolchain or checksum (pgraph/ingest.go, LoaderEnv and its packages.Load).

# ----------------------------------------------------------------- next ------

say ""
case ":${PATH}:" in
  *":${INSTALL_DIR}:"*) ON_PATH=yes ;;
  *)                    ON_PATH=no ;;
esac

# `rashomon demo` is offered only when the rashomon just placed lists the verb
# in its own usage text. This script is the one on main, and RASHOMON_VERSION
# can name an older release, so it must never print a command the installed
# binary does not have. A binary that does not run (the wrong architecture, a
# block by the system) or that exits non-zero prints no demo line, and the
# install has still succeeded: the answer is read from the text alone.
DEMO=no
HELP=$("$INSTALL_DIR/rashomon" --help </dev/null 2>&1) || true
if printf '%s\n' "$HELP" | grep -q -E '^ +rashomon demo( |$)'; then DEMO=yes; fi
# The same question for the optional steps after watch.
MARKS=no
if printf '%s\n' "$HELP" | grep -q -E '^ +rashomon edit-marks( |$)'; then MARKS=yes; fi
INDEX=no
if printf '%s\n' "$HELP" | grep -q -E '^ +rashomon graph index( |$)'; then INDEX=yes; fi
AGENTS=no
if printf '%s\n' "$HELP" | grep -q -E '^ +rashomon watch --agent( |$)'; then AGENTS=yes; fi
# Both lists print these after watch, which makes the store that holds the
# edit-marks switch.
optional_steps() {
  if [ "$AGENTS" = yes ]; then
    say "    rashomon watch --agent all  # brief Codex, Cursor and Antigravity too"
  fi
  if [ "$MARKS" = yes ]; then
    say "    rashomon edit-marks on  # also mark edits that move tests, skips or asserts"
  fi
  if [ "$INDEX" = yes ]; then
    say "    rashomon graph index    # in a repository: brief the agent from its code"
    if [ "$PGRAPH" = yes ]; then
      say "    pgraph sync . && rashomon graph index  # the same, in a Go repository"
    fi
  fi
}

if [ "$ON_PATH" = yes ]; then
  say "Next:"
  if [ "$DEMO" = yes ]; then
    say "    rashomon demo           # see it catch a false claim; uses no tokens"
  fi
  say "    rashomon watch          # install the recorders into your Claude Code settings"
  optional_steps
  say "    claude                  # work normally"
  say "    rashomon report         # read the session back"
  say "    rashomon detach         # remove the recorders"
else
  # This script cannot change the PATH of the terminal it was piped from, and
  # it does not write a shell profile: rashomon changes nothing until the
  # person says yes, and an installer that edited a profile unasked would
  # break that. So the first command is the binary's full path, which works
  # as typed, and the PATH lines are printed for the person to run.
  #
  # A directory under HOME is written ~/... or $HOME/..., which is what a
  # person types and what a profile line should hold. A path a shell would
  # split or expand is double-quoted instead.
  SHOWN_DIR=$INSTALL_DIR
  PATH_DIR=$INSTALL_DIR
  # HOME may be unset or empty (a container, cron) when the person named the
  # directory themselves; an empty HOME would make "$HOME"/* match every path.
  if [ -n "${HOME:-}" ]; then
    case "$INSTALL_DIR" in
      "$HOME"/*) rest=${INSTALL_DIR#"$HOME"}
                 SHOWN_DIR="~${rest}"
                 PATH_DIR="\$HOME${rest}" ;;
    esac
  fi
  case "$INSTALL_DIR" in
    *[!A-Za-z0-9_./+-]*) RASHOMON_CMD="\"${INSTALL_DIR}/rashomon\"" ;;
    *)                   RASHOMON_CMD="${SHOWN_DIR}/rashomon" ;;
  esac

  say "Next:"
  if [ "$DEMO" = yes ]; then
    say "    ${RASHOMON_CMD} demo"
    say "        # a short example where it catches a false claim; uses no tokens"
    say ""
  fi
  say "    ${RASHOMON_CMD} watch"
  say "        # installs the recorders into your Claude Code settings, if you say yes"
  say ""
  # The startup file for the shell the person logged in with. A login shell
  # on macOS reads ~/.bash_profile, not ~/.bashrc; fish keeps its own list.
  PROFILE=""
  case "${SHELL:-}" in
    */zsh)  PROFILE="~/.zshrc" ;;
    */bash) if [ "$OS" = darwin ]; then PROFILE="~/.bash_profile"; else PROFILE="~/.bashrc"; fi ;;
  esac

  say "${SHOWN_DIR} is not on your PATH, so typing rashomon alone fails until it is."
  case "${SHELL:-}" in
    */fish)
      say "Put it there, for this terminal and every new one:"
      say "    fish_add_path \"${PATH_DIR}\"" ;;
    *)
      if [ -n "$PROFILE" ]; then
        say "Put it there for this terminal, then for every new terminal:"
        say "    export PATH=\"${PATH_DIR}:\$PATH\""
        say "    echo 'export PATH=\"${PATH_DIR}:\$PATH\"' >> ${PROFILE}"
      else
        say "Put it there for this terminal:"
        say "    export PATH=\"${PATH_DIR}:\$PATH\""
        say "and add that same line to your shell's startup file to keep it."
      fi ;;
  esac
  say ""
  say "Then:"
  optional_steps
  say "    claude                  # work normally"
  say "    rashomon report         # read the session back"
  say "    rashomon detach         # remove the recorders"
fi
say ""
say "Network traffic is not observed. The report lists the hosts each command"
say "named, and says so: nothing in it saw whether a host was reached."
