'use client';

import { useState, useEffect } from 'react';
import Link from 'next/link';
import { api } from '@/lib/api';
import type { CreatorStats, CreatorPlanInfo, CreatorPermissions, Content, Tenant, ApiResponse } from '@/types';
import {
  Eye,
  Heart,
  MessageCircle,
  Users,
  BarChart3,
  TrendingUp,
  Zap,
  Globe,
  ArrowRight,
  AlertCircle,
  CheckCircle,
  XCircle,
  Save,
  Loader2,
} from 'lucide-react';

// ── Analytics integration card ───────────────────────────────────────────────
//
// Folded in from the now-removed /creator/settings/integrations page.
// Living inside the growth center keeps the closed loop tight: the analytics
// data the creator looks at every day comes from the same place where they
// configure where it's pulled from.

function AnalyticsConfigCard() {
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState('');
  const [errorFlag, setErrorFlag] = useState(false);

  const [gaId, setGaId] = useState('');
  const [umamiUrl, setUmamiUrl] = useState('');

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const res = (await api.creatorGetSite()) as ApiResponse<Tenant>;
        if (cancelled) return;
        const settings = res.data.settings ? JSON.parse(res.data.settings) : {};
        const a = settings.analytics || {};
        setGaId(a.ga_id || '');
        setUmamiUrl(a.umami_url || '');
      } catch {
        if (!cancelled) {
          setErrorFlag(true);
          setMessage('加载流量分析配置失败');
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => { cancelled = true; };
  }, []);

  async function handleSave() {
    setSaving(true);
    setMessage('');
    setErrorFlag(false);
    try {
      const res = (await api.creatorGetSite()) as ApiResponse<Tenant>;
      const settings = res.data.settings ? JSON.parse(res.data.settings) : {};
      settings.analytics = { ga_id: gaId.trim(), umami_url: umamiUrl.trim() };
      await api.creatorUpdateSite({ settings: JSON.stringify(settings) });
      setMessage('保存成功，下一次构建生效');
    } catch (err: unknown) {
      setErrorFlag(true);
      setMessage('保存失败：' + (err instanceof Error ? err.message : '未知错误'));
    } finally {
      setSaving(false);
    }
  }

  const configured = !!(gaId || umamiUrl);

  return (
    <div className="bg-white rounded-xl border border-border p-6">
      <div className="flex items-start gap-4 mb-5">
        <div className="w-12 h-12 rounded-xl bg-blue-50 flex items-center justify-center shrink-0">
          <Globe size={24} className="text-blue-500" />
        </div>
        <div className="flex-1">
          <div className="flex items-center gap-2 mb-1">
            <h3 className="font-semibold text-text">流量分析</h3>
            {configured ? (
              <span className="text-xs text-green-700 bg-green-50 border border-green-200 px-2 py-0.5 rounded-full">
                已接入
              </span>
            ) : (
              <span className="text-xs text-amber-700 bg-amber-50 border border-amber-200 px-2 py-0.5 rounded-full">
                待配置
              </span>
            )}
          </div>
          <p className="text-sm text-text-secondary">
            接入 Google Analytics 或 Umami 后即可在站点上跟踪 PV/UV、热门内容和付费转化漏斗。
          </p>
        </div>
      </div>

      {loading ? (
        <div className="flex items-center justify-center h-24 text-text-muted">
          <Loader2 size={16} className="animate-spin mr-2" />
          加载中…
        </div>
      ) : (
        <>
          <div className="grid sm:grid-cols-2 gap-4 mb-4">
            <div>
              <label className="block text-sm font-medium text-text mb-1">Google Analytics ID</label>
              <input
                type="text"
                value={gaId}
                onChange={(e) => setGaId(e.target.value)}
                placeholder="G-XXXXXXXXXX"
                className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm focus:outline-none focus:border-primary"
              />
            </div>
            <div>
              <label className="block text-sm font-medium text-text mb-1">Umami 脚本 URL</label>
              <input
                type="url"
                value={umamiUrl}
                onChange={(e) => setUmamiUrl(e.target.value)}
                placeholder="https://analytics.example.com/script.js"
                className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm focus:outline-none focus:border-primary"
              />
            </div>
          </div>

          {message && (
            <p className={`text-sm mb-3 ${errorFlag ? 'text-red-600' : 'text-green-600'}`}>{message}</p>
          )}

          <div className="flex items-center gap-3">
            <button
              onClick={handleSave}
              disabled={saving}
              className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary-hover disabled:opacity-50 transition-colors"
            >
              {saving ? <Loader2 size={14} className="animate-spin" /> : <Save size={14} />}
              保存
            </button>
            {configured && (
              <p className="text-xs text-text-muted">配置后下一次构建即注入到站点 head</p>
            )}
          </div>
        </>
      )}
    </div>
  );
}

