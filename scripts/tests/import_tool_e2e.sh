#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=./lib.sh
source "$SCRIPT_DIR/lib.sh"

require_bin curl jq
require_env CREATOR_TOKEN

IMPORT_SOURCE_TYPE="${IMPORT_SOURCE_TYPE:-hugo}"
IMPORT_FIXTURE_PATH="${IMPORT_FIXTURE_PATH:-}"
IMPORT_LANGUAGE_STRATEGY="${IMPORT_LANGUAGE_STRATEGY:-keep_source}"
IMPORT_DEFAULT_LANGUAGE="${IMPORT_DEFAULT_LANGUAGE:-zh}"

TMP_DIR=""
cleanup() {
  if [[ -n "$TMP_DIR" && -d "$TMP_DIR" ]]; then
    rm -rf "$TMP_DIR"
  fi
}
trap cleanup EXIT

build_default_hugo_fixture() {
  require_bin zip
  TMP_DIR="$(mktemp -d)"
  mkdir -p "$TMP_DIR/content/posts"
  cat > "$TMP_DIR/config.yaml" <<'YAML'
baseURL: "https://example.com"
title: "Import Sample"
menu:
  main:
    - name: "Home"
      url: "/"
      weight: 1
    - name: "Docs"
      url: "/docs"
      weight: 2
YAML
  cat > "$TMP_DIR/content/posts/hello.md" <<'MD'
---
title: "Hello Import"
slug: "hello-import"
date: 2026-04-08T00:00:00Z
---

Hello from import fixture.
MD
  (cd "$TMP_DIR" && zip -q -r sample-hugo.zip config.yaml content)
  IMPORT_FIXTURE_PATH="$TMP_DIR/sample-hugo.zip"
}

if [[ -z "$IMPORT_FIXTURE_PATH" ]]; then
  log_warn "未指定 IMPORT_FIXTURE_PATH，自动生成最小 Hugo 样本。"
  build_default_hugo_fixture
fi

if [[ ! -f "$IMPORT_FIXTURE_PATH" ]]; then
  log_fail "导入样本不存在: $IMPORT_FIXTURE_PATH"
  exit 1
fi

log_info "BASE_URL=$BASE_URL"
log_info "IMPORT_SOURCE_TYPE=$IMPORT_SOURCE_TYPE"
log_info "IMPORT_FIXTURE_PATH=$IMPORT_FIXTURE_PATH"
log_info "IMPORT_LANGUAGE_STRATEGY=$IMPORT_LANGUAGE_STRATEGY"
log_info "IMPORT_DEFAULT_LANGUAGE=$IMPORT_DEFAULT_LANGUAGE"

ARTIFACT_ID=""
JOB_ID=""
CONFIRM_TOKEN=""

print_case "IMP-API-01" "上传导入文件"
request_multipart "POST" "/creator/imports/upload" "$CREATOR_TOKEN" \
  -F "file=@${IMPORT_FIXTURE_PATH}" \
  -F "source_type=${IMPORT_SOURCE_TYPE}"
assert_http "200" "IMP-API-01"
assert_json_code "0" "IMP-API-01"
ARTIFACT_ID="$(echo "$RESP_BODY" | jq -r '.data.artifact_id')"
if [[ -z "$ARTIFACT_ID" || "$ARTIFACT_ID" == "null" ]]; then
  log_fail "IMP-API-01 未返回 artifact_id"
  exit 1
fi
log_ok "IMP-API-01 artifact_id=$ARTIFACT_ID"

print_case "IMP-API-02" "创建导入任务"
request_json "POST" "/creator/imports" "$CREATOR_TOKEN" "$(cat <<JSON
{
  "source_type": "$IMPORT_SOURCE_TYPE",
  "source_mode": "upload_file",
  "artifact_id": $ARTIFACT_ID,
  "options": {
    "navigation_mode": "replace",
    "slug_strategy": "suffix",
    "media_strategy": "copy"
  }
}
JSON
)"
assert_http "200" "IMP-API-02"
assert_json_code "0" "IMP-API-02"
JOB_ID="$(echo "$RESP_BODY" | jq -r '.data.id')"
if [[ -z "$JOB_ID" || "$JOB_ID" == "null" ]]; then
  log_fail "IMP-API-02 未返回 job_id"
  exit 1
