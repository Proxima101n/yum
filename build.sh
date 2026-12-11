#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

mkdir -p web

echo "Building native CLI → ./yum"
go build -o yum ./cmd/yum

echo "Building dev server → ./yum-serve"
go build -o yum-serve ./cmd/serve

echo "Building interpreter → web/yum.wasm"
GOOS=js GOARCH=wasm go build -ldflags="-s -w" -o web/yum.wasm ./cmd/wasm

GOROOT="$(go env GOROOT)"
if [ -f "$GOROOT/lib/wasm/wasm_exec.js" ]; then
  cp "$GOROOT/lib/wasm/wasm_exec.js" web/wasm_exec.js
elif [ -f "$GOROOT/misc/wasm/wasm_exec.js" ]; then
  cp "$GOROOT/misc/wasm/wasm_exec.js" web/wasm_exec.js
else
  echo "error: wasm_exec.js not found in GOROOT ($GOROOT)" >&2
  exit 1
fi

mkdir -p web/examples
rm -f web/examples/*.yum
cp examples/*.yum web/examples/

echo "Done."
echo "  ./yum program.yum        run a file"
echo "  ./serve.sh               open the site (landing + playground)"
