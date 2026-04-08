#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
export CMS_BUILDER_CONFIG="${CMS_BUILDER_CONFIG:-${ROOT_DIR}/config/builder.docker.yaml}"

exec "${ROOT_DIR}/bin/cms-builder"