fi
log_ok "IMP-API-02 job_id=$JOB_ID"

print_case "IMP-PF-01" "执行 preflight"
request_json "POST" "/creator/imports/$JOB_ID/preflight" "$CREATOR_TOKEN" \
  '{"scan_navigation":true,"scan_media_links":true,"scan_shortcodes":true}'
assert_http "200" "IMP-PF-01"
assert_json_code "0" "IMP-PF-01"
assert_jq_true '.data != null' "IMP-PF-01"
CONFIRM_TOKEN="$(echo "$RESP_BODY" | jq -r '.data.confirm_token // empty')"
log_ok "IMP-PF-01"

print_case "IMP-EXE-02" "confirm_token 错误应拒绝"
request_json "POST" "/creator/imports/$JOB_ID/execute" "$CREATOR_TOKEN" \
  '{"confirm_token":"invalid-token","navigation_mode":"replace","slug_strategy":"suffix","dry_run":false}'
assert_http "400" "IMP-EXE-02"
assert_jq_true '.code != 0' "IMP-EXE-02"
log_ok "IMP-EXE-02"

print_case "IMP-EXE-01" "执行导入"
if [[ -z "$CONFIRM_TOKEN" ]]; then
  log_warn "preflight 未返回 confirm_token，使用兼容空值执行（若后端要求必填会失败）"
fi
request_json "POST" "/creator/imports/$JOB_ID/execute" "$CREATOR_TOKEN" "$(cat <<JSON
{
  "confirm_token": "${CONFIRM_TOKEN}",
  "navigation_mode": "replace",
  "slug_strategy": "suffix",
  "language_strategy": "${IMPORT_LANGUAGE_STRATEGY}",
  "default_language": "${IMPORT_DEFAULT_LANGUAGE}",
  "import_comments": false,
  "import_authors": "map_to_current",
  "dry_run": false
}
JSON
)"
assert_http "200" "IMP-EXE-01"
assert_json_code "0" "IMP-EXE-01"
log_ok "IMP-EXE-01"

print_case "IMP-Q-01" "查询导入任务列表"
request_json "GET" "/creator/imports?page=1&per_page=20" "$CREATOR_TOKEN"
assert_http "200" "IMP-Q-01"
assert_json_code "0" "IMP-Q-01"
log_ok "IMP-Q-01"

print_case "IMP-Q-02" "查询导入任务详情"
request_json "GET" "/creator/imports/$JOB_ID" "$CREATOR_TOKEN"
assert_http "200" "IMP-Q-02"
assert_json_code "0" "IMP-Q-02"
log_ok "IMP-Q-02"

print_case "IMP-Q-03" "查询导入报告"
request_json "GET" "/creator/imports/$JOB_ID/report" "$CREATOR_TOKEN"
assert_http "200" "IMP-Q-03"
assert_json_code "0" "IMP-Q-03"
log_ok "IMP-Q-03"

print_case "IMP-C-01" "创建第二个任务并取消"
request_json "POST" "/creator/imports" "$CREATOR_TOKEN" "$(cat <<JSON
{
  "source_type": "$IMPORT_SOURCE_TYPE",
  "source_mode": "upload_file",
  "artifact_id": $ARTIFACT_ID,
  "options": {
    "navigation_mode": "skip",
    "slug_strategy": "skip",
    "media_strategy": "copy"
  }
}
JSON
)"
assert_http "200" "IMP-C-01-create"
assert_json_code "0" "IMP-C-01-create"
JOB_ID_2="$(echo "$RESP_BODY" | jq -r '.data.id')"
request_json "POST" "/creator/imports/$JOB_ID_2/cancel" "$CREATOR_TOKEN" '{}'
assert_http "200" "IMP-C-01-cancel"
assert_json_code "0" "IMP-C-01-cancel"
log_ok "IMP-C-01"

print_case "IMP-RB-01" "回滚导入任务"
request_json "POST" "/creator/imports/$JOB_ID/rollback" "$CREATOR_TOKEN" \
  '{"mode":"strict","reason":"e2e rollback check"}'
assert_http "200" "IMP-RB-01"
assert_json_code "0" "IMP-RB-01"
log_ok "IMP-RB-01"

echo ""
log_ok "导入工具 E2E 测试完成"
