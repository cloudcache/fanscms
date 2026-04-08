#!/bin/bash
# /Users/admin/Development/HAICER/fanscms/scripts/docker-entrypoint.sh
set -e

# 等待 MySQL 到达就绪状态
echo "Waiting for MySQL at $DB_HOST:3306 (SSL Disabled)..."
# 使用 MariaDB 格式的 --ssl=FALSE 绕过 SSL 校验
until mysqladmin ping -h "$DB_HOST" -u "$DB_USER" -p"$DB_PASS" --ssl=FALSE 2>/dev/null; do
    sleep 2
done

# 执行自动化迁移逻辑
# 按照文件名顺序执行 migrations/ 目录下的所有 SQL 文件
echo "Running database migrations from /app/migrations..."
for sql in /app/migrations/*.sql; do
    if [ -f "$sql" ]; then
        echo "Applying migration: $(basename "$sql")"
        mysql -h "$DB_HOST" -u "$DB_USER" -p"$DB_PASS" "$DB_NAME" --ssl=FALSE < "$sql"
    fi
done

# 根据传入参数决定角色
if [ "$1" = "builder" ]; then
    echo "Starting Build Worker (cmd/builder)..."
    exec /app/cms-builder
else
    echo "Starting CMS Server (cmd/server)..."
    exec /app/cms-server
fi
