# CMS Linux amd64 Release

打包时间：2026-04-09 12:04:51 (Asia/Shanghai)

## 目录结构

- `backend/bin/cms-server`
- `backend/bin/cms-builder`
- `backend/config/config.yaml`
- `backend/config/builder.yaml`
- `frontend/`（前端源码包，不含 `node_modules` / `.next`，需在 Linux 上执行构建）

## 1. 启动后端（server + builder）

```bash
cd backend
chmod +x ./bin/cms-server ./bin/cms-builder

# server
CMS_CONFIG=./config/config.yaml ./bin/cms-server

# builder（新终端）
CMS_BUILDER_CONFIG=./config/builder.yaml ./bin/cms-builder
```

## 2. 启动前端

```bash
cd frontend
npm install
npm run build
PORT=3000 npm run start
```

## 3. turbo 可选命令（前端）

默认稳定路径（推荐）：

```bash
npm run dev
npm run build
```

turbo 可选路径：

```bash
npm run dev:turbo
npm run build:turbo
```
