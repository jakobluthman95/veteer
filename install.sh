#!/bin/sh
# Install Veteer from the latest GitHub release: the vtr command, and on a Mac the app too.
#   curl -fsSL https://raw.githubusercontent.com/jakobluthman95/veteer/main/install.sh | sh
#
# Options (environment variables):
#   VTR_VERSION      release to install, e.g. v0.1.0 (default: latest)
#   VTR_INSTALL_DIR  where to put the binary (default: ~/.local/bin)
#   VTR_NO_APP       set to 1 to install only the vtr command on a Mac
#   VTR_APP_DIR      where to put the Mac app (default: where it is now, else /Applications,
#                    or ~/Applications when you can't write there)
#   VTR_DOWNLOAD_URL where to download the archives from (for testing)
set -eu

REPO="jakobluthman95/veteer"
INSTALL_DIR="${VTR_INSTALL_DIR:-$HOME/.local/bin}"

say() { printf '%s\n' "$*"; }
fail() { printf 'vtr install: %s\n' "$*" >&2; exit 1; }

command -v curl >/dev/null 2>&1 || fail "curl is required"
command -v tar >/dev/null 2>&1 || fail "tar is required"

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) fail "unsupported OS $(uname -s); build from source instead (see the README)" ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) fail "unsupported CPU $(uname -m); build from source instead (see the README)" ;;
esac

tag="${VTR_VERSION:-latest}"
if [ "$tag" = latest ]; then
  # /releases/latest redirects to /releases/tag/<tag>
  url=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest") ||
    fail "could not reach GitHub"
  case "$url" in
    */releases/tag/*) tag="${url##*/}" ;;
    *) fail "no releases published yet; build from source instead (see the README)" ;;
  esac
fi
case "$tag" in v*) ;; *) tag="v$tag" ;; esac

base="${VTR_DOWNLOAD_URL:-https://github.com/$REPO/releases/download/$tag}"
archive="veteer_${tag#v}_${os}_${arch}.tar.gz"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

say "Downloading Veteer $tag ($os/$arch)..."
curl -fsSL -o "$tmp/$archive" "$base/$archive" || fail "download failed: $base/$archive"
curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt" || fail "download failed: $base/checksums.txt"

# verify <file>: check a downloaded file against checksums.txt.
verify() {
  expected=$(grep " $1\$" "$tmp/checksums.txt" | cut -d' ' -f1)
  [ -n "$expected" ] || fail "$1 is not listed in checksums.txt"
  if command -v sha256sum >/dev/null 2>&1; then
    actual=$(sha256sum "$tmp/$1" | cut -d' ' -f1)
  else
    actual=$(shasum -a 256 "$tmp/$1" | cut -d' ' -f1)
  fi
  [ "$expected" = "$actual" ] || fail "checksum mismatch for $1"
}
verify "$archive"

tar -xzf "$tmp/$archive" -C "$tmp" vtr
mkdir -p "$INSTALL_DIR"
mv "$tmp/vtr" "$INSTALL_DIR/vtr"
chmod 755 "$INSTALL_DIR/vtr"
say "Installed $("$INSTALL_DIR/vtr" --version) to $INSTALL_DIR/vtr"
if [ -f "$INSTALL_DIR/dgm" ] && [ ! -L "$INSTALL_DIR/dgm" ]; then
  ln -sf vtr "$INSTALL_DIR/dgm"
  say ""
  say "Dogumentor is now called Veteer, and its command is vtr. dgm still works:"
  say "$INSTALL_DIR/dgm now starts vtr."
fi
if [ -e "$INSTALL_DIR/mdv" ]; then
  say ""
  say "mdv is now called Veteer, and its command is vtr. The old $INSTALL_DIR/mdv"
  say "is no longer updated; remove it with: rm \"$INSTALL_DIR/mdv\""
fi

app=""
install_app() {
  zip="Veteer-macos.zip"
  dir="${VTR_APP_DIR:-}"
  if [ -z "$dir" ]; then
    if [ -d "$HOME/Applications/Veteer.app" ] && [ ! -d /Applications/Veteer.app ]; then dir="$HOME/Applications"
    elif [ -w /Applications ]; then dir=/Applications
    else dir="$HOME/Applications"; fi
  fi
  target="$dir/Veteer.app"
  say ""
  if ! grep -q " $zip\$" "$tmp/checksums.txt"; then
    say "The Mac app of $tag isn't published yet. Run this again in a few minutes to install it."
    return 0
  fi
  if pgrep -f "^$target/Contents/MacOS/" >/dev/null 2>&1; then
    say "Veteer is open, so the app wasn't replaced. Quit it and run this again."
    return 0
  fi
  say "Downloading the Mac app..."
  curl -fsSL -o "$tmp/$zip" "$base/$zip" || fail "download failed: $base/$zip"
  verify "$zip"
  mkdir -p "$dir"
  # Unpack next to the target, so the swap is a rename and can be undone.
  work=$(mktemp -d "$dir/.veteer-install.XXXXXX") || fail "can't write to $dir"
  trap 'rm -rf "$tmp" "$work"' EXIT
  ditto -x -k "$tmp/$zip" "$work" || fail "couldn't unpack $zip"
  codesign --verify --deep "$work/Veteer.app" 2>/dev/null || fail "the downloaded app is damaged"
  if [ -e "$target" ]; then mv "$target" "$work/old.app" || fail "can't replace $target"; fi
  if ! mv "$work/Veteer.app" "$target"; then
    if [ -e "$work/old.app" ]; then mv "$work/old.app" "$target"; fi
    fail "couldn't put the app in $dir"
  fi
  rm -rf "$work"
  app="$target"
  say "Installed the app to $app"
  for old in /Applications/Dogumentor.app "$HOME/Applications/Dogumentor.app"; do
    if [ -d "$old" ]; then say "You also have $old, from before the app was called Veteer. Quit it, and delete it once Veteer works."; fi
  done
}
if [ "$os" = darwin ] && [ "${VTR_NO_APP:-}" != 1 ]; then install_app; fi

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *)
    say ""
    say "$INSTALL_DIR is not on your PATH. Add it, for example:"
    say "  echo 'export PATH=\"$INSTALL_DIR:\$PATH\"' >> ~/.zshrc && source ~/.zshrc"
    ;;
esac

say ""
if [ -n "$app" ]; then
  say "Next: open Veteer from $dir. It helps you connect your agents and choose a docs folder."
  exit 0
fi
say "Next:"
say "  vtr init            choose the docs folder (Notion and GitHub are optional)"
say "  vtr skill install   teach your AI agent to use Veteer"
say "  vtr doctor          check everything"
