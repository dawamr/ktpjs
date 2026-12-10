#!/bin/sh
# Installs the pinned golangci-lint and govulncheck into ./.bin.
# Versions are read from .tool-versions.env (see that file for the source of
# each pin). The golangci-lint archive checksum is verified against the
# digest published on the GitHub release when one exists for the platform.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN_DIR="$ROOT/.bin"
# shellcheck source=/dev/null
. "$ROOT/.tool-versions.env"

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"   # linux / darwin
ARCH="$(uname -m)"                              # x86_64 / arm64
case "$ARCH" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) echo "unsupported architecture: $ARCH" >&2; exit 1 ;;
esac

mkdir -p "$BIN_DIR"

# --- golangci-lint -----------------------------------------------------------
GOLANGCI="golangci-lint-${GOLANGCI_LINT_VERSION}"
if [ ! -x "$BIN_DIR/golangci-lint" ] || ! "$BIN_DIR/golangci-lint" version 2>/dev/null | grep -q "$GOLANGCI_LINT_VERSION"; then
  NAME="golangci-lint-${GOLANGCI_LINT_VERSION}-${OS}-${ARCH}.tar.gz"
  URL="https://github.com/golangci/golangci-lint/releases/download/v${GOLANGCI_LINT_VERSION}/${NAME}"
  TMP="$(mktemp -d)"
  echo ">> downloading $URL"
  curl -fsSL "$URL" -o "$TMP/$NAME"

  VARNAME="GOLANGCI_LINT_SHA256_$(echo "${OS}_${ARCH}" | tr '[:lower:]' '[:upper:]')"
  EXPECTED="$(eval echo \"\${$VARNAME:-}\")"
  if [ -n "$EXPECTED" ]; then
    echo "$EXPECTED  $TMP/$NAME" | shasum -a 256 -c - >/dev/null
    echo ">> golangci-lint checksum verified"
  else
    echo "!! no pinned checksum for ${OS}/${ARCH}; refusing to install unverified archive" >&2
    exit 1
  fi

  tar -xzf "$TMP/$NAME" -C "$TMP"
  mv "$TMP/golangci-lint-${GOLANGCI_LINT_VERSION}-${OS}-${ARCH}/golangci-lint" "$BIN_DIR/golangci-lint"
  rm -rf "$TMP"
fi
"$BIN_DIR/golangci-lint" version

# --- govulncheck -------------------------------------------------------------
# Distributed as a Go module; built from the pinned module version with the
# local Go toolchain. Requires go >= 1.23 on PATH.
if [ ! -x "$BIN_DIR/govulncheck" ]; then
  command -v go >/dev/null 2>&1 || { echo "go toolchain required to build govulncheck" >&2; exit 1; }
  echo ">> building govulncheck v${GOVULNCHECK_VERSION}"
  GOBIN="$BIN_DIR" go install "golang.org/x/vuln/cmd/govulncheck@v${GOVULNCHECK_VERSION}"
fi
"$BIN_DIR/govulncheck" -version

echo ">> tools installed in $BIN_DIR"
