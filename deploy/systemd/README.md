# systemd Service Files

## Services

| 文件 | 进程 | 默认端口 | 配置文件 |
|---|---|---|---|
| `cms-server.service` | API Server | 8080 | `/app/config/config.yaml` |
| `cms-router.service` | Router（租户路由/静态文件） | 9000 | `/app/config/router.yaml` |
| `cms-builder.service` | Builder（SSG 构建 worker） | — | `/app/config/builder.yaml` |
| `cms-frontend.service` | Next.js 前端管理后台 | 3000 | `PORT` env |

## 安装步骤

```bash
# 1. 复制 service 文件
sudo cp deploy/systemd/*.service /etc/systemd/system/

# 2. 创建运行用户（如果没有）
sudo useradd -r -s /bin/false -d /app cms

# 3. 确保 /app 目录及二进制文件归属正确
sudo chown -R cms:cms /app

# 4. 重载 systemd
sudo systemctl daemon-reload

# 5. 启用开机自启
sudo systemctl enable cms-server cms-router cms-builder cms-frontend

# 6. 启动服务
sudo systemctl start cms-server cms-router cms-builder cms-frontend
```

## 常用命令

```bash
# 查看状态
sudo systemctl status cms-server
sudo systemctl status cms-router
sudo systemctl status cms-builder
sudo systemctl status cms-frontend

# 查看日志（实时）
sudo journalctl -u cms-server -f
sudo journalctl -u cms-builder -f

# 重启某个服务
sudo systemctl restart cms-builder

# 停止全部
sudo systemctl stop cms-frontend cms-builder cms-router cms-server
```

## 构建二进制文件

```bash
cd /path/to/source

CGO_ENABLED=0 GOOS=linux go build -o /app/bin/server  ./cmd/server/
CGO_ENABLED=0 GOOS=linux go build -o /app/bin/router  ./cmd/router/
CGO_ENABLED=0 GOOS=linux go build -o /app/bin/builder ./cmd/builder/

# 前端
cd frontend
npm ci
npm run build
```

## 敏感配置（可选）

不想把密码写进 yaml，可以用 `EnvironmentFile`：

```ini
# /app/config/secrets.env （chmod 600, chown cms:cms）
JWT_SECRET=your-secret-here
DB_DSN=cms:password@tcp(127.0.0.1:3306)/cms?charset=utf8mb4&parseTime=True&loc=Local
PAYMENT_WEBHOOK_SECRET=whsec_xxx
```

然后在 service 文件里取消注释 `EnvironmentFile=/app/config/secrets.env` 那行。

## 启动顺序

```
mysql / rabbitmq
    ↓
cms-server  (API, port 8080)
    ↓
cms-router  (静态文件 + 反向代理, port 9000)
cms-builder (构建 worker, 消费 RabbitMQ)
cms-frontend (Next.js 管理后台, port 3000)
```
