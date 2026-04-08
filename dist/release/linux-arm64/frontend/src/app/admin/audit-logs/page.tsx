'use client';

import { useState, useEffect, useCallback } from 'react';
import { api } from '@/lib/api';
import type { AuditLog, ApiResponse } from '@/types';
import {
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  ChevronUp,
  Shield,
  Filter,
} from 'lucide-react';

const ACTION_STYLES: Record<string, string> = {
  create: 'bg-green-100 text-green-700',
  update: 'bg-blue-100 text-blue-700',
  delete: 'bg-red-100 text-red-600',
  login: 'bg-purple-100 text-purple-700',
  logout: 'bg-gray-100 text-gray-600',
  status_change: 'bg-yellow-100 text-yellow-700',
};

const RESOURCE_OPTIONS = [
  { value: '', label: '全部资源' },
  { value: 'content', label: '内容' },
  { value: 'user', label: '用户' },
  { value: 'category', label: '分类' },
  { value: 'tag', label: '标签' },
  { value: 'comment', label: '评论' },
  { value: 'product', label: '产品' },
  { value: 'order', label: '订单' },
  { value: 'config', label: '配置' },
  { value: 'media', label: '媒体' },
];

const ACTION_OPTIONS = [
  { value: '', label: '全部动作' },
  { value: 'create', label: '创建' },
  { value: 'update', label: '更新' },
  { value: 'delete', label: '删除' },
  { value: 'login', label: '登录' },
  { value: 'status_change', label: '状态变更' },
];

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

