'use client';

import React, { useState, useEffect, useRef, useCallback } from 'react';
import { api } from '@/lib/api';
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
} from 'lucide-react';

// ─────────────────────────── Types ───────────────────────────

type BuildStatus = 'queued' | 'building' | 'success' | 'failed';
type BuildType = 'full' | 'incremental';

interface BuildRecord {
  id: string;
  type: BuildType;
  triggered_by: string;
  page_count: number;
  duration_ms: number;
  status: BuildStatus;
  created_at: string;
  log_lines: string[];
}

interface BuildStats {
  last_build_time: string;
  last_duration_ms: number;
  total_pages: number;
  output_size_mb: number;
}

// ─────────────────────────── Mock Data ───────────────────────────

const MOCK_LOG_LINES = [
  '[2026-03-21 10:00:01] Starting build process...',
  '[2026-03-21 10:00:01] Loading configuration from /etc/cms/build.toml',
  '[2026-03-21 10:00:02] Resolving content dependencies...',
  '[2026-03-21 10:00:02] Found 128 content entries',
  '[2026-03-21 10:00:03] Generating category index pages...',
  '[2026-03-21 10:00:04] Generating tag index pages...',
  '[2026-03-21 10:00:05] Rendering markdown to HTML (128 pages)...',
  '[2026-03-21 10:00:08] Optimizing images (342 assets)...',
  '[2026-03-21 10:00:12] Generating sitemap.xml...',
  '[2026-03-21 10:00:12] Generating RSS feed...',
  '[2026-03-21 10:00:13] Writing output to /var/www/static/...',
  '[2026-03-21 10:00:14] Build completed successfully. 128 pages generated in 13.2s',
];

function generateMockHistory(): BuildRecord[] {
  const statuses: BuildStatus[] = ['success', 'success', 'failed', 'success', 'success', 'success', 'building', 'success', 'success', 'queued'];
  const types: BuildType[] = ['full', 'incremental', 'full', 'incremental', 'incremental', 'full', 'incremental', 'incremental', 'full', 'incremental'];
  const triggerers = ['admin', 'system', 'admin', 'webhook', 'admin', 'cron', 'admin', 'webhook', 'admin', 'admin'];
  const records: BuildRecord[] = [];

  for (let i = 0; i < 10; i++) {
    const date = new Date();
    date.setHours(date.getHours() - i * 3);
    records.push({
      id: `build-${String(1000 - i)}`,
      type: types[i],
      triggered_by: triggerers[i],
      page_count: statuses[i] === 'queued' ? 0 : Math.floor(Math.random() * 50) + 80,
      duration_ms: statuses[i] === 'queued' || statuses[i] === 'building' ? 0 : Math.floor(Math.random() * 15000) + 5000,
      status: statuses[i],
      created_at: date.toISOString(),
      log_lines: MOCK_LOG_LINES,
    });
  }
  return records;
}

const MOCK_STATS: BuildStats = {
  last_build_time: new Date(Date.now() - 3600000).toISOString(),
  last_duration_ms: 13200,
  total_pages: 128,
  output_size_mb: 42.5,
};

// ─────────────────────────── Helpers ───────────────────────────

function formatDate(dateStr: string) {
  const d = new Date(dateStr);
  return d.toLocaleDateString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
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
  building: 'bg-blue-100 text-blue-700 animate-pulse',
  success: 'bg-green-100 text-green-700',
  failed: 'bg-red-100 text-red-600',
};

