#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

PORT="${1:-8080}"

if [ ! -f web/yum.wasm ]; then
  echo "web/yum.wasm is missing — run ./build.sh first" >&2
  exit 1
fi
if [ ! -x ./yum-serve ]; then
  echo "yum-serve is missing — run ./build.sh first" >&2
  exit 1
fi

exec ./yum-serve -port "$PORT"
