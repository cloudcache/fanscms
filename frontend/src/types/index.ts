export interface User {
  id: string;
  username: string;
  email: string;
  display_name: string;
  avatar_url: string;
  status: string;
  roles: string[];
  created_at: string;
}

export interface AuthTokens {
  access_token: string;
  refresh_token: string;
  expires_in: number;
}

export interface Content {
  id: string;
  tenant_id?: number;
  title: string;
  slug: string;
  excerpt?: string;
  cover_image_url?: string;
  author?: Author;
  type: string;
  content_kind?: 'article' | 'text_post' | 'photo' | 'video';
  status: string;
  render_mode: string;
  visibility: string;
  language: string;
  version: number;
  published_at?: string;
  created_at: string;
  updated_at: string;
  categories?: Category[];
  tags?: Tag[];
  // Populated on editor reads so saves don't wipe existing taxonomy.
  category_ids?: number[];
  tag_ids?: number[];
  reaction_counts?: { like: number; dislike: number };
  comment_count?: number;
  reading_time?: number;
  body?: string;
  admin_note?: string;
  access_policy?: string;
  pricing_rule?: string;
  single_price?: number | null;
  single_currency?: string;
  // Hugo front matter `layout` slug (theme-specific). Empty = default lookup.
  layout?: string;
  // Theme-specific front matter (JSON object stringified).
  meta_json?: string;
  workspace_revision_id?: number;
  media?: Media[];
}

export interface Author {
  id: string;
  username: string;
  display_name: string;
  avatar_url: string;
}

export interface Category {
  id: number;
  name: string;
  slug: string;
  tenant_id?: number;
  tenant_slug?: string;
  parent_id?: number;
  description?: string;
  sort_order: number;
  show_in_menu?: boolean;
  children?: Category[];
}

export interface Tag {
  id: number;
  name: string;
  slug: string;
  tenant_id?: number;
  tenant_slug?: string;
}

// Editorial curation (featured / recommended / pinned) — report 11 §C.
export type CurationKind = 'featured' | 'recommended' | 'pinned';
export type CurationScopeType = 'global' | 'category' | 'tag';

export interface CurationItem {
  kind: CurationKind;
  scope_type: CurationScopeType;
  scope_id?: number;   // creator scope: local category/tag id
  scope_key?: string;  // slug for the scope term ('' for global)
  sort_order?: number;
}

export interface CurationEntry extends CurationItem {
  id: number;
  content_id: number;
  owner_type: 'creator' | 'platform';
  tenant_id: number;
}

// Tenant collaborators (report 11 §B).
export type MemberRole = 'admin' | 'editor' | 'author';

export interface TenantMember {
  id: number;
  tenant_id: number;
  user_id: number;
  role: MemberRole;
  status: 'active' | 'suspended' | 'revoked';
  username?: string;
  email?: string;
  created_at: string;
}

export interface TenantMemberInvite {
  id: number;
  tenant_id: number;
  email: string;
  role: MemberRole;
  status: 'pending' | 'accepted' | 'revoked' | 'expired';
  expires_at: string;
  created_at: string;
}

export interface InviteInfo {
  site_name: string;
  email: string;
  role: MemberRole;
  valid: boolean;
}

export interface TenantRef {
  tenant_id: number;
  slug: string;
  name: string;
  role: string; // "owner" or member role
}

// Git-sync binding (report 11 §Git binding).
export interface GitConfig {
  repo_url?: string | null;
  branch: string;
  sync_enabled: boolean;
  has_secret: boolean;
  last_synced_at?: string | null;
  last_commit?: string | null;
  webhook_url: string;
}

export interface Comment {
  id: number;
  content_id: number;
  user_id?: number;
  guest_name?: string;
  body: string;
  status: string;
  created_at: string;
  author?: Author;
}

export interface SubscriptionProduct {
  id: number;
  name: string;
  description?: string;
  type: 'one_time' | 'recurring';
  price: number;
  currency: string;
  duration_days?: number;
  billing_cycle?: string;
  tier: string;
  status: string;
}

export interface Subscription {
  id: number;
  product: SubscriptionProduct;
  status: string;
  tier: string;
  started_at?: string;
  expires_at?: string;
}

export interface UserAccessInfo {
  is_logged_in: boolean;
  has_recurring: boolean;
  has_one_time: boolean;
  tier: string;
  remaining_days: number;
}

export interface ApiResponse<T> {
  code: number;
  message: string;
  data: T;
  meta?: {
    page: number;
    per_page: number;
    total: number;
  };
}

export interface Reaction {
  type: 'like' | 'dislike' | null;
}

