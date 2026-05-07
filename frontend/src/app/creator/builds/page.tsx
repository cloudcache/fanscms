'use client';

import { useEffect, useState, useCallback } from 'react';
import { api } from '@/lib/api';
import type { BuildJob, ApiResponse } from '@/types';
import {
  CheckCircle2,
  XCircle,
  Clock,
  Loader2,
  RefreshCw,
  AlertTriangle,
  FileCode,
  ChevronDown,
  ChevronUp,
  Ban,
} from 'lucide-react';

const STATUS_CONFIG: Record<
  string,
  { label: string; color: string; bg: string; icon: React.ComponentType<{ size?: number; className?: string }> }
> = {
  queued: { label: '排队中', color: 'text-amber-600', bg: 'bg-amber-50', icon: Clock },
  running: { label: '构建中', color: 'text-blue-600', bg: 'bg-blue-50', icon: Loader2 },
  success: { label: '成功', color: 'text-green-600', bg: 'bg-green-50', icon: CheckCircle2 },
  failed: { label: '失败', color: 'text-red-600', bg: 'bg-red-50', icon: XCircle },
  mq_failed: { label: '队列失败', color: 'text-red-600', bg: 'bg-red-50', icon: AlertTriangle },
  cancelled: { label: '已取消', color: 'text-gray-500', bg: 'bg-gray-50', icon: Ban },
};

const REASON_LABELS: Record<string, string> = {
  content_publish: '内容发布',
  content_update: '内容更新',
  content_delete: '内容删除',
  full_rebuild: '完整重建',
  manual_sync: '手动同步',
  theme_change: '主题变更',
  settings_change: '设置变更',
  rollback: '回退',
  import: '内容导入',
};

function formatDuration(ms?: number): string {
  if (!ms) return '-';
  if (ms < 1000) return `${ms}ms`;
  return `${(ms / 1000).toFixed(1)}s`;
}

function formatTime(dateStr?: string): string {
  if (!dateStr) return '-';
  return new Date(dateStr).toLocaleString('zh-CN', {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  });
}

function timeAgo(dateStr: string): string {
  const diff = Date.now() - new Date(dateStr).getTime();
  const mins = Math.floor(diff / 60000);
  if (mins < 1) return '刚刚';
  if (mins < 60) return `${mins}分钟前`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours}小时前`;
  const days = Math.floor(hours / 24);
  return `${days}天前`;
}

function BuildStatusBadge({ status }: { status: string }) {
  const cfg = STATUS_CONFIG[status] || STATUS_CONFIG.failed;
  const Icon = cfg.icon;
  return (
    <span className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-medium ${cfg.bg} ${cfg.color}`}>
      <Icon size={14} className={status === 'running' ? 'animate-spin' : ''} />
      {cfg.label}
    </span>
  );
}

