'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useAuth } from '@/lib/auth-context';
import { api } from '@/lib/api';
import type { CreatorDashboard, Content, ApiResponse } from '@/types';
import type { BuildJob } from '@/types';
import {
  FileText,
  Eye,
  Heart,
  Users,
  PenLine,
  Wallet,
  BarChart3,
  ArrowRight,
  CheckCircle2,
  XCircle,
  Clock,
  Loader2,
} from 'lucide-react';

const STATUS_LABELS: Record<string, string> = {
  draft: '草稿',
  review: '审核中',
  published: '已发布',
  hidden: '已隐藏',
};

const STATUS_COLORS: Record<string, string> = {
  draft: 'bg-gray-100 text-gray-600',
  review: 'bg-amber-100 text-amber-700',
  published: 'bg-green-100 text-green-700',
  hidden: 'bg-red-100 text-red-600',
};

function formatDate(dateStr: string) {
  return new Date(dateStr).toLocaleDateString('zh-CN', {
    month: 'short', day: 'numeric', year: 'numeric',
  });
}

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

const STAT_CONFIGS = [
  { key: 'post_count' as const, label: '文章数', icon: FileText, bg: 'bg-blue-50', iconColor: 'text-blue-600' },
  { key: 'total_views' as const, label: '总浏览量', icon: Eye, bg: 'bg-green-50', iconColor: 'text-green-600' },
  { key: 'total_likes_received' as const, label: '总获赞', icon: Heart, bg: 'bg-red-50', iconColor: 'text-red-600' },
  { key: 'follower_count' as const, label: '粉丝数', icon: Users, bg: 'bg-purple-50', iconColor: 'text-purple-600' },
];

