# 平台虚拟货币「灵」与钱包体系设计文档

> 状态：草稿，待审批
> 版本：v0.1
> 日期：2026-04-17

---

## 一、虚拟货币命名

**「灵」（Líng）**

> 取自"灵感"之灵，亦借古汉语"灵符"之意——古代持符者可凭符节换取物资，是最早的有价凭证之一。
> "灵"同时贯通创作（灵感、灵气）与价值流通（灵验、通灵），区别于世俗的钻石金币，更有文人气质。

| 属性 | 值 |
|---|---|
| 单位全称 | 灵（Líng） |
| 界面符号 | `✦`（或直接显示汉字「灵」） |
| 存储精度 | 整数（BIGINT），1 灵 = 1 单位，无小数，避免浮点精度问题 |
| 默认汇率 | 1 CNY = 1 灵（admin 可配置） |

---
决策：
## 二、整体资金流向

```
访客充值（法币）
    │  走平台收款网关（Stripe / PayPal / x402）
    │  → recharge_orders → paid
    ▼
访客钱包（灵余额）
    │  扣除灵（visitor_subscription / content_purchase）
    ▼
平台撮合账本
    ├── 平台手续费（platform.ling.creator_fee_rate）──► 平台收入统计
    └── 创作者应得（net）────────────────────────────► creator_earnings
                                                              │
                                                              ▼
                                                    创作者申请提现
                                                              │  灵 → 法币换算
                                                              │  再扣税务/提现手续费
                                                              ▼
                                                    管理员审批 → 出款
                                                    （创作者绑定的收款通道）
```

### 关键原则

1. **访客充值** 走平台统一收款网关（admin 后台配置，见支付设置文档）
2. **访客消费** 仅扣除钱包中的灵，**不直接打款给创作者**
3. **创作者绑定的收款渠道** 仅用于**提现出款**，不参与访客支付流程
4. **创作者平台套餐订阅**（创作者购买平台服务）依旧走法币直付，不经过灵体系
5. **兼容开关** `platform.ling.visitor_pay_with_ling` 为 `false` 时，访客订阅/单篇购买回退到创作者自配支付网关的旧逻辑，适用于过渡期

---

## 三、数据库设计

### 3.1 `user_wallets` — 用户钱包

