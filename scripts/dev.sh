#!/bin/bash
set -e

PROJECT_DIR="$(cd "$(dirname "$0")/.." && pwd)"

# ===== 配置（按需修改） =====
export DB_DSN="${DB_DSN:-cms:cms_password@tcp(127.0.0.1:3306)/cms?charset=utf8mb4&parseTime=True&loc=Local}"
export JWT_SECRET="${JWT_SECRET:-dev-jwt-secret-change-in-production}"
export INTERNAL_KEY="${INTERNAL_KEY:-dev-internal-key}"

# 创建运行时目录
mkdir -p "$PROJECT_DIR/storage" "$PROJECT_DIR/content-files" "$PROJECT_DIR/public"

echo ""
echo "=========================================="
echo "  LookingGlass CMS - 开发模式"
echo "=========================================="
echo ""

# 启动后端
echo "[1/2] 启动后端 (Go)..."
cd "$PROJECT_DIR"
go run cmd/server/main.go &
BACKEND_PID=$!

# 等后端启动
sleep 2

# 启动前端
echo "[2/2] 启动前端 (Next.js)..."
cd "$PROJECT_DIR/frontend"
npm run dev &
FRONTEND_PID=$!

# 捕获退出信号
cleanup() {
    echo ""
    echo "正在停止服务..."
    kill $BACKEND_PID $FRONTEND_PID 2>/dev/null
    wait $BACKEND_PID $FRONTEND_PID 2>/dev/null
    echo "已停止。"
    exit 0
}
trap cleanup SIGINT SIGTERM

echo ""
echo "=========================================="
echo "  后端 API:  http://localhost:8080"
echo "  前端页面:  http://localhost:3000"
echo "  管理后台:  http://localhost:3000/admin"
echo "  创作中心:  http://localhost:3000/creator"
echo "  健康检查:  http://localhost:8080/health"
echo ""
echo "  按 Ctrl+C 停止所有服务"
echo "=========================================="
echo ""

wait