function ActionBadge({ action }: { action: string }) {
  return (
    <span
      className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${
        ACTION_STYLES[action] || 'bg-gray-100 text-gray-600'
      }`}
    >
      {action}
    </span>
  );
}

function tryParseJson(str?: string): object | null {
  if (!str) return null;
  try {
    return JSON.parse(str);
  } catch {
    return null;
  }
}

function JsonDiff({ oldValue, newValue }: { oldValue?: string; newValue?: string }) {
  const oldJson = tryParseJson(oldValue);
  const newJson = tryParseJson(newValue);

  return (
    <div className="grid grid-cols-1 md:grid-cols-2 gap-4 px-5 py-4 bg-bg-secondary border-t border-border-light">
      <div>
        <h4 className="text-xs font-medium text-text-muted mb-2">旧值</h4>
        <div className="bg-white rounded-lg border border-border p-3 overflow-x-auto max-h-60 overflow-y-auto">
          {oldJson ? (
            <pre className="text-xs font-mono text-text whitespace-pre-wrap">
              {JSON.stringify(oldJson, null, 2)}
            </pre>
          ) : oldValue ? (
            <pre className="text-xs font-mono text-text whitespace-pre-wrap">{oldValue}</pre>
          ) : (
            <span className="text-xs text-text-muted italic">（空）</span>
          )}
        </div>
      </div>
      <div>
        <h4 className="text-xs font-medium text-text-muted mb-2">新值</h4>
        <div className="bg-white rounded-lg border border-border p-3 overflow-x-auto max-h-60 overflow-y-auto">
          {newJson ? (
            <pre className="text-xs font-mono text-text whitespace-pre-wrap">
              {JSON.stringify(newJson, null, 2)}
            </pre>
          ) : newValue ? (
            <pre className="text-xs font-mono text-text whitespace-pre-wrap">{newValue}</pre>
          ) : (
            <span className="text-xs text-text-muted italic">（空）</span>
          )}
        </div>
      </div>
    </div>
  );
}

export default function AuditLogsPage() {
  const [logs, setLogs] = useState<AuditLog[]>([]);
  const [loading, setLoading] = useState(true);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [perPage] = useState(20);
  const [actionFilter, setActionFilter] = useState('');
  const [resourceFilter, setResourceFilter] = useState('');
  const [dateFrom, setDateFrom] = useState('');
  const [dateTo, setDateTo] = useState('');
  const [expandedId, setExpandedId] = useState<number | null>(null);

  const fetchLogs = useCallback(async () => {
    setLoading(true);
    try {
      const params: Record<string, string> = {
        page: String(page),
        per_page: String(perPage),
      };
      if (actionFilter) params.action = actionFilter;
      if (resourceFilter) params.resource_type = resourceFilter;
      if (dateFrom) params.date_from = dateFrom;
      if (dateTo) params.date_to = dateTo;

      const res = (await api.adminGetAuditLogs(params)) as ApiResponse<AuditLog[]>;
      setLogs(res.data || []);
      setTotal(res.meta?.total || 0);
    } catch (err) {
      console.error('Failed to load audit logs:', err);
    } finally {
      setLoading(false);
    }
  }, [page, perPage, actionFilter, resourceFilter, dateFrom, dateTo]);

  useEffect(() => {
    fetchLogs();
  }, [fetchLogs]);

  const totalPages = Math.ceil(total / perPage);

  return (
    <div className="max-w-6xl">
      <div className="flex items-center justify-between mb-6">
        <h1 className="text-2xl font-bold text-text">审计日志</h1>
      </div>

      {/* Filter bar */}
      <div className="bg-white rounded-xl border border-border p-4 mb-4 flex flex-wrap items-center gap-3">
        <Filter size={16} className="text-text-muted" />

        <select
          value={actionFilter}
          onChange={(e) => { setActionFilter(e.target.value); setPage(1); }}
          className="h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
        >
          {ACTION_OPTIONS.map((opt) => (
            <option key={opt.value} value={opt.value}>{opt.label}</option>
          ))}
        </select>

        <select
          value={resourceFilter}
          onChange={(e) => { setResourceFilter(e.target.value); setPage(1); }}
          className="h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
        >
          {RESOURCE_OPTIONS.map((opt) => (
            <option key={opt.value} value={opt.value}>{opt.label}</option>
          ))}
        </select>

        <input
          type="date"
          value={dateFrom}
          onChange={(e) => { setDateFrom(e.target.value); setPage(1); }}
          className="h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
        />
        <span className="text-text-muted text-sm">至</span>
        <input
          type="date"
          value={dateTo}
          onChange={(e) => { setDateTo(e.target.value); setPage(1); }}
          className="h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
        />
      </div>

      {/* Table */}
      <div className="bg-white rounded-xl border border-border overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border bg-bg-secondary">
                <th className="text-left px-5 py-3 font-medium text-text-secondary w-40">时间</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-28">操作者</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-24">动作</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-24">资源类型</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-24">资源ID</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary">IP地址</th>
                <th className="w-10" />
              </tr>
            </thead>
            <tbody>
              {loading ? (
                [...Array(8)].map((_, i) => (
                  <tr key={i} className="border-b border-border-light animate-pulse">
                    <td className="px-5 py-4"><div className="h-4 w-32 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-16 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-14 bg-bg-tertiary rounded-full" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-16 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-12 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-24 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4" />
                  </tr>
                ))
              ) : logs.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-5 py-12 text-center">
                    <Shield size={36} className="mx-auto text-text-muted mb-2" />
                    <p className="text-text-muted text-sm">暂无审计日志</p>
                  </td>
                </tr>
              ) : (
                logs.map((log) => (
                  <tr key={log.id} className="group">
                    <td colSpan={7} className="p-0">
                      <div
                        onClick={() => setExpandedId(expandedId === log.id ? null : log.id)}
                        className="flex items-center cursor-pointer border-b border-border-light hover:bg-bg-secondary transition-colors"
                      >
                        <td className="px-5 py-3 text-text-muted text-xs w-40 whitespace-nowrap">
                          {formatDate(log.created_at)}
                        </td>
                        <td className="px-3 py-3 text-text text-sm w-28">
                          {log.operator_name}
                        </td>
                        <td className="px-3 py-3 w-24">
                          <ActionBadge action={log.action} />
                        </td>
                        <td className="px-3 py-3 text-text-secondary text-sm w-24">
                          {log.resource_type}
                        </td>
                        <td className="px-3 py-3 text-text font-mono text-xs w-24">
                          {log.resource_id}
                        </td>
                        <td className="px-3 py-3 text-text-muted text-xs font-mono">
                          {log.ip}
                        </td>
                        <td className="px-3 py-3 w-10">
                          {(log.old_value || log.new_value) && (
                            expandedId === log.id ? (
                              <ChevronUp size={16} className="text-text-muted" />
                            ) : (
                              <ChevronDown size={16} className="text-text-muted" />
                            )
                          )}
                        </td>
                      </div>
                      {expandedId === log.id && (log.old_value || log.new_value) && (
                        <JsonDiff oldValue={log.old_value} newValue={log.new_value} />
                      )}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>

        {/* Pagination */}
        {totalPages > 1 && (
          <div className="flex items-center justify-between px-5 py-3 border-t border-border">
            <span className="text-xs text-text-muted">
              共 {total} 条，第 {page}/{totalPages} 页
            </span>
            <div className="flex items-center gap-1">
              <button
                onClick={() => setPage((p) => Math.max(1, p - 1))}
                disabled={page === 1}
                className="p-1.5 rounded hover:bg-bg-secondary disabled:opacity-30 disabled:cursor-not-allowed transition-colors"
              >
                <ChevronLeft size={16} className="text-text-secondary" />
              </button>
              {Array.from({ length: Math.min(totalPages, 7) }, (_, i) => {
                let pageNum: number;
                if (totalPages <= 7) {
                  pageNum = i + 1;
                } else if (page <= 4) {
                  pageNum = i + 1;
                } else if (page >= totalPages - 3) {
                  pageNum = totalPages - 6 + i;
                } else {
                  pageNum = page - 3 + i;
                }
                return (
                  <button
                    key={pageNum}
                    onClick={() => setPage(pageNum)}
                    className={`w-8 h-8 rounded text-xs font-medium transition-colors ${
                      page === pageNum
                        ? 'bg-primary text-white'
                        : 'text-text-secondary hover:bg-bg-secondary'
                    }`}
                  >
                    {pageNum}
                  </button>
                );
              })}
              <button
                onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                disabled={page === totalPages}
                className="p-1.5 rounded hover:bg-bg-secondary disabled:opacity-30 disabled:cursor-not-allowed transition-colors"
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