// ── helpers ───────────────────────────────────────────────────────────────────

function SkeletonCard() {
  return (
    <div className="bg-white rounded-xl border border-border p-5 animate-pulse">
      <div className="flex items-center gap-3">
        <div className="w-10 h-10 rounded-lg bg-bg-tertiary" />
        <div className="flex-1">
          <div className="h-3 w-16 bg-bg-tertiary rounded mb-2" />
          <div className="h-6 w-20 bg-bg-tertiary rounded" />
        </div>
      </div>
    </div>
  );
}

function formatDate(dateStr: string) {
  return new Date(dateStr).toLocaleDateString('zh-CN', {
    year: 'numeric', month: '2-digit', day: '2-digit',
  });
}

function UsageBar({ current, limit, label, unit }: { current: number; limit: number; label: string; unit: string }) {
  const unlimited = limit === -1;
  const pct = unlimited ? 0 : limit === 0 ? 100 : Math.min(100, Math.round((current / limit) * 100));
  const danger = !unlimited && pct >= 85;
  const warn = !unlimited && pct >= 60 && pct < 85;

  return (
    <div className="space-y-1">
      <div className="flex items-center justify-between text-xs">
        <span className="text-text-secondary font-medium">{label}</span>
        <span className={`font-semibold ${danger ? 'text-red-600' : warn ? 'text-amber-600' : 'text-text-muted'}`}>
          {unlimited ? `${current} / 不限` : `${current} / ${limit} ${unit}`}
        </span>
      </div>
      {!unlimited && (
        <div className="h-1.5 rounded-full bg-bg-tertiary overflow-hidden">
          <div
            className={`h-full rounded-full transition-all ${
              danger ? 'bg-red-500' : warn ? 'bg-amber-400' : 'bg-primary'
            }`}
            style={{ width: `${pct}%` }}
          />
        </div>
      )}
    </div>
  );
}

// ── stat cards config ─────────────────────────────────────────────────────────

const STAT_CONFIGS = [
  { key: 'total_views' as const, label: '总浏览量', icon: Eye, bg: 'bg-blue-50', iconColor: 'text-blue-600' },
  { key: 'total_likes_received' as const, label: '总获赞', icon: Heart, bg: 'bg-red-50', iconColor: 'text-red-600' },
  { key: 'post_count' as const, label: '总文章数', icon: BarChart3, bg: 'bg-green-50', iconColor: 'text-green-600' },
  { key: 'follower_count' as const, label: '粉丝数', icon: Users, bg: 'bg-purple-50', iconColor: 'text-purple-600' },
];

const QUOTA_KEYS: { usageKey: string; label: string; unit: string }[] = [
  { usageKey: 'storage_mb', label: '存储空间', unit: 'MB' },
  { usageKey: 'custom_domains', label: '自定义域名', unit: '个' },
  { usageKey: 'visitor_plans', label: '访客订阅方案', unit: '个' },
  { usageKey: 'custom_pages', label: '自定义页面', unit: '个' },
];

// ── page ──────────────────────────────────────────────────────────────────────

