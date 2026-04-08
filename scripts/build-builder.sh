#!/usr/bin/env bash
set -euo pipefail

PROJECT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
OUTPUT_DIR="${OUTPUT_DIR:-$PROJECT_DIR/bin}"
CGO_ENABLED_VALUE="${CGO_ENABLED:-0}"
OUTPUT_BIN="${OUTPUT_DIR%/}/cms-builder"

mkdir -p "$OUTPUT_DIR"

ENV_VARS=("CGO_ENABLED=$CGO_ENABLED_VALUE")
if [[ -n "${GOOS:-}" ]]; then
  ENV_VARS+=("GOOS=$GOOS")
fi
if [[ -n "${GOARCH:-}" ]]; then
  ENV_VARS+=("GOARCH=$GOARCH")
fi

echo "Building cms-builder -> $OUTPUT_BIN"
env "${ENV_VARS[@]}" go build -trimpath -ldflags "-s -w" -o "$OUTPUT_BIN" ./cmd/builder
echo "Build finished: $OUTPUT_BIN"