export default function CreatorDashboardPage() {
  const { user } = useAuth();
  const [dashboard, setDashboard] = useState<CreatorDashboard | null>(null);
  const [latestBuild, setLatestBuild] = useState<BuildJob | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    async function fetchDashboard() {
      try {
        const [dashRes, buildRes] = await Promise.all([
          api.creatorGetDashboard() as Promise<ApiResponse<CreatorDashboard>>,
          api.creatorListBuilds({ page: 1, per_page: 1 }).catch(() => null),
        ]);
        if (!cancelled) {
          setDashboard(dashRes.data);
          const builds = (buildRes as ApiResponse<BuildJob[]> | null)?.data;
          if (builds && builds.length > 0) setLatestBuild(builds[0]);
        }
      } catch (err) {
        console.error('Failed to load dashboard:', err);
      } finally {
        if (!cancelled) setLoading(false);
      }
    }
    fetchDashboard();
    return () => { cancelled = true; };
  }, []);

  const today = new Date().toLocaleDateString('zh-CN', {
    year: 'numeric', month: 'long', day: 'numeric', weekday: 'long',
  });

  return (
    <div className="max-w-5xl space-y-8">

      {/* Greeting */}
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold text-text">
            你好，{user?.display_name || user?.username || '创作者'}
          </h1>
          <p className="text-text-muted text-sm mt-1">{today}</p>
        </div>
        {/* Primary CTA */}
        <Link
          href="/creator/contents/new"
          className="hidden sm:inline-flex items-center gap-2 px-5 py-2.5 bg-primary text-white text-sm font-semibold rounded-lg hover:bg-primary-hover transition-colors shadow-sm"
        >
          <PenLine size={16} />
          写文章
        </Link>
      </div>

      {/* Stat Cards */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        {loading
          ? [...Array(4)].map((_, i) => <SkeletonCard key={i} />)
          : STAT_CONFIGS.map((cfg) => {
              const Icon = cfg.icon;
              const value = dashboard?.stats ? dashboard.stats[cfg.key] : 0;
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

      {/* Build status card */}
      {!loading && latestBuild && (
        <Link
          href="/creator/builds"
          className={`block rounded-xl border p-4 transition-colors hover:shadow-sm ${
            latestBuild.status === 'failed' || latestBuild.status === 'mq_failed'
              ? 'border-red-200 bg-red-50/50 hover:bg-red-50'
              : latestBuild.status === 'success'
                ? 'border-green-200 bg-green-50/50 hover:bg-green-50'
                : latestBuild.status === 'running' || latestBuild.status === 'queued'
                  ? 'border-blue-200 bg-blue-50/50 hover:bg-blue-50'
                  : 'border-border bg-white hover:bg-bg-secondary'
          }`}
        >
          <div className="flex items-center gap-3">
            {latestBuild.status === 'success' && <CheckCircle2 size={20} className="text-green-600" />}
            {latestBuild.status === 'failed' && <XCircle size={20} className="text-red-600" />}
            {latestBuild.status === 'mq_failed' && <XCircle size={20} className="text-red-600" />}
            {latestBuild.status === 'running' && <Loader2 size={20} className="text-blue-600 animate-spin" />}
            {latestBuild.status === 'queued' && <Clock size={20} className="text-amber-600" />}
            {latestBuild.status === 'cancelled' && <Clock size={20} className="text-gray-400" />}
            <div className="flex-1 min-w-0">
              <span className="text-sm font-medium text-text">
                最新构建:
                {latestBuild.status === 'success' && ' 成功'}
                {latestBuild.status === 'failed' && ' 失败'}
                {latestBuild.status === 'mq_failed' && ' 队列失败'}
                {latestBuild.status === 'running' && ' 正在构建...'}
                {latestBuild.status === 'queued' && ' 排队中'}
                {latestBuild.status === 'cancelled' && ' 已取消'}
              </span>
              {latestBuild.duration_ms != null && (
                <span className="ml-2 text-xs text-text-muted">
                  耗时 {latestBuild.duration_ms < 1000 ? `${latestBuild.duration_ms}ms` : `${(latestBuild.duration_ms / 1000).toFixed(1)}s`}
                </span>
              )}
            </div>
            <span className="text-xs text-text-muted shrink-0">
              {new Date(latestBuild.created_at).toLocaleString('zh-CN', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })}
            </span>
            <ArrowRight size={14} className="text-text-muted shrink-0" />
          </div>
          {(latestBuild.status === 'failed' || latestBuild.status === 'mq_failed') && latestBuild.error_log && (
            <p className="mt-2 text-xs text-red-600 line-clamp-2 font-mono">
              {latestBuild.error_log.slice(0, 200)}
            </p>
          )}
        </Link>
      )}

      {/* Three-line shortcut cards */}
      <div className="grid sm:grid-cols-3 gap-4">
        {/* 发布闭环: 写 → 设元数据 → 发布 → 看到站点 */}
        <div className="bg-white rounded-xl border border-border p-5 space-y-3">
          <div className="flex items-center gap-2">
            <div className="w-8 h-8 rounded-lg bg-primary/10 flex items-center justify-center">
              <PenLine size={16} className="text-primary" />
            </div>
            <span className="text-sm font-semibold text-text">发布中心</span>
          </div>
          <div className="space-y-1.5 text-sm">
            <Link href="/creator/contents/new" className="flex items-center justify-between text-text-secondary hover:text-primary transition-colors group py-0.5">
              <span>写新文章</span>
              <ArrowRight size={14} className="opacity-0 group-hover:opacity-100 transition-opacity" />
            </Link>
            <Link href="/creator/contents" className="flex items-center justify-between text-text-secondary hover:text-primary transition-colors group py-0.5">
              <span>全部内容</span>
              <ArrowRight size={14} className="opacity-0 group-hover:opacity-100 transition-opacity" />
            </Link>
            <Link href="/creator/taxonomy" className="flex items-center justify-between text-text-secondary hover:text-primary transition-colors group py-0.5">
              <span>分类与标签</span>
              <ArrowRight size={14} className="opacity-0 group-hover:opacity-100 transition-opacity" />
            </Link>
            <Link href="/creator/imports" className="flex items-center justify-between text-text-secondary hover:text-primary transition-colors group py-0.5">
              <span>内容导入</span>
              <ArrowRight size={14} className="opacity-0 group-hover:opacity-100 transition-opacity" />
            </Link>
          </div>
        </div>

        {/* 变现 */}
        <div className="bg-white rounded-xl border border-border p-5 space-y-3">
          <div className="flex items-center gap-2">
            <div className="w-8 h-8 rounded-lg bg-green-50 flex items-center justify-center">
              <Wallet size={16} className="text-green-600" />
            </div>
            <span className="text-sm font-semibold text-text">变现中心</span>
          </div>
          <div className="space-y-1.5 text-sm">
            <Link href="/creator/visitor-plans" className="flex items-center justify-between text-text-secondary hover:text-primary transition-colors group py-0.5">
              <span>订阅方案</span>
              <ArrowRight size={14} className="opacity-0 group-hover:opacity-100 transition-opacity" />
            </Link>
            <Link href="/creator/earnings" className="flex items-center justify-between text-text-secondary hover:text-primary transition-colors group py-0.5">
              <span>收益中心</span>
              <ArrowRight size={14} className="opacity-0 group-hover:opacity-100 transition-opacity" />
            </Link>
            <Link href="/creator/settings/payment" className="flex items-center justify-between text-text-secondary hover:text-primary transition-colors group py-0.5">
              <span>收款设置</span>
              <ArrowRight size={14} className="opacity-0 group-hover:opacity-100 transition-opacity" />
            </Link>
          </div>
        </div>

        {/* 成长闭环: 看流量数据 → SEO 优化 → 套餐升级 → 解锁更多能力 */}
        <div className="bg-white rounded-xl border border-border p-5 space-y-3">
          <div className="flex items-center gap-2">
            <div className="w-8 h-8 rounded-lg bg-purple-50 flex items-center justify-center">
              <BarChart3 size={16} className="text-purple-600" />
            </div>
            <span className="text-sm font-semibold text-text">成长中心</span>
          </div>
          <div className="space-y-1.5 text-sm">
            <Link href="/creator/stats" className="flex items-center justify-between text-text-secondary hover:text-primary transition-colors group py-0.5">
              <span>数据中心</span>
              <ArrowRight size={14} className="opacity-0 group-hover:opacity-100 transition-opacity" />
            </Link>
            <Link href="/creator/settings/seo" className="flex items-center justify-between text-text-secondary hover:text-primary transition-colors group py-0.5">
              <span>SEO 优化</span>
              <ArrowRight size={14} className="opacity-0 group-hover:opacity-100 transition-opacity" />
            </Link>
            <Link href="/creator/settings/billing" className="flex items-center justify-between text-text-secondary hover:text-primary transition-colors group py-0.5">
              <span>套餐管理</span>
              <ArrowRight size={14} className="opacity-0 group-hover:opacity-100 transition-opacity" />
            </Link>
          </div>
        </div>
      </div>

      {/* Recent contents */}
      {loading ? (
        <div className="bg-white rounded-xl border border-border animate-pulse">
          <div className="p-5 border-b border-border">
            <div className="h-5 w-24 bg-bg-tertiary rounded" />
          </div>
          {[...Array(5)].map((_, i) => (
            <div key={i} className="px-5 py-3 border-b border-border-light last:border-0">
              <div className="h-4 w-3/4 bg-bg-tertiary rounded" />
            </div>
          ))}
        </div>
      ) : (
        <div className="bg-white rounded-xl border border-border">
          <div className="px-5 py-4 border-b border-border flex items-center justify-between">
            <h2 className="text-sm font-semibold text-text">最近内容</h2>
            <Link href="/creator/contents" className="text-xs text-primary hover:underline">
              查看全部
            </Link>
          </div>
          <div className="divide-y divide-border-light">
            {dashboard?.recent_contents && dashboard.recent_contents.length > 0 ? (
              dashboard.recent_contents.slice(0, 5).map((content: Content) => (
                <div key={content.id} className="px-5 py-3 flex items-center gap-3">
                  <div className="flex-1 min-w-0">
                    <Link
                      href={`/creator/contents/${content.id}/edit`}
                      className="text-sm font-medium text-text hover:text-primary transition-colors truncate block"
                    >
                      {content.title}
                    </Link>
                    <p className="text-xs text-text-muted mt-0.5">
                      {formatDate(content.updated_at)}
                    </p>
                  </div>
                  <span className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${STATUS_COLORS[content.status] || 'bg-gray-100 text-gray-600'}`}>
                    {STATUS_LABELS[content.status] || content.status}
                  </span>
                </div>
              ))
            ) : (
              <div className="px-5 py-12 text-center">
                <FileText size={32} className="mx-auto text-text-muted mb-2" />
                <p className="text-sm text-text-muted">还没有创作内容</p>
                <Link
                  href="/creator/contents/new"
                  className="text-sm text-primary hover:underline mt-1 inline-block"
                >
                  开始写作
                </Link>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
