#!/bin/bash
set -e

# ===== 配置 =====
DB_USER="${DB_USER:-root}"
DB_PASS="${DB_PASS:-}"
DB_HOST="${DB_HOST:-127.0.0.1}"
DB_PORT="${DB_PORT:-3306}"
DB_NAME="${DB_NAME:-cms}"
APP_USER="${APP_USER:-cms}"
APP_PASS="${APP_PASS:-cms_password}"

PROJECT_DIR="$(cd "$(dirname "$0")/.." && pwd)"

echo "=========================================="
echo "  LookingGlass CMS - 数据库初始化"
echo "=========================================="
echo ""

# MySQL 密码参数
MYSQL_OPTS="-u $DB_USER -h $DB_HOST -P $DB_PORT"
if [ -n "$DB_PASS" ]; then
    MYSQL_OPTS="$MYSQL_OPTS -p$DB_PASS"
fi

# 创建数据库和用户
echo "[1/5] 创建数据库 $DB_NAME ..."
mysql $MYSQL_OPTS -e "
  CREATE DATABASE IF NOT EXISTS $DB_NAME CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
  CREATE USER IF NOT EXISTS '$APP_USER'@'%' IDENTIFIED BY '$APP_PASS';
  GRANT ALL PRIVILEGES ON $DB_NAME.* TO '$APP_USER'@'%';
  FLUSH PRIVILEGES;
"
echo "  ✓ 数据库和用户创建完成"

# 执行迁移
APP_MYSQL="mysql -u $APP_USER -p$APP_PASS -h $DB_HOST -P $DB_PORT $DB_NAME"

echo "[2/5] 执行迁移 001_init_schema.sql ..."
$APP_MYSQL < "$PROJECT_DIR/migrations/001_init_schema.sql"
echo "  ✓ 基础表创建完成 (18 张表 + 5 个默认角色)"

echo "[3/5] 执行迁移 002_add_tier_fields.sql ..."
$APP_MYSQL < "$PROJECT_DIR/migrations/002_add_tier_fields.sql"
echo "  ✓ 订阅 tier 字段添加完成"

echo "[4/5] 执行迁移 003_creator_system.sql ..."
$APP_MYSQL < "$PROJECT_DIR/migrations/003_creator_system.sql"
echo "  ✓ 创作者系统表创建完成"

echo "[5/5] 创建初始管理员..."
echo ""
echo "  请先通过 API 或前端注册一个账号，然后执行以下 SQL 提升为管理员："
echo ""
echo "  mysql -u $APP_USER -p'$APP_PASS' $DB_NAME -e \""
echo "    INSERT INTO user_roles (user_id, role_id)"
echo "    SELECT 1, id FROM roles WHERE name IN ('super_admin','admin','creator');"
echo "    UPDATE users SET is_creator = TRUE WHERE id = 1;"
echo "  \""
echo ""
echo "=========================================="
echo "  数据库初始化完成！"
echo ""
echo "  DSN: $APP_USER:$APP_PASS@tcp($DB_HOST:$DB_PORT)/$DB_NAME?charset=utf8mb4&parseTime=True&loc=Local"
echo "=========================================="
