# /Users/admin/Development/HAICER/fanscms/frontend/Dockerfile

# Stage 1: Build
FROM node:22-alpine AS builder
WORKDIR /app

# 安装 pnpm
ENV PNPM_HOME="/pnpm"
ENV PATH="$PNPM_HOME:$PATH"
RUN corepack enable && corepack prepare pnpm@latest --activate

# 安装依赖
COPY package*.json ./
# 如果存在 lock 文件则复制，没有则基于 package.json 生成
COPY pnpm-lock.yaml* ./
RUN pnpm install --frozen-lockfile || pnpm install

# 复制源码并构建
COPY . .
RUN pnpm run build

# Stage 2: Runner
FROM node:22-alpine AS runner
WORKDIR /app

ENV NODE_ENV=production

# 复制构建产物 (Next.js standalone 模式)
# 注意：需要在 next.config.js 中配置 output: 'standalone'
COPY --from=builder /app/public ./public
COPY --from=builder /app/.next/standalone ./
COPY --from=builder /app/.next/static ./.next/static

EXPOSE 3000

CMD ["node", "server.js"]
