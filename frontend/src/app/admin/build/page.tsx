'use client';

import React, { useState, useEffect, useRef, useCallback } from 'react';
import { api, ApiError } from '@/lib/api';
import type { ApiResponse, BuildJob } from '@/types';
import {
  Hammer,
  RefreshCw,
  Trash2,
  Clock,
  Timer,
  FileText,
  HardDrive,
  ChevronDown,
  ChevronUp,
  ChevronLeft,
  ChevronRight,
  AlertTriangle,
  Copy,
  Check,
  Loader2,
  X,
  Wrench,
} from 'lucide-react';

// ─────────────────────────── Types ───────────────────────────

type BuildStatus = 'queued' | 'running' | 'success' | 'failed' | 'mq_failed' | 'cancelled';
type BuildType = 'full' | 'incremental';

interface BuildRecord {
  id: number;
  tenant_id: number;
  type: BuildType;
  reason: string;
  page_count: number;
  duration_ms: number;
  status: BuildStatus;
  created_at: string;
  started_at?: string;
  finished_at?: string;
  error_log?: string;
  log_lines: string[];
}

interface BuildStats {
  last_build_time: string | null;
  last_duration_ms: number;
  total_pages: number;
  output_size_mb: number;
}

interface TenantOption {
  id: number;
  name: string;
  slug: string;
}

// ─────────────────────────── Helpers ───────────────────────────

function formatDate(dateStr?: string | null) {
  if (!dateStr) return '-';
  const d = new Date(dateStr);
  if (Number.isNaN(d.getTime())) return dateStr;
  return d.toLocaleString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
    timeZone: 'UTC',
  });
}

function formatDuration(ms: number) {
  if (ms === 0) return '-';
  if (ms < 1000) return `${ms}ms`;
  return `${(ms / 1000).toFixed(1)}s`;
}

// ─────────────────────────── Status Badge ───────────────────────────

const STATUS_STYLES: Record<BuildStatus, string> = {
  queued: 'bg-yellow-100 text-yellow-700',
  running: 'bg-blue-100 text-blue-700 animate-pulse',
  success: 'bg-green-100 text-green-700',
  failed: 'bg-red-100 text-red-600',
  mq_failed: 'bg-red-100 text-red-600',
  cancelled: 'bg-gray-200 text-gray-700',
};

const STATUS_LABELS: Record<BuildStatus, string> = {
  queued: '排队中',
  running: '构建中',
  success: '成功',
  failed: '失败',
  mq_failed: '投递失败',
  cancelled: '已取消',
};

