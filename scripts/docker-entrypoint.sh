#!/bin/bash
set -e

# 1. 解析数据库主机和端口
DB_HOST_WAIT=$(echo $DB_DSN | sed -n 's/.*tcp(\([^:]*\):.*/\1/p')
if [ -z "$DB_HOST_WAIT" ]; then
    DB_HOST_WAIT=${DB_HOST:-db}
fi

DB_PORT_WAIT=$(echo $DB_DSN | sed -n 's/.*tcp([^:]*:\([0-9]*\)).*/\1/p')
if [ -z "$DB_PORT_WAIT" ]; then
    DB_PORT_WAIT=${DB_PORT:-3306}
fi

# 2. 等待驱动变量 (兼容模式)
W_USER=${DB_USER:-cms}
W_PASS=${DB_PASSWORD:-${DB_PASS:-cms_password}}
W_NAME=${DB_NAME:-cms}

# 3. 等待 MySQL 就绪
echo "Waiting for MySQL at $DB_HOST_WAIT:$DB_PORT_WAIT (SSL Disabled)..."
until mysqladmin ping -h "$DB_HOST_WAIT" -P "$DB_PORT_WAIT" -u "$W_USER" -p"$W_PASS" --ssl=FALSE 2>/dev/null; do
    sleep 2
done
echo "MySQL is alive"

# 4. 执行自动化迁移逻辑 (仅限 server 角色)
if [ "$1" = "server" ] || [ -z "$1" ]; then
    echo "Ensuring migration tracker table exists..."
    mysql -h "$DB_HOST_WAIT" -P "$DB_PORT_WAIT" -u "$W_USER" -p"$W_PASS" "$W_NAME" --ssl=FALSE -e "CREATE TABLE IF NOT EXISTS _migrations (filename VARCHAR(255) PRIMARY KEY, executed_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP);"

    echo "Checking for pending migrations in /app/migrations..."
    for sql in $(ls /app/migrations/*.sql | sort); do
        filename=$(basename "$sql")
        is_executed=$(mysql -h "$DB_HOST_WAIT" -P "$DB_PORT_WAIT" -u "$W_USER" -p"$W_PASS" "$W_NAME" --ssl=FALSE -N -s -e "SELECT count(*) FROM _migrations WHERE filename='$filename'")
        
        if [ "$is_executed" -eq 0 ]; then
            echo "Applying migration: $filename"
            if mysql -h "$DB_HOST_WAIT" -P "$DB_PORT_WAIT" -u "$W_USER" -p"$W_PASS" "$W_NAME" --ssl=FALSE < "$sql"; then
                mysql -h "$DB_HOST_WAIT" -P "$DB_PORT_WAIT" -u "$W_USER" -p"$W_PASS" "$W_NAME" --ssl=FALSE -e "INSERT INTO _migrations (filename) VALUES ('$filename')"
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

# 5. 启动对应角色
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
