# Caddy 控制面实施规格 V1（DB 真相源 + 文件分片 + Reconcile）

日期：2026-04-11  
状态：Ready for Review（先评审，后编码）  
分支：`codex/fixed`

---

## 1. 目标与范围

建设一套可持续运行的 Caddy 控制面，满足：

1. 平台固定业务入口（admin / creator / platform 主站 / docs）独立固化，不依赖 DB 动态生成。
2. DB 仅管理两类站点对象：
   - `platform_subdomain`
   - `custom_domain`
3. DB 管理站点统一支持 `both`（同时 HTTP + HTTPS），且不做全局 80->443 自动跳转。
4. 单域名 CRUD 原子发布，失败可回滚，不拖垮其他域名。
5. Caddy 或 server 任一重启后可自动恢复。
6. TLS 策略：
   - `custom_domain`：HTTPS 走 on-demand TLS + ask。
   - `platform_subdomain`：不默认依赖 on-demand TLS。

---

## 2. 设计边界（锁定）

## 2.1 不做全局 HTTP->HTTPS 跳转

主配置使用 `auto_https disable_redirects`。  
所有站点显式声明 `http://domain, https://domain`。

## 2.2 未知第三方域名 HTTPS 不承诺友好提示页

未知 `custom_domain` 若无证书，TLS 握手会在证书阶段失败；友好提示仅能稳定覆盖 HTTP。

## 2.3 站点对象在 Caddy 层建模

以“每域名一个 Caddy 站点对象”为准，不退化成仅应用层 Host 分发。

---

## 3. 控制面架构

## 3.1 配置组织

1. 固定主配置：`/etc/caddy/Caddyfile`
2. 分片目录：`/etc/caddy/sites-enabled/*.caddy`
3. 每个 DB 管理域名对应一个分片文件（单域名单文件）

主配置负责：

1. 全局选项与 admin API
2. `auto_https disable_redirects`
3. `on_demand_tls { ask ... }`
4. 平台固定入口站点
5. `import /etc/caddy/sites-enabled/*.caddy`
6. HTTP 未开通提示兜底站

## 3.2 平台固定入口（不进 DB）

固定入口（写死主配置）：

1. `app.<platform_domain>` -> frontend/admin/creator
2. `<platform_domain>`、`www.<platform_domain>` -> platform 主站/docs
3. `/api/*` -> cms-server

---

## 4. 数据模型（V1）

V1 不引入第二套业务真相源。  
业务真相保持：

1. `platform_subdomain`：`tenants.platform_subdomain + tenants.status`
2. `custom_domain`：`tenant_domains.domain + tenant_domains.ssl_status + tenant_domains.verified_at + tenant_domains.tenant_id`

新表仅用于“控制面发布状态与审计”，不承载业务状态。

## 4.1 新表：`caddy_site_state`（控制面状态）

用途：

1. 记录每个站点对象（由业务表投影而来）的期望发布版本与实际发布结果。
2. 支撑幂等、回滚、reconcile。
3. 不替代 `tenants/tenant_domains` 的状态字段。

关键字段：

1. `source_type`: `platform_subdomain|custom_domain`
2. `tenant_id` / `tenant_domain_id`: 回指业务表主键
3. `rendered_domain` / `normalized_domain`: controller 渲染后的域名快照
4. `root_path`: controller 渲染后的站点根目录快照
5. `desired_hash` / `applied_hash`
6. `generation` / `last_applied_generation`
7. `last_apply_result` / `last_error` / `last_applied_at`

DDL（与迁移脚本一致）：

