import type {
  User,
  AuthTokens,
  Content,
  Category,
  Tag,
  CurationItem,
  CurationEntry,
  TenantMember,
  TenantMemberInvite,
  InviteInfo,
  TenantRef,
  GitConfig,
  Comment,
  AdminComment,
  SubscriptionProduct,
  Subscription,
  UserAccessInfo,
  ApiResponse,
  AdminUser,
  Media,
  Order,
  AuditLog,
  SiteConfig,
  ContentVersion,
  MemberLabel,
  MemberRow,
  NewsletterCampaign,
  MemberImportSummary,
  MemberWebhook,
  MemberSegment,
  MemberAnalytics,
  MemberWebhookDelivery,
  DashboardStats,
  BuildJob,
  MarkdownContent,
  WorkspaceVisualEditorProfile,
  VisualEditorContentProfile,
  UploadResult,
  Theme,
  TemplateFile,
  CreatorApplication,
  CreatorInvitation,
  CreatorStats,
  CreatorDashboard,
  UserProfile,
  Tenant,
  TenantDomain,
  PlatformTheme,
  MarketplaceTheme,
  ThemeReview,
  ThemeInstallation,
  CreatorPlan,
  CreatorPlanInfo,
  CreatorPermissions,
  CapabilityCatalog,
  CapabilitiesEffectSet,
  ImportArtifact,
  ImportJob,
  VisitorPlan,
  VisitorSubscription,
  LingConfig,
  WalletInfo,
  WalletTransaction,
  RechargeOrder,
  CreatorEarnings,
  EarningRecord,
  WithdrawalRequest,
  ComposeContentPayload,
} from '@/types';

const API_BASE = process.env.NEXT_PUBLIC_API_BASE || '/api/v1';

class ApiClient {
  private token: string | null = null;

  private getTenantForwardHeaders(): Record<string, string> {
    if (typeof window === 'undefined') return {};
    const host = window.location.host;
    const proto = window.location.protocol.replace(':', '');
    const headers: Record<string, string> = {};
    if (host) headers['X-Forwarded-Host'] = host;
    if (proto) headers['X-Forwarded-Proto'] = proto;
    return headers;
  }

  // ── Token refresh 三层防御 ──────────────────────────────────
  //
  // 问题场景：用户疯狂 F5 / 多 tab 并行 / 页面内 N 个接口同时 401
  //
  // 层 1: refreshPromise — 同页面内多个 401 共享一个 Promise，不重复发请求
  // 层 2: localStorage 互斥锁 — 跨 tab/跨页面，同一时刻只有一个 refresh 请求在飞
  // 层 3: 冷却窗口 — 刚刷新成功 < COOLDOWN_MS 内再收到 401，直接从 localStorage 拿新 token 重试
  //
  private refreshPromise: Promise<boolean> | null = null;

  /** 冷却窗口 ms — 在此时间内不会重复发 refresh 请求 */
  private static REFRESH_COOLDOWN_MS = 5000;
  /** 锁最大存活 ms — 防止 tab 崩溃后锁永远不释放 */
  private static REFRESH_LOCK_TTL_MS = 15000;
  /** localStorage key 常量 */
  private static LS_LOCK = '_token_refresh_lock';
  private static LS_REFRESH_AT = '_token_refresh_at';

  setToken(token: string | null) {
    this.token = token;
    if (token) {
      localStorage.setItem('access_token', token);
    } else {
      localStorage.removeItem('access_token');
    }
  }

  getToken(): string | null {
    if (this.token) return this.token;
    if (typeof window !== 'undefined') {
      this.token = localStorage.getItem('access_token');
    }
    return this.token;
  }

  private async request<T>(path: string, options: RequestInit = {}): Promise<T> {
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      ...this.getTenantForwardHeaders(),
      ...(options.headers as Record<string, string>),
    };

    const token = this.getToken();
    if (token) {
      headers['Authorization'] = `Bearer ${token}`;
    }

    // Active-site selection for collaborators: send X-Tenant-ID on /creator routes
    // so the backend resolves the chosen tenant + membership role (report 11 §B).
    // Owners acting on their own site leave this unset.
    if (typeof window !== 'undefined' && path.startsWith('/creator/')) {
      const activeTenant = window.localStorage.getItem('active_tenant_id');
      if (activeTenant) headers['X-Tenant-ID'] = activeTenant;
    }

    // 记住本次请求携带的 token，用于后面判断是否已被别人刷新
    const tokenAtRequest = token;

    const res = await fetch(`${API_BASE}${path}`, { ...options, headers });

    if (!res.ok && res.status === 401) {
      // 先检查：在我们等待响应的期间，token 是否已经被其他调用刷新过了？
      const freshToken = localStorage.getItem('access_token');
      if (freshToken && freshToken !== tokenAtRequest) {
        // 别人（同页面其他请求 / 其他 tab）已经刷新成功，直接用新 token 重试
        this.token = freshToken;
        headers['Authorization'] = `Bearer ${freshToken}`;
        return this.retryRequest<T>(path, options, headers);
      }

      // 没人刷新过，自己来
      const refreshed = await this.tryRefresh();
      if (refreshed) {
        headers['Authorization'] = `Bearer ${this.token}`;
        return this.retryRequest<T>(path, options, headers);
      }
    }

    const text = await res.text();
    let data;
    try {
      data = JSON.parse(text);
    } catch {
      throw new ApiError(res.status, text || `HTTP ${res.status}`, []);
    }

    if (data.code !== 0) {
      throw new ApiError(data.code, data.message, data.errors);
    }

