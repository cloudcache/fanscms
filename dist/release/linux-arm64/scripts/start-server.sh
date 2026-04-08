#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
export CMS_CONFIG="${CMS_CONFIG:-${ROOT_DIR}/config/config.docker.yaml}"

exec "${ROOT_DIR}/bin/cms-server"