// Admin types
export interface AdminUser {
  id: string;
  username: string;
  email: string;
  display_name: string;
  avatar_url: string;
  status: 'active' | 'disabled' | 'banned';
  roles: string[];
  login_fail_count: number;
  last_login_at?: string;
  created_at: string;
}

export interface Media {
  id: string;       // UUID string (backend sends uuid as "id")
  filename: string;
  storage_path: string;
  public_url: string;
  mime_type: string;
  file_size: number;
  width?: number;
  height?: number;
  duration_ms?: number;
  metadata_json?: string;
  alt_text?: string;
  access_level: string;
  uploader_id: number;
  created_at: string;
}

export type ComposeAction = 'text_post' | 'photo' | 'video';

export interface ComposeContentPayload {
  action: ComposeAction;
  title?: string;
  body?: string;
  media_ids?: string[];
  status?: 'draft' | 'published';
  visibility?: string;
  language?: string;
}

export interface Order {
  id: number;
  order_no: string;
  user_id: number;
  product_id: number;
  product?: SubscriptionProduct;
  amount: number;
  currency: string;
  status: 'pending' | 'paid' | 'failed' | 'cancelled' | 'refunded';
  payment_channel?: string;
  paid_at?: string;
  created_at: string;
}

export interface AuditLog {
  id: number;
  operator_id: number;
  operator_name: string;
  action: string;
  resource_type: string;
  resource_id: string;
  old_value?: string;
  new_value?: string;
  ip: string;
  user_agent: string;
  created_at: string;
}

export interface SiteConfig {
  id: number;
  config_key: string;
  config_value: string;
  value_type: 'string' | 'int' | 'bool' | 'json';
  description?: string;
  updated_at: string;
}

export interface ContentVersion {
  id: number;
  content_id: number;
  version: number;
  title: string;
  content_hash: string;
  changed_by: number;
  change_note?: string;
  created_at: string;
}

export interface AdminComment extends Comment {
  content_title?: string;
  content_slug?: string;
  ip?: string;
  user_agent?: string;
}

export interface DashboardStats {
  total_users: number;
  total_contents: number;
  total_comments: number;
  total_orders: number;
  recent_contents: Content[];
  recent_comments: Comment[];
}

export interface MarkdownContent {
  content: string;
}

export interface VisualEditorFieldRef {
  name: string;
  source: string;
  type: string;
}

export interface VisualEditorComponent {
  id: string;
  kind: string;
  editor: string;
  enabled: boolean;
  editable: boolean;
  source_layer: string;
  source_path?: string;
  fields: VisualEditorFieldRef[];
  paid_block_count?: number;
  metadata?: Record<string, unknown>;
}

export interface VisualEditorBlock {
  id: string;
  kind: string;
  order: number;
  label: string;
  editable: boolean;
  marker?: string;
  metadata?: Record<string, unknown>;
}

export interface VisualEditorContentProfile {
  content_id: string;
  workspace_revision_id?: number;
  logical_path?: string;
  bundle_kind?: string;
  section_path?: string;
  layout?: string;
  route_path?: string;
  components: VisualEditorComponent[];
  blocks?: VisualEditorBlock[];
}

export interface WorkspaceVisualEditorProfile {
  workspace_revision_id?: number;
  preview_url?: string;
  capability_tier: string;
  target_mode: string;
  workspace_status?: string;
  editable_surfaces: string[];
  visual_components: string[];
  workspace_profile?: Record<string, unknown>;
}

export interface UploadResult {
  url: string;
  filename: string;
  size: number;
  mime_type: string;
}

export interface Theme {
  dir_name: string;  // filesystem directory name — used for activate/delete API calls
  name: string;
  version: string;
  description: string;
  author: string;
  license?: string;
  screenshot_url?: string;
  is_active: boolean;
  active?: boolean;  // backend may return "active" instead of "is_active"; normalized in UI
  params?: Record<string, unknown>;
  source?: 'platform' | 'marketplace';
  market_id?: number;
  status?: string;
  pricing?: string;
  installs?: number;
}

export interface TemplateFile {
  name: string;
  path: string;
  type: 'file' | 'directory';
  children?: TemplateFile[];
  size?: number;
  modified_at?: string;
}

export interface BuildRecord {
  build_id: string;
  type: 'full' | 'incremental';
  status: 'queued' | 'building' | 'success' | 'failed';
  triggered_by: string;
  pages_built: number;
  duration_ms: number;
  errors: string[];
  created_at: string;
  completed_at?: string;
}