```sql
CREATE TABLE user_wallets (
  id               BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
  user_id          BIGINT UNSIGNED  NOT NULL UNIQUE,
  balance          BIGINT UNSIGNED  NOT NULL DEFAULT 0,    -- 当前可用灵余额
  frozen_balance   BIGINT UNSIGNED  NOT NULL DEFAULT 0,    -- 冻结中（提现审批期间）
  total_recharged  BIGINT UNSIGNED  NOT NULL DEFAULT 0,    -- 历史累计充值灵
  total_spent      BIGINT UNSIGNED  NOT NULL DEFAULT 0,    -- 历史累计消费灵
  created_at       DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at       DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
                                    ON UPDATE CURRENT_TIMESTAMP(3),
  CONSTRAINT fk_wallet_user FOREIGN KEY (user_id) REFERENCES users(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

### 3.2 `wallet_transactions` — 钱包流水

每一笔余额变动都写一条不可变的流水记录，`balance_after` 字段可用于快速对账。

```sql
CREATE TABLE wallet_transactions (
  id            BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
  user_id       BIGINT UNSIGNED  NOT NULL,
  type          VARCHAR(32)      NOT NULL,
  -- recharge      充值入账
  -- spend         消费扣除（订阅/单篇购买）
  -- refund        退款返还
  -- reward        平台赠送/活动奖励
  -- freeze        冻结（提现申请中）
  -- unfreeze      解冻（提现拒绝/撤销）
  -- withdraw      提现出账（提现成功后）
  amount        BIGINT           NOT NULL,          -- 正数=入账，负数=出账（SIGNED）
  balance_after BIGINT UNSIGNED  NOT NULL,          -- 变动后余额快照（用于对账审计）
  ref_type      VARCHAR(32)      NULL,
  -- recharge_order | visitor_subscription | content_purchase | withdrawal_request
  ref_id        BIGINT UNSIGNED  NULL,              -- 关联记录 ID
  remark        VARCHAR(256)     NULL,
  created_at    DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  INDEX idx_wt_user (user_id, created_at),
  INDEX idx_wt_ref  (ref_type, ref_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

### 3.3 `recharge_orders` — 充值订单

```sql
CREATE TABLE recharge_orders (
  id              BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
  order_no        VARCHAR(64)      NOT NULL UNIQUE,
  user_id         BIGINT UNSIGNED  NOT NULL,
  fiat_amount     DECIMAL(10,2)    NOT NULL,         -- 实付法币金额
  fiat_currency   VARCHAR(8)       NOT NULL DEFAULT 'CNY',
  ling_amount     BIGINT UNSIGNED  NOT NULL,          -- 应到账灵数量（按汇率换算）
  exchange_rate   DECIMAL(10,4)    NOT NULL DEFAULT 1.0000, -- 下单时锁定汇率快照
  payment_channel VARCHAR(32)      NULL,             -- stripe | paypal | x402
  provider_ref    VARCHAR(128)     NULL,             -- 支付平台流水号
  status          VARCHAR(20)      NOT NULL DEFAULT 'pending',
  -- pending | paid | failed | refunded
  paid_at         DATETIME(3)      NULL,
  created_at      DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at      DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
                                   ON UPDATE CURRENT_TIMESTAMP(3),
  INDEX idx_ro_user (user_id, status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

### 3.4 `creator_earnings` — 创作者收益账本

每位创作者一条汇总记录，记录当前可提现余额和历史累计数据。

```sql
CREATE TABLE creator_earnings (
  id                    BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
  tenant_id             BIGINT UNSIGNED  NOT NULL UNIQUE,
  creator_id            BIGINT UNSIGNED  NOT NULL,
  available_ling        BIGINT UNSIGNED  NOT NULL DEFAULT 0,  -- 当前可提现灵
  frozen_ling           BIGINT UNSIGNED  NOT NULL DEFAULT 0,  -- 提现申请冻结中
  total_earned_ling     BIGINT UNSIGNED  NOT NULL DEFAULT 0,  -- 历史累计获得灵（含手续费）
  total_platform_fee    BIGINT UNSIGNED  NOT NULL DEFAULT 0,  -- 平台已扣手续费（灵）
  total_withdrawn_ling  BIGINT UNSIGNED  NOT NULL DEFAULT 0,  -- 已提现灵
  created_at            DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at            DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
                                         ON UPDATE CURRENT_TIMESTAMP(3),
  CONSTRAINT fk_ce_tenant FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

### 3.5 `creator_earning_records` — 创作者收益明细

```sql
CREATE TABLE creator_earning_records (
  id            BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
  tenant_id     BIGINT UNSIGNED  NOT NULL,
  creator_id    BIGINT UNSIGNED  NOT NULL,
  type          VARCHAR(32)      NOT NULL,
  -- visitor_subscription | content_purchase | refund
  gross_ling    BIGINT UNSIGNED  NOT NULL,   -- 访客支付的灵（扣费前总额）
  fee_ling      BIGINT UNSIGNED  NOT NULL,   -- 平台扣除手续费（灵）
  fee_rate      DECIMAL(5,4)     NOT NULL,   -- 当时手续费率快照
  net_ling      BIGINT UNSIGNED  NOT NULL,   -- 创作者实得灵
  payer_user_id BIGINT UNSIGNED  NULL,       -- 付款方访客 user_id
  ref_type      VARCHAR(32)      NULL,       -- visitor_subscription | content_purchase
  ref_id        BIGINT UNSIGNED  NULL,       -- 关联订阅/购买记录 ID
  created_at    DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  INDEX idx_cer_tenant (tenant_id, created_at),
  INDEX idx_cer_payer  (payer_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

### 3.6 `withdrawal_requests` — 创作者提现申请

```sql
CREATE TABLE withdrawal_requests (
  id                 BIGINT UNSIGNED  AUTO_INCREMENT PRIMARY KEY,
  creator_id         BIGINT UNSIGNED  NOT NULL,
  tenant_id          BIGINT UNSIGNED  NOT NULL,
  ling_amount        BIGINT UNSIGNED  NOT NULL,       -- 申请提现灵数量
  exchange_rate      DECIMAL(10,4)    NOT NULL,       -- 申请时锁定汇率（灵→法币）
  fiat_amount_gross  DECIMAL(10,2)    NOT NULL,       -- 换算后法币毛额
  withdrawal_fee_rate DECIMAL(5,4)   NOT NULL,        -- 提现手续费/税费率快照
  withdrawal_fee_fiat DECIMAL(10,2)  NOT NULL,        -- 提现费用（法币）
  fiat_amount_net    DECIMAL(10,2)    NOT NULL,       -- 实际出款法币净额
  fiat_currency      VARCHAR(8)       NOT NULL DEFAULT 'CNY',
  payment_channel    VARCHAR(32)      NULL,            -- 使用创作者绑定的哪个出款通道
  payment_account    VARCHAR(256)     NULL,            -- 出款账户快照（防止事后变更影响审计）
  status             VARCHAR(20)      NOT NULL DEFAULT 'pending',
  -- pending | approved | rejected | processing | completed
  admin_note         VARCHAR(512)     NULL,
  processed_at       DATETIME(3)      NULL,
  created_at         DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at         DATETIME(3)      NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
                                      ON UPDATE CURRENT_TIMESTAMP(3),
  INDEX idx_wr_creator (creator_id, status),
  INDEX idx_wr_tenant  (tenant_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

---

## 四、Admin 可配置项

在 `site_configs` 表中新增以下配置项，均可通过 admin 后台 `/admin/configs` 修改：

| config_key | 默认值 | value_type | 说明 |
|---|---|---|---|
| `platform.ling.name` | `灵` | string | 货币显示名称 |
| `platform.ling.symbol` | `✦` | string | 界面符号 |
| `platform.ling.exchange_rate` | `1.0000` | string | 1 CNY = N 灵（支持小数） |
| `platform.ling.min_recharge` | `10` | int | 单次最低充值（灵） |
| `platform.ling.max_recharge` | `50000` | int | 单次最高充值（灵） |
| `platform.ling.creator_fee_rate` | `0.1000` | string | 平台对创作者收入的手续费率（10%） |
| `platform.ling.withdrawal_fee_rate` | `0.0100` | string | 提现税务/手续费率（1%） |
| `platform.ling.min_withdrawal` | `100` | int | 最低提现金额（灵） |
| `platform.ling.withdrawal_require_approval` | `true` | bool | 提现是否需要管理员人工审批 |
| `platform.ling.visitor_pay_with_ling` | `true` | bool | 访客付费是否走灵体系（false 时回退到创作者直连网关） |

> **待定：** 是否按创作者套餐等级差异化 `creator_fee_rate`？
> 例如：免费创作者 15%，标准套餐 10%，专业套餐 5%。
> 若需要，可在 `creator_plans` 表新增 `earning_fee_rate` 字段覆盖全局配置。

---

## 五、API 端点规划

### 用户钱包（所有已登录用户）

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/wallet/me` | 查询余额、冻结余额、历史统计 |
| GET | `/wallet/me/transactions` | 分页流水记录（支持 type 过滤） |
| POST | `/wallet/recharge` | 发起充值，返回 `checkout_url` |
| GET | `/wallet/recharge/:order_no` | 查询充值订单状态（轮询用） |

### 创作者收益与提现

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/creator/earnings` | 收益汇总（可用/冻结/累计/已提现） |
| GET | `/creator/earnings/records` | 收益明细分页（支持 type/时间过滤） |
| POST | `/creator/withdraw` | 申请提现（传入灵数量） |
| GET | `/creator/withdrawals` | 提现申请记录 |

### Admin 管理

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/admin/wallets` | 用户钱包列表（支持搜索） |
| GET | `/admin/wallets/:user_id` | 指定用户钱包详情 + 流水 |
| GET | `/admin/recharge-orders` | 充值订单列表 |
| GET | `/admin/creator-earnings` | 所有创作者收益汇总 |
| GET | `/admin/withdrawals` | 提现申请列表（支持 status 过滤） |
| PUT | `/admin/withdrawals/:id/approve` | 审批通过（触发出款） |
| PUT | `/admin/withdrawals/:id/reject` | 拒绝提现（解冻灵，退回可用余额） |
| GET | `/admin/ling-config` | 查看当前灵配置（汇率/费率等） |
| PUT | `/admin/ling-config` | 批量更新灵配置 |

---

## 六、核心流程说明

### 6.1 访客订阅 / 单篇购买（走灵）

```
1. 前端拉取 GET /wallet/me → 展示余额
2. 用户点击订阅/购买
3. POST /site/:slug/subscribe 或 /site/:slug/content/:id/purchase
4. 后端事务（单个 DB 事务，失败全部回滚）：
   a. SELECT FOR UPDATE 锁定 user_wallets 行
   b. 检查 balance >= price，不足则返回 402 + { need_recharge: true }
   c. 扣减 user_wallets.balance，增加 total_spent
   d. 写 wallet_transactions（type=spend）
   e. 计算平台手续费（gross × creator_fee_rate）
   f. 写 creator_earning_records
   g. 增加 creator_earnings.available_ling（净额）和 total_platform_fee
   h. 创建 visitor_subscription 或 content_purchase 记录
5. 余额不足时：前端弹出充值引导弹窗
```

### 6.2 访客充值

```
1. 用户选择充值金额（灵数量）和支付方式
2. POST /wallet/recharge { ling_amount: 100, payment_channel: 'stripe' }
3. 后端：
   a. 读取 platform.ling.exchange_rate 锁定当前汇率
   b. 换算法币金额：fiat = ling_amount / exchange_rate
   c. 创建 recharge_orders（status=pending）
   d. 调用平台网关 CreateCheckoutSession（Stripe/PayPal/x402）
   e. 返回 { order_no, checkout_url } 给前端
4. 用户完成支付
5. 支付成功 webhook（POST /webhooks/payment?provider=stripe）：
   a. 匹配 recharge_orders 记录（通过 order_no from metadata）
   b. 事务：更新 status=paid，写入 paid_at
   c. 增加 user_wallets.balance 和 total_recharged
   d. 写 wallet_transactions（type=recharge）
6. 前端可轮询 GET /wallet/recharge/:order_no 确认到账
```

### 6.3 创作者申请提现

```
1. GET /creator/earnings → 查看可提现灵余额
2. POST /creator/withdraw { ling_amount: 500 }
3. 后端：
   a. 校验 ling_amount >= platform.ling.min_withdrawal
   b. 校验 creator_earnings.available_ling >= ling_amount
   c. 读取汇率和提现费率快照
   d. 计算：
      fiat_gross = ling_amount × (1 / exchange_rate)
      fee_fiat   = fiat_gross × withdrawal_fee_rate
      fiat_net   = fiat_gross - fee_fiat
   e. 锁定创作者收款账户信息快照（payment_account）
   f. 事务：available_ling 减，frozen_ling 加，创建 withdrawal_requests（pending）
4a. 若 withdrawal_require_approval = true：
    → 等待 admin 审批
    → PUT /admin/withdrawals/:id/approve
    → 调用创作者绑定的收款网关出款 API
    → 成功：frozen_ling 减，total_withdrawn 加，status=completed
    → 失败：status=rejected，admin_note 填写原因，解冻灵
4b. 若 withdrawal_require_approval = false（自动）：
    → 直接触发出款
    → 同上成功/失败处理
```

---

## 七、余额不足时的 UX 设计

> **待定：** 以下两种方案，请确认选用哪种。

**方案 A：弹窗内嵌充值**
- 点击订阅/购买 → 若余额不足，页面弹出充值弹窗
- 弹窗内直接选择金额和支付方式，完成支付后自动继续订阅流程

**方案 B：跳转充值页**
- 余额不足时返回提示 + 跳转到 `/wallet/recharge`
- 用户充值完成后手动返回重新操作
- 实现更简单，但体验稍差

---

## 八、x402 链上充值特殊说明

x402 协议走区块链即时支付，链上金额到账后需要特殊处理：

- 充值流程与 Stripe/PayPal 相同，使用同一套 `recharge_orders` 表
- Webhook 入口：`POST /webhooks/x402`（已有），验证链上交易哈希
- 关键差异：x402 金额单位为链上代币（如 USDC），需在后端换算：
  `ling_amount = on_chain_amount_usd × exchange_rate`
- 建议 x402 充值仅接受稳定币（USDC/USDT），汇率参照 USD 换算

---

## 九、支付通道变更影响评估

### 9.1 关键原则（不可破坏的约束）

1. **访客充值** → 走平台收款网关（admin 后台配置，存 `site_configs`）
2. **访客消费** → 仅扣钱包里的灵，不直接打款给创作者
3. **创作者收款渠道** → 仅用于提现出款，不参与访客支付流程
4. **创作者平台套餐订阅** → 始终走法币直付，完全隔离于灵体系

### 9.2 受影响的现有代码路径

#### ① 访客订阅 `POST /site/:slug/subscribe`
- **文件**：`internal/tenant/handler_plans.go` → `VisitorSubscribe`
- **现在**：走创作者自配网关 → 创建 order → 返回 checkout_url
- **变更后**：改为扣灵（走钱包）；仅当 `platform.ling.visitor_pay_with_ling = false` 时走原逻辑
- **兼容策略**：在方法入口读取配置开关，走不同分支，原逻辑代码保留不删除

#### ② 单篇购买 `POST /site/:slug/content/:id/purchase`
- **文件**：`internal/purchase/handler.go` → `Purchase`
- **现在**：创建 `pending_payment` 记录，`checkout_url` 为空（Phase 2 骨架，尚未接入网关）
- **变更后**：直接扣灵，流程更短；无需 checkout 跳转
- **兼容策略**：同上，读取开关分支，旧骨架代码保留

#### ③ 充值 Webhook `POST /webhooks/payment`
- **文件**：`internal/subscription/service.go` → `processPayment`
- **现在**：支持 `source = visitor_plan | creator_plan | platform` 三种分支，分别激活对应订阅
- **变更后**：新增 `source = recharge` 分支 → 给对应用户钱包入账
- **注意**：充值订单的 `source` 需在创建 `recharge_orders` 时写入 order `extra` 字段，确保 webhook 能正确路由

#### ④ 创作者平台套餐 `POST /orders`
- **文件**：`internal/subscription/handler.go` → `CreateOrder`
- **影响**：**无变更**，继续走法币 + platform gateway，此链路完全隔离

#### ⑤ x402 Webhook `POST /webhooks/x402`
- **文件**：`internal/subscription/handler.go` → `X402PaymentVerify`
- **现在**：验证链上交易 → 调用 `ProcessVerifiedPayment`
- **变更后**：若 order source 为 `recharge`，同样路由到钱包入账分支；否则走原激活订阅逻辑
- **注意**：x402 链上金额单位为稳定币（USDC/USDT），需在后端按 USD → CNY → 灵 换算

### 9.3 兼容性开关行为矩阵

| 场景 | `visitor_pay_with_ling = true` | `visitor_pay_with_ling = false` |
|---|---|---|
| 访客订阅，钱包余额充足 | 扣灵，立即激活订阅 | 跳转创作者网关 checkout |
| 访客订阅，余额不足 | 返回 402 + `need_recharge: true` | 跳转创作者网关 checkout |
| 单篇购买，余额充足 | 扣灵，立即解锁内容 | 跳转创作者网关 checkout |
| 单篇购买，余额不足 | 返回 402 + `need_recharge: true` | 跳转创作者网关 checkout |
| 创作者平台套餐订阅 | **不受影响**，始终走法币 | **不受影响**，始终走法币 |
| 访客充值（recharge） | 正常入账 | 正常入账（充值逻辑与此开关无关） |
| 创作者提现 | 正常提现 | 正常提现（与此开关无关） |

### 9.4 可回归测试验证点

以下为切换支付体系后必须通过的回归测试用例：

**钱包基础功能**
- [ ] 用户充值 → 余额正确增加，流水可查
- [ ] 充值 webhook 幂等性：同一 order_no 重复回调只入账一次
- [ ] 钱包流水 `balance_after` 与实时余额一致（对账）

**访客消费**
- [ ] 余额充足时订阅成功，灵正确扣减，流水可查
- [ ] 余额充足时单篇购买成功，灵正确扣减，access-check 返回 allowed
- [ ] 余额不足时返回 402，钱包余额不变
- [ ] 同一用户并发下单时余额扣减不出现超卖（需 SELECT FOR UPDATE）

**创作者收益**
- [ ] 访客订阅后 `creator_earning_records` 有对应明细
- [ ] 手续费计算正确（gross - fee = net，fee = gross × fee_rate）
- [ ] `creator_earnings.available_ling` 与明细求和一致

**提现流程**
- [ ] 提现冻结后 `available_ling` 减少，`frozen_ling` 增加
- [ ] 审批通过后出款，`frozen_ling` 归零，`total_withdrawn_ling` 增加
- [ ] 审批拒绝后 `frozen_ling` 归零，`available_ling` 恢复
- [ ] 重复提现申请（可用余额不足）被正确拒绝

**兼容性开关**
- [ ] `visitor_pay_with_ling = false` 时，订阅流程回退到原创作者网关逻辑
- [ ] 切换开关不影响历史已完成的订阅和购买记录
- [ ] 切换开关不影响创作者平台套餐订阅

**隔离验证**
- [ ] 创作者平台套餐订阅全程不涉及钱包和灵
- [ ] 创作者绑定的收款渠道在访客支付时不被调用（仅在 withdrawal approved 时调用）

### 9.5 待确认：创作者级别独立开关

> **待定：** `visitor_pay_with_ling` 目前为全局开关。是否需要支持每位创作者独立配置？
>
> 场景：平台整体已启用灵支付，但某位已有大量老用户的创作者希望保持原有直连网关方式，
> 过渡期内不想要求访客充值。
>
> 若需要，可在 `tenants.settings` JSON 中新增 `payment.disable_ling: true` 字段，
> 创作者可在创作者中心自行关闭（或仅 admin 可配置）。

决策：需要支持特定的创作者或特定创作者订阅计划的用户可以配置为直连其自有支付网关，仅允许admin配置；
---

## 十、待确认事项

请审阅以下问题并决策后方可开始编码：

1. **货币名称**：「灵」是否认可？若需调整请提供替换名称。
决策：可以使用ling或lith，利；
2. **创作者手续费分层**：目前设计为全局统一费率（admin 配置）。
   是否需要按创作者套餐等级给予差异化费率？
   （如：免费创作者 15%，标准套餐 10%，专业套餐 5%）
决策：按创作者计划即套餐等级给予差异化费率，也可以为特定创作者单独设置
3. **余额不足 UX**：选方案 A（弹窗内嵌）还是方案 B（跳转充值页）？
决策：跳转充值页，充值成功可返回原页面；
4. **提现审批**：默认人工审批。是否需要支持「小额自动、大额人工」规则？
   （如：提现 < 1000 灵自动打款，≥ 1000 灵人工审批）
决策：默认人工审批，后台admin可配置支持「小额自动、大额人工」规则。
5. **灵的兑换方向**：目前设计为单向（法币 → 灵，不支持灵 → 法币直接兑换给访客）。
   创作者提现是 灵 → 法币，但**访客账户的灵无法退回法币**，是否认可？
决策：按目前设计为单向（法币 → 灵，不支持灵 → 法币直接兑换给访客），创作者提现是 灵 → 法币，但**访客账户的灵无法退回法币**，特定情况下人工处理退回法币。

6. **充值有效期**：灵是否有有效期（如 1 年不消费自动过期）？建议无有效期，更友好。
决策：无有效期设定。
7. **创作者独立开关**：是否允许单个创作者在过渡期内关闭灵支付（回退旧逻辑）？
   参见第九章 9.5 节分析。
决策：需要支持特定的创作者或特定创作者订阅计划的用户可以配置为直连其自有支付网关，仅允许admin配置；
8. **实施顺序**：是否按文档中的 P1→P6 阶段分批实施？还是一次性全量交付？
分批实施，但是实施过程不打断不变更不增加其他内容，保持专注；