    return data;
  }

  /** 用新 token 重试一次请求，失败直接抛异常不再递归 */
  private async retryRequest<T>(path: string, options: RequestInit, headers: Record<string, string>): Promise<T> {
    const retryRes = await fetch(`${API_BASE}${path}`, { ...options, headers });
    const retryData = await retryRes.json();
    if (retryData.code !== 0) {
      throw new ApiError(retryData.code, retryData.message, retryData.errors);
    }
    return retryData;
  }

  /** Upload helper — does NOT set Content-Type (browser adds multipart boundary automatically) */
  private async upload<T>(path: string, formData: FormData): Promise<T> {
    const headers: Record<string, string> = {
      ...this.getTenantForwardHeaders(),
    };
    const token = this.getToken();
    if (token) headers['Authorization'] = `Bearer ${token}`;
    // Uploads (e.g. /media) resolve the tenant from the request; collaborators and
    // admins must send the active site or the upload targets the wrong tenant.
    if (typeof window !== 'undefined') {
      const activeTenant = window.localStorage.getItem('active_tenant_id');
      if (activeTenant) headers['X-Tenant-ID'] = activeTenant;
    }

    const res = await fetch(`${API_BASE}${path}`, {
      method: 'POST',
      headers,
      body: formData,
    });
    const text = await res.text();
    let data;
    try {
      data = JSON.parse(text);
    } catch {
      // Non-JSON response — typically a 413 Payload Too Large from a reverse
      // proxy / WAF in front of the API, or a 502/504 gateway error.
      throw new ApiError(res.status, text || `HTTP ${res.status}`, []);
    }
    if (!res.ok || data.code !== 0) {
      throw new ApiError(data.code ?? res.status, data.message ?? `HTTP ${res.status}`, data.errors ?? []);
    }
    return data;
  }

  // ── 层 1: 同页面 Promise 去重 ──────────────────────────────

  private async tryRefresh(): Promise<boolean> {
    // 同一个 ApiClient 实例内，多个并发 401 共享一个 Promise
    if (this.refreshPromise) return this.refreshPromise;

    this.refreshPromise = this._refreshWithLock();
    try {
      return await this.refreshPromise;
    } finally {
      this.refreshPromise = null;
    }
  }

  // ── 层 2 + 3: 跨 tab localStorage 互斥锁 + 冷却窗口 ──────

  private async _refreshWithLock(): Promise<boolean> {
    if (typeof window === 'undefined') return false;

    // ── 层 3: 冷却窗口检查 ──
    // 如果最近一次成功刷新就在几秒内，直接从 localStorage 拿 token
    const lastRefreshAt = parseInt(localStorage.getItem(ApiClient.LS_REFRESH_AT) || '0', 10);
    if (Date.now() - lastRefreshAt < ApiClient.REFRESH_COOLDOWN_MS) {
      const freshToken = localStorage.getItem('access_token');
      if (freshToken) {
        this.token = freshToken;
        return true;
      }
    }

    // ── 层 2: 跨 tab 互斥锁 ──
    // 检查是否有其他 tab 正在刷新
    const existingLock = localStorage.getItem(ApiClient.LS_LOCK);
    if (existingLock) {
      const lockTime = parseInt(existingLock, 10);
      if (Date.now() - lockTime < ApiClient.REFRESH_LOCK_TTL_MS) {
        // 有其他 tab 持锁且未超时，等它完成
        return this._waitForExternalRefresh();
      }
      // 锁已超时（tab 崩溃等），强制接管
    }

    // 获取锁
    localStorage.setItem(ApiClient.LS_LOCK, String(Date.now()));

    try {
      return await this._doRefresh();
    } finally {
      localStorage.removeItem(ApiClient.LS_LOCK);
    }
  }

  /**
   * 等待其他 tab 完成 refresh。
   * 监听 storage 事件（其他 tab 写 localStorage 时触发）或轮询兜底。
   */
  private _waitForExternalRefresh(): Promise<boolean> {
    return new Promise((resolve) => {
      let settled = false;
      const settle = (val: boolean) => {
        if (settled) return;
        settled = true;
        clearTimeout(timeout);
        clearInterval(poll);
        window.removeEventListener('storage', onStorage);
        resolve(val);
      };

      // 最多等 6 秒
      const timeout = setTimeout(() => settle(false), 6000);

      // 监听 storage 事件 — 其他 tab 释放锁或写入新 token 时触发
      const onStorage = (e: StorageEvent) => {
        if (e.key === 'access_token' && e.newValue) {
          this.token = e.newValue;
          settle(true);
        }
        if (e.key === ApiClient.LS_LOCK && !e.newValue) {
          // 锁释放了，看看是否拿到新 token
          const t = localStorage.getItem('access_token');
          if (t) {
            this.token = t;
            settle(true);
          } else {
            settle(false);
          }
        }
      };
      window.addEventListener('storage', onStorage);

      // 轮询兜底 — storage 事件在同 tab 内不触发，同 tab 靠 refreshPromise 去重
      // 这里主要防 edge case（某些浏览器 storage 事件不可靠）
      const poll = setInterval(() => {
        const lock = localStorage.getItem(ApiClient.LS_LOCK);
        if (!lock) {
          const t = localStorage.getItem('access_token');
          if (t) {
            this.token = t;
            settle(true);
          } else {
            settle(false);
          }
        }
      }, 300);
    });
  }

  /** 真正发 refresh 请求 */
  private async _doRefresh(): Promise<boolean> {
    try {
      const rt = localStorage.getItem('refresh_token');
      if (!rt) return false;

      const res = await fetch(`${API_BASE}/auth/refresh`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: rt }),
      });
      const data = await res.json();

      if (data.code === 0 && data.data?.access_token) {
        this.setToken(data.data.access_token);
        localStorage.setItem('refresh_token', data.data.refresh_token);
        // 记录刷新时间戳，供冷却窗口判断
        localStorage.setItem(ApiClient.LS_REFRESH_AT, String(Date.now()));
        return true;
      }
      return false;
    } catch {
      return false;
    }
  }

  private buildQs(params?: Record<string, string>): string {
    if (!params) return '';
    const filtered = Object.fromEntries(
      Object.entries(params).filter(([, v]) => v !== '' && v !== undefined)
    );
    return Object.keys(filtered).length > 0 ? '?' + new URLSearchParams(filtered).toString() : '';
  }

  // ─────────────────────────── Auth ───────────────────────────

  async register(username: string, email: string, password: string) {
    return this.request<ApiResponse<{ user_id: string; username: string; email: string }>>('/auth/register', {
      method: 'POST',
      body: JSON.stringify({ username, email, password }),
    });
  }

  async requestMagicLink(email: string) {
    return this.request<ApiResponse<{ message: string }>>('/auth/magic-link', {
      method: 'POST',
      body: JSON.stringify({ email }),
    });
  }

  async verifyMagicLink(token: string) {
    return this.request<ApiResponse<{ access_token: string; refresh_token: string; expires_in: number }>>('/auth/magic-link/verify', {
      method: 'POST',
      body: JSON.stringify({ token }),
    });
  }

  async login(email: string, password: string) {
    return this.request<ApiResponse<AuthTokens>>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    });
  }

  async refresh(refreshToken: string) {
    return this.request<ApiResponse<AuthTokens>>('/auth/refresh', {
      method: 'POST',
      body: JSON.stringify({ refresh_token: refreshToken }),
    });
  }

  async becomeCreator() {
    return this.request<ApiResponse<AuthTokens>>('/users/me/become-creator', { method: 'POST' });
  }

  async logout() {
    const rt = typeof window !== 'undefined' ? localStorage.getItem('refresh_token') : null;
    return this.request<ApiResponse<null>>('/auth/logout', {
      method: 'POST',
      body: JSON.stringify({ refresh_token: rt }),
    });
  }

  async forgotPassword(email: string) {
    return this.request<ApiResponse<{ message: string }>>('/auth/forgot-password', {
      method: 'POST',
      body: JSON.stringify({ email }),
    });
  }

  async resetPassword(token: string, password: string) {
    return this.request<ApiResponse<{ message: string }>>('/auth/reset-password', {
      method: 'POST',
      body: JSON.stringify({ token, password }),
    });
  }

  async verifyEmail(token: string) {
    return this.request<ApiResponse<{ message: string }>>('/auth/verify-email', {
      method: 'POST',
      body: JSON.stringify({ token }),
    });
  }

  async resendVerification(email: string) {
    return this.request<ApiResponse<{ message: string }>>('/auth/resend-verification', {
      method: 'POST',
      body: JSON.stringify({ email }),
    });
  }

  // ─────────────────────────── User (self) ───────────────────────────

  async getMe() {
    return this.request<ApiResponse<User>>('/users/me');
  }

  async updateMe(data: { display_name?: string; avatar_url?: string }) {
    return this.request<ApiResponse<User>>('/users/me', {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async changeMyPassword(oldPassword: string, newPassword: string) {
    return this.request<ApiResponse<null>>('/users/me/password', {
      method: 'PUT',
      body: JSON.stringify({ old_password: oldPassword, new_password: newPassword }),
    });
  }

  async closeAccount() {
    return this.request<ApiResponse<{ message: string }>>('/users/me/close', { method: 'POST' });
  }

  // ─────────────────────────── Public Contents ───────────────────────────

  async getContents(params?: Record<string, string>) {
    return this.request<ApiResponse<Content[]>>(`/contents${this.buildQs(params)}`);
  }

  async getContent(slug: string) {
    return this.request<ApiResponse<Content>>(`/contents/${slug}`);
  }

  async getContentMarkdown(slug: string) {
    return this.request<ApiResponse<MarkdownContent>>(`/contents/${slug}/markdown`);
  }

  // ─────────────────────────── Comments ───────────────────────────

  async getComments(slug: string, page = 1) {
    return this.request<ApiResponse<Comment[]>>(`/contents/${slug}/comments?page=${page}`);
  }

  async postComment(slug: string, body: string) {
    return this.request<ApiResponse<Comment>>(`/contents/${slug}/comments`, {
      method: 'POST',
      body: JSON.stringify({ body }),
    });
  }

  // ─────────────────────────── Reactions ───────────────────────────

  async toggleReaction(slug: string, type: 'like' | 'dislike') {
    return this.request<ApiResponse<{ like: number; dislike: number }>>(`/contents/${slug}/reactions`, {
      method: 'POST',
      body: JSON.stringify({ type }),
    });
  }

  async removeReaction(slug: string) {
    return this.request<ApiResponse<null>>(`/contents/${slug}/reactions`, {
      method: 'DELETE',
    });
  }

  async getMyReaction(slug: string) {
    return this.request<ApiResponse<{ type: 'like' | 'dislike' | null }>>(`/contents/${slug}/reactions/me`);
  }

  // ─────────────────────────── Subscriptions (public) ───────────────────────────

  async getProducts() {
    return this.request<ApiResponse<SubscriptionProduct[]>>('/subscription-products');
  }

  async getMySubscriptions() {
    return this.request<ApiResponse<Subscription[]>>('/subscriptions/me');
  }

  async getMyAccess() {
    return this.request<ApiResponse<UserAccessInfo>>('/subscriptions/me/access');
  }

  async createOrder(productId: number, paymentChannel: string) {
    return this.request<ApiResponse<{
      order: Order;
      checkout: { session_id?: string; redirect_url?: string; provider_ref?: string } | null;
    }>>('/orders', {
      method: 'POST',
      body: JSON.stringify({ product_id: productId, payment_channel: paymentChannel }),
    });
  }

  async getOrder(orderNo: string) {
    return this.request<ApiResponse<Order>>(`/orders/${encodeURIComponent(orderNo)}`);
  }

  // ─────────────────────────── Categories & Tags (public) ───────────────────────────

  async getCategories() {
    return this.request<ApiResponse<Category[]>>('/categories');
  }

  async getTags() {
    return this.request<ApiResponse<Tag[]>>('/tags');
  }

  // ─────────────────────────── Admin: Categories & Tags ───────────────────────────

  async adminGetCategories(tenantId?: number) {
    const qs = tenantId ? `?tenant_id=${tenantId}` : '';
    return this.request<ApiResponse<Category[]>>(`/admin/categories${qs}`);
  }

  async adminGetTags(tenantId?: number) {
    const qs = tenantId ? `?tenant_id=${tenantId}` : '';
    return this.request<ApiResponse<Tag[]>>(`/admin/tags${qs}`);
  }

  // ─────────────────────────── Creator: Categories & Tags ───────────────────────────

  async creatorGetCategories() {
    return this.request<ApiResponse<Category[]>>('/creator/categories');
  }

  async creatorCreateCategory(data: { name: string; slug?: string; parent_id?: number; description?: string; sort_order?: number; show_in_menu?: boolean }) {
    return this.request<ApiResponse<Category>>('/creator/categories', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async creatorUpdateCategory(id: number, data: { name: string; slug?: string; parent_id?: number; description?: string; sort_order?: number; show_in_menu?: boolean }) {
    return this.request<ApiResponse<Category>>(`/creator/categories/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async creatorDeleteCategory(id: number) {
    return this.request<ApiResponse<null>>(`/creator/categories/${id}`, { method: 'DELETE' });
  }

  async creatorGetTags() {
    return this.request<ApiResponse<Tag[]>>('/creator/tags');
  }

  async creatorCreateTag(data: { name: string; slug?: string }) {
    return this.request<ApiResponse<Tag>>('/creator/tags', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async creatorUpdateTag(id: number, data: { name: string; slug?: string }) {
    return this.request<ApiResponse<Tag>>(`/creator/tags/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async creatorDeleteTag(id: number) {
    return this.request<ApiResponse<null>>(`/creator/tags/${id}`, { method: 'DELETE' });
  }

  // ─── content curation (featured / recommended / pinned) — report 11 §C ───
  async creatorGetCurations(contentId: string) {
    return this.request<ApiResponse<CurationEntry[]>>(`/creator/contents/${contentId}/curations`);
  }

  async creatorSetCurations(contentId: string, items: CurationItem[]) {
    return this.request<ApiResponse<null>>(`/creator/contents/${contentId}/curations`, {
      method: 'PUT',
      body: JSON.stringify({ items }),
    });
  }

  async adminGetCurations(contentId: string) {
    return this.request<ApiResponse<CurationEntry[]>>(`/admin/contents/${contentId}/curations`);
  }

  async adminSetCurations(contentId: string, items: CurationItem[]) {
    return this.request<ApiResponse<null>>(`/admin/contents/${contentId}/curations`, {
      method: 'PUT',
      body: JSON.stringify({ items }),
    });
  }

  // ─── collaborators / team (report 11 §B) ───
  async creatorListMembers() {
    return this.request<ApiResponse<TenantMember[]>>('/creator/members');
  }

  async creatorListInvites() {
    return this.request<ApiResponse<TenantMemberInvite[]>>('/creator/invites');
  }

  async creatorInviteMember(email: string, role: string) {
    return this.request<ApiResponse<TenantMemberInvite>>('/creator/members/invite', {
      method: 'POST',
      body: JSON.stringify({ email, role }),
    });
  }

  async creatorUpdateMemberRole(memberId: number, role: string) {
    return this.request<ApiResponse<null>>(`/creator/members/${memberId}/role`, {
      method: 'PUT',
      body: JSON.stringify({ role }),
    });
  }

  async creatorRemoveMember(memberId: number) {
    return this.request<ApiResponse<null>>(`/creator/members/${memberId}`, { method: 'DELETE' });
  }

  async creatorRevokeInvite(inviteId: number) {
    return this.request<ApiResponse<null>>(`/creator/invites/${inviteId}`, { method: 'DELETE' });
  }

  async getInviteInfo(token: string) {
    return this.request<ApiResponse<InviteInfo>>(`/invite/${token}`);
  }

  async acceptInvite(token: string) {
    return this.request<ApiResponse<TenantMember>>('/invite/accept', {
      method: 'POST',
      body: JSON.stringify({ token }),
    });
  }

  async myTenants() {
    return this.request<ApiResponse<TenantRef[]>>('/me/tenants');
  }

  /** Active collaborator site selection (sent as X-Tenant-ID on /creator routes). */
  setActiveTenant(id: number | null) {
    if (typeof window === 'undefined') return;
    if (id == null) window.localStorage.removeItem('active_tenant_id');
    else window.localStorage.setItem('active_tenant_id', String(id));
  }

  getActiveTenant(): number | null {
    if (typeof window === 'undefined') return null;
    const v = window.localStorage.getItem('active_tenant_id');
    return v ? Number(v) : null;
  }

  // ─── git-sync binding (report 11 §Git binding) ───
  async getGitConfig() {
    return this.request<ApiResponse<GitConfig>>('/creator/site/git');
  }

  async updateGitConfig(data: { repo_url: string; branch: string; sync_enabled: boolean }) {
    return this.request<ApiResponse<null>>('/creator/site/git', {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async rotateGitSecret() {
    return this.request<ApiResponse<{ webhook_secret: string; webhook_url: string }>>('/creator/site/git/secret', {
      method: 'POST',
    });
  }

  // ═══════════════════════════ ADMIN ════════════════════════��══

  // ─────────────────────────── Admin Dashboard ───────────────────────────

  async adminGetDashboard() {
    return this.request<ApiResponse<DashboardStats>>('/admin/dashboard');
  }

  // ─────────────────────────── Admin Contents ───────────────────────────

  async adminGetContents(params?: Record<string, string>) {
    return this.request<ApiResponse<Content[]>>(`/admin/contents${this.buildQs(params)}`);
  }

  async adminGetContent(id: string) {
    return this.request<ApiResponse<Content>>(`/admin/contents/${id}`);
  }

  async adminCreateContent(data: Record<string, unknown>) {
    return this.request<ApiResponse<Content>>('/admin/contents', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async adminUpdateContent(id: string, data: Record<string, unknown>) {
    return this.request<ApiResponse<Content>>(`/admin/contents/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async adminUpdateStatus(id: string, status: string, scheduledAt?: string) {
    return this.request<ApiResponse<{ content: Content; build_queued?: boolean }>>(`/admin/contents/${id}/status`, {
      method: 'PUT',
      body: JSON.stringify({ status, scheduled_at: scheduledAt }),
    });
  }

  async adminBatchUpdateContentStatus(ids: string[], status: string, scheduledAt?: string, expiredAt?: string) {
    return this.request<ApiResponse<{
      total: number;
      success: number;
      failed: Array<{ id: string; error: string }>;
      build_queued?: boolean;
    }>>('/admin/contents/batch/status', {
      method: 'PUT',
      body: JSON.stringify({
        ids,
        status,
        scheduled_at: scheduledAt,
        expired_at: expiredAt,
      }),
    });
  }

  async adminDeleteContent(id: string) {
    return this.request<ApiResponse<null>>(`/admin/contents/${id}`, { method: 'DELETE' });
  }

  async adminBatchDeleteContents(ids: string[]) {
    return this.request<ApiResponse<{
      total: number;
      success: number;
      failed: Array<{ id: string; error: string }>;
    }>>('/admin/contents/batch/delete', {
      method: 'POST',
      body: JSON.stringify({ ids }),
    });
  }

  // ─────────────────────────── Admin Markdown ───────────────────────────

  async adminGetMarkdown(id: string) {
    return this.request<ApiResponse<MarkdownContent>>(`/admin/contents/${id}/markdown`);
  }

  async adminSaveMarkdown(id: string, content: string, autoSave = false) {
    return this.request<ApiResponse<{ version: number; content_hash: string }>>(`/admin/contents/${id}/markdown`, {
      method: 'PUT',
      body: JSON.stringify({ content, auto_save: autoSave }),
    });
  }

  async adminUploadMarkdownImage(id: string, file: File) {
    const formData = new FormData();
    formData.append('file', file);
    return this.upload<ApiResponse<UploadResult>>(`/admin/contents/${id}/markdown/upload-image`, formData);
  }

  // ─────────────────────────── Admin Versions ───────────────────────────

  async adminGetVersions(id: string) {
    return this.request<ApiResponse<ContentVersion[]>>(`/admin/contents/${id}/versions`);
  }

  async adminRollbackVersion(id: string, version: number) {
    return this.request<ApiResponse<Content>>(`/admin/contents/${id}/rollback`, {
      method: 'POST',
      body: JSON.stringify({ version }),
    });
  }

  // ─────────────────────────── Admin Preview ───────────────────────────

  async adminPreviewContent(id: string, asRole?: string) {
    const qs = asRole ? `?as_role=${asRole}` : '';
    return this.request<ApiResponse<{ content: Content; markdown: string; workspace_id?: number; workspace_revision_id?: number; build_job_id?: number; preview_status_url?: string; preview_url?: string }>>(`/admin/contents/${id}/preview${qs}`);
  }

  // ─────────────────────────── Admin Users ───────────────────────────

  async adminGetUsers(params?: Record<string, string>) {
    return this.request<ApiResponse<AdminUser[]>>(`/users${this.buildQs(params)}`);
  }

  async adminGetUser(id: string) {
    return this.request<ApiResponse<AdminUser>>(`/users/${id}`);
  }

  async adminUpdateUserStatus(id: string, status: string) {
    return this.request<ApiResponse<null>>(`/users/${id}/status`, {
      method: 'PUT',
      body: JSON.stringify({ status }),
    });
  }

  async adminUpdateUserRoles(id: string, roles: string[]) {
    return this.request<ApiResponse<null>>(`/users/${id}/roles`, {
      method: 'PUT',
      body: JSON.stringify({ roles }),
    });
  }

  async adminUpdateUser(id: string, data: { display_name?: string; avatar_url?: string; email?: string; username?: string }) {
    return this.request<ApiResponse<AdminUser>>(`/users/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async adminResetPassword(id: string, password: string) {
    return this.request<ApiResponse<null>>(`/users/${id}/password`, {
      method: 'PUT',
      body: JSON.stringify({ password }),
    });
  }

  // ─────────────────────────── Admin Categories ───────────────────────────

  async adminCreateCategory(data: { name: string; slug?: string; parent_id?: number; show_in_menu?: boolean }) {
    return this.request<ApiResponse<Category>>('/admin/categories', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async adminUpdateCategory(id: number, data: { name: string; slug?: string; show_in_menu?: boolean }) {
    return this.request<ApiResponse<Category>>(`/admin/categories/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async adminDeleteCategory(id: number) {
    return this.request<ApiResponse<null>>(`/admin/categories/${id}`, { method: 'DELETE' });
  }

  // ─────────────────────────── Admin Tags ───────────────────────────

  async adminCreateTag(data: { name: string; slug?: string }) {
    return this.request<ApiResponse<Tag>>('/admin/tags', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async adminUpdateTag(id: number, data: { name: string; slug?: string }) {
    return this.request<ApiResponse<Tag>>(`/admin/tags/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async adminDeleteTag(id: number) {
    return this.request<ApiResponse<null>>(`/admin/tags/${id}`, { method: 'DELETE' });
  }

  // ─────────────────────────── Admin Comments ───────────────────────────

  async adminGetComments(params?: Record<string, string>) {
    return this.request<ApiResponse<AdminComment[]>>(`/admin/comments${this.buildQs(params)}`);
  }

  async adminUpdateCommentStatus(id: number, status: string) {
    return this.request<ApiResponse<null>>(`/admin/comments/${id}/status`, {
      method: 'PUT',
      body: JSON.stringify({ status }),
    });
  }

  async adminBatchUpdateCommentStatus(ids: number[], status: string) {
    return this.request<ApiResponse<{
      total: number;
      success: number;
      failed: Array<{ id: number; error: string }>;
    }>>('/admin/comments/batch/status', {
      method: 'PUT',
      body: JSON.stringify({ ids, status }),
    });
  }

  async adminDeleteComment(id: number) {
    return this.request<ApiResponse<null>>(`/admin/comments/${id}`, { method: 'DELETE' });
  }

  async adminBatchDeleteComments(ids: number[]) {
    return this.request<ApiResponse<{
      total: number;
      success: number;
      failed: Array<{ id: number; error: string }>;
    }>>('/admin/comments/batch/delete', {
      method: 'POST',
      body: JSON.stringify({ ids }),
    });
  }

  async adminBatchUpdateUserStatus(ids: string[], status: string) {
    return this.request<ApiResponse<{ total: number; success: number; failed: Array<{ id: string; error: string }> }>>(
      '/users/batch/status',
      { method: 'PUT', body: JSON.stringify({ ids: ids.map(Number), status }) }
    );
  }

  async adminBatchDeleteMedia(ids: string[]) {
    return this.request<ApiResponse<{ total: number; success: number; failed: Array<{ id: string; error: string }> }>>(
      '/media/batch/delete',
      { method: 'POST', body: JSON.stringify({ ids }) }
    );
  }

  // ─────────────────────────── Admin Media ───────────────────────────

  async adminUploadMedia(file: File) {
    const formData = new FormData();
    formData.append('file', file);
    return this.upload<ApiResponse<Media>>('/media', formData);
  }

  async adminGetMedia(params?: Record<string, string>) {
    return this.request<ApiResponse<Media[]>>(`/media${this.buildQs(params)}`);
  }

  async adminGetMediaDetail(uuid: string) {
    return this.request<ApiResponse<Media>>(`/media/${uuid}`);
  }

  async adminDeleteMedia(uuid: string) {
    return this.request<ApiResponse<null>>(`/media/${uuid}`, { method: 'DELETE' });
  }

  // ─────────────────────────── Admin Subscription Products ───────────────────────────

  async adminCreateProduct(data: Record<string, unknown>) {
    return this.request<ApiResponse<SubscriptionProduct>>('/admin/subscription-products', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async adminUpdateProduct(id: number, data: Record<string, unknown>) {
    return this.request<ApiResponse<SubscriptionProduct>>(`/admin/subscription-products/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async adminUpdateProductStatus(id: number, status: string) {
    return this.request<ApiResponse<null>>(`/admin/subscription-products/${id}/status`, {
      method: 'PUT',
      body: JSON.stringify({ status }),
    });
  }

  async adminDeleteProduct(id: number) {
    return this.request<ApiResponse<null>>(`/admin/subscription-products/${id}`, { method: 'DELETE' });
  }

  // ─────────────────────────── Admin Orders ───────────────────────────

  async adminGetOrders(params?: Record<string, string>) {
    return this.request<ApiResponse<Order[]>>(`/admin/orders${this.buildQs(params)}`);
  }

  async adminGetOrder(id: number) {
    return this.request<ApiResponse<Order>>(`/admin/orders/${id}`);
  }

  async adminRefundOrder(orderNo: string) {
    return this.request<ApiResponse<{ order_no: string; status: string }>>(
      `/admin/orders/${encodeURIComponent(orderNo)}/refund`,
      { method: 'POST' }
    );
  }

  // ─────────────────────────── Admin Audit Logs ───────────────────────────

  async adminGetAuditLogs(params?: Record<string, string>) {
    return this.request<ApiResponse<AuditLog[]>>(`/admin/audit-logs${this.buildQs(params)}`);
  }

  // ─────────────────────────── Admin Site Configs ───────────────────────────

  async adminGetConfigs() {
    return this.request<ApiResponse<SiteConfig[]>>('/admin/configs');
  }

  async adminUpdateConfig(key: string, value: string) {
    return this.request<ApiResponse<SiteConfig>>(`/admin/configs/${key}`, {
      method: 'PUT',
      body: JSON.stringify({ config_value: value }),
    });
  }

  // ─────────────────────────── Admin Tenants (Site Management) ───────────────────────────

  async adminGetTenants(params?: Record<string, string>) {
    return this.request<ApiResponse<Tenant[]>>(`/admin/tenants${this.buildQs(params)}`);
  }

  async adminUpdateTenantModeration(id: number, data: { content_moderation?: string; comment_moderation?: string }) {
    return this.request<ApiResponse<Tenant>>(`/admin/tenants/${id}/moderation`, {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async adminUpdateTenantTheme(
    id: number,
    data: {
      theme_mode: 'platform' | 'marketplace' | 'custom';
      theme_name: string;
      theme_engine?: 'go' | 'hugo';
      theme_id?: number;
    },
  ) {
    return this.request<ApiResponse<Tenant>>(`/admin/tenants/${id}/theme`, {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async adminSuspendTenant(id: number, reason: string, message: string) {
    return this.request<ApiResponse<Tenant>>(`/admin/tenants/${id}/suspend`, {
      method: 'POST',
      body: JSON.stringify({ reason, message }),
    });
  }

  async adminUnsuspendTenant(id: number) {
    return this.request<ApiResponse<Tenant>>(`/admin/tenants/${id}/unsuspend`, {
      method: 'POST',
      body: JSON.stringify({}),
    });
  }

  async adminSetContentNote(id: number, adminNote: string, hidden?: boolean) {
    return this.request<ApiResponse<null>>(`/admin/contents/${id}/admin-note`, {
      method: 'PUT',
      body: JSON.stringify({ admin_note: adminNote, hidden }),
    });
  }

  // ─────────────────────────── Admin Themes ───────────────────────────

  async adminGetThemes() {
    return this.request<ApiResponse<Theme[]>>('/admin/themes');
  }

  async adminSetActiveTheme(theme: string) {
    return this.request<ApiResponse<null>>('/admin/themes/active', {
      method: 'PUT',
      body: JSON.stringify({ theme }),
    });
  }

  async adminUploadTheme(file: File) {
    const formData = new FormData();
    formData.append('file', file);
    return this.upload<ApiResponse<Theme>>('/admin/themes/upload', formData);
  }

  async adminDeleteTheme(name: string) {
    return this.request<ApiResponse<null>>(`/admin/themes/${name}`, { method: 'DELETE' });
  }

  // ─────────────────────────── Admin Templates ───────────────────────────

  async adminGetTemplateTree() {
    return this.request<ApiResponse<TemplateFile[]>>('/admin/templates/');
  }

  async adminGetTemplate(path: string) {
    return this.request<ApiResponse<{ content: string; language: string }>>(`/admin/templates/${path}`);
  }

  async adminSaveTemplate(path: string, content: string) {
    return this.request<ApiResponse<null>>(`/admin/templates/${path}`, {
      method: 'PUT',
      body: JSON.stringify({ content }),
    });
  }

  // ─── Admin: Tenant Template Editing ───

  async adminGetTenantTemplateTree(tenantId: number) {
    return this.request<ApiResponse<string[]>>(`/admin/tenants/${tenantId}/template-tree`);
  }

  async adminGetTemplateContext() {
    return this.request<ApiResponse<import('@/types').WorkspaceEditorContext>>('/admin/template-context');
  }

  async adminGetTenantTemplateContext(tenantId: number) {
    return this.request<ApiResponse<import('@/types').WorkspaceEditorContext>>(`/admin/tenants/${tenantId}/template-context`);
  }

  async adminGetTenantTemplate(tenantId: number, path: string) {
    return this.request<ApiResponse<{ path: string; content: string }>>(`/admin/tenants/${tenantId}/templates/${path}`);
  }

  async adminSaveTenantTemplate(tenantId: number, path: string, content: string) {
    return this.request<ApiResponse<null>>(`/admin/tenants/${tenantId}/templates/${path}`, {
      method: 'PUT',
      body: JSON.stringify({ content }),
    });
  }

  async adminGetDataContext() {
    return this.request<ApiResponse<import('@/types').WorkspaceEditorContext>>('/admin/data-context');
  }

  async adminGetDataTree() {
    return this.request<ApiResponse<string[]>>('/admin/data-tree');
  }

  async adminGetDataFile(path: string) {
    return this.request<ApiResponse<{ path: string; content: string }>>(`/admin/data-files/${path}`);
  }

  async adminSaveDataFile(path: string, content: string) {
    return this.request<ApiResponse<{ path: string }>>(`/admin/data-files/${path}`, {
      method: 'PUT',
      body: JSON.stringify({ content }),
    });
  }

  async adminGetTenantDataContext(tenantId: number) {
    return this.request<ApiResponse<import('@/types').WorkspaceEditorContext>>(`/admin/tenants/${tenantId}/data-context`);
  }

  async adminGetTenantDataTree(tenantId: number) {
    return this.request<ApiResponse<string[]>>(`/admin/tenants/${tenantId}/data-tree`);
  }

  async adminGetTenantDataFile(tenantId: number, path: string) {
    return this.request<ApiResponse<{ path: string; content: string }>>(`/admin/tenants/${tenantId}/data-files/${path}`);
  }

  async adminSaveTenantDataFile(tenantId: number, path: string, content: string) {
    return this.request<ApiResponse<{ path: string }>>(`/admin/tenants/${tenantId}/data-files/${path}`, {
      method: 'PUT',
      body: JSON.stringify({ content }),
    });
  }

  // ─────────────────────────── Admin Build ───────────────────────────

  async adminListBuilds(params?: Record<string, string>) {
    return this.request<ApiResponse<BuildJob[]>>(`/admin/builds${this.buildQs(params)}`);
  }

  async adminTriggerBuild(fullRebuild: boolean, contentIds?: number[], tenantId?: number) {
    const tid = tenantId ?? 1;
    return this.request<ApiResponse<{ build_job_id: number; status: string; message?: string }>>('/admin/builds/trigger', {
      method: 'POST',
      body: JSON.stringify({ tenant_id: tid, full_rebuild: fullRebuild, content_ids: contentIds || [] }),
    });
  }

  async adminPurgeCache(keys?: string[]) {
    return this.request<ApiResponse<{ status: string; keys: string[] }>>('/admin/builds/cache-purge', {
      method: 'POST',
      body: JSON.stringify({ keys: keys || [], purge_all: !keys || keys.length === 0 }),
    });
  }

  async adminFixStuckJobs(tenantId?: number, staleMinutes?: number) {
    const params: Record<string, string> = {};
    if (tenantId && tenantId > 0) params.tenant_id = String(tenantId);
    if (staleMinutes && staleMinutes > 0) params.stale_minutes = String(staleMinutes);
    return this.request<ApiResponse<{ status: string; cancelled: number; message: string }>>(
      `/admin/builds/fix-stuck${this.buildQs(params)}`,
      { method: 'POST' },
    );
  }

  // ─────────────────────────── Admin Creator Applications ───────────────────────────

  async adminGetCreatorApplications(params?: Record<string, string>) {
    return this.request<ApiResponse<CreatorApplication[]>>(`/admin/creator-applications${this.buildQs(params)}`);
  }

  async adminReviewCreatorApplication(id: number, approved: boolean, note: string) {
    return this.request<ApiResponse<null>>(`/admin/creator-applications/${id}`, {
      method: 'PUT',
      body: JSON.stringify({ approved, review_note: note }),
    });
  }

  // ─────────────────────────── Admin Creator Invitations ───────────────────────────

  async adminCreateCreatorInvitation(maxUses: number, expiresAt?: string) {
    return this.request<ApiResponse<CreatorInvitation>>('/admin/creator-invitations', {
      method: 'POST',
      body: JSON.stringify({ max_uses: maxUses, expires_at: expiresAt }),
    });
  }

  async adminGetCreatorInvitations(params?: Record<string, string>) {
    return this.request<ApiResponse<CreatorInvitation[]>>(`/admin/creator-invitations${this.buildQs(params)}`);
  }

  // ─────────────────────────── Creator ───────────────────────────

  async creatorApply(text: string, portfolioURLs: string[]) {
    return this.request<ApiResponse<null>>('/creator/apply', {
      method: 'POST',
      body: JSON.stringify({ application_text: text, portfolio_urls: portfolioURLs }),
    });
  }

  async creatorGetApplicationStatus() {
    return this.request<ApiResponse<CreatorApplication>>('/creator/apply/status');
  }

  async creatorRedeemInvitation(code: string) {
    return this.request<ApiResponse<null>>('/creator/invite/redeem', {
      method: 'POST',
      body: JSON.stringify({ code }),
    });
  }

  async creatorGetContents(params?: Record<string, string>) {
    return this.request<ApiResponse<Content[]>>(`/creator/contents${this.buildQs(params)}`);
  }

  async creatorCreateContent(data: Record<string, unknown>) {
    return this.request<ApiResponse<Content>>('/creator/contents', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async creatorComposeContent(payload: ComposeContentPayload) {
    return this.request<ApiResponse<{ content: Content; edit_url: string; public_route_path: string }>>('/creator/contents/compose', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  async creatorGetContent(id: string) {
    return this.request<ApiResponse<Content>>(`/creator/contents/${id}`);
  }

  async creatorUpdateContent(id: string, data: Record<string, unknown>) {
    return this.request<ApiResponse<Content>>(`/creator/contents/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async creatorUpdateContentStatus(id: string, status: string) {
    return this.request<ApiResponse<{ content: Content; build_queued?: boolean }>>(`/creator/contents/${id}/status`, {
      method: 'PUT',
      body: JSON.stringify({ status }),
    });
  }

  async creatorDeleteContent(id: string) {
    return this.request<ApiResponse<null>>(`/creator/contents/${id}`, { method: 'DELETE' });
  }

  async creatorBatchUpdateContentStatus(ids: string[], status: string) {
    return this.request<ApiResponse<{ total: number; success: number; failed: Array<{ id: string; error: string }> }>>(
      '/creator/contents/batch/status',
      { method: 'PUT', body: JSON.stringify({ ids, status }) }
    );
  }

  async creatorBatchDeleteContents(ids: string[]) {
    return this.request<ApiResponse<{ total: number; success: number; failed: Array<{ id: string; error: string }> }>>(
      '/creator/contents/batch/delete',
      { method: 'POST', body: JSON.stringify({ ids }) }
    );
  }

  async creatorGetMarkdown(id: string) {
    return this.request<ApiResponse<MarkdownContent>>(`/creator/contents/${id}/markdown`);
  }

  async creatorSaveMarkdown(id: string, content: string, autoSave = false) {
    return this.request<ApiResponse<{ version: number; content_hash: string }>>(`/creator/contents/${id}/markdown`, {
      method: 'PUT',
      body: JSON.stringify({ content, auto_save: autoSave }),
    });
  }

  async creatorUploadImage(id: string, file: File) {
    const formData = new FormData();
    formData.append('file', file);
    return this.upload<ApiResponse<UploadResult>>(`/creator/contents/${id}/markdown/upload-image`, formData);
  }

  async creatorUploadMedia(file: File, options?: { alt_text?: string; access_level?: string }) {
    const formData = new FormData();
    formData.append('file', file);
    if (options?.alt_text) formData.append('alt_text', options.alt_text);
    if (options?.access_level) formData.append('access_level', options.access_level);
    return this.upload<ApiResponse<Media>>('/media', formData);
  }

  async creatorGetVersions(id: string) {
    return this.request<ApiResponse<ContentVersion[]>>(`/creator/contents/${id}/versions`);
  }

  async creatorRollbackVersion(id: string, version: number) {
    return this.request<ApiResponse<Content>>(`/creator/contents/${id}/rollback`, {
      method: 'POST',
      body: JSON.stringify({ version }),
    });
  }

  async creatorPreviewMarkdown(markdown: string) {
    return this.request<ApiResponse<{ html: string }>>('/creator/preview-markdown', {
      method: 'POST',
      body: JSON.stringify({ markdown }),
    });
  }

  async creatorPreviewContent(id: string, asRole?: string) {
    const qs = asRole ? `?as_role=${asRole}` : '';
    return this.request<ApiResponse<{ content: Content; markdown: string; workspace_id?: number; workspace_revision_id?: number; build_job_id?: number; preview_status_url?: string; preview_url?: string }>>(`/creator/contents/${id}/preview${qs}`);
  }

  async creatorGetWorkspaceVisualEditorProfile() {
    return this.request<ApiResponse<WorkspaceVisualEditorProfile>>('/creator/workspace/visual-editor');
  }

  async creatorPublishWorkspaceRevision(revisionID: number) {
    return this.request<ApiResponse<{ workspace_revision_id: number; tenant_id: number; build_job_id?: number }>>(`/creator/workspace/revisions/${revisionID}/publish`, {
      method: 'POST',
    });
  }

  async creatorGetContentVisualEditorProfile(id: string) {
    return this.request<ApiResponse<VisualEditorContentProfile>>(`/creator/contents/${id}/visual-editor`);
  }

  async creatorPatchVisualEditorComponent(id: string, component: string, fields: Record<string, unknown>, autoSave = false) {
    return this.request<ApiResponse<VisualEditorContentProfile>>(`/creator/contents/${id}/visual-editor/components/${component}`, {
      method: 'PUT',
      body: JSON.stringify({ fields, auto_save: autoSave }),
    });
  }

  async creatorGetStats() {
    return this.request<ApiResponse<CreatorStats>>('/creator/stats');
  }

  // ─────────────────────────── Creator: Builds ───────────────────────────

  async creatorListBuilds(params?: { page?: number; per_page?: number }) {
    const q: Record<string, string> = {};
    if (params?.page) q.page = String(params.page);
    if (params?.per_page) q.per_page = String(params.per_page);
    return this.request<ApiResponse<BuildJob[]>>(`/creator/builds${this.buildQs(q)}`);
  }

  async creatorGetBuild(id: number) {
    return this.request<ApiResponse<BuildJob>>(`/creator/builds/${id}`);
  }

  // ─────────────────────────── Creator: Theme Layouts ───────────────────────────

  async creatorGetThemeLayouts() {
    return this.request<ApiResponse<string[]>>('/creator/themes/active/layouts');
  }

  async creatorGetDashboard() {
    return this.request<ApiResponse<CreatorDashboard>>('/creator/dashboard');
  }

  // ─────────────────────────── Follow ───────────────────────────

  async followUser(userId: string) {
    return this.request<ApiResponse<null>>(`/users/${userId}/follow`, { method: 'POST' });
  }

  async unfollowUser(userId: string) {
    return this.request<ApiResponse<null>>(`/users/${userId}/follow`, { method: 'DELETE' });
  }

  async getFollowers(userId: string, page = 1) {
    return this.request<ApiResponse<User[]>>(`/users/${userId}/followers?page=${page}`);
  }

  async getFollowing(userId: string, page = 1) {
    return this.request<ApiResponse<User[]>>(`/users/${userId}/following?page=${page}`);
  }

  async isFollowing(userId: string) {
    return this.request<ApiResponse<{ following: boolean }>>(`/users/${userId}/follow/status`);
  }

  async getUserProfile(username: string) {
    return this.request<ApiResponse<UserProfile>>(`/users/profile/${username}`);
  }

  async getUserContents(username: string, page = 1) {
    return this.request<ApiResponse<Content[]>>(`/users/profile/${username}/contents?page=${page}`);
  }

  // ─────────────────────────── Public: Creator Sub-site ───────────────────────────

  async getPublicSite<T = Record<string, unknown>>(slug: string) {
    return this.request<ApiResponse<T>>(`/site/${slug}`);
  }

  async getPublicSiteContents(slug: string, page = 1, perPage = 20, type?: string) {
    let url = `/site/${slug}/contents?page=${page}&per_page=${perPage}`;
    if (type) url += `&type=${type}`;
    return this.request<ApiResponse<Content[]>>(url);
  }

  async getPublicSiteContent(siteSlug: string, contentSlug: string) {
    return this.request<ApiResponse<Content>>(`/site/${siteSlug}/contents/${contentSlug}`);
  }

  async getPublicSiteContentMarkdown(siteSlug: string, contentSlug: string) {
    return this.request<ApiResponse<{ content: string }>>(`/site/${siteSlug}/contents/${contentSlug}/markdown`);
  }

  // ─────────────────────────── Creator: Site Management ───────────────────────────

  async creatorGetSite() {
    return this.request<ApiResponse<Tenant>>('/creator/site');
  }

  async creatorUpdateSite(data: Record<string, unknown>) {
    return this.request<ApiResponse<Tenant>>('/creator/site', {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async creatorUpdateDesign(data: Record<string, unknown>) {
    return this.request<ApiResponse<Tenant>>('/creator/site/design', {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async creatorUpdateNavigation(navigation: Array<{ label: string; url: string }>) {
    return this.request<ApiResponse<Tenant>>('/creator/site/navigation', {
      method: 'PUT',
      body: JSON.stringify({ navigation }),
    });
  }

  async creatorUpdateSEO(data: Record<string, unknown>) {
    return this.request<ApiResponse<Tenant>>('/creator/site/seo', {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async creatorGetLocalization() {
    return this.request<ApiResponse<{
      enabled: boolean;
      supported_languages: string[];
      default_language: string;
      auto_detect: boolean;
      home_slugs: Record<string, string>;
    }>>('/creator/site/localization');
  }

  async creatorUpdateLocalization(data: {
    enabled: boolean;
    supported_languages: string[];
    default_language: string;
    auto_detect: boolean;
    home_slugs: Record<string, string>;
  }) {
    return this.request<ApiResponse<{
      enabled: boolean;
      supported_languages: string[];
      default_language: string;
      auto_detect: boolean;
      home_slugs: Record<string, string>;
    }>>('/creator/site/localization', {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  // ─────────────────────────── Creator: Domain Management ───────────────────────────

  async creatorGetDomains() {
    return this.request<ApiResponse<TenantDomain[]>>('/creator/domains');
  }

  async creatorAddDomain(domain: string) {
    return this.request<ApiResponse<TenantDomain>>('/creator/domains', {
      method: 'POST',
      body: JSON.stringify({ domain }),
    });
  }

  async creatorDeleteDomain(id: number) {
    return this.request<ApiResponse<null>>(`/creator/domains/${id}`, { method: 'DELETE' });
  }

  async creatorVerifyDomain(id: number) {
    return this.request<ApiResponse<TenantDomain>>(`/creator/domains/${id}/verify`, { method: 'POST' });
  }

  // ─────────────────────────── Creator: Theme Management ───────────────────────────

  async creatorGetPlatformThemes() {
    return this.request<ApiResponse<PlatformTheme[]>>('/creator/themes/platform');
  }

  async creatorGetInstalledThemes() {
    return this.request<ApiResponse<ThemeInstallation[]>>('/creator/themes/installed');
  }

  async creatorInstallTheme(themeId: number) {
    return this.request<ApiResponse<ThemeInstallation>>(`/creator/themes/install/${themeId}`, { method: 'POST' });
  }

  async creatorUninstallTheme(themeId: number) {
    return this.request<ApiResponse<null>>(`/creator/themes/uninstall/${themeId}`, { method: 'DELETE' });
  }

  async creatorActivateTheme(themeMode: string, themeName: string, themeId?: number) {
    return this.request<ApiResponse<Tenant>>('/creator/themes/activate', {
      method: 'PUT',
      body: JSON.stringify({ theme_mode: themeMode, theme_name: themeName, theme_id: themeId }),
    });
  }

  // ─────────────────────────── Theme Marketplace (Public) ───────────────────────────

  async getMarketplaceThemes(params?: Record<string, string>) {
    return this.request<ApiResponse<MarketplaceTheme[]>>(`/themes/marketplace${this.buildQs(params)}`);
  }

  async getMarketplaceTheme(slug: string) {
    return this.request<ApiResponse<MarketplaceTheme>>(`/themes/marketplace/${slug}`);
  }

  async getThemeReviews(slug: string, params?: Record<string, string>) {
    return this.request<ApiResponse<ThemeReview[]>>(`/themes/marketplace/${slug}/reviews${this.buildQs(params)}`);
  }

  async createThemeReview(slug: string, rating: number, title?: string, body?: string) {
    return this.request<ApiResponse<ThemeReview>>(`/themes/marketplace/${slug}/reviews`, {
      method: 'POST',
      body: JSON.stringify({ rating, title, body }),
    });
  }

  // ─────────────────────────── Admin: Theme Marketplace ───────────────────────────

  async adminGetMarketplaceThemes(params?: Record<string, string>) {
    return this.request<ApiResponse<MarketplaceTheme[]>>(`/admin/themes/marketplace${this.buildQs(params)}`);
  }

  async adminReviewTheme(id: number, status: string, note?: string) {
    return this.request<ApiResponse<MarketplaceTheme>>(`/admin/themes/marketplace/${id}/review`, {
      method: 'PUT',
      body: JSON.stringify({ status, note }),
    });
  }

  // ─────────────────────────── Creator: Template Editing ───────────────────────────

  async creatorGetTemplateTree() {
    return this.request<ApiResponse<string[]>>('/creator/template-tree');
  }

  async creatorGetTemplateContext() {
    return this.request<ApiResponse<import('@/types').WorkspaceEditorContext>>('/creator/template-context');
  }

  async creatorReadTemplate(path: string) {
    return this.request<ApiResponse<{ path: string; content: string }>>(`/creator/templates/${path}`);
  }

  async creatorWriteTemplate(path: string, content: string) {
    return this.request<ApiResponse<{ path: string }>>(`/creator/templates/${path}`, {
      method: 'PUT',
      body: JSON.stringify({ content }),
    });
  }

  async creatorGetDataContext() {
    return this.request<ApiResponse<import('@/types').WorkspaceEditorContext>>('/creator/data-context');
  }

  async creatorGetDataTree() {
    return this.request<ApiResponse<string[]>>('/creator/data-tree');
  }

  async creatorReadDataFile(path: string) {
    return this.request<ApiResponse<{ path: string; content: string }>>(`/creator/data-files/${path}`);
  }

  async creatorWriteDataFile(path: string, content: string) {
    return this.request<ApiResponse<{ path: string }>>(`/creator/data-files/${path}`, {
      method: 'PUT',
      body: JSON.stringify({ content }),
    });
  }

  // ─────────────────────────── Creator: Imports ───────────────────────────

  async creatorImportUpload(file: File, sourceType: 'hugo' | 'ghost' | 'wordpress' | '') {
    const form = new FormData();
    form.append('file', file);
    if (sourceType) form.append('source_type', sourceType);
    return this.upload<ApiResponse<ImportArtifact>>('/creator/imports/upload', form);
  }

  async creatorImportCreateJob(payload: {
    source_type: 'hugo' | 'ghost' | 'wordpress';
    source_mode: 'upload_file' | 'remote_url' | 'api_pull';
    artifact_id?: number;
    options?: Record<string, unknown>;
  }) {
    return this.request<ApiResponse<ImportJob>>('/creator/imports', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  async adminGetWorkspaceVisualEditorProfile() {
    return this.request<ApiResponse<WorkspaceVisualEditorProfile>>('/admin/workspace/visual-editor');
  }

  async adminPublishWorkspaceRevision(revisionID: number) {
    return this.request<ApiResponse<{ workspace_revision_id: number; tenant_id: number; build_job_id?: number }>>(`/admin/workspace/revisions/${revisionID}/publish`, {
      method: 'POST',
    });
  }

  async adminGetContentVisualEditorProfile(id: string) {
    return this.request<ApiResponse<VisualEditorContentProfile>>(`/admin/contents/${id}/visual-editor`);
  }

  async adminPatchVisualEditorComponent(id: string, component: string, fields: Record<string, unknown>, autoSave = false) {
    return this.request<ApiResponse<VisualEditorContentProfile>>(`/admin/contents/${id}/visual-editor/components/${component}`, {
      method: 'PUT',
      body: JSON.stringify({ fields, auto_save: autoSave }),
    });
  }

  async creatorImportListJobs(params?: { page?: number; per_page?: number; status?: string; source_type?: string }) {
    const query: Record<string, string> = {};
    if (params?.page) query.page = String(params.page);
    if (params?.per_page) query.per_page = String(params.per_page);
    if (params?.status) query.status = params.status;
    if (params?.source_type) query.source_type = params.source_type;
    return this.request<ApiResponse<ImportJob[]>>(`/creator/imports${this.buildQs(query)}`);
  }

  async creatorImportGetJob(id: number) {
    return this.request<ApiResponse<ImportJob>>(`/creator/imports/${id}`);
  }

  async creatorImportGetReport(id: number) {
    // report schema is flexible in current backend implementation
    return this.request<ApiResponse<Record<string, unknown>>>(`/creator/imports/${id}/report`);
  }

  async creatorImportPreflight(
    id: number,
    payload = { scan_navigation: true, scan_media_links: true, scan_shortcodes: true }
  ) {
    return this.request<ApiResponse<Record<string, unknown>>>(`/creator/imports/${id}/preflight`, {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  async creatorImportExecute(
    id: number,
    payload: {
      confirm_token: string;
      navigation_mode?: 'replace' | 'append' | 'skip';
      slug_strategy?: 'suffix' | 'skip' | 'overwrite';
      language_strategy?: 'keep_source' | 'map' | 'default';
      default_language?: string;
      language_map?: Record<string, string>;
      import_comments?: boolean;
      import_authors?: 'map_to_current' | 'create_shadow' | 'skip';
      dry_run?: boolean;
    }
  ) {
    return this.request<ApiResponse<ImportJob>>(`/creator/imports/${id}/execute`, {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  async creatorImportCancel(id: number) {
    return this.request<ApiResponse<ImportJob>>(`/creator/imports/${id}/cancel`, {
      method: 'POST',
      body: JSON.stringify({}),
    });
  }

  async creatorImportRollback(id: number, mode: 'strict' | 'best_effort', reason: string) {
    return this.request<ApiResponse<ImportJob>>(`/creator/imports/${id}/rollback`, {
      method: 'POST',
      body: JSON.stringify({ mode, reason }),
    });
  }

  // ─────────────────────────── Admin: Creator Plans ───────────────────────────

  async adminGetCreatorPlans(status?: string) {
    const qs = status ? `?status=${status}` : '';
    return this.request<ApiResponse<CreatorPlan[]>>(`/admin/creator-plans${qs}`);
  }

  async adminCreateCreatorPlan(data: Partial<CreatorPlan>) {
    return this.request<ApiResponse<CreatorPlan>>('/admin/creator-plans', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async adminUpdateCreatorPlan(id: number, data: Partial<CreatorPlan>) {
    return this.request<ApiResponse<CreatorPlan>>(`/admin/creator-plans/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async adminUpdateCreatorPlanStatus(id: number, status: string) {
    return this.request<ApiResponse<null>>(`/admin/creator-plans/${id}/status`, {
      method: 'PUT',
      body: JSON.stringify({ status }),
    });
  }

  async adminAssignPlan(tenantId: number, planId: number, reason?: string) {
    return this.request<ApiResponse<unknown>>(`/admin/tenants/${tenantId}/assign-plan`, {
      method: 'POST',
      body: JSON.stringify({ plan_id: planId, reason: reason || '' }),
    });
  }

  async adminGetCreatorPlanCapabilities(id: number) {
    return this.request<ApiResponse<{ plan_id: number; plan_slug: string; allows: string[]; denies: string[] }>>(
      `/admin/creator-plans/${id}/capabilities`,
    );
  }

  async adminUpdateCreatorPlanCapabilities(id: number, allows: string[], denies: string[]) {
    return this.request<ApiResponse<{ plan_id: number; allows: string[]; denies: string[] }>>(
      `/admin/creator-plans/${id}/capabilities`,
      {
        method: 'PUT',
        body: JSON.stringify({ allows, denies }),
      },
    );
  }

  // ─────────────────────────── Admin: Capabilities ───────────────────────────

  async adminGetCapabilities(params?: { layer?: string; resource?: string; status?: string; page?: number; per_page?: number }) {
    const query: Record<string, string> = {};
    if (params?.layer) query.layer = params.layer;
    if (params?.resource) query.resource = params.resource;
    if (params?.status) query.status = params.status;
    if (params?.page) query.page = String(params.page);
    if (params?.per_page) query.per_page = String(params.per_page);
    return this.request<ApiResponse<CapabilityCatalog[]>>(`/admin/capabilities${this.buildQs(query)}`);
  }

  async adminCreateCapability(payload: Partial<CapabilityCatalog>) {
    return this.request<ApiResponse<CapabilityCatalog>>('/admin/capabilities', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  }

  async adminUpdateCapability(code: string, payload: Partial<CapabilityCatalog>) {
    return this.request<ApiResponse<CapabilityCatalog>>(`/admin/capabilities/${encodeURIComponent(code)}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    });
  }

  async adminGetRoleCapabilities(role: string) {
    return this.request<ApiResponse<{ role: string; allows: string[]; denies: string[] }>>(`/admin/roles/${role}/capabilities`);
  }

  async adminUpdateRoleCapabilities(role: string, data: CapabilitiesEffectSet) {
    return this.request<ApiResponse<{ role: string; allows: string[]; denies: string[] }>>(`/admin/roles/${role}/capabilities`, {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  // ─────────────────────────── Creator: Plan & Visitor Plans ───────────────────────────

  async creatorGetPlan() {
    return this.request<ApiResponse<CreatorPlanInfo>>('/creator/plan');
  }

  async creatorUpgradePlan(planId: number, returnUrl?: string) {
    return this.request<ApiResponse<{
      order_no?: string;
      amount?: number;
      currency?: string;
      checkout_url?: string;
      payment_channel?: string;
      message?: string;
    }>>('/creator/plan/upgrade', {
      method: 'POST',
      body: JSON.stringify({ plan_id: planId, return_url: returnUrl || '' }),
    });
  }

  async creatorGetPermissions(includeQuota = true, includeDenied = false) {
    return this.request<ApiResponse<CreatorPermissions>>(
      `/creator/permissions?include_quota=${includeQuota ? 'true' : 'false'}&include_denied=${includeDenied ? 'true' : 'false'}`,
    );
  }

  async creatorGetVisitorPlans() {
    return this.request<ApiResponse<VisitorPlan[]>>('/creator/visitor-plans');
  }

  async adminGetTenantVisitorPlans(tenantId: number) {
    return this.request<ApiResponse<VisitorPlan[]>>(`/admin/tenants/${tenantId}/visitor-plans`);
  }

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  async creatorCreateVisitorPlan(data: Record<string, any>) {
    return this.request<ApiResponse<VisitorPlan>>('/creator/visitor-plans', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  async creatorUpdateVisitorPlan(id: number, data: Record<string, any>) {
    return this.request<ApiResponse<VisitorPlan>>(`/creator/visitor-plans/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async creatorUpdateVisitorPlanStatus(id: number, status: string) {
    return this.request<ApiResponse<null>>(`/creator/visitor-plans/${id}/status`, {
      method: 'PUT',
      body: JSON.stringify({ status }),
    });
  }

  async creatorDeleteVisitorPlan(id: number) {
    return this.request<ApiResponse<null>>(`/creator/visitor-plans/${id}`, {
      method: 'DELETE',
    });
  }

  // ─────────────────────────── Public: Plans ───────────────────────────

  async getCreatorPlans() {
    return this.request<ApiResponse<CreatorPlan[]>>('/creator-plans');
  }

  async getVisitorPlans(slug: string) {
    return this.request<ApiResponse<VisitorPlan[]>>(`/site/${slug}/plans`);
  }

  // ─────────────────────────── Visitor: Subscriptions ───────────────────────────

  async visitorSubscribe(slug: string, planId: number) {
    return this.request<ApiResponse<Record<string, unknown>>>(`/site/${slug}/subscribe`, {
      method: 'POST',
      body: JSON.stringify({ plan_id: planId }),
    });
  }

  async getMyVisitorSubscriptions() {
    return this.request<ApiResponse<VisitorSubscription[]>>('/my-subscriptions');
  }

  async cancelMySubscription(id: number) {
    return this.request<ApiResponse<null>>(`/my-subscriptions/${id}/cancel`, {
      method: 'POST',
    });
  }

  // ─────────────────────────── Creator: Payment Settings ───────────────────────────

  async creatorGetPaymentSettings() {
    return this.request<ApiResponse<Record<string, unknown>>>('/creator/payment-settings');
  }

  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  async creatorUpdatePaymentSettings(data: Record<string, any>) {
    return this.request<ApiResponse<Record<string, unknown>>>('/creator/payment-settings', {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  // ─────────────────────────── Creator: Content Pricing ───────────────────────────

  async creatorUpdateContentPricing(contentId: string, singlePrice: number | null, currency = 'CNY') {
    return this.request<ApiResponse<{ single_price: number | null; single_currency: string }>>(
      `/creator/contents/${contentId}/pricing`,
      {
        method: 'PUT',
        body: JSON.stringify({ single_price: singlePrice, single_currency: currency }),
      },
    );
  }

  // ─────────────────────────── Visitor: Content Purchase ───────────────────────────

  async getContentPrice(slug: string, contentId: string) {
    return this.request<ApiResponse<{ content_id: number; single_price: number | null; single_currency: string; purchasable: boolean }>>(
      `/site/${slug}/content/${contentId}/price`,
    );
  }

  async purchaseContent(slug: string, contentId: string) {
    return this.request<ApiResponse<{ purchase_id: number; amount: number; currency: string; status: string; checkout_url: string }>>(
      `/site/${slug}/content/${contentId}/purchase`,
      { method: 'POST' },
    );
  }

  async checkContentPurchased(slug: string, contentId: string) {
    return this.request<ApiResponse<{ purchased: boolean; purchase_id?: number; purchased_at?: string }>>(
      `/site/${slug}/content/${contentId}/purchased`,
    );
  }

  // ─────────────────────────── Wallet (灵) ───────────────────────────

  async getMyWallet() {
    return this.request<ApiResponse<{ wallet: WalletInfo; config: LingConfig }>>('/wallet/me');
  }

  async getWalletConfig() {
    return this.request<ApiResponse<LingConfig>>('/wallet/config');
  }

  async listMyWalletTransactions(params?: { page?: number; per_page?: number; type?: string }) {
    const q = new URLSearchParams();
    if (params?.page) q.set('page', String(params.page));
    if (params?.per_page) q.set('per_page', String(params.per_page));
    if (params?.type) q.set('type', params.type);
    const qs = q.toString();
    return this.request<ApiResponse<WalletTransaction[]>>(`/wallet/me/transactions${qs ? `?${qs}` : ''}`);
  }

  async createRecharge(data: { ling_amount: number; payment_channel: string; return_url?: string }) {
    return this.request<ApiResponse<RechargeOrder>>('/wallet/recharge', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async getRechargeStatus(orderNo: string) {
    return this.request<ApiResponse<RechargeOrder>>(`/wallet/recharge/${orderNo}`);
  }

  // ─────────────────────────── Creator: Earnings & Withdrawals ───────────────────────────

  async creatorGetEarnings() {
    return this.request<ApiResponse<{ earnings: CreatorEarnings; config: Record<string, unknown> }>>('/creator/earnings');
  }

  async creatorListEarningRecords(params?: { page?: number; per_page?: number; type?: string }) {
    const q = new URLSearchParams();
    if (params?.page) q.set('page', String(params.page));
    if (params?.per_page) q.set('per_page', String(params.per_page));
    if (params?.type) q.set('type', params.type);
    const qs = q.toString();
    return this.request<ApiResponse<EarningRecord[]>>(`/creator/earnings/records${qs ? `?${qs}` : ''}`);
  }

  async creatorCreateWithdrawal(data: { ling_amount: number; payment_channel?: string; payment_account?: string }) {
    return this.request<ApiResponse<WithdrawalRequest>>('/creator/withdraw', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async creatorListWithdrawals(params?: { page?: number; per_page?: number; status?: string }) {
    const q = new URLSearchParams();
    if (params?.page) q.set('page', String(params.page));
    if (params?.per_page) q.set('per_page', String(params.per_page));
    if (params?.status) q.set('status', params.status);
    const qs = q.toString();
    return this.request<ApiResponse<WithdrawalRequest[]>>(`/creator/withdrawals${qs ? `?${qs}` : ''}`);
  }

  // ─────────────────────────── Admin: Wallets ───────────────────────────

  async adminListWallets(params?: { page?: number; per_page?: number; search?: string }) {
    const q = new URLSearchParams();
    if (params?.page) q.set('page', String(params.page));
    if (params?.per_page) q.set('per_page', String(params.per_page));
    if (params?.search) q.set('search', params.search);
    const qs = q.toString();
    return this.request<ApiResponse<WalletInfo[]>>(`/admin/wallets${qs ? `?${qs}` : ''}`);
  }

  async adminListWithdrawals(params?: { page?: number; per_page?: number; status?: string }) {
    const q = new URLSearchParams();
    if (params?.page) q.set('page', String(params.page));
    if (params?.per_page) q.set('per_page', String(params.per_page));
    if (params?.status) q.set('status', params.status);
    const qs = q.toString();
    return this.request<ApiResponse<WithdrawalRequest[]>>(`/admin/withdrawals${qs ? `?${qs}` : ''}`);
  }

  async adminApproveWithdrawal(id: number) {
    return this.request<ApiResponse<WithdrawalRequest>>(`/admin/withdrawals/${id}/approve`, { method: 'PUT' });
  }

  async adminMarkWithdrawalPaid(id: number, payoutReference: string, payoutProof?: string) {
    return this.request<ApiResponse<WithdrawalRequest>>(`/admin/withdrawals/${id}/mark-paid`, {
      method: 'PUT',
      body: JSON.stringify({ payout_reference: payoutReference, payout_proof: payoutProof || '' }),
    });
  }

  async adminRejectWithdrawal(id: number, adminNote?: string) {
    return this.request<ApiResponse<WithdrawalRequest>>(`/admin/withdrawals/${id}/reject`, {
      method: 'PUT',
      body: JSON.stringify({ admin_note: adminNote || '' }),
    });
  }

  async adminListRechargeOrders(params?: { page?: number; per_page?: number; status?: string }) {
    const q = new URLSearchParams();
    if (params?.page) q.set('page', String(params.page));
    if (params?.per_page) q.set('per_page', String(params.per_page));
    if (params?.status) q.set('status', params.status);
    const qs = q.toString();
    return this.request<ApiResponse<RechargeOrder[]>>(`/admin/recharge-orders${qs ? `?${qs}` : ''}`);
  }

  async adminGetLingConfig() {
    return this.request<ApiResponse<LingConfig>>('/admin/ling-config');
  }

  async adminUpdateLingConfig(data: Partial<LingConfig>) {
    return this.request<ApiResponse<LingConfig>>('/admin/ling-config', {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }
  // ─────────────────────────── Member labels / newsletters ───────────────────────────

  async creatorListMemberLabels() {
    return this.request<ApiResponse<MemberLabel[]>>('/creator/member-labels');
  }

  async creatorCreateMemberLabel(data: { name: string; color?: string }) {
    return this.request<ApiResponse<MemberLabel>>('/creator/member-labels', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async creatorDeleteMemberLabel(id: number) {
    return this.request<ApiResponse<null>>(`/creator/member-labels/${id}`, { method: 'DELETE' });
  }

  async creatorListMemberDirectory(params?: { page?: number; per_page?: number; search?: string; label_id?: number }) {
    const q = new URLSearchParams();
    if (params?.page) q.set('page', String(params.page));
    if (params?.per_page) q.set('per_page', String(params.per_page));
    if (params?.search) q.set('search', params.search);
    if (params?.label_id) q.set('label_id', String(params.label_id));
    const qs = q.toString();
    return this.request<ApiResponse<{ items: MemberRow[]; total: number; page: number; per_page: number }>>(
      `/creator/member-directory${qs ? `?${qs}` : ''}`,
    );
  }

  async creatorSetMemberLabels(userId: number, labelIds: number[]) {
    return this.request<ApiResponse<null>>(`/creator/member-directory/${userId}/labels`, {
      method: 'PUT',
      body: JSON.stringify({ label_ids: labelIds }),
    });
  }

  async creatorListNewsletters() {
    return this.request<ApiResponse<NewsletterCampaign[]>>('/creator/newsletters');
  }

  async creatorCreateNewsletter(data: { subject: string; body_html: string; audience_type: string; label_id?: number; segment_id?: number }) {
    return this.request<ApiResponse<NewsletterCampaign>>('/creator/newsletters', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async creatorSendNewsletter(id: number) {
    return this.request<ApiResponse<NewsletterCampaign>>(`/creator/newsletters/${id}/send`, { method: 'POST' });
  }

  async creatorExportMembers(): Promise<Blob> {
    const headers: Record<string, string> = { ...this.getTenantForwardHeaders() };
    const token = this.getToken();
    if (token) headers['Authorization'] = `Bearer ${token}`;
    if (typeof window !== 'undefined') {
      const t = window.localStorage.getItem('active_tenant_id');
      if (t) headers['X-Tenant-ID'] = t;
    }
    const res = await fetch(`${API_BASE}/creator/member-directory/export`, { headers });
    if (!res.ok) throw new ApiError(res.status, '导出失败', []);
    return res.blob();
  }

  async creatorImportMembers(file: File) {
    const form = new FormData();
    form.append('file', file);
    return this.upload<ApiResponse<MemberImportSummary>>('/creator/member-directory/import', form);
  }

  async creatorListMemberWebhooks() {
    return this.request<ApiResponse<MemberWebhook[]>>('/creator/member-webhooks');
  }

  async creatorCreateMemberWebhook(data: { url: string; secret: string; events: string[] }) {
    return this.request<ApiResponse<MemberWebhook>>('/creator/member-webhooks', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async creatorUpdateMemberWebhook(id: number, data: { url?: string; secret?: string; events?: string[]; active?: boolean }) {
    return this.request<ApiResponse<MemberWebhook>>(`/creator/member-webhooks/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async creatorDeleteMemberWebhook(id: number) {
    return this.request<ApiResponse<null>>(`/creator/member-webhooks/${id}`, { method: 'DELETE' });
  }

  async creatorTestMemberWebhook(id: number) {
    return this.request<ApiResponse<{ message: string }>>(`/creator/member-webhooks/${id}/test`, { method: 'POST' });
  }

  async creatorListMemberSegments() {
    return this.request<ApiResponse<MemberSegment[]>>('/creator/member-segments');
  }

  async creatorCreateMemberSegment(data: { name: string; rules: Record<string, unknown> }) {
    return this.request<ApiResponse<MemberSegment>>('/creator/member-segments', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async creatorDeleteMemberSegment(id: number) {
    return this.request<ApiResponse<null>>(`/creator/member-segments/${id}`, { method: 'DELETE' });
  }

  async creatorListMemberWebhookDeliveries(params?: { webhook_id?: number; status?: string; page?: number; per_page?: number }) {
    const q = new URLSearchParams();
    if (params?.webhook_id) q.set('webhook_id', String(params.webhook_id));
    if (params?.status) q.set('status', params.status);
    if (params?.page) q.set('page', String(params.page));
    if (params?.per_page) q.set('per_page', String(params.per_page));
    const qs = q.toString();
    return this.request<ApiResponse<{ items: MemberWebhookDelivery[]; total: number }>>(
      `/creator/member-webhook-deliveries${qs ? `?${qs}` : ''}`,
    );
  }

  async creatorRetryMemberWebhookDelivery(id: number) {
    return this.request<ApiResponse<{ message: string }>>(`/creator/member-webhook-deliveries/${id}/retry`, { method: 'POST' });
  }

  async creatorUpdateMemberSegment(id: number, data: { name: string; rules: Record<string, unknown> }) {
    return this.request<ApiResponse<MemberSegment>>(`/creator/member-segments/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  async creatorCountMemberSegment(id: number) {
    return this.request<ApiResponse<{ count: number }>>(`/creator/member-segments/${id}/count`);
  }

  async creatorPreviewMemberSegment(rules: Record<string, unknown>) {
    return this.request<ApiResponse<{ count: number }>>('/creator/member-segments/preview', {
      method: 'POST',
      body: JSON.stringify({ rules }),
    });
  }

  async creatorMemberAnalytics(days = 30) {
    return this.request<ApiResponse<MemberAnalytics>>(`/creator/member-analytics?days=${days}`);
  }

}

export class ApiError extends Error {
  code: number;
  errors?: Array<{ field: string; reason: string }>;

  constructor(code: number, message: string, errors?: Array<{ field: string; reason: string }>) {
    super(message);
    this.code = code;
    this.errors = errors;
  }




}

export const api = new ApiClient();