export default function CreatorStatsPage() {
  const [stats, setStats] = useState<CreatorStats | null>(null);
  const [contents, setContents] = useState<Content[]>([]);
  const [planInfo, setPlanInfo] = useState<CreatorPlanInfo | null>(null);
  const [permissions, setPermissions] = useState<CreatorPermissions | null>(null);
  const [loading, setLoading] = useState(true);
  const [planLoading, setPlanLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    async function fetchData() {
      try {
        const [statsRes, contentsRes] = await Promise.all([
          api.creatorGetStats() as Promise<ApiResponse<CreatorStats>>,
          api.creatorGetContents({ per_page: '50', status: 'published' }) as Promise<ApiResponse<Content[]>>,
        ]);
        if (cancelled) return;
        setStats(statsRes.data);
        const sorted = (contentsRes.data || []).sort((a, b) => {
          const aV = a.reaction_counts?.like ?? 0;
          const bV = b.reaction_counts?.like ?? 0;
          return bV - aV;
        });
        setContents(sorted);
      } catch (err) {
        console.error('Failed to load stats:', err);
      } finally {
        if (!cancelled) setLoading(false);
      }
    }
    fetchData();
    return () => { cancelled = true; };
  }, []);

  useEffect(() => {
    let cancelled = false;
    async function fetchPlan() {
      try {
        const [planRes, permRes] = await Promise.all([
          api.creatorGetPlan() as Promise<ApiResponse<CreatorPlanInfo>>,
          api.creatorGetPermissions(true, true) as Promise<ApiResponse<CreatorPermissions>>,
        ]);
        if (cancelled) return;
        setPlanInfo(planRes.data);
        setPermissions(permRes.data);
      } catch {
        // plan info is non-critical
      } finally {
        if (!cancelled) setPlanLoading(false);
      }
    }
    fetchPlan();
    return () => { cancelled = true; };
  }, []);

  const denied = permissions?.denied ?? [];

  return (
    <div className="max-w-5xl space-y-8">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold text-text">成长中心</h1>
      </div>

      {/* ── 一. 核心指标 ─────────────────────────────────────────────────── */}
      <section>
        <h2 className="text-sm font-semibold text-text-muted uppercase tracking-wider mb-3">核心指标</h2>
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
          {loading
            ? [...Array(4)].map((_, i) => <SkeletonCard key={i} />)
            : STAT_CONFIGS.map((cfg) => {
                const Icon = cfg.icon;
                const value = stats ? stats[cfg.key] : 0;
                return (
                  <div
                    key={cfg.key}
                    className="bg-white rounded-xl border border-border p-5 hover:shadow-sm transition-shadow"
                  >
                    <div className="flex items-center gap-3">
                      <div className={`w-10 h-10 rounded-lg ${cfg.bg} flex items-center justify-center`}>
                        <Icon size={20} className={cfg.iconColor} />
                      </div>
                      <div>
                        <p className="text-xs text-text-muted font-medium">{cfg.label}</p>
                        <p className="text-xl font-bold text-text">{(value ?? 0).toLocaleString()}</p>
                      </div>
                    </div>
                  </div>
                );
              })}
        </div>
      </section>

      {/* ── 二. 站点流量 (含流量分析配置) ─────────────────────────────────── */}
      <section>
        <div className="flex items-center justify-between mb-3">
          <h2 className="text-sm font-semibold text-text-muted uppercase tracking-wider">站点流量</h2>
        </div>
        <AnalyticsConfigCard />
      </section>

      {/* ── 三. 内容表现 ─────────────────────────────────────────────────── */}
      <section>
        <h2 className="text-sm font-semibold text-text-muted uppercase tracking-wider mb-3">内容表现</h2>
        <div className="bg-white rounded-xl border border-border overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-border bg-bg-secondary">
                  <th className="text-left px-5 py-3 font-medium text-text-secondary">标题</th>
                  <th className="text-center px-3 py-3 font-medium text-text-secondary w-20">浏览</th>
                  <th className="text-center px-3 py-3 font-medium text-text-secondary w-16">赞</th>
                  <th className="text-center px-3 py-3 font-medium text-text-secondary w-16">评论</th>
                  <th className="text-left px-3 py-3 font-medium text-text-secondary w-28">发布日期</th>
                </tr>
              </thead>
              <tbody>
                {loading ? (
                  [...Array(5)].map((_, i) => (
                    <tr key={i} className="border-b border-border-light animate-pulse">
                      <td className="px-5 py-4"><div className="h-4 w-48 bg-bg-tertiary rounded" /></td>
                      <td className="px-3 py-4"><div className="h-4 w-10 bg-bg-tertiary rounded mx-auto" /></td>
                      <td className="px-3 py-4"><div className="h-4 w-8 bg-bg-tertiary rounded mx-auto" /></td>
                      <td className="px-3 py-4"><div className="h-4 w-8 bg-bg-tertiary rounded mx-auto" /></td>
                      <td className="px-3 py-4"><div className="h-4 w-20 bg-bg-tertiary rounded" /></td>
                    </tr>
                  ))
                ) : contents.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="px-5 py-12 text-center text-text-muted">
                      暂无已发布的内容
                    </td>
                  </tr>
                ) : (
                  contents.map((content) => (
                    <tr key={content.id} className="border-b border-border-light hover:bg-bg-secondary transition-colors">
                      <td className="px-5 py-3">
                        <Link
                          href={`/creator/contents/${content.id}/edit`}
                          className="text-text font-medium hover:text-primary transition-colors line-clamp-1"
                        >
                          {content.title}
                        </Link>
                      </td>
                      <td className="px-3 py-3 text-center text-text-secondary">
                        <span className="inline-flex items-center gap-1 justify-center">
                          <Eye size={13} className="text-text-muted" />
                          {content.reaction_counts?.like ?? 0}
                        </span>
                      </td>
                      <td className="px-3 py-3 text-center text-text-secondary">
                        <span className="inline-flex items-center gap-1 justify-center">
                          <Heart size={13} className="text-text-muted" />
                          {content.reaction_counts?.like ?? 0}
                        </span>
                      </td>
                      <td className="px-3 py-3 text-center text-text-secondary">
                        <span className="inline-flex items-center gap-1 justify-center">
                          <MessageCircle size={13} className="text-text-muted" />
                          {content.comment_count ?? 0}
                        </span>
                      </td>
                      <td className="px-3 py-3 text-text-muted text-xs">
                        {content.published_at ? formatDate(content.published_at) : '-'}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>
      </section>

      {/* ── 四. 我的套餐 ─────────────────────────────────────────────────── */}
      <section>
        <div className="flex items-center justify-between mb-3">
          <h2 className="text-sm font-semibold text-text-muted uppercase tracking-wider">我的套餐</h2>
          <Link
            href="/creator/settings/billing"
            className="flex items-center gap-1 text-xs text-primary hover:underline"
          >
            套餐详情
            <ArrowRight size={12} />
          </Link>
        </div>

        {planLoading ? (
          <div className="bg-white rounded-xl border border-border p-6 animate-pulse">
            <div className="h-5 w-32 bg-bg-tertiary rounded mb-4" />
            <div className="space-y-3">
              {[...Array(4)].map((_, i) => <div key={i} className="h-4 bg-bg-tertiary rounded" />)}
            </div>
          </div>
        ) : planInfo ? (
          <div className="bg-white rounded-xl border border-border p-6 space-y-6">
            {/* Plan name + subscription status */}
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-3">
                <div className="w-9 h-9 rounded-lg bg-amber-50 flex items-center justify-center">
                  <Zap size={18} className="text-amber-500" />
                </div>
                <div>
                  <p className="font-semibold text-text">{planInfo.plan.name}</p>
                  {planInfo.subscription && (
                    <p className="text-xs text-text-muted">
                      {planInfo.subscription.expires_at
                        ? `有效期至 ${new Date(planInfo.subscription.expires_at).toLocaleDateString('zh-CN')}`
                        : '长期有效'}
                    </p>
                  )}
                </div>
              </div>
              <Link
                href="/creator/settings/billing"
                className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium border border-border rounded-lg text-text-secondary hover:bg-bg-secondary hover:text-text transition-colors"
              >
                查看升级方案
                <ArrowRight size={12} />
              </Link>
            </div>

            {/* Quota usage bars */}
            {permissions?.quota && Object.keys(permissions.quota).length > 0 && (
              <div className="space-y-3">
                <p className="text-xs font-semibold text-text-muted uppercase tracking-wider">配额用量</p>
                {QUOTA_KEYS.filter((q) => permissions.quota![q.usageKey] !== undefined).map((q) => {
                  const quotaItem = permissions.quota![q.usageKey];
                  return (
                    <UsageBar
                      key={q.usageKey}
                      label={q.label}
                      unit={q.unit}
                      current={quotaItem.current}
                      limit={planInfo.features[q.usageKey as keyof typeof planInfo.features] as number ?? -1}
                    />
                  );
                })}
              </div>
            )}

            {/* Denied capabilities */}
            {denied.length > 0 && (
              <div>
                <p className="text-xs font-semibold text-text-muted uppercase tracking-wider mb-2">
                  当前套餐不含以下功能
                </p>
                <div className="flex flex-wrap gap-2">
                  {denied.slice(0, 8).map((cap) => (
                    <span
                      key={cap}
                      className="inline-flex items-center gap-1 px-2 py-1 text-xs text-text-secondary bg-bg-secondary rounded-md border border-border"
                    >
                      <XCircle size={12} className="text-red-400" />
                      {cap.replace(/^(menu|action|data)\./i, '').replace(/\./g, ' / ')}
                    </span>
                  ))}
                  {denied.length > 8 && (
                    <span className="text-xs text-text-muted self-center">+{denied.length - 8} 项</span>
                  )}
                </div>
                <div className="mt-3">
                  <Link
                    href="/creator/settings/billing"
                    className="inline-flex items-center gap-2 px-4 py-2 bg-amber-500 text-white text-sm font-semibold rounded-lg hover:bg-amber-600 transition-colors"
                  >
                    <Zap size={15} />
                    解锁更多功能
                  </Link>
                </div>
              </div>
            )}

            {/* All good */}
            {denied.length === 0 && (
              <div className="flex items-center gap-2 text-sm text-green-700">
                <CheckCircle size={16} className="text-green-500" />
                当前套餐的所有功能均已解锁
              </div>
            )}
          </div>
        ) : (
          <div className="bg-white rounded-xl border border-border p-6 flex items-center gap-3 text-text-muted text-sm">
            <AlertCircle size={18} className="text-amber-400 shrink-0" />
            无法加载套餐信息，请刷新页面重试
          </div>
        )}
      </section>
    </div>
  );
}