function BuildRow({ job }: { job: BuildJob }) {
  const [expanded, setExpanded] = useState(false);
  const hasError = job.status === 'failed' || job.status === 'mq_failed';
  const hasLog = !!job.error_log;

  return (
    <div className="border-b border-border-light last:border-0">
      <div
        className={`px-5 py-4 flex items-center gap-4 ${hasLog ? 'cursor-pointer hover:bg-bg-secondary/50' : ''} transition-colors`}
        onClick={() => hasLog && setExpanded(!expanded)}
      >
        {/* Status */}
        <div className="w-28 shrink-0">
          <BuildStatusBadge status={job.status} />
        </div>

        {/* Reason + time */}
        <div className="flex-1 min-w-0">
          <div className="text-sm font-medium text-text">
            {REASON_LABELS[job.reason] || job.reason}
            {job.full_rebuild && (
              <span className="ml-2 text-xs text-text-muted font-normal">(完整重建)</span>
            )}
          </div>
          <div className="text-xs text-text-muted mt-0.5">
            {timeAgo(job.created_at)} · {formatTime(job.created_at)}
          </div>
        </div>

        {/* Metrics */}
        <div className="hidden sm:flex items-center gap-6 text-xs text-text-muted shrink-0">
          {job.pages_built != null && job.pages_built > 0 && (
            <span>{job.pages_built} 页</span>
          )}
          <span className="w-16 text-right">{formatDuration(job.duration_ms)}</span>
        </div>

        {/* Expand indicator */}
        {hasLog && (
          <div className="shrink-0 text-text-muted">
            {expanded ? <ChevronUp size={16} /> : <ChevronDown size={16} />}
          </div>
        )}
      </div>

      {/* Expanded error log */}
      {expanded && hasLog && (
        <div className="px-5 pb-4">
          <div className="bg-gray-900 text-gray-100 rounded-lg p-4 text-xs font-mono leading-relaxed max-h-80 overflow-auto whitespace-pre-wrap">
            {job.error_log}
          </div>
          {job.error_file && (
            <div className="mt-2 flex items-center gap-2 text-xs">
              <FileCode size={14} className="text-text-muted" />
              <span className="text-text-muted">
                错误文件: <code className="px-1 py-0.5 bg-bg-secondary rounded">{job.error_file}</code>
                {job.error_line != null && job.error_line > 0 && (
                  <> 第 {job.error_line} 行</>
                )}
              </span>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

export default function CreatorBuildsPage() {
  const [builds, setBuilds] = useState<BuildJob[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const perPage = 20;

  const fetchBuilds = useCallback(async (p: number, isRefresh = false) => {
    if (isRefresh) setRefreshing(true);
    else setLoading(true);
    try {
      const res = await api.creatorListBuilds({ page: p, per_page: perPage }) as ApiResponse<BuildJob[]>;
      setBuilds(res.data || []);
      setTotal(res.meta?.total || 0);
    } catch (err) {
      console.error('Failed to load builds:', err);
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    fetchBuilds(page);
  }, [page, fetchBuilds]);

  // Auto-refresh when there are active builds
  useEffect(() => {
    const hasActive = builds.some((b) => b.status === 'queued' || b.status === 'running');
    if (!hasActive) return;
    const timer = setInterval(() => fetchBuilds(page, true), 5000);
    return () => clearInterval(timer);
  }, [builds, page, fetchBuilds]);

  const latestBuild = builds[0];
  const totalPages = Math.ceil(total / perPage);

  return (
    <div className="max-w-4xl space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold text-text">构建记录</h1>
          <p className="text-sm text-text-muted mt-1">
            查看站点构建状态和历史记录，排查构建失败原因
          </p>
        </div>
        <button
          onClick={() => fetchBuilds(page, true)}
          disabled={refreshing}
          className="inline-flex items-center gap-2 px-4 py-2 text-sm font-medium text-text-secondary bg-white border border-border rounded-lg hover:bg-bg-secondary transition-colors disabled:opacity-50"
        >
          <RefreshCw size={14} className={refreshing ? 'animate-spin' : ''} />
          刷新
        </button>
      </div>

      {/* Latest build status card */}
      {!loading && latestBuild && (
        <div className={`rounded-xl border p-5 ${
          latestBuild.status === 'failed' || latestBuild.status === 'mq_failed'
            ? 'border-red-200 bg-red-50/50'
            : latestBuild.status === 'success'
              ? 'border-green-200 bg-green-50/50'
              : latestBuild.status === 'running' || latestBuild.status === 'queued'
                ? 'border-blue-200 bg-blue-50/50'
                : 'border-border bg-white'
        }`}>
          <div className="flex items-center justify-between">
            <div>
              <div className="text-xs text-text-muted uppercase tracking-wider font-semibold mb-2">最新构建</div>
              <div className="flex items-center gap-3">
                <BuildStatusBadge status={latestBuild.status} />
                <span className="text-sm text-text">
                  {REASON_LABELS[latestBuild.reason] || latestBuild.reason}
                </span>
              </div>
            </div>
            <div className="text-right text-xs text-text-muted">
              <div>{formatTime(latestBuild.created_at)}</div>
              {latestBuild.duration_ms != null && (
                <div className="mt-0.5">耗时 {formatDuration(latestBuild.duration_ms)}</div>
              )}
              {latestBuild.pages_built != null && latestBuild.pages_built > 0 && (
                <div className="mt-0.5">{latestBuild.pages_built} 页</div>
              )}
            </div>
          </div>

          {/* Error summary for failed builds */}
          {(latestBuild.status === 'failed' || latestBuild.status === 'mq_failed') && latestBuild.error_log && (
            <div className="mt-3 bg-gray-900 text-gray-100 rounded-lg p-3 text-xs font-mono leading-relaxed max-h-40 overflow-auto whitespace-pre-wrap">
              {latestBuild.error_log}
            </div>
          )}
        </div>
      )}

      {/* Build history list */}
      <div className="bg-white rounded-xl border border-border">
        <div className="px-5 py-4 border-b border-border">
          <h2 className="text-sm font-semibold text-text">构建历史</h2>
        </div>
        {loading ? (
          <div className="flex items-center justify-center py-12">
            <Loader2 className="w-6 h-6 animate-spin text-text-muted" />
          </div>
        ) : builds.length === 0 ? (
          <div className="py-12 text-center text-sm text-text-muted">
            暂无构建记录
          </div>
        ) : (
          <div>
            {builds.map((job) => (
              <BuildRow key={job.id} job={job} />
            ))}
          </div>
        )}

        {/* Pagination */}
        {totalPages > 1 && (
          <div className="px-5 py-3 border-t border-border flex items-center justify-between text-sm">
            <span className="text-text-muted">
              共 {total} 条记录
            </span>
            <div className="flex items-center gap-2">
              <button
                onClick={() => setPage((p) => Math.max(1, p - 1))}
                disabled={page <= 1}
                className="px-3 py-1 rounded border border-border text-text-secondary hover:bg-bg-secondary disabled:opacity-40 transition-colors"
              >
                上一页
              </button>
              <span className="text-text-muted">
                {page} / {totalPages}
              </span>
              <button
                onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                disabled={page >= totalPages}
                className="px-3 py-1 rounded border border-border text-text-secondary hover:bg-bg-secondary disabled:opacity-40 transition-colors"
              >
                下一页
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