const STATUS_LABELS: Record<BuildStatus, string> = {
  queued: '排队中',
  building: '构建中',
  success: '成功',
  failed: '失败',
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
  const [stats] = useState<BuildStats>(MOCK_STATS);
  const [globalStatus, setGlobalStatus] = useState<string>('idle');
  const [expandedId, setExpandedId] = useState<string | null>(null);
  const [page, setPage] = useState(1);
  const [perPage] = useState(10);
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

  // Load mock data
  useEffect(() => {
    setLoading(true);
    const timer = setTimeout(() => {
      setBuilds(generateMockHistory());
      // Derive global status from most recent build
      const mockHistory = generateMockHistory();
      const latest = mockHistory[0];
      if (latest) {
        setGlobalStatus(latest.status === 'queued' || latest.status === 'building' ? 'building' : latest.status);
      }
      setBuilds(mockHistory);
      setLoading(false);
    }, 600);
    return () => clearTimeout(timer);
  }, []);

  // Simulate build progress
  const simulateBuild = useCallback((buildId: string, type: BuildType) => {
    setGlobalStatus('building');

    // Transition from queued -> building after 1.5s
    setTimeout(() => {
      setBuilds((prev) =>
        prev.map((b) =>
          b.id === buildId ? { ...b, status: 'building' as BuildStatus } : b
        )
      );
    }, 1500);

    // Transition from building -> success after 5s
    setTimeout(() => {
      setBuilds((prev) =>
        prev.map((b) =>
          b.id === buildId
            ? {
                ...b,
                status: 'success' as BuildStatus,
                page_count: type === 'full' ? 128 : 12,
                duration_ms: Math.floor(Math.random() * 10000) + 3000,
              }
            : b
        )
      );
      setGlobalStatus('success');
    }, 5000);
  }, []);

  // ─── Actions ───

  const handleFullBuild = () => {
    setConfirmDialog({
      open: true,
      title: '全量构建',
      message: '确定要执行全量构建吗？这将重新生成所有页面。',
      onConfirm: async () => {
        setConfirmLoading(true);
        try {
          const res = await api.adminTriggerBuild(true);
          const buildId = res.data?.build_id || `build-${Date.now()}`;
          const newRecord: BuildRecord = {
            id: buildId,
            type: 'full',
            triggered_by: 'admin',
            page_count: 0,
            duration_ms: 0,
            status: 'queued',
            created_at: new Date().toISOString(),
            log_lines: MOCK_LOG_LINES,
          };
          setBuilds((prev) => [newRecord, ...prev]);
          setToast({ message: `全量构建已触发，ID: ${buildId}`, type: 'success' });
          simulateBuild(buildId, 'full');
        } catch {
          // API might not be live yet — still add mock record
          const buildId = `build-${Date.now()}`;
          const newRecord: BuildRecord = {
            id: buildId,
            type: 'full',
            triggered_by: 'admin',
            page_count: 0,
            duration_ms: 0,
            status: 'queued',
            created_at: new Date().toISOString(),
            log_lines: MOCK_LOG_LINES,
          };
          setBuilds((prev) => [newRecord, ...prev]);
          setToast({ message: `全量构建已触发，ID: ${buildId}`, type: 'success' });
          simulateBuild(buildId, 'full');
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
        setConfirmLoading(true);
        try {
          const res = await api.adminTriggerBuild(false);
          const buildId = res.data?.build_id || `build-${Date.now()}`;
          const newRecord: BuildRecord = {
            id: buildId,
            type: 'incremental',
            triggered_by: 'admin',
            page_count: 0,
            duration_ms: 0,
            status: 'queued',
            created_at: new Date().toISOString(),
            log_lines: MOCK_LOG_LINES,
          };
          setBuilds((prev) => [newRecord, ...prev]);
          setToast({ message: `增量构建已触发，ID: ${buildId}`, type: 'success' });
          simulateBuild(buildId, 'incremental');
        } catch {
          const buildId = `build-${Date.now()}`;
          const newRecord: BuildRecord = {
            id: buildId,
            type: 'incremental',
            triggered_by: 'admin',
            page_count: 0,
            duration_ms: 0,
            status: 'queued',
            created_at: new Date().toISOString(),
            log_lines: MOCK_LOG_LINES,
          };
          setBuilds((prev) => [newRecord, ...prev]);
          setToast({ message: `增量构建已触发，ID: ${buildId}`, type: 'success' });
          simulateBuild(buildId, 'incremental');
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
          await api.adminPurgeCache();
          setToast({ message: '缓存已清除', type: 'success' });
        } catch {
          setToast({ message: '缓存已清除（模拟）', type: 'success' });
        } finally {
          setConfirmLoading(false);
          setConfirmDialog((prev) => ({ ...prev, open: false }));
        }
      },
    });
  };

  // ─── Pagination ───

  const totalPages = Math.ceil(builds.length / perPage);
  const paginatedBuilds = builds.slice((page - 1) * perPage, page * perPage);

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
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 mb-6">
        <div className="flex items-center gap-4">
          <h1 className="text-2xl font-bold text-text">静态构建</h1>
          <GlobalStatusIndicator status={globalStatus} />
        </div>
        <div className="flex items-center gap-2">
          <button
            onClick={handleFullBuild}
            className="inline-flex items-center gap-2 px-5 py-2.5 text-sm font-medium text-white bg-primary rounded-lg hover:bg-primary/90 transition-colors"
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
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border bg-bg-secondary">
                <th className="text-left px-5 py-3 font-medium text-text-secondary">构建ID</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary">类型</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary">触发者</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary">页面数</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary">耗时</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary">状态</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary">时间</th>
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
                      <td className="px-3 py-3.5 text-text-secondary">{build.triggered_by}</td>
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
                          <BuildLogPanel lines={build.log_lines} />
                        </td>
                      </tr>
                    )}
                  </React.Fragment>
                ))
              )}
            </tbody>
          </table>
        </div>

        {/* Pagination */}
        {!loading && totalPages > 1 && (
          <div className="flex items-center justify-between px-5 py-3 border-t border-border-light bg-bg-secondary">
            <span className="text-xs text-text-muted">
              共 {builds.length} 条记录，第 {page}/{totalPages} 页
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
