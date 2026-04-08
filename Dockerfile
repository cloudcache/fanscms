# /Users/admin/Development/HAICER/fanscms/Dockerfile

# Stage 1: Build
FROM golang:1.26.2-alpine AS builder

WORKDIR /app

# 安装构建依赖
RUN apk add --no-cache git gcc musl-dev

# 缓存依赖
COPY go.mod go.sum ./
RUN go mod download

# 复制源码
COPY . .

# 编译两个核心入口 (API Server 和 Build Worker)
RUN go build -ldflags="-s -w" -o cms-server ./cmd/server/main.go
RUN go build -ldflags="-s -w" -o cms-builder ./cmd/builder/main.go

# Stage 2: Runtime
FROM alpine:latest

# 安装基础运行时包
RUN apk add --no-cache ca-certificates tzdata bash mysql-client

WORKDIR /app

# 复制产物
COPY --from=builder /app/cms-server /app/
COPY --from=builder /app/cms-builder /app/
COPY --from=builder /app/migrations /app/migrations/
COPY --from=builder /app/themes /app/themes/
COPY --from=builder /app/config/config.example.yaml /app/config/config.yaml

# 复制启动脚本
COPY scripts/docker-entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod +x /usr/local/bin/entrypoint.sh

# 默认环境变量
ENV CMS_CONFIG=/app/config/config.yaml
ENV TZ=Asia/Shanghai

EXPOSE 8080

ENTRYPOINT ["entrypoint.sh"]
