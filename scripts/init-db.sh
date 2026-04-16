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
MIGRATIONS_DIR="$PROJECT_DIR/migrations"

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
echo "[1/3] 创建数据库 $DB_NAME ..."
mysql $MYSQL_OPTS -e "
  CREATE DATABASE IF NOT EXISTS $DB_NAME CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
  CREATE USER IF NOT EXISTS '$APP_USER'@'%' IDENTIFIED BY '$APP_PASS';
  GRANT ALL PRIVILEGES ON $DB_NAME.* TO '$APP_USER'@'%';
  FLUSH PRIVILEGES;
"
echo "  ✓ 数据库和用户创建完成"

# 按编号顺序执行所有迁移文件
APP_MYSQL="mysql -u $APP_USER -p$APP_PASS -h $DB_HOST -P $DB_PORT $DB_NAME"

echo ""
echo "[2/3] 执行全部迁移..."

# 收集并排序所有 migration 文件
migration_files=$(ls "$MIGRATIONS_DIR"/*.sql 2>/dev/null | sort)
if [ -z "$migration_files" ]; then
    echo "  ✗ 未找到迁移文件: $MIGRATIONS_DIR/*.sql"
    exit 1
fi

total=$(echo "$migration_files" | wc -l | tr -d ' ')
count=0
for f in $migration_files; do
    count=$((count + 1))
    fname=$(basename "$f")
    echo "  [$count/$total] $fname ..."
    $APP_MYSQL < "$f"
    echo "    ✓ 完成"
done

echo ""
echo "  ✓ 全部 $total 个迁移执行完成"

# 验证表数量
table_count=$($APP_MYSQL -N -e "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='$DB_NAME';" 2>/dev/null)
echo "  ✓ 数据库共 $table_count 张表"

echo ""
echo "[3/3] 创建初始管理员..."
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
