import type {
  User,
  AuthTokens,
  Content,
  Category,
  Tag,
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
  DashboardStats,
  MarkdownContent,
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
  MarketplaceTheme,
  ThemeReview,
  ThemeInstallation,
} from '@/types';

const API_BASE = process.env.NEXT_PUBLIC_API_BASE || '/api/v1';

class ApiClient {
  private token: string | null = null;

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
      ...(options.headers as Record<string, string>),
    };

    const token = this.getToken();
    if (token) {
      headers['Authorization'] = `Bearer ${token}`;
    }

    const res = await fetch(`${API_BASE}${path}`, { ...options, headers });

    if (!res.ok && res.status === 401) {
      // Token expired — try to refresh
      const refreshed = await this.tryRefresh();
      if (refreshed) {
        headers['Authorization'] = `Bearer ${this.token}`;
        const retryRes = await fetch(`${API_BASE}${path}`, { ...options, headers });
        const retryData = await retryRes.json();
        if (retryData.code !== 0) {
          throw new ApiError(retryData.code, retryData.message, retryData.errors);
        }
        return retryData;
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

  /** Upload helper — does NOT set Content-Type (browser adds multipart boundary automatically) */
  private async upload<T>(path: string, formData: FormData): Promise<T> {
    const headers: Record<string, string> = {};
    const token = this.getToken();
    if (token) headers['Authorization'] = `Bearer ${token}`;

    const res = await fetch(`${API_BASE}${path}`, {
      method: 'POST',
      headers,
      body: formData,
    });
    const data = await res.json();
    if (data.code !== 0) throw new ApiError(data.code, data.message, data.errors);
    return data;
  }

  /** Try silent token refresh */
  private async tryRefresh(): Promise<boolean> {
    try {
      const rt = typeof window !== 'undefined' ? localStorage.getItem('refresh_token') : null;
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

  async logout() {
    const rt = typeof window !== 'undefined' ? localStorage.getItem('refresh_token') : null;
    return this.request<ApiResponse<null>>('/auth/logout', {
      method: 'POST',
      body: JSON.stringify({ refresh_token: rt }),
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
    return this.request<ApiResponse<{ id: number; order_no: string; amount: number }>>('/orders', {
      method: 'POST',
      body: JSON.stringify({ product_id: productId, payment_channel: paymentChannel }),
    });
  }

  // ─────────────────────────── Categories & Tags (public) ───────────────────────────

  async getCategories() {
    return this.request<ApiResponse<Category[]>>('/categories');
  }

  async getTags() {
    return this.request<ApiResponse<Tag[]>>('/tags');
  }

  // ═══════════════════════════ ADMIN ═══════════════════════════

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
    return this.request<ApiResponse<Content>>(`/admin/contents/${id}/status`, {
      method: 'PUT',
      body: JSON.stringify({ status, scheduled_at: scheduledAt }),
    });
  }

  async adminDeleteContent(id: string) {
    return this.request<ApiResponse<null>>(`/admin/contents/${id}`, { method: 'DELETE' });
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
    return this.request<ApiResponse<{ content: Content; markdown: string }>>(`/admin/contents/${id}/preview${qs}`);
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

  // ─────────────────────────── Admin Categories ───────────────────────────

  async adminCreateCategory(data: { name: string; slug?: string; parent_id?: number }) {
    return this.request<ApiResponse<Category>>('/admin/categories', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }

  async adminUpdateCategory(id: number, data: { name: string; slug?: string }) {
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

  async adminDeleteComment(id: number) {
    return this.request<ApiResponse<null>>(`/admin/comments/${id}`, { method: 'DELETE' });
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

  // ─────────────────────────── Admin Build ───────────────────────────

  async adminTriggerBuild(fullRebuild: boolean, contentIds?: number[]) {
    return this.request<ApiResponse<{ build_id: string; status: string }>>('/internal/build', {
      method: 'POST',
      body: JSON.stringify({ full_rebuild: fullRebuild, content_ids: contentIds || [] }),
    });
  }

  async adminPurgeCache(keys?: string[]) {
    return this.request<ApiResponse<null>>('/internal/cache-purge', {
      method: 'POST',
      body: JSON.stringify({ keys: keys || [], purge_all: !keys || keys.length === 0 }),
    });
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
    return this.request<ApiResponse<Content>>(`/creator/contents/${id}/status`, {
      method: 'PUT',
      body: JSON.stringify({ status }),
    });
  }

  async creatorDeleteContent(id: string) {
    return this.request<ApiResponse<null>>(`/creator/contents/${id}`, { method: 'DELETE' });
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

  async creatorGetVersions(id: string) {
    return this.request<ApiResponse<ContentVersion[]>>(`/creator/contents/${id}/versions`);
  }

  async creatorRollbackVersion(id: string, version: number) {
    return this.request<ApiResponse<Content>>(`/creator/contents/${id}/rollback`, {
      method: 'POST',
      body: JSON.stringify({ version }),
    });
  }

  async creatorGetStats() {
    return this.request<ApiResponse<CreatorStats>>('/creator/stats');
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

  async getPublicSite(slug: string) {
    return this.request<ApiResponse<Record<string, unknown>>>(`/site/${slug}`);
  }

  async getPublicSiteContents(slug: string, page = 1, perPage = 20, type?: string) {
    let url = `/site/${slug}/contents?page=${page}&per_page=${perPage}`;
    if (type) url += `&type=${type}`;
    return this.request<ApiResponse<Content[]>>(url);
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

  async creatorReadTemplate(path: string) {
    return this.request<ApiResponse<{ path: string; content: string }>>(`/creator/templates/${path}`);
  }

  async creatorWriteTemplate(path: string, content: string) {
    return this.request<ApiResponse<{ path: string }>>(`/creator/templates/${path}`, {
      method: 'PUT',
      body: JSON.stringify({ content }),
    });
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
