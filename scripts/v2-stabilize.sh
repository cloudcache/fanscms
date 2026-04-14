#!/bin/bash
set -e

echo "🚀 [FansCMS V2] 启动自愈型运维流程..."

# 1. 强制对齐 Git 代码
echo "📦 同步远程分支 (deploy/test)..."
git fetch origin deploy/test
git reset --hard origin/deploy/test

# 2. 补全 .env 环境变量
echo "🔑 检查并加固密钥因子..."
MY_DOMAIN=$(grep PLATFORM_DOMAIN .env | cut -d'=' -f2)
if [ -z "$MY_DOMAIN" ]; then MY_DOMAIN="fanscms.ptunc.com"; fi

grep -q "DB_DSN=" .env || {
  echo "🏗️ 正在合成 DB_DSN..."
  DB_U=$(grep DB_USER .env | cut -d'=' -f2); DB_U=${DB_U:-cms}
  DB_P=$(grep DB_PASS .env | cut -d'=' -f2); DB_P=${DB_P:-cms_password}
  DB_H=$(grep DB_HOST .env | cut -d'=' -f2); DB_H=${DB_H:-db}
  DB_N=$(grep DB_NAME .env | cut -d'=' -f2); DB_N=${DB_N:-cms}
  echo "DB_DSN=$DB_U:$DB_P@tcp($DB_H:3306)/$DB_N?charset=utf8mb4&parseTime=true" >> .env
}
grep -q "RABBITMQ_URL=" .env || {
  echo "🏗️ 正在合成 RABBITMQ_URL..."
  MQ_P=$(grep MQ_PASS .env | cut -d'=' -f2); MQ_P=${MQ_P:-cms_password}
  echo "RABBITMQ_URL=amqp://cms:$MQ_P@cms-mq:5672/" >> .env
}
grep -q "INTERNAL_KEY=" .env || echo "INTERNAL_KEY=$(openssl rand -hex 16)" >> .env
grep -q "CADDY_ASK_TOKEN=" .env || echo "CADDY_ASK_TOKEN=$(openssl rand -hex 16)" >> .env
grep -q "PLATFORM_DOMAIN=" .env || echo "PLATFORM_DOMAIN=$MY_DOMAIN" >> .env
grep -q "FRONTEND_DOMAINS=" .env || echo "FRONTEND_DOMAINS=app.$MY_DOMAIN,$MY_DOMAIN" >> .env

# 3. 强制对齐数据库结构 (关键手术)
echo "💉 执行数据库 DDL 紧急对齐..."
DB_PASS=$(grep DB_PASSWORD .env | cut -d'=' -f2)
if [ -z "$DB_PASS" ]; then DB_PASS=$(grep DB_PASS .env | cut -d'=' -f2); fi

docker exec -i cms-db mysql -ucms -p"$DB_PASS" cms <<SQL
SET FOREIGN_KEY_CHECKS=0;
ALTER TABLE tenants MODIFY id BIGINT UNSIGNED AUTO_INCREMENT;
ALTER TABLE tenant_domains MODIFY id BIGINT UNSIGNED AUTO_INCREMENT;
SET FOREIGN_KEY_CHECKS=1;
SQL
echo "  ✓ 数据库类型对齐成功"

# 4. 配置双向渲染 (Server & Builder)
echo "📝 渲染全量配置文件 (config.yaml & builder.yaml)..."
python3 -c "import os;env={k:v.strip().strip('\"\'') for k,v in [l.split('=',1) for l in open('.env') if '=' in l and not l.startswith('#')]};f_list=['config.example.yaml','builder.example.yaml'];[([t:=open('config/'+f).read()],[t:=t.replace('\${'+k+'}', v) for k,v in env.items()],open('config/'+f.replace('.example',''),'w').write(t)) for f in f_list]"
echo "  ✓ 配置文件渲染完成"

# 5. 容器重构
echo "🏗️ 彻底重启服务集群 (强制重构)..."
docker compose down
docker compose up -d --build --remove-orphans

echo "✅ [FansCMS V2] 运维修复完成！"
