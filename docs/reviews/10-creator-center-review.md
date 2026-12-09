# 10 — Creator Center Deep Review (content flow · monetization · payment channels · IA/UX)

**Date:** 2026-06-08 · **Method:** 4 read-only agents over the current code (post this session's RBAC / money-cents / J-fixes). · **Scope:** (1) article/page create→edit→publish→build pipeline, (2) monetization end-to-end, (3) payment-channel integration status, (4) creator-center functionality/structure/navigation.

---

## ✅ Resolution status (2026-06-08, fix pass)

| ID | Fix | Files |
|----|-----|-------|
| **M-1 + P-1** | **Gateway chosen by permission** (`registry.ResolveSalesGateway`): a creator's own gateway is used when their plan grants `custom_payment` AND they've configured one (`scope=creator` → paid directly, **no** Ling earnings credit), else the platform gateway (`scope=platform` → earnings credited). The chosen `gateway_scope` is recorded on the order; `creditFiatOrderEarnings` skips creator-scope (no double-pay); a new **per-tenant webhook** `POST /webhooks/payment/tenant/:tenant_id` verifies creator-gateway callbacks with the creator's secret (P-1), and the URL is surfaced in the creator's payment-settings page. | `payment/registry.go`, `tenant/handler_plans.go`, `purchase/handler.go`, `subscription/{handler,service}.go`, `creator/settings/payment/page.tsx` |
| **P-2** | PayPal mapped by **event type**: only `PAYMENT.CAPTURE.COMPLETED` = paid; `CHECKOUT.ORDER.APPROVED` triggers a capture and is informational (no access granted); webhook handler acks empty-status events. | `payment/paypal.go`, `subscription/handler.go` |
| **M-2** | Setting `single_price>0` flips content visibility to purchase-gated (`purchased` → `paid_once` paywall); clearing reverts to public. Takes effect on next publish/build. | `purchase/handler.go` |
| **Build errors** | Swallowed `PublishBuild` errors now logged (`publishWorkspaceBuild` + 2 direct sites) so a failed enqueue is observable. | `creator/handler.go` |
| **IA** | Dashboard `/creator` added to sidebar (概览); templates page title localized (模板编辑). | `creator/layout.tsx`, `creator/templates/page.tsx` |

**Verified:** `go build` + touched-package tests pass; frontend `tsc --noEmit` clean. **Deferred (documented in fix order):** x402 web3 UI + on-chain verification, scheduler for scheduled-publish, admin moderation queue, server-side preview wiring, immediate rebuild on pricing change, orphaned-API cleanup, nav-label canonicalization. (Per-tenant webhook URLs were implemented, re-enabling creator gateways.)

---

## 🔴 Executive summary — money issues first (✅ ALL RESOLVED — see Resolution status above)

> Historical problem statement. M-1, P-1, M-2, P-2 are all **fixed** in the current code.

| ID | Severity | Issue |
|----|----------|-------|
| **M-1** | **Critical 💸** | **Fiat visitor sales double-pay the creator.** Visitor-plan & content-purchase fiat orders check out through the **creator's own** Stripe/PayPal (`GetCreatorGateway`) — the money goes straight to the creator — but the webhook *also* credits withdrawable Ling earnings (`CreditOrderEarnings`). The creator is paid twice; the platform pays out funds it never held. **This is an interaction introduced by the J1 fix** (which assumed the platform always holds the funds). `internal/subscription/service.go:681,786`; orders at `handler_plans.go:929`, `purchase/handler.go:347`. |
| **P-1** | **Critical** | **Payment webhooks ignore per-creator gateways.** `PaymentWebhook` always verifies via `GetPlatformGateway(provider)` with no order/tenant lookup, but creator sales were checked out on the creator's gateway. So a creator-owned Stripe/PayPal webhook is verified with the *platform's* secret → signature fails → **payment never activates** (or is validated with the wrong key). Only the x402 path branches correctly. `internal/subscription/handler.go:350`. |
| **M-2** | **High 💸** | **Per-content `single_price` is not wired to the paywall.** Access mode (`paid_once`, etc.) is derived only from `visibility` + in-body block tags; the build/access pipeline never reads `single_price`. A creator who sets a price but leaves visibility public sells nothing — content is served in full to everyone. `internal/build/content_contract_scan.go` vs `internal/purchase/handler.go`. |
| **P-2** | **High 💸** | **PayPal grants access on `APPROVED` without capturing funds.** `paypal.go:221-228` maps both `COMPLETED` and `APPROVED` to "paid"; orders use intent CAPTURE but capture is never called → buyer approves, funds never taken, access granted. |

**Bottom line:** the monetization loop is *structurally* complete and access-gating is correctly fail-safe, but the **funds-vs-earnings accounting and the per-creator webhook routing are not yet consistent** — these are real money-loss paths and should be fixed before any fiat channel goes live.

---

## 1. Content create → edit → publish → build pipeline

**Assessment:** Happy path works end-to-end for posts and pages (quick-create → markdown/visual edit → publish → full SSG render → atomic swap); workspace-overlay + revision scoping + tenant isolation are coherent. Weaknesses are unfinished features that silently no-op and pervasive error-swallowing on build triggers.

- **[High] Build-trigger errors swallowed everywhere.** `PublishBuild` returns `(id, error)` but nearly all creator call sites discard it (`creator/handler.go:516,905,972,1019`, `publishWorkspaceBuild:1040-1051`). A publish returns HTTP 200 while the rebuild silently fails to enqueue (MQ down / prefetch `mq_failed`) → creator sees "已发布" but the live site is stale. *Fix: log/surface the enqueue error (frontend already polls `build-jobs/latest`).*
- **[High] Scheduled publishing modeled but never executed.** `scheduled` state + `scheduled_at`/`expired_at` are persisted, but **no scheduler/cron** promotes `scheduled→published` or expires content; creators can't even reach the state. Dead feature. *Fix: implement a periodic promoter+expirer, or remove the plumbing.*
- **[High] ✅ FIXED (engine consistency) — draft preview now uses goldmark.** New `pkg/mdrender` holds the single canonical goldmark config (GFM+Footnote+AutoHeadingID+Unsafe), reused by both `ssg.go` and a new `POST /creator/preview-markdown` endpoint; `ContentPreviewCanvas` calls it debounced, so the body preview matches the Go-SSG output character-for-character. Hugo shortcodes/render-hooks/theme templates+CSS intentionally pass through as source (not executed). Sends the live buffer → also fixes the unsaved-markdown gap. Tests in `pkg/mdrender`. *(Remaining: true WYSIWYG full-Hugo preview can still be wired via the existing `PreviewMyContent`→`_preview/revisions/:id`.)*
- **[Medium] No moderation queue.** `review` state has no purpose-built admin queue/notification — approval is an undiscoverable generic `PUT /admin/contents/:id/status`. Submitted content is easy to strand.
- **[Medium] Auto-save can clobber visual-editor edits.** The 30s markdown auto-save (keyed on a possibly-stale closure) and the separate visual-editor block endpoint aren't serialized → intermittent loss of block edits. `edit/page.tsx:267-286` vs `458-493`.
- **[Medium] ✅ FIXED — Published-slug auto-mutation breaks live URLs.** `Update`'s untitled→title auto-upgrade now carries a `content.PublishedAt == nil` guard, so a published item's slug is never silently changed by setting a title (drafts still auto-upgrade; published slug changes require an explicit `req.Slug`). `content/service.go`; tests `content/slug_guard_test.go`. *(Explicit slug changes on published content still lack alias/redirect — separate, lower-priority.)*
- **[Low] "Incremental build" is a misnomer** (every trigger is a full render; `WithContentIDs` is just a dedup key) — correct but wasteful; **[Low]** `custom`/`creator_content` types have no defined section (behave like pages).

## 2. Monetization end-to-end

**Assessment:** The Ling path (recharge → wallet → `SpendForCreator` → earnings → withdrawal) is coherent, atomic, and idempotent at app + DB level; the cents migration and webhook amount-verification are clean; the new `CreditOrderEarnings` is itself well-built (idempotent by `(fiat_order, order_id)`, correct fee split). Two structural inconsistencies undermine it: **M-1 (double-pay)** and **M-2 (price not gated)** above.

- **[Medium] Recharge credit not atomic with order flip.** `MarkPaid` runs in a tx but `wallet.Credit` opens its *own* tx (the "same session" comment is wrong); idempotency makes it safe in practice, but a crash between commits leaves wallet credited / order pending (self-heals on retry). *Fix: a `CreditTx(tx,...)` variant.* `recharge.go:183-195`.
- **[Low] Visitor "already subscribed" check ignores `pending_payment`** → dangling pending subs; a fast double-submit could double-debit Ling (two RefIDs). `handler_plans.go:809-816`.
- **[Low] Sub-1-Ling prices floor to 1 Ling** (cosmetic pricing drift).
- **[Info ✅] Access enforcement is fail-safe and consistent** — anonymous/error/timeout → blur; creator/admin bypass explicit; `paid_once`/subscription/tier all require satisfied constraints; both Ling and fiat converge on the same `content_purchases`/`visitor_subscriptions` rows. `router/access.go`, `cmd/server/main.go:562-691`.

## 3. Payment-channel integration status

| Channel | Status | Gating issues |
|---|---|---|
| **Stripe** | **Ready** (platform) / Partial (per-creator) | Per-creator webhooks broken by platform-only routing (P-1). Otherwise complete: real Checkout Sessions, SDK signature verification, correct amount/currency. |
| **PayPal** | **Partial** | Treats `APPROVED` as paid without capture (P-2); per-creator webhook routing broken (P-1); legacy `VerifyWebhook` is a dead stub (P-6). |
| **x402** | **Stub** | **No frontend wallet flow exists** — `RedirectURL:""`, channel can't complete a payment in the UI (P-3); no on-chain verification fallback, hard facilitator dependency, client-supplied tx_hash trusted (P-4). |

- **P-1 (Critical)** webhook routing — see top table. *Fix: in `PaymentWebhook`, look up the order and use `GetCreatorGateway(order.TenantID, provider)` when tenant-scoped (mirror `X402PaymentVerify`).*
- **P-2 (High)** PayPal capture — *only treat `PAYMENT.CAPTURE.COMPLETED` as paid; call capture on approval.*
- **P-3 (Critical for x402)** no web3 UI (no `ethers`/`wagmi`/`window.ethereum` anywhere; checkout consumers only handle `checkout_url`). *Mark x402 unavailable or build the wallet flow.*
- **P-4 (High)** x402 verification depends entirely on an external facilitator; the `eth_getTransactionReceipt` fallback is a TODO; recipient/chain/amount not independently asserted.
- **P-5 (Medium)** no real refund support (only a `paid→refunded` status flip; no gateway Refund call).
- **P-7 (Low/Med)** replay/idempotency relies solely on `order.Status`; no processed-event-ID dedup table.
- **P-8 (Info)** enablement: platform gateways via `site_configs` (admin UI), per-creator via tenant `settings` gated by `action.payment.custom_config` + plan `custom_payment`; secrets masked on read. Reasonable.

## 4. Creator-center functionality / structure / navigation

**Assessment:** Unusually coherent IA. One layout (`creator/layout.tsx`) wraps every page with a single permission-gated sidebar organized around closed-loop jobs — 发布 / 变现 / 成长 / 外观 / 设置 — mirrored by the dashboard. Core flows are genuinely guided (write→publish→visit loop; earnings cold-start → plans). Empty/loading states are near-universal; no dead nav links. Weaknesses are detail-level, not structural.

- **[High] Dashboard `/creator` has no sidebar link** — only reachable via the brand logo; no "概览/home" affordance. *Add it as the first `NAV_ITEMS` entry.*
- **[High] Site-level visual workspace has no entry point** — `creatorGetWorkspaceVisualEditorProfile`/`creatorPublishWorkspaceRevision` have zero UI callers. Whole capability orphaned. *Add `/creator/workspace` or remove the API.*
- **[Medium] Orphaned APIs:** data-file editing (`creatorGetDataTree`/`ReadDataFile`/`WriteDataFile`) and `creatorPreviewContent` are unused (ties to §1 preview gap). *Wire or drop.*
- **[Medium] Nav label ≠ page title** in several places (数据中心/成长中心/数据中心 for one page; 套餐升级 vs 套餐管理; 订阅方案 vs 访客订阅计划) — erodes wayfinding. *One canonical name per destination.*
- **[Medium] `/creator/templates` is the only English-titled page** ("Template Editor") and drops non-technical creators into a raw Hugo-template file editor with no caution. *Localize + add an "advanced" guard/intro.*
- **[Medium] Withdrawal payout details are re-typed each time** and conflated with `settings/payment` (inbound gateways). *Add a saved payout method; disambiguate "收款网关(订阅)" vs payout.*
- **[Low]** inconsistent container/padding conventions; no breadcrumbs on deep settings; "设置" split across 3 nav sections (intentional, job-oriented); `settings/design`+`settings/integrations` are client-side redirect flashes.

---

## Recommended fix order
1. **M-1** (double-pay) + **P-1** (webhook routing) — the two money-losing defects; fix together since both concern the creator-gateway vs platform-gateway distinction. Rule: **credit Ling earnings only for sales whose funds the platform holds** (Ling path + platform-gateway fiat); creator-gateway fiat sales must NOT credit earnings, and their webhooks must verify against the creator's gateway.
2. **P-2** (PayPal capture) and **M-2** (wire `single_price` → `paid_once` gating) — revenue-correctness.
3. **Build-trigger error surfacing** (§1) — stale-site-without-warning is a silent data-integrity issue.
4. **P-3/P-4** — decide x402 in/out; if in, build the wallet flow + on-chain verification, else mark unavailable.
5. IA polish (dashboard nav link, orphaned APIs, label/title canonicalization, preview wiring) + scheduler/moderation-queue decisions.

### Strengths confirmed
Fail-safe blur/full access gating; idempotent integer-cents Ling ledger; single coherent permission-gated creator layout with guided core loops; Stripe platform path production-ready; clean money helper on both backend and frontend.
