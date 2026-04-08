#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
cd "${ROOT_DIR}/frontend"

if [[ ! -d node_modules ]]; then
  npm install
fi

npm run build
npm run start
