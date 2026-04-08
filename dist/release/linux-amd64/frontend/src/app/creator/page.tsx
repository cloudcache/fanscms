'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useAuth } from '@/lib/auth-context';
import { api } from '@/lib/api';
import type { CreatorDashboard, Content, ApiResponse } from '@/types';
import {
  FileText,
  Eye,
  Heart,
  Users,
  PenLine,
  TrendingUp,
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
  const d = new Date(dateStr);
  return d.toLocaleDateString('zh-CN', {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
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
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    async function fetchDashboard() {
      try {
        const res = (await api.creatorGetDashboard()) as ApiResponse<CreatorDashboard>;
        if (!cancelled) setDashboard(res.data);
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
    year: 'numeric',
    month: 'long',
    day: 'numeric',
    weekday: 'long',
  });

  return (
    <div className="max-w-5xl">
      {/* Greeting */}
      <div className="mb-6">
        <h1 className="text-2xl font-bold text-text">
          你好, {user?.display_name || user?.username || '创作者'}
        </h1>
        <p className="text-text-muted text-sm mt-1">{today}</p>
      </div>

      {/* Stat Cards */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4 mb-8">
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

      {/* Quick Actions */}
      <div className="flex items-center gap-3 mb-6">
        <Link
          href="/creator/contents/new"
          className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary-hover transition-colors"
        >
          <PenLine size={16} />
          写新文章
        </Link>
        <Link
          href="/creator/stats"
          className="inline-flex items-center gap-2 px-4 py-2 border border-border text-text-secondary text-sm font-medium rounded-lg hover:bg-bg-secondary hover:text-text transition-colors"
        >
          <TrendingUp size={16} />
          查看数据
        </Link>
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
