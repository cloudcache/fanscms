# Stage 1: Build
FROM golang:1.26.2 AS builder

WORKDIR /app

# 复制依赖定义
COPY go.mod go.sum ./
RUN go mod download

# 复制源码
COPY . .

# 构建三个核心组件
RUN CGO_ENABLED=0 GOOS=linux go build -o cms-server ./cmd/server
RUN CGO_ENABLED=0 GOOS=linux go build -o cms-builder ./cmd/builder
RUN CGO_ENABLED=0 GOOS=linux go build -o cms-router ./cmd/router

# Stage 2: Runner
FROM debian:trixie-slim

WORKDIR /app

# 安装 Debian 13 下的运行时工具 (MariaDB Client)
RUN apt-get update && apt-get install -y \
    ca-certificates \
    tzdata \
    git \
    default-mysql-client \
    && rm -rf /var/lib/apt/lists/*

# 复制构建产物
COPY --from=builder /app/cms-server .
COPY --from=builder /app/cms-builder .
COPY --from=builder /app/cms-router .

# 复制基础资源
COPY --from=builder /app/migrations ./migrations
COPY --from=builder /app/scripts/docker-entrypoint.sh /usr/local/bin/

RUN chmod +x /usr/local/bin/docker-entrypoint.sh

# 默认数据卷映射
VOLUME ["/app/storage", "/app/content-files", "/app/themes"]

EXPOSE 8080

ENTRYPOINT ["docker-entrypoint.sh"]
CMD ["server"]
