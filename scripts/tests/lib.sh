#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080/api/v1}"

RED=$'\033[31m'
GREEN=$'\033[32m'
YELLOW=$'\033[33m'
BLUE=$'\033[34m'
RESET=$'\033[0m'

RESP_BODY=""
RESP_STATUS=""

log_info() {
  echo "${BLUE}[INFO]${RESET} $*"
}

log_warn() {
  echo "${YELLOW}[WARN]${RESET} $*"
}

log_ok() {
  echo "${GREEN}[PASS]${RESET} $*"
}

log_fail() {
  echo "${RED}[FAIL]${RESET} $*" >&2
}

require_bin() {
  local b
  for b in "$@"; do
    command -v "$b" >/dev/null 2>&1 || {
      log_fail "缺少依赖命令: $b"
      exit 1
    }
  done
}

require_env() {
  local k
  for k in "$@"; do
    if [[ -z "${!k:-}" ]]; then
      log_fail "缺少环境变量: $k"
      exit 1
    fi
  done
}

request_json() {
  local method="$1"
  local path="$2"
  local token="${3:-}"
  local body="${4:-}"
  local url="${BASE_URL}${path}"
  local out

  if [[ -n "$token" && -n "$body" ]]; then
    out=$(curl -sS -X "$method" "$url" \
      -H "Content-Type: application/json" \
      -H "Authorization: Bearer $token" \
      -d "$body" \
      -w $'\n__HTTP_STATUS__:%{http_code}')
  elif [[ -n "$token" ]]; then
    out=$(curl -sS -X "$method" "$url" \
      -H "Authorization: Bearer $token" \
      -w $'\n__HTTP_STATUS__:%{http_code}')
  elif [[ -n "$body" ]]; then
    out=$(curl -sS -X "$method" "$url" \
      -H "Content-Type: application/json" \
      -d "$body" \
      -w $'\n__HTTP_STATUS__:%{http_code}')
  else
    out=$(curl -sS -X "$method" "$url" \
      -w $'\n__HTTP_STATUS__:%{http_code}')
  fi

  RESP_BODY="${out%$'\n'__HTTP_STATUS__:*}"
  RESP_STATUS="${out##*$'\n'__HTTP_STATUS__:}"
}

request_multipart() {
  local method="$1"
  local path="$2"
  local token="$3"
  shift 3
  local url="${BASE_URL}${path}"
  local out

  out=$(curl -sS -X "$method" "$url" \
    -H "Authorization: Bearer $token" \
    "$@" \
    -w $'\n__HTTP_STATUS__:%{http_code}')

  RESP_BODY="${out%$'\n'__HTTP_STATUS__:*}"
  RESP_STATUS="${out##*$'\n'__HTTP_STATUS__:}"
}

assert_http() {
  local expected="$1"
  local title="${2:-}"
  if [[ "$RESP_STATUS" != "$expected" ]]; then
    log_fail "$title HTTP 期望=$expected 实际=$RESP_STATUS"
    echo "$RESP_BODY" | jq . 2>/dev/null || echo "$RESP_BODY"
    exit 1
  fi
}

assert_json_code() {
  local expected="$1"
  local title="${2:-}"
  local actual
  actual=$(echo "$RESP_BODY" | jq -r '.code // empty' 2>/dev/null || true)
  if [[ -z "$actual" || "$actual" != "$expected" ]]; then
    log_fail "$title code 期望=$expected 实际=${actual:-<empty>}"
    echo "$RESP_BODY" | jq . 2>/dev/null || echo "$RESP_BODY"
    exit 1
  fi
}

assert_jq_true() {
  local jq_expr="$1"
  local title="${2:-}"
  if ! echo "$RESP_BODY" | jq -e "$jq_expr" >/dev/null 2>&1; then
    log_fail "$title 断言失败: $jq_expr"
    echo "$RESP_BODY" | jq . 2>/dev/null || echo "$RESP_BODY"
    exit 1
  fi
}

print_case() {
  local id="$1"
  local desc="$2"
  echo ""
  echo "[$id] $desc"
}
