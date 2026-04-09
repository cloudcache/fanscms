'use client';

import { useState, useEffect } from 'react';
import { api } from '@/lib/api';
import type { CreatorStats, Content, ApiResponse } from '@/types';
import {
  Eye,
  Heart,
  MessageCircle,
  Users,
  BarChart3,
} from 'lucide-react';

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
  { key: 'total_views' as const, label: '总浏览量', icon: Eye, bg: 'bg-blue-50', iconColor: 'text-blue-600' },
  { key: 'total_likes_received' as const, label: '总获赞', icon: Heart, bg: 'bg-red-50', iconColor: 'text-red-600' },
  { key: 'post_count' as const, label: '总文章数', icon: BarChart3, bg: 'bg-green-50', iconColor: 'text-green-600' },
  { key: 'follower_count' as const, label: '粉丝数', icon: Users, bg: 'bg-purple-50', iconColor: 'text-purple-600' },
];

function formatDate(dateStr: string) {
  const d = new Date(dateStr);
  return d.toLocaleDateString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  });
}

export default function CreatorStatsPage() {
  const [stats, setStats] = useState<CreatorStats | null>(null);
  const [contents, setContents] = useState<Content[]>([]);
  const [loading, setLoading] = useState(true);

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
        // Sort by views descending (using reaction_counts.like as proxy if no view count)
        const sorted = (contentsRes.data || []).sort((a, b) => {
          const aViews = a.reaction_counts?.like ?? 0;
          const bViews = b.reaction_counts?.like ?? 0;
          return bViews - aViews;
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

  return (
    <div className="max-w-5xl">
      <h1 className="text-2xl font-bold text-text mb-6">数据分析</h1>

      {/* Overview cards */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4 mb-8">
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

      {/* Chart placeholder */}
      <div className="bg-white rounded-xl border border-border p-8 mb-6 text-center">
        <BarChart3 size={40} className="mx-auto text-text-muted mb-3" />
        <p className="text-sm text-text-muted">图表功能即将推出</p>
      </div>

      {/* Content performance table */}
      <div className="bg-white rounded-xl border border-border overflow-hidden">
        <div className="px-5 py-4 border-b border-border">
          <h2 className="text-sm font-semibold text-text">内容表现</h2>
        </div>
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
                      <span className="text-text font-medium">{content.title}</span>
                    </td>
                    <td className="px-3 py-3 text-center text-text-secondary">
                      <span className="inline-flex items-center gap-1">
                        <Eye size={13} className="text-text-muted" />
                        {content.reaction_counts?.like ?? 0}
                      </span>
                    </td>
                    <td className="px-3 py-3 text-center text-text-secondary">
                      <span className="inline-flex items-center gap-1">
                        <Heart size={13} className="text-text-muted" />
                        {content.reaction_counts?.like ?? 0}
                      </span>
                    </td>
                    <td className="px-3 py-3 text-center text-text-secondary">
                      <span className="inline-flex items-center gap-1">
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
    </div>
  );
}
