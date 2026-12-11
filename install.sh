#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
root="$(pwd)"

if [ ! -x ./yum ]; then
  ./build.sh
fi

if [ -n "${PREFIX:-}" ] && [ -d "$PREFIX/bin" ]; then
  dest_dir="$PREFIX/bin"
else
  dest_dir="$HOME/.local/bin"
fi
mkdir -p "$dest_dir"

# Install a tiny launcher so rebuilds in this project are picked up
# automatically, instead of leaving a stale copy behind.
cat > "$dest_dir/yum" <<EOF
#!/bin/sh
exec "$root/yum" "\$@"
EOF
chmod 755 "$dest_dir/yum"

echo "Installed $dest_dir/yum → $root/yum"

case ":$PATH:" in
  *":$dest_dir:"*) ;;
  *)
    echo "Add this to your shell profile so bare \`yum\` works:"
    echo "  export PATH=\"$dest_dir:\$PATH\""
    ;;
esac
