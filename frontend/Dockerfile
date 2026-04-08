# Stage 1: Build
FROM node:22 AS builder

WORKDIR /app

# 安装 pnpm (Debian 环境)
RUN corepack enable && corepack prepare pnpm@latest --activate

# 复制依赖定义
COPY package.json pnpm-lock.yaml* ./

# 尝试冻结安装，失败则普通安装
RUN pnpm install --frozen-lockfile || pnpm install

# 复制源码并构建
COPY . .
RUN pnpm run build

# Stage 2: Runner
FROM node:22-slim AS runner

WORKDIR /app

ENV NODE_ENV=production

# 复制构建产物 (Next.js standalone 模式)
COPY --from=builder /app/.next/standalone ./
COPY --from=builder /app/.next/static ./.next/static

EXPOSE 3000

ENV PORT=3000
ENV HOSTNAME="0.0.0.0"

CMD ["node", "server.js"]
