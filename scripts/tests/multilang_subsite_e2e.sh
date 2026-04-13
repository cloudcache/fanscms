#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=./lib.sh
source "$SCRIPT_DIR/lib.sh"

require_bin curl jq
require_env SUPER_ADMIN_TOKEN CREATOR_TOKEN_FREE CREATOR_TOKEN_PRO

INTERNAL_KEY="${INTERNAL_KEY:-}"
SITE_LANG_HOME_ZH="${SITE_LANG_HOME_ZH:-home-zh}"
SITE_LANG_HOME_EN="${SITE_LANG_HOME_EN:-home-en}"

log_info "BASE_URL=$BASE_URL"

print_case "LOC-E2E-01" "free 创作者尝试保存多语言配置应被计划门控拒绝"
request_json "PUT" "/creator/site/localization" "$CREATOR_TOKEN_FREE" "$(cat <<JSON
{
  "enabled": true,
  "supported_languages": ["zh", "en"],
  "default_language": "zh",
  "auto_detect": true,
  "home_slugs": {
    "zh": "$SITE_LANG_HOME_ZH",
    "en": "$SITE_LANG_HOME_EN"
  }
}
JSON
)"
assert_http "403" "LOC-E2E-01"
assert_jq_true '.code == 40310' "LOC-E2E-01"
log_ok "LOC-E2E-01"

print_case "LOC-E2E-02" "pro 创作者读取 localization"
request_json "GET" "/creator/site/localization" "$CREATOR_TOKEN_PRO"
assert_http "200" "LOC-E2E-02"
assert_json_code "0" "LOC-E2E-02"
assert_jq_true '.data.default_language != null' "LOC-E2E-02"
log_ok "LOC-E2E-02"

print_case "LOC-E2E-03" "pro 创作者写入 localization 成功"
request_json "PUT" "/creator/site/localization" "$CREATOR_TOKEN_PRO" "$(cat <<JSON
{
  "enabled": true,
  "supported_languages": ["zh", "en"],
  "default_language": "zh",
  "auto_detect": true,
  "home_slugs": {
    "zh": "$SITE_LANG_HOME_ZH",
    "en": "$SITE_LANG_HOME_EN"
  }
}
JSON
)"
assert_http "200" "LOC-E2E-03"
assert_json_code "0" "LOC-E2E-03"
assert_jq_true '.data.default_language == "zh"' "LOC-E2E-03"
log_ok "LOC-E2E-03"

print_case "LOC-E2E-04" "default_language 不在 supported_languages 中应报错"
request_json "PUT" "/creator/site/localization" "$CREATOR_TOKEN_PRO" "$(cat <<JSON
{
  "enabled": true,
  "supported_languages": ["zh", "en"],
  "default_language": "fr",
  "auto_detect": true,
  "home_slugs": {
    "zh": "$SITE_LANG_HOME_ZH",
    "en": "$SITE_LANG_HOME_EN"
  }
}
JSON
)"
assert_http "400" "LOC-E2E-04"
assert_jq_true '.code != 0' "LOC-E2E-04"
log_ok "LOC-E2E-04"

if [[ -n "$INTERNAL_KEY" ]]; then
  print_case "CDY-E2E-01" "on-demand ask 接口可访问性检查"
  OUT=$(curl -sS -X GET "${BASE_URL}/internal/caddy/on-demand-check?domain=invalid.not-allowed.invalid" \
    -H "X-Internal-Key: ${INTERNAL_KEY}" \
    -w $'\n__HTTP_STATUS__:%{http_code}')
  RESP_BODY="${OUT%$'\n'__HTTP_STATUS__:*}"
  RESP_STATUS="${OUT##*$'\n'__HTTP_STATUS__:}"
  if [[ "$RESP_STATUS" != "403" && "$RESP_STATUS" != "400" ]]; then
    log_fail "CDY-E2E-01 HTTP 期望=403/400 实际=$RESP_STATUS"
    echo "$RESP_BODY" | jq . 2>/dev/null || echo "$RESP_BODY"
    exit 1
  fi
  log_ok "CDY-E2E-01"
else
  log_warn "未设置 INTERNAL_KEY，跳过 CDY-E2E-01"
fi

echo ""
log_ok "多语言子站 + Caddy 集成 E2E 测试完成"