export interface BuildJob {
  id: number;
  tenant_id: number;
  status: 'queued' | 'running' | 'success' | 'failed' | 'mq_failed' | 'cancelled';
  reason: string;
  full_rebuild: boolean;
  pages_built?: number;
  duration_ms?: number;
  created_at: string;
  started_at?: string;
  finished_at?: string;
  error_log?: string;
  diagnostics_json?: string;
  error_file?: string;
  error_line?: number;
  git_mode?: string;
  retry_count?: number;
  max_retry?: number;
}

export interface BuildStats {
  last_build_at?: string;
  last_duration_ms?: number;
  total_pages?: number;
  output_size_bytes?: number;
}

export interface CreatorApplication {
  id: number;
  user_id: number;
  status: 'pending' | 'approved' | 'rejected';
  application_text: string;
  portfolio_urls: string[];
  reviewer_id?: number;
  review_note?: string;
  reviewed_at?: string;
  created_at: string;
  user?: Author;
  reviewer?: Author;
}

export interface CreatorInvitation {
  id: number;
  code: string;
  created_by: number;
  used_by?: number;
  max_uses: number;
  use_count: number;
  expires_at?: string;
  created_at: string;
  creator?: Author;
  used_by_user?: Author;
}

export interface CreatorStats {
  post_count: number;
  total_views: number;
  total_likes_received: number;
  follower_count: number;
  following_count: number;
}

export interface CreatorDashboard {
  stats: CreatorStats;
  recent_contents: Content[];
}

export interface UserProfile {
  id: string;
  username: string;
  display_name: string;
  avatar_url: string;
  bio?: string;
  is_creator: boolean;
  follower_count: number;
  following_count: number;
  post_count: number;
  created_at: string;
}

// ─────────────────────────── Tenant / Sub-site ───────────────────────────

export interface Tenant {
  id: number;
  uuid: string;
  creator_id: number;
  slug: string;
  platform_subdomain?: string;
  name: string;
  tagline?: string;
  description?: string;
  logo_url?: string;
  favicon_url?: string;
  cover_url?: string;
  accent_color: string;
  theme_mode: 'platform' | 'marketplace' | 'custom';
  theme_engine: 'go';
  theme_id?: number;
  theme_name: string;
  theme_params?: string;
  custom_css?: string;
  git_repo_url?: string;
  git_branch: string;
  git_sync_enabled: boolean;
  plan: string;
  plan_id?: number;
  plan_expires_at?: string;
  status: 'active' | 'suspended' | 'closed';
  language: string;
  timezone: string;
  locale: string;
  per_page: number;
  content_moderation: 'inherit' | 'required' | 'off';
  comment_moderation: 'inherit' | 'required' | 'off';
  suspend_reason?: string;
  suspend_message?: string;
  settings?: string;
  default_domain?: string;
  default_site_url?: string;
  creator_profile_url?: string;
  domains?: TenantDomain[];
  creator?: { id: number; username: string; display_name: string; avatar_url: string };
  created_at: string;
  updated_at: string;
}

export interface TenantDomain {
  id: number;
  tenant_id: number;
  domain: string;
  is_primary: boolean;
  verify_token: string;
  verify_record_type?: string;
  verify_record_name?: string;
  verify_record_value?: string;
  ssl_status: 'pending' | 'verifying' | 'provisioning' | 'active' | 'failed';
  verified_at?: string;
  last_check_at?: string;
  created_at: string;
  updated_at: string;
}

export interface PlatformTheme {
  dir_name: string;     // filesystem directory slug — use this as theme_name when activating
  name: string;         // human-readable display name
  description?: string;
  author?: string;
  version?: string;
  engine_type: 'go' | 'hugo';  // build engine — shown in UI, used to set theme_engine on activate
}

export interface MarketplaceTheme {
  id: number;
  uuid: string;
  name: string;
  slug: string;
  description?: string;
  long_description?: string;
  author_id?: number;
  author_name: string;
  version: string;
  engine_type: 'go' | 'hugo';
  source_format: 'native' | 'hugo' | 'ghost';
  category: string;
  tags?: string;
  pricing: 'free' | 'paid' | 'freemium';
  price: number;
  currency: string;
  screenshots?: string;
  preview_url?: string;
  demo_url?: string;
  features?: string;
  install_count: number;
  rating_avg: number;
  rating_count: number;
  status: string;
  published_at?: string;
  created_at: string;
}

export interface ThemeReview {
  id: number;
  theme_id: number;
  user_id: number;
  rating: number;
  title?: string;
  body?: string;
  created_at: string;
  user?: Author;
}

export interface ThemeInstallation {
  id: number;
  tenant_id: number;
  theme_id: number;
  version: string;
  installed_at: string;
  uninstalled_at?: string;
  theme?: MarketplaceTheme;
}