```sql
CREATE TABLE IF NOT EXISTS caddy_site_state (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  source_type ENUM('platform_subdomain','custom_domain') NOT NULL,
  tenant_id BIGINT UNSIGNED NULL,
  tenant_domain_id BIGINT UNSIGNED NULL,
  rendered_domain VARCHAR(255) NULL,
  normalized_domain VARCHAR(255) NULL,
  root_path VARCHAR(1024) NULL,
  desired_present TINYINT(1) NOT NULL DEFAULT 1,
  desired_hash CHAR(64) NULL,
  applied_hash CHAR(64) NULL,
  generation BIGINT UNSIGNED NOT NULL DEFAULT 0,
  last_applied_generation BIGINT UNSIGNED NOT NULL DEFAULT 0,
  last_apply_result ENUM('unknown','success','failed','rollback') NOT NULL DEFAULT 'unknown',
  last_error TEXT NULL,
  last_applied_at DATETIME(3) NULL,
  platform_tenant_id BIGINT UNSIGNED
      GENERATED ALWAYS AS (
          CASE WHEN source_type = 'platform_subdomain' THEN tenant_id ELSE NULL END
      ) STORED,
  custom_domain_ref BIGINT UNSIGNED
      GENERATED ALWAYS AS (
          CASE WHEN source_type = 'custom_domain' THEN tenant_domain_id ELSE NULL END
      ) STORED,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_caddy_site_state_platform (platform_tenant_id),
  UNIQUE KEY uk_caddy_site_state_custom (custom_domain_ref),
  UNIQUE KEY uk_caddy_site_state_domain (normalized_domain),
  KEY idx_caddy_site_state_desired (desired_present),
  KEY idx_caddy_site_state_apply_result (last_apply_result),
  CONSTRAINT fk_caddy_site_state_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE,
  CONSTRAINT fk_caddy_site_state_tenant_domain FOREIGN KEY (tenant_domain_id) REFERENCES tenant_domains(id) ON DELETE CASCADE,
  CONSTRAINT chk_caddy_site_state_source_ref CHECK (
    (source_type = 'platform_subdomain' AND tenant_id IS NOT NULL AND tenant_domain_id IS NULL) OR
    (source_type = 'custom_domain' AND tenant_id IS NOT NULL AND tenant_domain_id IS NOT NULL)
  )
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

## 4.2 新表：`caddy_apply_log`（发布审计）

```sql
CREATE TABLE IF NOT EXISTS caddy_apply_log (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  caddy_site_state_id BIGINT UNSIGNED NULL,
  action ENUM('create','update','delete','reconcile','startup') NOT NULL,
  result ENUM('success','failed','rollback') NOT NULL,
  caddy_validate_ok TINYINT(1) NOT NULL DEFAULT 0,
  caddy_reload_ok TINYINT(1) NOT NULL DEFAULT 0,
  detail_json JSON NULL,
  error_message TEXT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_caddy_apply_log_site (caddy_site_state_id),
  KEY idx_caddy_apply_log_created (created_at),
  CONSTRAINT fk_caddy_apply_log_site FOREIGN KEY (caddy_site_state_id) REFERENCES caddy_site_state(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

## 4.3 域名规范化规则

入库前统一：

1. 转小写
2. 去尾部 `.`
3. IDNA/punycode 规范化

`normalized_domain` 作为控制面快照唯一键（允许 NULL）。

## 4.4 与旧表的关系（必须锁定）

1. 旧 API 继续读写 `tenants` 与 `tenant_domains`。
2. controller 从旧表读取期望状态，upsert 到 `caddy_site_state`。
3. `caddy_site_state` 不反向驱动业务状态。
4. 禁止新增与业务语义重复的控制面状态字段（例如再次维护业务 `status`/`verified`）。

---

## 5. 目录结构（生产）

```text
/etc/caddy/
  Caddyfile
  sites-enabled/
    a.platform.example.com.caddy
    foo.customer.com.caddy

/var/lib/cms-caddy-controller/
  desired.snapshot.json
  applied.snapshot.json
  backup/
    <timestamp>-<domain>.caddy.bak
  lock/
    publish.lock
```

---

## 6. 分片文件模板

## 6.1 platform_subdomain 分片（不默认 on-demand）

```caddyfile
http://{domain}, https://{domain} {
    root * {root_path}
    try_files {path} {path}/ {path}/index.html {path}.html =404
    file_server
}
```

## 6.2 custom_domain 分片（on-demand）

```caddyfile
http://{domain}, https://{domain} {
    tls {
        on_demand
    }
    root * {root_path}
    try_files {path} {path}/ {path}/index.html {path}.html =404
    file_server
}
```

---

## 7. Controller 状态机

## 7.1 业务状态来源（非控制面字段）

发布判定从业务表读取：

1. `platform_subdomain` 可发布：`tenants.status='active' AND tenants.deleted_at IS NULL`
2. `custom_domain` 可发布：`tenant_domains.ssl_status='active' AND tenant_domains.verified_at IS NOT NULL AND tenants.status='active'`

控制面不再重复维护业务状态。

## 7.2 发布状态机（单域名）

```text
queued
  -> render_fragment
  -> write_temp_file
  -> atomic_rename
  -> caddy_validate
      -> fail => rollback_file -> failed
  -> caddy_reload
      -> fail => rollback_file -> rollback
  -> success (update last_applied_generation)
```

## 7.3 并发与串行

1. 全局发布锁（单 writer）：
   - 文件锁 `publish.lock` 或 DB advisory lock。
2. 高频去抖（100~500ms 批处理）：
   - 合并同域名连续更新。
3. 幂等：
   - `content_hash` 未变化则跳过。

---

## 8. CRUD 工作流（原子）

## 8.1 Create / Update

1. 业务事务写 `tenants/tenant_domains`。
2. controller 投影到 `caddy_site_state`（更新 `generation`）。
3. 生成目标分片内容。
4. 写 `*.tmp` + `fsync` + `rename`。
5. `caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile`
6. validate 成功 -> `caddy reload --config /etc/caddy/Caddyfile --adapter caddyfile`
7. 成功后写 `last_applied_generation = generation`。
8. 任一步失败：回滚分片文件，记录 `caddy_apply_log`。

## 8.2 Delete

1. 业务表删除/停用（`tenant_domains` 删除或 tenant/status 变化）。
2. controller 识别“期望不存在”，并在 `caddy_site_state` 标记 `desired_present=0`。
3. 删除分片文件（先备份）。
4. validate + reload。
5. 失败则恢复备份文件，`caddy_site_state.last_error` 记录失败原因。

---

## 9. Reconcile 机制（重启恢复核心）

## 9.1 启动 reconcile

server 启动后必须执行：

1. 从 `tenants + tenant_domains` 读取可发布集合。
2. 同步到 `caddy_site_state` 后重建 `sites-enabled`（仅业务表期望集合）。
3. validate + reload。

## 9.2 周期 reconcile

每 30s：

1. 比较 DB 期望集合与磁盘分片集合。
2. 自动修复“漏文件/脏文件/漂移文件”。
3. 可选健康检查：调用 Caddy admin API 确认 `srv0` 存在。

## 9.3 Caddy/server 重启场景

1. Caddy 重启：读取磁盘分片，立即恢复。
2. server 重启：启动 reconcile 自动收敛。
3. 两者先后重启：仍可由周期 reconcile 收敛。

---

## 10. TLS 准入（ask）

## 10.1 on-demand 全局配置

在主 Caddyfile 中配置：

```caddyfile
{
    on_demand_tls {
        ask http://127.0.0.1:8080/api/v1/internal/caddy/on-demand-check
    }
}
```

## 10.2 ask 放行规则（仅 custom_domain）

允许条件（全部满足）：

1. 域名在 `tenant_domains` 中存在
2. `domain_source = custom_domain`（由查询路径保证）
3. `tenant_domains.ssl_status = 'active'`
4. `tenant_domains.verified_at IS NOT NULL`
5. 关联 tenant 未删除且 `tenants.status='active'`
6. `caddy_site_state` 存在且 `root_path` 已就绪（可选，非阻断）

其余一律拒绝。

## 10.3 性能要求

ask 仅本地 DB 查询，不做：

1. DNS 实时探测
2. 外部 HTTP/RPC
3. 文件系统深度扫描

---

## 11. 主配置样例（Caddyfile）

```caddyfile
{
    admin 127.0.0.1:2019
    auto_https disable_redirects
    email ops@example.com
    on_demand_tls {
        ask http://127.0.0.1:8080/api/v1/internal/caddy/on-demand-check
    }
}

http://app.example.com, https://app.example.com {
    reverse_proxy 127.0.0.1:3000
}

http://example.com, https://example.com,
http://www.example.com, https://www.example.com {
    root * /home/fans/public/@platform
    try_files {path} {path}/ {path}/index.html {path}.html =404
    file_server
}

@api path /api/*
http://example.com, https://example.com,
http://www.example.com, https://www.example.com {
    handle @api {
        reverse_proxy 127.0.0.1:8080
    }
}

import /etc/caddy/sites-enabled/*.caddy

http:// {
    respond "你所访问的域名尚未开通" 404
}
```

---

## 12. systemd 启动参数（V1）

## 12.1 caddy.service（示例）

```ini
[Unit]
Description=Caddy
After=network-online.target
Wants=network-online.target

[Service]
Type=notify
User=caddy
Group=caddy
ExecStart=/usr/bin/caddy run --environ --config /etc/caddy/Caddyfile --adapter caddyfile
ExecReload=/usr/bin/caddy reload --config /etc/caddy/Caddyfile --adapter caddyfile
TimeoutStopSec=5s
LimitNOFILE=1048576
Restart=on-failure
RestartSec=2s

[Install]
WantedBy=multi-user.target
```

说明：

1. 不使用 `--resume` 作为主机制。
2. 配置来源固定为落盘主配置 + 分片目录。

## 12.2 cms-server.service（示例）

```ini
[Unit]
Description=CMS Server
After=network-online.target mysql.service rabbitmq-server.service caddy.service
Wants=network-online.target

[Service]
User=fans
Group=fans
WorkingDirectory=/home/fans/cms
Environment=CMS_CONFIG=/home/fans/config/config.yaml
ExecStart=/home/fans/bin/cms-server
Restart=always
RestartSec=2s

[Install]
WantedBy=multi-user.target
```

---

## 13. 回归测试脚本（V1 草案）

新增脚本：`scripts/tests/caddy_control_plane_v1_e2e.sh`

```bash
#!/usr/bin/env bash
set -euo pipefail

BASE_API="${BASE_API:-http://127.0.0.1:8080/api/v1}"
CADDY_ADMIN="${CADDY_ADMIN:-http://127.0.0.1:2019}"
DOMAIN="${1:-demo.example.com}"

echo "[1] create/update domain object"
# TODO: 调用 creator/admin API 创建 tenant_domains 或更新 tenants.platform_subdomain

echo "[2] wait reconcile and check shard file exists"
test -f "/etc/caddy/sites-enabled/${DOMAIN}.caddy"

echo "[3] validate caddy runtime has srv0"
curl -fsS "${CADDY_ADMIN}/config/apps/http/servers/srv0" >/dev/null

echo "[4] restart caddy and verify auto recovery"
sudo systemctl restart caddy
sleep 3
curl -fsS "${CADDY_ADMIN}/config/apps/http/servers/srv0" >/dev/null

echo "[5] delete domain and ensure shard removed"
# TODO: 调用 API 删除
# test ! -f "/etc/caddy/sites-enabled/${DOMAIN}.caddy"

echo "PASS"
```

最小验收用例：

1. 单域名 create 不影响其他域名访问。
2. 单域名 update 失败回滚，旧配置仍生效。
3. 单域名 delete 成功移除分片并 reload。
4. Caddy 重启后站点仍可访问（分片持久化）。
5. server 重启后 reconcile 不产生漂移。

---

## 14. 上线步骤（建议）

1. 部署 DB migration（新增 `caddy_site_state` / `caddy_apply_log`）。
2. 上线 controller（写分片 + validate/reload + reconcile）。
3. 切换 Caddy 主配置为 `import sites-enabled/*.caddy` 模式。
4. controller 启动后自动从业务表投影到 `caddy_site_state`（无需人工双写）。
5. 启动灰度租户验证后全量切换。

---

## 15. 验收标准（必须全部满足）

1. 任意单域名 CRUD 失败时，不影响其他域名站点可用性。
2. Caddy 重启后 10 秒内恢复站点服务（依赖分片持久化）。
3. server 重启后自动 reconcile，不需要人工重推。
4. custom_domain 仅在 `active + verified` 时 ask 放行。
5. 平台固定入口在 DB 异常时仍可访问。
