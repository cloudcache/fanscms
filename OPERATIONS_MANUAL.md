# FansCMS 生产环境一键部署与运维手册

本手册采用“全指令流”设计，所有操作均可直接复制到终端执行。适用于 Debian 13 / Ubuntu 环境。

---

## 🛠️ 第一阶段：环境初始化 (纯净系统)

### 1. 一键安装 Docker 引擎
```bash
curl -fsSL https://get.docker.com | bash && usermod -aG docker $USER
```

### 2. 获取部署代码并初始化目录
```bash
git clone -b deploy/test https://github.com/cloudcache/fanscms.git /opt/fanscms && cd /opt/fanscms
mkdir -p storage content-files themes config
```

---

## ⚙️ 第二阶段：配置自动化

### 1. 一键生成标准 `.env` 文件
```bash
cat <<EOF > .env
DB_USER=cms
DB_NAME=cms
DB_PASS=$(openssl rand -hex 12)
DB_ROOT_PASSWORD=$(openssl rand -hex 16)
MQ_PASS=$(openssl rand -hex 12)
JWT_SECRET=$(openssl rand -hex 32)
TUNNEL_TOKEN=你的CLOUDFLARE_TOKEN_在这里
EOF
```

### 2. 一键渲染生产配置文件 (Python One-liner)
无需脚本文件，直接执行此命令，它会自动将 `.env` 的值注入 `config.yaml`：
```bash
python3 -c "import os,re;e={k:v.strip('\"\' ') for k,v in [l.split('=',1) for l in open('.env') if '=' in l and not l.startswith('#')]};t=open('config/config.example.yaml').read();[t:=t.replace(f'\${{{k}}}',v) for k,v in e.items()];t=t.replace('127.0.0.1:3306','db:3306').replace('driver: memory','driver: redis').replace('mode: debug','mode: release');open('config/config.yaml','w').write(t);print('✅ config.yaml 渲染完成')"
```

---

## 🚀 第三阶段：容器编排与启动

### 1. 全量启动服务
```bash
docker compose up -d --build
```

### 2. 强制刷新配置与容器 (挂载或配置不生效时使用)
```bash
docker compose up -d --force-recreate
```
*注：该命令会重新创建所有容器，强制应用最新的 Caddyfile 挂载和环境变量。*

### 3. 一键导入基础数据 (cms.sql)
```bash
export $(grep -v '^#' .env | xargs) && docker compose exec -T server mysql -h db -u root -p"\$DB_ROOT_PASSWORD" --ssl=FALSE cms < cms.sql
```

---

## 🔧 第四阶段：日常运维上帝指令

### 1. 强制重置超级管理员 admin 密码为 admin888
```bash
export $(grep -v '^#' .env | xargs) && docker compose exec -T server mysql -h db -u root -p"\$DB_ROOT_PASSWORD" --ssl=FALSE cms -e "UPDATE users SET password = '\$2a\$12\$Y9KlkJ.9I7uG6lXv8pE8OeZUn2mP.4M5W2R5K7vT6xH5qL2u3n4m' WHERE username = 'admin';"
```

### 2. 实时监控全线业务日志
```bash
docker compose logs -f server gateway tunnel
```

### 3. 修改配置后的一键生效流
```bash
python3 -c "import os,re;e={k:v.strip('\"\' ') for k,v in [l.split('=',1) for l in open('.env') if '=' in l and not l.startswith('#')]};t=open('config/config.example.yaml').read();[t:=t.replace(f'\${{{k}}}',v) for k,v in e.items()];t=t.replace('127.0.0.1:3306','db:3306').replace('driver: memory','driver: redis').replace('mode: debug','mode: release');open('config/config.yaml','w').write(t)" && docker compose restart server
```

---

## 📁 目录持久化说明
*   `/opt/fanscms/storage`: 用户上传资源
*   `/opt/fanscms/themes`: 网站模板
*   `/opt/fanscms/config/config.yaml`: 核心配置文件
