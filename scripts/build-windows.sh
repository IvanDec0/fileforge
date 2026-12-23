#!/usr/bin/env bash
# Cross-build the FileForge Desktop Windows x64 installer from Linux.
#
# FileForge and go-vips are pure Go, so the Windows build is a CGO-free
# cross-compile: no libvips package or MinGW toolchain is required. The script
# builds the frontend, cross-compiles the desktop exe and the headless CLI,
# signs them when a certificate is configured and produces the NSIS installer
# and portable ZIP.
#
# Requirements: go, node, npm, makensis, python3, zip and the Wails v3 CLI
# (wails3). Code signing is optional: scripts/sign-windows.sh signs when a
# certificate is configured and warns otherwise. Set REQUIRE_SIGNING=1 to make
# it mandatory.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
STAGE_DIR="${FILEFORGE_WINDOWS_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/fileforge-windows}/portable/FileForge Desktop"
INSTALLER="$ROOT_DIR/bin/fileforge-desktop-amd64-installer.exe"
PORTABLE="$ROOT_DIR/bin/fileforge-desktop-windows-amd64.zip"

require_command() {
  command -v "$1" >/dev/null 2>&1 || {
    echo "Missing required command: $1" >&2
    exit 1
  }
}

for command in go node npm makensis python3 zip; do
  require_command "$command"
done

WAILS3_BIN="${WAILS3_BIN:-}"
if [ -z "$WAILS3_BIN" ]; then
  WAILS3_BIN="$(command -v wails3 || true)"
fi
if [ -z "$WAILS3_BIN" ] && [ -x "$HOME/go/bin/wails3" ]; then
  WAILS3_BIN="$HOME/go/bin/wails3"
fi
if [ -z "$WAILS3_BIN" ] || [ ! -x "$WAILS3_BIN" ]; then
  echo "Missing the Wails v3 CLI. Install it or set WAILS3_BIN." >&2
  exit 1
fi

echo "==> Building the frontend"
(
  cd "$ROOT_DIR/frontend"
  if [ ! -d node_modules ]; then
    npm ci
  fi
  npm run build
)

# Resolve the build identity once so the desktop exe and the CLI share one
# version, commit and timestamp. GOOS is already windows here, so reset it for
# the host-side helper.
VERSION_LDFLAGS="$(cd "$ROOT_DIR" && GOOS= GOARCH= CGO_ENABLED=0 go run ./scripts/versionflags)"

echo "==> Generating the Windows resources and executable"
rm -rf "$STAGE_DIR"
mkdir -p "$STAGE_DIR"
SYSO="$ROOT_DIR/wails_windows_amd64.syso"
trap 'rm -f "$SYSO"' EXIT
"$WAILS3_BIN" generate syso \
  -arch amd64 \
  -icon "$ROOT_DIR/build/windows/icon.ico" \
  -manifest "$ROOT_DIR/build/windows/wails.exe.manifest" \
  -info "$ROOT_DIR/build/windows/info.json" \
  -out "$SYSO"
(
  cd "$ROOT_DIR"
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags production -trimpath -buildvcs=false \
    -ldflags="-w -s -H windowsgui $VERSION_LDFLAGS" \
    -o "$STAGE_DIR/fileforge-desktop.exe" .
)

# The headless CLI stays a console binary (no -H windowsgui) and is staged next
# to the desktop exe so the NSIS file copy and the portable ZIP both pick it up.
echo "==> Building the Windows headless CLI"
(
  cd "$ROOT_DIR"
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false \
    -ldflags="-w -s $VERSION_LDFLAGS" \
    -o "$STAGE_DIR/fileforge-cli.exe" ./cmd/fileforge-cli
)

# Sign the staged executables before makensis runs, so the installer packages
# signed binaries and the portable ZIP below picks them up as well. The hook
# warns and continues when no certificate is configured.
echo "==> Signing the staged executables"
"$ROOT_DIR/scripts/sign-windows.sh" \
  "$STAGE_DIR/fileforge-desktop.exe" \
  "$STAGE_DIR/fileforge-cli.exe"

echo "==> Building the NSIS installer"
BOOTSTRAPPER="$ROOT_DIR/build/windows/nsis/MicrosoftEdgeWebview2Setup.exe"
if [ ! -f "$BOOTSTRAPPER" ]; then
  "$WAILS3_BIN" generate webview2bootstrapper -dir "$ROOT_DIR/build/windows/nsis"
fi
mkdir -p "$ROOT_DIR/bin"
rm -f "$INSTALLER"
(
  cd "$ROOT_DIR/build/windows/nsis"
  makensis \
    -DARG_WAILS_AMD64_BINARY="$STAGE_DIR/fileforge-desktop.exe" \
    -DFILEFORGE_CLI_BINARY="$STAGE_DIR/fileforge-cli.exe" \
    project.nsi
)

# Sign the installer after makensis produced it. The uninstaller NSIS embeds
# stays unsigned: signing it would need the NSIS !uninstfinalize hook.
echo "==> Signing the NSIS installer"
"$ROOT_DIR/scripts/sign-windows.sh" "$INSTALLER"

# The portable ZIP bundles the already-signed executables; the ZIP itself is
# not signed.
echo "==> Creating the portable ZIP"
rm -f "$PORTABLE"
(
  cd "$(dirname "$STAGE_DIR")"
  zip -9 -qr "$PORTABLE" "FileForge Desktop"
)

echo
echo "Installer: $INSTALLER"
echo "Portable:  $PORTABLE"