export interface NavigationItem {
  label: string;
  url: string;
}

export interface WorkspaceEditorContext {
  scope: 'platform' | 'tenant';
  tenant_id?: number;
  tenant_slug?: string;
  theme_mode: string;
  theme_name: string;
  revision_id?: number;
  parent_revision_id?: number;
  editor_target: string;
}

// ─────────────────────────── Creator Plans ───────────────────────────

export interface PlanFeatures {
  storage_mb: number;
  custom_domains: number;
  visitor_plans: number;
  custom_pages: number;
  collaborators: number;
  /** 0 = inherit global site_config default, -1 = unlimited, N = explicit MB cap */
  max_import_size_mb: number;
  /** 0 = inherit global site_config default, -1 = unlimited, N = explicit MB cap */
  max_media_size_mb: number;
  custom_payment: boolean;
  custom_ads: boolean;
  custom_branding: boolean;
  paid_themes: boolean;
  api_access: boolean;
  priority_build: boolean;
  multi_language: boolean;
}

export interface CreatorPlan {
  id: number;
  name: string;
  slug: string;
  description?: string;
  price: number;
  currency: string;
  billing_cycle: 'monthly' | 'quarterly' | 'yearly' | 'lifetime' | 'free';
  trial_days: number;
  features: string | PlanFeatures; // JSON string from backend, parsed on frontend
  sort_order: number;
  is_default: boolean;
  highlight: boolean;
  status: 'active' | 'inactive' | 'archived';
  created_at: string;
  updated_at: string;
}

export interface CreatorPlanInfo {
  plan: CreatorPlan;
  features: PlanFeatures;
  usage: Record<string, number>;
  subscription?: {
    id: number;
    status: string;
    started_at: string;
    expires_at?: string;
    canceled_at?: string;
  };
}

export interface CreatorPermissions {
  plan: {
    id: number;
    name: string;
    slug: string;
  };
  menus: string[];
  actions: string[];
  data_scopes: Record<string, string>;
  quota?: Record<
    string,
    {
      current: number;
      limit: number;
      allowed: boolean;
    }
  >;
  denied?: string[];
}

export interface CapabilityCatalog {
  id: number;
  code: string;
  name: string;
  layer: 'menu' | 'data' | 'action';
  resource: string;
  operation: string;
  scope?: 'self' | 'tenant' | 'global' | 'all';
  quota_key?: string;
  description?: string;
  status: 'active' | 'inactive';
  created_at: string;
  updated_at: string;
}

export interface CapabilitiesEffectSet {
  allows: string[];
  denies: string[];
}

// ─────────────────────────── Creator Imports ───────────────────────────

export interface ImportArtifact {
  id: number;
  job_id?: number;
  storage_path: string;
  original_name: string;
  mime_type?: string;
  size_bytes: number;
  sha256: string;
  detected_type: 'hugo' | 'ghost' | 'wordpress' | 'unknown';
  created_at: string;
}

export interface ImportJob {
  id: number;
  tenant_id: number;
  source_type: 'hugo' | 'ghost' | 'wordpress';
  source_mode: 'upload_file' | 'remote_url' | 'api_pull';
  status:
    | 'draft'
    | 'preflight_running'
    | 'preflight_failed'
    | 'ready'
    | 'running'
    | 'completed'
    | 'failed'
    | 'canceled'
    | 'rolled_back';
  artifact_id?: number;
  options_json?: string;
  summary_json?: string;
  error_message?: string;
  created_by: number;
  started_at?: string;
  finished_at?: string;
  created_at: string;
  updated_at: string;
}

export interface VisitorPlan {
  id: number;
  tenant_id: number;
  name: string;
  slug: string;
  description?: string;
  price: number;
  currency: string;
  billing_cycle: 'monthly' | 'quarterly' | 'yearly' | 'lifetime' | 'free';
  trial_days: number;
  access_scope: 'all' | 'tagged';
  access_filter?: string;
  tier_level: number;
  sort_order: number;
  highlight: boolean;
  status: 'active' | 'inactive' | 'archived';
  created_at: string;
  updated_at: string;
}

export interface VisitorSubscription {
  id: number;
  tenant_id: number;
  user_id: number;
  plan_id: number;
  order_id?: number;
  status: 'active' | 'trialing' | 'grace_period' | 'expired' | 'canceled' | 'past_due';
  started_at: string;
  expires_at?: string;
  canceled_at?: string;
  trial_ends_at?: string;
  created_at: string;
  updated_at: string;
  plan?: VisitorPlan;
}