function StatusBadge({ status }: { status: BuildStatus }) {
  return (
    <span
      className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${STATUS_STYLES[status]}`}
    >
      {STATUS_LABELS[status]}
    </span>
  );
}

// ─────────────────────────── Global Status Indicator ───────────────────────────

const GLOBAL_STATUS_STYLES: Record<string, { dot: string; text: string; label: string }> = {
  idle: { dot: 'bg-gray-400', text: 'text-text-muted', label: '空闲' },
  building: { dot: 'bg-blue-500 animate-pulse', text: 'text-blue-600', label: '构建中' },
  success: { dot: 'bg-green-500', text: 'text-green-600', label: '就绪' },
  failed: { dot: 'bg-red-500', text: 'text-red-600', label: '构建失败' },
};

function GlobalStatusIndicator({ status }: { status: string }) {
  const s = GLOBAL_STATUS_STYLES[status] || GLOBAL_STATUS_STYLES.idle;
  return (
    <div className="flex items-center gap-2">
      <span className={`w-2.5 h-2.5 rounded-full ${s.dot}`} />
      <span className={`text-sm font-medium ${s.text}`}>{s.label}</span>
    </div>
  );
}

// ─────────────────────────── Confirm Dialog ───────────────────────────

function ConfirmDialog({
  open,
  title,
  message,
  onConfirm,
  onCancel,
  loading,
}: {
  open: boolean;
  title: string;
  message: string;
  onConfirm: () => void;
  onCancel: () => void;
  loading?: boolean;
}) {
  if (!open) return null;
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center">
      <div className="absolute inset-0 bg-black/40" onClick={onCancel} />
      <div className="relative bg-white rounded-xl shadow-xl p-6 w-full max-w-md mx-4">
        <div className="flex items-start gap-3 mb-4">
          <div className="w-10 h-10 rounded-full bg-yellow-100 flex items-center justify-center flex-shrink-0">
            <AlertTriangle size={20} className="text-yellow-600" />
          </div>
          <div>
            <h3 className="text-lg font-semibold text-text">{title}</h3>
            <p className="text-sm text-text-secondary mt-1">{message}</p>
          </div>
        </div>
        <div className="flex justify-end gap-3">
          <button
            onClick={onCancel}
            disabled={loading}
            className="px-4 py-2 text-sm font-medium text-text-secondary bg-bg-secondary rounded-lg hover:bg-bg-tertiary transition-colors disabled:opacity-50"
          >
            取消
          </button>
          <button
            onClick={onConfirm}
            disabled={loading}
            className="px-4 py-2 text-sm font-medium text-white bg-primary rounded-lg hover:bg-primary/90 transition-colors disabled:opacity-50 flex items-center gap-2"
          >
            {loading && <Loader2 size={14} className="animate-spin" />}
            确认
          </button>
        </div>
      </div>
    </div>
  );
}

// ─────────────────────────── Toast ───────────────────────────

function Toast({
  message,
  type,
  onClose,
}: {
  message: string;
  type: 'success' | 'error';
  onClose: () => void;
}) {
  useEffect(() => {
    const timer = setTimeout(onClose, 4000);
    return () => clearTimeout(timer);
  }, [onClose]);

  return (
    <div
      className={`fixed top-6 right-6 z-50 flex items-center gap-3 px-4 py-3 rounded-xl shadow-lg text-sm font-medium ${
        type === 'success'
          ? 'bg-green-600 text-white'
          : 'bg-red-600 text-white'
      }`}
    >
      <span>{message}</span>
      <button onClick={onClose} className="hover:opacity-80">
        <X size={16} />
      </button>
    </div>
  );
}

// ─────────────────────────── Build Log Panel ───────────────────────────

function BuildLogPanel({ lines }: { lines: string[] }) {
  const logRef = useRef<HTMLDivElement>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (logRef.current) {
      logRef.current.scrollTop = logRef.current.scrollHeight;
    }
  }, [lines]);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(lines.join('\n'));
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      // clipboard API not available
    }
  };

  return (
    <div className="border-t border-border-light">
      <div className="flex items-center justify-between px-5 py-2 bg-[#1a1a2e]">
        <span className="text-xs text-gray-400 font-mono">Build Log</span>
        <button
          onClick={handleCopy}
          className="flex items-center gap-1 text-xs text-gray-400 hover:text-green-400 transition-colors"
        >
          {copied ? <Check size={12} /> : <Copy size={12} />}
          {copied ? '已复制' : '复制'}
        </button>
      </div>
      <div
        ref={logRef}
        className="bg-[#1a1a2e] text-green-400 font-mono text-xs p-4 max-h-64 overflow-y-auto"
      >
        {lines.map((line, i) => (
          <div key={i} className="py-0.5 leading-relaxed whitespace-pre-wrap">
            {line}
          </div>
        ))}
      </div>
    </div>
  );
}

// ─────────────────────────── Stats Card ───────────────────────────

function StatsCard({
  icon: Icon,
  iconColor,
  label,
  value,
}: {
  icon: React.ComponentType<{ size?: number; className?: string }>;
  iconColor: string;
  label: string;
  value: string;
}) {
  return (
    <div className="bg-white rounded-xl border border-border p-5">
      <div className="flex items-center gap-3 mb-3">
        <div className={`w-9 h-9 rounded-lg flex items-center justify-center ${iconColor}`}>
          <Icon size={18} className="text-white" />
        </div>
        <span className="text-sm text-text-secondary">{label}</span>
      </div>
      <div className="text-xl font-bold text-text">{value}</div>
    </div>
  );
}

// ─────────────────────────── Main Page ───────────────────────────

export default function BuildPage() {
  const [builds, setBuilds] = useState<BuildRecord[]>([]);
  const [stats, setStats] = useState<BuildStats>({
    last_build_time: null,
    last_duration_ms: 0,
    total_pages: 0,
    output_size_mb: 0,
  });
  const [tenants, setTenants] = useState<TenantOption[]>([]);
  const [tenantId, setTenantId] = useState<number>(0);
  const [globalStatus, setGlobalStatus] = useState<string>('idle');
  const [expandedId, setExpandedId] = useState<number | null>(null);
  const [page, setPage] = useState(1);
  const [perPage] = useState(10);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);

  // Dialog state
  const [confirmDialog, setConfirmDialog] = useState<{
    open: boolean;
    title: string;
    message: string;
    onConfirm: () => void;
  }>({ open: false, title: '', message: '', onConfirm: () => {} });
  const [confirmLoading, setConfirmLoading] = useState(false);

  // Toast state
  const [toast, setToast] = useState<{ message: string; type: 'success' | 'error' } | null>(null);

  const fetchTenants = useCallback(async () => {
    try {
      const res = await api.adminGetTenants({ page: '1', per_page: '100' }) as ApiResponse<Array<{ id: number; name: string; slug: string }>>;
      const items = (res.data || []).map((t) => ({ id: t.id, name: t.name, slug: t.slug }));
      setTenants(items);
      if (items.length > 0 && tenantId === 0) {
        setTenantId(items[0].id);
      }
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : '加载站点列表失败';
      setToast({ message: msg, type: 'error' });
    }
  }, [tenantId]);

  const mapJob = (job: BuildJob): BuildRecord => ({
    id: job.id,
    tenant_id: job.tenant_id,
    type: job.full_rebuild ? 'full' : 'incremental',
    reason: job.reason,
    page_count: job.pages_built || 0,
    duration_ms: job.duration_ms || 0,
    status: job.status,
    created_at: job.created_at,
    started_at: job.started_at,
    finished_at: job.finished_at,
    error_log: job.error_log,
    log_lines: job.error_log
      ? job.error_log
          .split('\n')
          .map((line) => line.trimEnd())
          .filter((line) => line.length > 0)
      : [],
  });

  const fetchBuilds = useCallback(async () => {
    if (tenantId <= 0) return;
    setLoading(true);
    try {
      const res = await api.adminListBuilds({
        page: String(page),
        per_page: String(perPage),
        tenant_id: String(tenantId),
      }) as ApiResponse<BuildJob[]>;

      const items = (res.data || []).map(mapJob);
      setBuilds(items);
      setExpandedId(items.length > 0 ? items[0].id : null);
      setTotal(res.meta?.total ?? items.length);

      const latest = items[0];
      if (!latest) {
        setGlobalStatus('idle');
        setStats({
          last_build_time: null,
          last_duration_ms: 0,
          total_pages: 0,
          output_size_mb: 0,
        });
      } else {
        let status = 'idle';
        if (latest.status === 'queued' || latest.status === 'running') {
          status = 'building';
        } else if (latest.status === 'success') {
          status = 'success';
        } else if (latest.status === 'failed' || latest.status === 'mq_failed') {
          status = 'failed';
        }
        setGlobalStatus(status);
        setStats({
          last_build_time: latest.created_at,
          last_duration_ms: latest.duration_ms,
          total_pages: latest.page_count,
          output_size_mb: 0,
        });
      }
    } catch (err) {
      if (err instanceof ApiError && err.code === 40401) {
        setToast({ message: '后端缺少 /admin/builds 接口，请重启后端服务到最新代码', type: 'error' });
      } else {
        const msg = err instanceof ApiError ? err.message : '加载构建记录失败';
        setToast({ message: msg, type: 'error' });
      }
      setBuilds([]);
      setTotal(0);
      setGlobalStatus('failed');
    } finally {
      setLoading(false);
    }
  }, [page, perPage, tenantId]);

  useEffect(() => {
    fetchTenants();
  }, [fetchTenants]);

  useEffect(() => {
    if (tenantId <= 0) return;
    fetchBuilds();
  }, [fetchBuilds, tenantId]);

  // Poll while there are active jobs.
  useEffect(() => {
    const active = builds.some((b) => b.status === 'queued' || b.status === 'running');
    if (!active) return;
    const timer = setInterval(() => {
      fetchBuilds();
    }, 3000);
    return () => clearInterval(timer);
  }, [builds, fetchBuilds]);

  // ─── Actions ───

  const handleFullBuild = () => {
    setConfirmDialog({
      open: true,
      title: '全量构建',
      message: '确定要执行全量构建吗？这将重新生成所有页面。',
      onConfirm: async () => {
        if (tenantId <= 0) {
          setToast({ message: '请先选择站点', type: 'error' });
          return;
        }
        setConfirmLoading(true);
        try {
          const res = await api.adminTriggerBuild(true, [], tenantId);
          if (res.data?.status === 'no_changes') {
            setToast({ message: res.data.message || '没有检测到变更', type: 'success' });
          } else {
            setToast({ message: `全量构建已触发，任务ID: ${res.data?.build_job_id}`, type: 'success' });
          }
          await fetchBuilds();
        } catch {
          setToast({ message: '触发全量构建失败', type: 'error' });
        } finally {
          setConfirmLoading(false);
          setConfirmDialog((prev) => ({ ...prev, open: false }));
        }
      },
    });
  };

  const handleIncrementalBuild = () => {
    setConfirmDialog({
      open: true,
      title: '增量构建',
      message: '确定要执行增量构建吗？将只重新生成有变更的页面。',
      onConfirm: async () => {
        if (tenantId <= 0) {
          setToast({ message: '请先选择站点', type: 'error' });
          return;
        }
        setConfirmLoading(true);
        try {
          const res = await api.adminTriggerBuild(false, [], tenantId);
          if (res.data?.status === 'no_changes') {
            setToast({ message: res.data.message || '没有检测到变更', type: 'success' });
          } else {
            setToast({ message: `增量构建已触发，任务ID: ${res.data?.build_job_id}`, type: 'success' });
          }
          await fetchBuilds();
        } catch {
          setToast({ message: '触发增量构建失败', type: 'error' });
        } finally {
          setConfirmLoading(false);
          setConfirmDialog((prev) => ({ ...prev, open: false }));
        }
      },
    });
  };

  const handlePurgeCache = () => {
    setConfirmDialog({
      open: true,
      title: '清除缓存',
      message: '确定要清除所有构建缓存吗？下次构建将完全从头开始。',
      onConfirm: async () => {
        setConfirmLoading(true);
        try {
          const res = await api.adminPurgeCache();
          const keys = res.data?.keys || [];
          setToast({ message: `缓存已清除: ${keys.join(', ') || 'none'}`, type: 'success' });
        } catch {
          setToast({ message: '清除缓存失败', type: 'error' });
        } finally {
          setConfirmLoading(false);
          setConfirmDialog((prev) => ({ ...prev, open: false }));
        }
      },
    });
  };

  const handleFixStuck = () => {
    setConfirmDialog({
      open: true,
      title: '修复卡住的构建任务',
      message: '将把超过 10 分钟仍处于"排队中"或"构建中"的任务标记为"已取消"，然后可重新触发构建。',
      onConfirm: async () => {
        setConfirmLoading(true);
        try {
          const res = await api.adminFixStuckJobs(tenantId > 0 ? tenantId : undefined);
          const cancelled = res.data?.cancelled ?? 0;
          setToast({
            message: cancelled > 0
              ? `已取消 ${cancelled} 个卡住的任务，请重新触发构建`
              : (res.data?.message || '没有发现卡住的任务'),
            type: 'success',
          });
          await fetchBuilds();
        } catch {
          setToast({ message: '修复失败，请检查后端日志', type: 'error' });
        } finally {
          setConfirmLoading(false);
          setConfirmDialog((prev) => ({ ...prev, open: false }));
        }
      },
    });
  };

  // ─── Pagination ───

  const totalPages = Math.ceil(total / perPage) || 1;
  const paginatedBuilds = builds;

  // ─── Render ───

  return (
    <div className="max-w-6xl">
      {/* Toast */}
      {toast && (
        <Toast
          message={toast.message}
          type={toast.type}
          onClose={() => setToast(null)}
        />
      )}

      {/* Confirm Dialog */}
      <ConfirmDialog
        open={confirmDialog.open}
        title={confirmDialog.title}
        message={confirmDialog.message}
        onConfirm={confirmDialog.onConfirm}
        onCancel={() => setConfirmDialog((prev) => ({ ...prev, open: false }))}
        loading={confirmLoading}
      />

      {/* Top Action Area */}
      <div className="flex flex-col gap-4 mb-6">
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
          <div className="flex items-center gap-4">
            <h1 className="text-2xl font-bold text-text">静态构建</h1>
            <GlobalStatusIndicator status={globalStatus} />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              onClick={handleFullBuild}
              className="inline-flex items-center gap-2 px-4 py-2.5 text-sm font-medium text-white bg-primary rounded-lg hover:bg-primary/90 transition-colors"
            >
              <Hammer size={16} />
              全量构建
            </button>
            <button
              onClick={handleIncrementalBuild}
              className="inline-flex items-center gap-2 px-4 py-2.5 text-sm font-medium text-primary bg-primary/10 rounded-lg hover:bg-primary/20 transition-colors"
            >
              <RefreshCw size={16} />
              增量构建
            </button>
            <button
              onClick={handlePurgeCache}
              className="inline-flex items-center gap-2 px-4 py-2.5 text-sm font-medium text-text-secondary border border-border rounded-lg hover:bg-bg-secondary transition-colors"
            >
              <Trash2 size={16} />
              清除缓存
            </button>
            <button
              onClick={handleFixStuck}
              className="inline-flex items-center gap-2 px-4 py-2.5 text-sm font-medium text-orange-600 border border-orange-200 rounded-lg hover:bg-orange-50 transition-colors"
              title="取消长时间卡住的排队/构建中任务"
            >
              <Wrench size={16} />
              修复卡住
            </button>
          </div>
        </div>

        <div className="flex items-center gap-3">
          <span className="text-sm text-text-secondary">站点</span>
          <select
            value={tenantId}
            onChange={(e) => {
              setTenantId(Number(e.target.value));
              setPage(1);
            }}
            className="h-10 min-w-64 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
          >
            {tenants.length === 0 ? (
              <option value={0}>暂无站点</option>
            ) : (
              tenants.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name} ({t.slug})
                </option>
              ))
            )}
          </select>
        </div>
      </div>

      {/* Stats Cards */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4 mb-6">
        <StatsCard
          icon={Clock}
          iconColor="bg-blue-500"
          label="上次构建时间"
          value={formatDate(stats.last_build_time)}
        />
        <StatsCard
          icon={Timer}
          iconColor="bg-green-500"
          label="构建耗时"
          value={formatDuration(stats.last_duration_ms)}
        />
        <StatsCard
          icon={FileText}
          iconColor="bg-purple-500"
          label="生成页面数"
          value={`${stats.total_pages} 页`}
        />
        <StatsCard
          icon={HardDrive}
          iconColor="bg-orange-500"
          label="输出目录大小"
          value={`${stats.output_size_mb} MB`}
        />
      </div>

      {/* Build History Table */}
      <div className="bg-white rounded-xl border border-border overflow-hidden">

        {/* ── Mobile card list (< sm) ── */}
        <div className="sm:hidden divide-y divide-border-light">
          {loading ? (
            [...Array(3)].map((_, i) => (
              <div key={i} className="p-4 animate-pulse space-y-2">
                <div className="h-4 w-24 bg-bg-tertiary rounded" />
                <div className="h-3 w-40 bg-bg-tertiary rounded" />
              </div>
            ))
          ) : paginatedBuilds.length === 0 ? (
            <div className="p-10 text-center text-text-muted">
              <Hammer size={36} className="mx-auto mb-2 opacity-30" />
              <p className="text-sm">暂无构建记录</p>
            </div>
          ) : (
            paginatedBuilds.map((build) => (
              <div key={`m-${build.id}`}>
                <button
                  className="w-full text-left p-4"
                  onClick={() => setExpandedId(expandedId === build.id ? null : build.id)}
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex-1 min-w-0">
                      <div className="flex items-center gap-2 flex-wrap">
                        <span className="font-mono text-xs text-text-muted">#{build.id}</span>
                        <span className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${
                          build.type === 'full' ? 'bg-indigo-100 text-indigo-700' : 'bg-teal-100 text-teal-700'
                        }`}>
                          {build.type === 'full' ? '全量' : '增量'}
                        </span>
                        <StatusBadge status={build.status} />
                      </div>
                      <p className="text-xs text-text-secondary mt-1">{build.reason}</p>
                      <p className="text-xs text-text-muted mt-0.5">
                        {formatDate(build.created_at)}
                        {build.page_count > 0 && ` · ${build.page_count} 页`}
                        {build.duration_ms > 0 && ` · ${formatDuration(build.duration_ms)}`}
                      </p>
                    </div>
                    {expandedId === build.id ? <ChevronUp size={16} className="text-text-muted shrink-0 mt-1" /> : <ChevronDown size={16} className="text-text-muted shrink-0 mt-1" />}
                  </div>
                </button>
                {expandedId === build.id && (
                  <BuildLogPanel lines={build.log_lines.length > 0 ? build.log_lines : ['暂无详细日志，建议查看 build_jobs.error_log']} />
                )}
              </div>
            ))
          )}
        </div>

        {/* ── Desktop table (≥ sm) ── */}
        <div className="hidden sm:block overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border bg-bg-secondary">
                <th className="text-left px-5 py-3 font-medium text-text-secondary">构建ID</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary">类型</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary">触发原因</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary">页面数</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary">耗时</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary">状态</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary">时间 (UTC)</th>
                <th className="w-10" />
              </tr>
            </thead>
            <tbody>
              {loading ? (
                [...Array(6)].map((_, i) => (
                  <tr key={i} className="border-b border-border-light animate-pulse">
                    <td className="px-5 py-4"><div className="h-4 w-24 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-14 bg-bg-tertiary rounded-full" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-16 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-10 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-12 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-14 bg-bg-tertiary rounded-full" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-32 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4" />
                  </tr>
                ))
              ) : paginatedBuilds.length === 0 ? (
                <tr>
                  <td colSpan={8} className="px-5 py-16 text-center">
                    <div className="text-text-muted">
                      <Hammer size={40} className="mx-auto mb-3 opacity-30" />
                      <p className="text-sm">暂无构建记录</p>
                    </div>
                  </td>
                </tr>
              ) : (
                paginatedBuilds.map((build) => (
                  <React.Fragment key={build.id}>
                    <tr
                      className="border-b border-border-light hover:bg-bg-secondary/50 cursor-pointer transition-colors"
                      onClick={() => setExpandedId(expandedId === build.id ? null : build.id)}
                    >
                      <td className="px-5 py-3.5 font-mono text-xs text-text">{build.id}</td>
                      <td className="px-3 py-3.5">
                        <span
                          className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${
                            build.type === 'full'
                              ? 'bg-indigo-100 text-indigo-700'
                              : 'bg-teal-100 text-teal-700'
                          }`}
                        >
                          {build.type === 'full' ? '全量' : '增量'}
                        </span>
                      </td>
                      <td className="px-3 py-3.5 text-text-secondary">{build.reason}</td>
                      <td className="px-3 py-3.5 text-text">
                        {build.page_count > 0 ? build.page_count : '-'}
                      </td>
                      <td className="px-3 py-3.5 text-text">{formatDuration(build.duration_ms)}</td>
                      <td className="px-3 py-3.5">
                        <StatusBadge status={build.status} />
                      </td>
                      <td className="px-3 py-3.5 text-text-secondary text-xs">
                        {formatDate(build.created_at)}
                      </td>
                      <td className="px-3 py-3.5 text-text-muted">
                        {expandedId === build.id ? (
                          <ChevronUp size={16} />
                        ) : (
                          <ChevronDown size={16} />
                        )}
                      </td>
                    </tr>
                    {expandedId === build.id && (
                      <tr>
                        <td colSpan={8} className="p-0">
                          <BuildLogPanel lines={build.log_lines.length > 0 ? build.log_lines : ['暂无详细日志，建议查看 build_jobs.error_log']} />
                        </td>
                      </tr>
                    )}
                  </React.Fragment>
                ))
              )}
            </tbody>
          </table>
        </div>{/* end desktop table */}

        {/* Pagination */}
        {!loading && totalPages > 1 && (
          <div className="flex items-center justify-between px-5 py-3 border-t border-border-light bg-bg-secondary">
            <span className="text-xs text-text-muted">
              共 {total} 条记录，第 {page}/{totalPages} 页
            </span>
            <div className="flex items-center gap-1">
              <button
                disabled={page === 1}
                onClick={() => setPage((p) => p - 1)}
                className="p-1.5 rounded-lg hover:bg-bg-tertiary disabled:opacity-30 disabled:cursor-not-allowed transition-colors"
              >
                <ChevronLeft size={16} className="text-text-secondary" />
              </button>
              {[...Array(totalPages)].map((_, i) => (
                <button
                  key={i + 1}
                  onClick={() => setPage(i + 1)}
                  className={`w-8 h-8 rounded-lg text-xs font-medium transition-colors ${
                    page === i + 1
                      ? 'bg-primary text-white'
                      : 'text-text-secondary hover:bg-bg-tertiary'
                  }`}
                >
                  {i + 1}
                </button>
              ))}
              <button
                disabled={page === totalPages}
                onClick={() => setPage((p) => p + 1)}
                className="p-1.5 rounded-lg hover:bg-bg-tertiary disabled:opacity-30 disabled:cursor-not-allowed transition-colors"
              >
                <ChevronRight size={16} className="text-text-secondary" />
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
