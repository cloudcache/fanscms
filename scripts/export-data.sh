#!/bin/bash
set -e

# ===== 配置 =====
DB_USER="${DB_USER:-cms}"
DB_PASS="${DB_PASS:-cms_password}"
DB_HOST="${DB_HOST:-127.0.0.1}"
DB_PORT="${DB_PORT:-3306}"
DB_NAME="${DB_NAME:-cms}"

PROJECT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
OUTPUT_DIR="$PROJECT_DIR/export"
TIMESTAMP=$(date +%Y%m%d_%H%M%S)

MYSQL_OPTS="-u $DB_USER -p$DB_PASS -h $DB_HOST -P $DB_PORT $DB_NAME"

mkdir -p "$OUTPUT_DIR"

echo "=========================================="
echo "  LookingGlass CMS - 数据导出"
echo "=========================================="
echo ""

# -----------------------------------------------
# 1. 全量表结构 (schema only, 无数据)
# -----------------------------------------------
SCHEMA_FILE="$OUTPUT_DIR/schema_${TIMESTAMP}.sql"
echo "[1/3] 导出全量表结构..."
mysqldump $MYSQL_OPTS \
    --no-data \
    --routines \
    --triggers \
    --skip-comments \
    --set-gtid-purged=OFF \
    2>/dev/null > "$SCHEMA_FILE"
echo "  ✓ $SCHEMA_FILE ($(wc -l < "$SCHEMA_FILE" | tr -d ' ') lines)"

# -----------------------------------------------
# 2. 系统基础数据 (角色、权限、套餐、站点配置、主题)
#    这些是系统运行必需的种子数据
# -----------------------------------------------
SEED_FILE="$OUTPUT_DIR/seed_data_${TIMESTAMP}.sql"
echo ""
echo "[2/3] 导出系统基础数据..."

SEED_TABLES=(
    roles
    capability_catalog
    role_capabilities
    creator_plans
    creator_plan_capabilities
    site_configs
    theme_marketplace
)

mysqldump $MYSQL_OPTS \
    --no-create-info \
    --complete-insert \
    --skip-comments \
    --set-gtid-purged=OFF \
    "${SEED_TABLES[@]}" \
    2>/dev/null > "$SEED_FILE"
echo "  ✓ $SEED_FILE"
echo "    表: ${SEED_TABLES[*]}"

# -----------------------------------------------
# 3. 用户 + 内容相关数据
# -----------------------------------------------
DATA_FILE="$OUTPUT_DIR/user_content_data_${TIMESTAMP}.sql"
echo ""
echo "[3/3] 导出用户和内容数据..."

DATA_TABLES=(
    # 用户体系
    users
    user_roles
    user_stats
    creator_applications

    # 租户 (创作者站点)
    tenants
    tenant_domains
    theme_installations
    creator_plan_subscriptions

    # 内容体系
    contents
    content_versions
    categories
    tags
    content_categories
    content_tags
    media

    # 互动数据
    reactions
    reaction_counts
)

mysqldump $MYSQL_OPTS \
    --no-create-info \
    --complete-insert \
    --skip-comments \
    --set-gtid-purged=OFF \
    "${DATA_TABLES[@]}" \
    2>/dev/null > "$DATA_FILE"
echo "  ✓ $DATA_FILE"
echo "    表: ${DATA_TABLES[*]}"

echo ""
echo "=========================================="
echo "  导出完成！文件位于: $OUTPUT_DIR/"
echo ""
echo "  部署到新服务器的步骤:"
echo "    1. 运行 scripts/init-db.sh      (建库 + 全部 migration)"
echo "    2. mysql < seed_data_xxx.sql     (导入系统种子数据)"
echo "    3. mysql < user_content_data_xxx.sql  (导入用户和内容)"
echo ""
echo "  或者用 schema + data 方式:"
echo "    1. mysql < schema_xxx.sql        (建表结构)"
echo "    2. mysql < seed_data_xxx.sql     (系统数据)"
echo "    3. mysql < user_content_data_xxx.sql  (业务数据)"
echo "=========================================="
