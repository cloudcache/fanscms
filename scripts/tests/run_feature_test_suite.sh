#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

echo "============================================="
echo " Feature Test Suite (RBAC + Import Tool)"
echo "============================================="
echo ""

echo "[1/2] RBAC 能力与计划联动测试"
bash "$SCRIPT_DIR/rbac_capability_e2e.sh"

echo ""
echo "[2/2] 导入工具测试"
bash "$SCRIPT_DIR/import_tool_e2e.sh"

echo ""
echo "============================================="
echo " 所有特性测试脚本执行完成"
echo "============================================="
