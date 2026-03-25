'use client';

import { useEffect, useState } from 'react';
import { useAuth } from '@/lib/auth-context';
import { api } from '@/lib/api';
import type { DashboardStats, Content, Comment } from '@/types';
import {
  Users,
  FileText,
  MessageSquare,
  ShoppingCart,
} from 'lucide-react';

function formatDate(dateStr: string) {
  const d = new Date(dateStr);
  return d.toLocaleDateString('zh-CN', { month: 'short', day: 'numeric', year: 'numeric' });
}

function StatusBadge({ status }: { status: string }) {
  const colorMap: Record<string, string> = {
    published: 'bg-green-100 text-green-700',
    draft: 'bg-gray-100 text-gray-600',
    pending: 'bg-yellow-100 text-yellow-700',
    archived: 'bg-red-100 text-red-600',
    approved: 'bg-green-100 text-green-700',
    rejected: 'bg-red-100 text-red-600',
  };
  const cls = colorMap[status] || 'bg-gray-100 text-gray-600';
  return (
    <span className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${cls}`}>
      {status}
    </span>
  );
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

function SkeletonTable() {
  return (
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
  );
}

const STAT_CONFIGS = [
  { key: 'total_users' as const, label: '总用户数', icon: Users, bg: 'bg-blue-50', iconColor: 'text-blue-600' },
  { key: 'total_contents' as const, label: '总内容数', icon: FileText, bg: 'bg-green-50', iconColor: 'text-green-600' },
  { key: 'total_comments' as const, label: '待审评论', icon: MessageSquare, bg: 'bg-yellow-50', iconColor: 'text-yellow-600' },
  { key: 'total_orders' as const, label: '总订单数', icon: ShoppingCart, bg: 'bg-purple-50', iconColor: 'text-purple-600' },
];

export default function AdminDashboardPage() {
  const { user } = useAuth();
  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    async function fetchDashboard() {
      try {
        const res: any = await api.adminGetDashboard();
        if (!cancelled) setStats(res.data);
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
    <div className="max-w-6xl">
      {/* Greeting */}
      <div className="mb-6">
        <h1 className="text-2xl font-bold text-text">
          你好, {user?.display_name || user?.username || '管理员'}
        </h1>
        <p className="text-text-muted text-sm mt-1">{today}</p>
      </div>

      {/* Stat Cards */}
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
                      <p className="text-xl font-bold text-text">{value.toLocaleString()}</p>
                    </div>
                  </div>
                </div>
              );
            })}
      </div>

      {/* Two-column sections */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        {/* Recent contents */}
        {loading ? (
          <SkeletonTable />
        ) : (
          <div className="bg-white rounded-xl border border-border">
            <div className="px-5 py-4 border-b border-border flex items-center justify-between">
              <h2 className="text-sm font-semibold text-text">最近发布</h2>
              <a href="/admin/contents" className="text-xs text-primary hover:underline">
                查看全部
              </a>
            </div>
            <div className="divide-y divide-border-light">
              {stats?.recent_contents && stats.recent_contents.length > 0 ? (
                stats.recent_contents.slice(0, 5).map((content: Content) => (
                  <div key={content.id} className="px-5 py-3 flex items-center gap-3">
                    <div className="flex-1 min-w-0">
                      <p className="text-sm font-medium text-text truncate">{content.title}</p>
                      <p className="text-xs text-text-muted mt-0.5">
                        {content.author?.display_name || '未知作者'}
                      </p>
                    </div>
                    <StatusBadge status={content.status} />
                    <span className="text-xs text-text-muted whitespace-nowrap">
                      {formatDate(content.published_at || content.created_at)}
                    </span>
                  </div>
                ))
              ) : (
                <div className="px-5 py-8 text-center text-sm text-text-muted">
                  暂无内容
                </div>
              )}
            </div>
          </div>
        )}

        {/* Pending comments */}
        {loading ? (
          <SkeletonTable />
        ) : (
          <div className="bg-white rounded-xl border border-border">
            <div className="px-5 py-4 border-b border-border flex items-center justify-between">
              <h2 className="text-sm font-semibold text-text">待审评论</h2>
              <a href="/admin/comments" className="text-xs text-primary hover:underline">
                查看全部
              </a>
            </div>
            <div className="divide-y divide-border-light">
              {stats?.recent_comments && stats.recent_comments.length > 0 ? (
                stats.recent_comments.slice(0, 5).map((comment: Comment) => (
                  <div key={comment.id} className="px-5 py-3">
                    <div className="flex items-center gap-2 mb-1">
                      <span className="text-sm font-medium text-text">
                        {comment.author?.display_name || comment.guest_name || '匿名'}
                      </span>
                      <StatusBadge status={comment.status} />
                      <span className="text-xs text-text-muted ml-auto whitespace-nowrap">
                        {formatDate(comment.created_at)}
                      </span>
                    </div>
                    <p className="text-sm text-text-secondary line-clamp-2">{comment.body}</p>
                  </div>
                ))
              ) : (
                <div className="px-5 py-8 text-center text-sm text-text-muted">
                  暂无待审评论
                </div>
              )}
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
