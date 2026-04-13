#!/usr/bin/env bash
set -euo pipefail

PROJECT_DIR="$(cd "$(dirname "$0")/.." && pwd)"

"$PROJECT_DIR/scripts/build-server.sh"
"$PROJECT_DIR/scripts/build-builder.sh"
"$PROJECT_DIR/scripts/build-router.sh"

echo "All binaries built successfully."
