#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=./lib.sh
source "$SCRIPT_DIR/lib.sh"

require_bin curl jq
require_env SUPER_ADMIN_TOKEN CREATOR_TOKEN_FREE CREATOR_TOKEN_PRO PLAN_ID_PRO

log_info "BASE_URL=$BASE_URL"

TS="$(date +%s)"
CAP_CODE="action.test.rbac_${TS}"

print_case "RBAC-API-01" "管理员查询能力列表（layer 过滤）"
request_json "GET" "/admin/capabilities?layer=action&page=1&per_page=10" "$SUPER_ADMIN_TOKEN"
assert_http "200" "RBAC-API-01"
assert_json_code "0" "RBAC-API-01"
assert_jq_true '.data != null' "RBAC-API-01"
log_ok "RBAC-API-01"

print_case "RBAC-API-02" "管理员创建能力"
request_json "POST" "/admin/capabilities" "$SUPER_ADMIN_TOKEN" "$(cat <<JSON
{
  "code": "$CAP_CODE",
  "name": "测试能力-$TS",
  "layer": "action",
  "resource": "test",
  "operation": "run",
  "scope": "tenant",
  "description": "rbac e2e test",
  "status": "active"
}
JSON
)"
assert_http "200" "RBAC-API-02"
assert_json_code "0" "RBAC-API-02"
log_ok "RBAC-API-02"

print_case "RBAC-API-03" "管理员更新能力状态"
request_json "PUT" "/admin/capabilities/$CAP_CODE" "$SUPER_ADMIN_TOKEN" '{"status":"inactive"}'
assert_http "200" "RBAC-API-03"
assert_json_code "0" "RBAC-API-03"
log_ok "RBAC-API-03"

print_case "RBAC-API-04" "角色能力冲突校验（allow/deny 同 code）"
request_json "PUT" "/admin/roles/creator/capabilities" "$SUPER_ADMIN_TOKEN" "$(cat <<JSON
{
  "allows": ["$CAP_CODE"],
  "denies": ["$CAP_CODE"]
}
JSON
)"
assert_http "400" "RBAC-API-04"
assert_jq_true '.code != 0' "RBAC-API-04"
log_ok "RBAC-API-04"

print_case "RBAC-API-05" "设置 Pro 计划能力"
request_json "PUT" "/admin/creator-plans/$PLAN_ID_PRO/capabilities" "$SUPER_ADMIN_TOKEN" "$(cat <<JSON
{
  "allows": ["menu.creator.settings.payment", "action.payment.custom_config"],
  "denies": ["action.theme.install_paid"]
}
JSON
)"
assert_http "200" "RBAC-API-05"
assert_json_code "0" "RBAC-API-05"
log_ok "RBAC-API-05"

print_case "RBAC-PERM-01" "free 创作者查询权限"
request_json "GET" "/creator/permissions" "$CREATOR_TOKEN_FREE"
assert_http "200" "RBAC-PERM-01"
assert_json_code "0" "RBAC-PERM-01"
assert_jq_true '.data.menus != null and .data.actions != null and .data.quota != null' "RBAC-PERM-01"
log_ok "RBAC-PERM-01"

print_case "RBAC-PERM-02" "pro 创作者查询权限"
request_json "GET" "/creator/permissions" "$CREATOR_TOKEN_PRO"
assert_http "200" "RBAC-PERM-02"
assert_json_code "0" "RBAC-PERM-02"
assert_jq_true '.data.menus != null and .data.actions != null' "RBAC-PERM-02"
log_ok "RBAC-PERM-02"

print_case "RBAC-PERM-03" "关闭 quota 返回"
request_json "GET" "/creator/permissions?include_quota=false" "$CREATOR_TOKEN_FREE"
assert_http "200" "RBAC-PERM-03"
assert_json_code "0" "RBAC-PERM-03"
log_ok "RBAC-PERM-03"

print_case "RBAC-GATE-01" "free 创作者新增域名应被计划限制"
DOMAIN="rbac-test-${TS}.example.com"
request_json "POST" "/creator/domains" "$CREATOR_TOKEN_FREE" "{\"domain\":\"$DOMAIN\"}"
assert_http "403" "RBAC-GATE-01"
assert_jq_true '.code == 40310 and .data.feature == "custom_domains"' "RBAC-GATE-01"
log_ok "RBAC-GATE-01"

print_case "RBAC-GATE-02" "free 创作者提交 custom_css 应被限制"
request_json "PUT" "/creator/site/design" "$CREATOR_TOKEN_FREE" '{"custom_css":"body { color: red; }"}'
assert_http "403" "RBAC-GATE-02"
assert_jq_true '.code == 40310 and .data.feature == "custom_branding"' "RBAC-GATE-02"
log_ok "RBAC-GATE-02"

print_case "RBAC-GATE-03" "无 custom_payment 的计划应拒绝更新支付设置"
request_json "PUT" "/creator/payment-settings" "$CREATOR_TOKEN_FREE" '{"provider":"stripe","enabled":true}'
assert_http "403" "RBAC-GATE-03"
assert_jq_true '.code == 40310 and .data.feature == "custom_payment"' "RBAC-GATE-03"
log_ok "RBAC-GATE-03"

echo ""
log_ok "RBAC 能力与计划联动 E2E 测试完成"
