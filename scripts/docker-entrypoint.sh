#!/bin/bash
# /Users/admin/Development/HAICER/fanscms/scripts/docker-entrypoint.sh
set -e

# 等待 MySQL 到达就绪状态
echo "Waiting for MySQL at $DB_HOST:3306 (SSL Disabled)..."
# 使用 MariaDB 格式的 --ssl=FALSE 绕过 SSL 校验
until mysqladmin ping -h "$DB_HOST" -u "$DB_USER" -p"$DB_PASS" --ssl=FALSE 2>/dev/null; do
    sleep 2
done

# 只有当第一个参数是 'server' 时，才执行自动化迁移逻辑
if [ "$1" = "server" ]; then
    echo "Ensuring migration tracker table exists..."
    mysql -h "$DB_HOST" -u "$DB_USER" -p"$DB_PASS" "$DB_NAME" --ssl=FALSE -e "CREATE TABLE IF NOT EXISTS _migrations (filename VARCHAR(255) PRIMARY KEY, executed_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP);"

    echo "Checking for pending migrations in /app/migrations..."
    for sql in $(ls /app/migrations/*.sql | sort); do
        filename=$(basename "$sql")
        # 检查该文件是否已经执行过
        is_executed=$(mysql -h "$DB_HOST" -u "$DB_USER" -p"$DB_PASS" "$DB_NAME" --ssl=FALSE -N -s -e "SELECT count(*) FROM _migrations WHERE filename='$filename'")
        
        if [ "$is_executed" -eq 0 ]; then
            echo "Applying migration: $filename"
            if mysql -h "$DB_HOST" -u "$DB_USER" -p"$DB_PASS" "$DB_NAME" --ssl=FALSE < "$sql"; then
                mysql -h "$DB_HOST" -u "$DB_USER" -p"$DB_PASS" "$DB_NAME" --ssl=FALSE -e "INSERT INTO _migrations (filename) VALUES ('$filename')"
                echo "Successfully applied $filename"
            else
                echo "Error applying $filename, stopping."
                exit 1
            fi
        else
            echo "Migration $filename already applied, skipping."
        fi
    done
fi

# 根据传入参数决定启动哪个角色
case "$1" in
    builder)
        echo "Starting Build Worker (cmd/builder)..."
        exec /app/cms-builder
        ;;
    router)
        echo "Starting CMS Router (cmd/router)..."
        exec /app/cms-router
        ;;
    *)
        echo "Starting CMS Server (cmd/server)..."
        exec /app/cms-server
        ;;
esac