export interface ContentPurchase {
  id: number;
  tenant_id: number;
  content_id: number;
  user_id: number;
  order_id?: number;
  amount: number;
  currency: string;
  status: 'pending_payment' | 'completed' | 'refunded';
  purchased_at: string;
  created_at: string;
}

export interface ContentPrice {
  content_id: number;
  single_price: number | null;
  single_currency: string;
  purchasable: boolean;
}

// ─── Wallet (灵) ──────────────────────────────────────────────────────────────

export interface LingConfig {
  name: string;
  symbol: string;
  exchange_rate: number;
  min_recharge: number;
  max_recharge: number;
  creator_fee_rate: number;
  withdrawal_fee_rate: number;
  min_withdrawal: number;
  withdrawal_require_approval: boolean;
  withdrawal_auto_threshold: number;
  visitor_pay_with_ling: boolean;
}

export interface WalletInfo {
  id: number;
  user_id: number;
  balance: number;
  total_recharged: number;
  total_spent: number;
  created_at: string;
  updated_at: string;
  username?: string;
  email?: string;
}

export interface WalletTransaction {
  id: number;
  user_id: number;
  amount: number;
  balance_after: number;
  type: string;
  ref_type: string;
  ref_id: number;
  remark: string;
  created_at: string;
}

export interface RechargeOrder {
  id: number;
  order_no: string;
  user_id: number;
  fiat_amount: number;
  fiat_currency: string;
  ling_amount: number;
  exchange_rate: number;
  payment_channel?: string;
  provider_ref?: string;
  status: 'pending' | 'paid' | 'failed' | 'cancelled';
  paid_at?: string;
  created_at: string;
  checkout_url?: string;
}

export interface CreatorEarnings {
  id: number;
  creator_id: number;
  tenant_id: number;
  total_earned_ling: number;
  available_ling: number;
  frozen_ling: number;
  total_platform_fee: number;
  total_withdrawn_ling: number;
  created_at: string;
  updated_at: string;
}

export interface EarningRecord {
  id: number;
  creator_id: number;
  tenant_id: number;
  amount: number;
  type: string;
  ref_type: string;
  ref_id: number;
  platform_fee: number;
  remark: string;
  created_at: string;
}

export interface WithdrawalRequest {
  id: number;
  creator_id: number;
  tenant_id: number;
  ling_amount: number;
  exchange_rate: number;
  fiat_amount_gross: number;
  withdrawal_fee_rate: number;
  withdrawal_fee_fiat: number;
  fiat_amount_net: number;
  fiat_currency: string;
  payment_channel?: string;
  payment_account?: string;
  status: 'pending' | 'approved' | 'rejected' | 'processing' | 'completed';
  auto_approved: boolean;
  admin_note?: string;
  processed_by?: number;
  processed_at?: string;
  payout_reference?: string;
  payout_proof?: string;
  paid_at?: string;
  created_at: string;
  updated_at: string;
  tenant_slug?: string;
  tenant_name?: string;
  creator_username?: string;
}

export interface MemberLabel {
  id: number;
  tenant_id?: number;
  name: string;
  slug: string;
  color?: string;
}

export interface MemberRow {
  user_id: number;
  username: string;
  email: string;
  display_name: string;
  subscription_status: string;
  plan_name: string;
  expires_at?: string;
  labels: MemberLabel[];
}

export interface NewsletterCampaign {
  id: number;
  subject: string;
  body_html: string;
  audience_type: string;
  label_id?: number;
  status: string;
  recipient_count: number;
  sent_count: number;
  failed_count: number;
  created_at: string;
  sent_at?: string;
}

export interface MemberImportSummary {
  created: number;
  updated: number;
  subscribed: number;
  labels_assigned: number;
  skipped: number;
  errors: string[];
}

export interface MemberWebhook {
  id: number;
  url: string;
  events: string[];
  active: boolean;
  created_at: string;
}

export interface MemberSegment {
  id: number;
  name: string;
  slug: string;
  rules: Record<string, unknown>;
  created_at: string;
}

export interface MemberWebhookDelivery {
  id: number;
  webhook_id: number;
  event: string;
  status: string;
  attempts: number;
  last_error?: string;
  next_attempt_at?: string;
  delivered_at?: string;
  created_at: string;
}

export interface MemberAnalytics {
  days: number;
  total_members: number;
  active_members: number;
  new_members: number;
  growth: Array<{ date: string; new: number }>;
  attribution: Array<{ source: string; count: number }>;
  plans: Array<{ plan_name: string; count: number }>;
  statuses: Array<{ status: string; count: number }>;
  newsletter: { sent: number; opened: number; open_rate: number; campaigns_sent: number };
}
