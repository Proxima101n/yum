#!/usr/bin/env bash
set -euo pipefail

repo="Proxima101n/yum"
version="${YUM_VERSION:-latest}"

say() { printf '%s\n' "$*"; }
die() { printf 'yum install: %s\n' "$*" >&2; exit 1; }

if [ "$version" != "latest" ] && [ "${version#v}" = "$version" ]; then
  version="v$version"
fi

os="$(uname -s)"
arch="$(uname -m)"

case "$os" in
  Linux) os_name="linux" ;;
  Darwin) os_name="darwin" ;;
  *) os_name="" ;;
esac

case "$arch" in
  x86_64 | amd64) arch_name="amd64" ;;
  aarch64 | arm64) arch_name="arm64" ;;
  *) arch_name="" ;;
esac

asset=""
if [ -n "$os_name" ] && [ -n "$arch_name" ]; then
  asset="yum-${os_name}-${arch_name}"
fi

if [ -n "${YUM_INSTALL_DIR:-}" ]; then
  dest_dir="$YUM_INSTALL_DIR"
elif [ -n "${PREFIX:-}" ] && [ -d "$PREFIX/bin" ]; then
  dest_dir="$PREFIX/bin"
elif [ -d /usr/local/bin ] && [ -w /usr/local/bin ]; then
  dest_dir="/usr/local/bin"
else
  dest_dir="$HOME/.local/bin"
fi

mkdir -p "$dest_dir" || die "cannot create $dest_dir"
[ -w "$dest_dir" ] || die "$dest_dir is not writable; set YUM_INSTALL_DIR"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

base="https://github.com/${repo}/releases"
if [ "$version" = "latest" ]; then
  base="${base}/latest/download"
else
  base="${base}/download/${version}"
fi

download() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$1" -o "$2" 2>/dev/null
  elif command -v wget >/dev/null 2>&1; then
    wget -q "$1" -O "$2"
  else
    return 1
  fi
}

checksum() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    return 1
  fi
}

install_binary() {
  cp "$1" "$dest_dir/yum"
  chmod 755 "$dest_dir/yum"
}

installed=""

if [ -n "$asset" ] && download "${base}/${asset}" "$tmp/${asset}"; then
  if download "${base}/SHA256SUMS" "$tmp/SHA256SUMS" 2>/dev/null; then
    expected="$(awk -v name="$asset" '$2 == name { print $1 }' "$tmp/SHA256SUMS")"
    if [ -n "$expected" ]; then
      actual="$(checksum "$tmp/${asset}" || true)"
      if [ -n "$actual" ] && [ "$actual" != "$expected" ]; then
        die "checksum mismatch for $asset"
      fi
    fi
  fi
  install_binary "$tmp/${asset}"
  installed="$dest_dir/yum"
else
  say "No prebuilt binary for ${os_name:-$os}/${arch_name:-$arch}; building from source."

  command -v go >/dev/null 2>&1 ||
    die "Go is required to build from source. Install Go from https://go.dev/dl/ and try again."

  if [ -f ./go.mod ] && grep -q '^module github.com/Proxima101n/yum$' ./go.mod; then
    src_dir="$(pwd)"
  else
    command -v git >/dev/null 2>&1 ||
      die "git is required to fetch the source. Install git and try again."
    git clone --depth 1 "https://github.com/${repo}.git" "$tmp/yum"
    src_dir="$tmp/yum"
  fi

  (cd "$src_dir" && go build -trimpath -ldflags="-s -w" -o "$tmp/yum-bin" ./cmd/yum)
  install_binary "$tmp/yum-bin"
  installed="$dest_dir/yum"
fi

"$installed" --version >/dev/null 2>&1 ||
  die "the installed binary at $installed did not run"

say "Installed $installed"

case ":$PATH:" in
  *":$dest_dir:"*) ;;
  *)
    say ""
    say "Add this to your shell profile so bare \`yum\` works:"
    say "  export PATH=\"$dest_dir:\$PATH\""
    ;;
esac
