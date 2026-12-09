'use client';

import { useState, useEffect, useCallback } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { api } from '@/lib/api';
import type { Content, ApiResponse } from '@/types';
import CurationModal from '@/components/CurationModal';
import { Plus, Search, ChevronLeft, ChevronRight, Trash2, Pencil, Pin } from 'lucide-react';

const STATUS_OPTIONS = [
  { value: '', label: '全部状态' },
  { value: 'draft', label: '草稿' },
  { value: 'review', label: '审核中' },
  { value: 'published', label: '已发布' },
  { value: 'hidden', label: '已隐藏' },
];

const TYPE_OPTIONS = [
  { value: '', label: '全部类型' },
  { value: 'article', label: '文章' },
  { value: 'page', label: '页面' },
];

const STATUS_LABELS: Record<string, string> = {
  draft: '草稿',
  review: '审核中',
  published: '已发布',
  hidden: '已隐藏',
  deleted: '已删除',
};

const TYPE_LABELS: Record<string, string> = {
  article: '文章',
  page: '页面',
};

function StatusBadge({ status }: { status: string }) {
  const styles: Record<string, string> = {
    draft: 'bg-gray-100 text-gray-600',
    review: 'bg-amber-100 text-amber-700',
    published: 'bg-green-100 text-green-700',
    hidden: 'bg-red-100 text-red-600',
    deleted: 'bg-gray-100 text-gray-400 line-through',
  };
  return (
    <span className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${styles[status] || 'bg-gray-100 text-gray-600'}`}>
      {STATUS_LABELS[status] || status}
    </span>
  );
}

function TypeBadge({ type }: { type: string }) {
  return (
    <span className="inline-block px-2 py-0.5 rounded bg-bg-tertiary text-text-secondary text-xs font-medium">
      {TYPE_LABELS[type] || type}
    </span>
  );
}

function formatDate(dateStr: string) {
  const d = new Date(dateStr);
  return d.toLocaleDateString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export default function ContentsPage() {
  const router = useRouter();
  const [contents, setContents] = useState<Content[]>([]);
  const [loading, setLoading] = useState(true);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [perPage] = useState(20);
  const [statusFilter, setStatusFilter] = useState('');
  const [typeFilter, setTypeFilter] = useState('');
  const [keyword, setKeyword] = useState('');
  const [searchInput, setSearchInput] = useState('');
  const [statusDropdownId, setStatusDropdownId] = useState<string | null>(null);
  const [curationTarget, setCurationTarget] = useState<Content | null>(null);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [batchMessage, setBatchMessage] = useState('');

  const fetchContents = useCallback(async () => {
    setLoading(true);
    try {
      const params: Record<string, string> = {
        page: String(page),
        per_page: String(perPage),
      };
      if (statusFilter) params.status = statusFilter;
      if (typeFilter) params.type = typeFilter;
      if (keyword) params.keyword = keyword;

      const res = (await api.adminGetContents(params)) as ApiResponse<Content[]>;
      setContents(res.data || []);
      setTotal(res.meta?.total || 0);
    } catch (err) {
      console.error('Failed to load contents:', err);
    } finally {
      setLoading(false);
    }
  }, [page, perPage, statusFilter, typeFilter, keyword]);

  useEffect(() => {
    fetchContents();
  }, [fetchContents]);

  useEffect(() => {
    setSelectedIds(new Set());
  }, [page, statusFilter, typeFilter, keyword]);

  const totalPages = Math.ceil(total / perPage);

  const handleSearch = () => {
    setPage(1);
    setKeyword(searchInput);
  };

  const handleStatusChange = async (id: string, newStatus: string) => {
    try {
      const res = (await api.adminUpdateStatus(id, newStatus)) as ApiResponse<{
        content: Content;
        build_queued?: boolean;
      }>;
      setStatusDropdownId(null);
      if (res.data?.build_queued === false) {
        setBatchMessage('内容状态已更新，但构建未入队，线上站点可能仍是旧内容，请稍后重试或检查消息队列');
      }
      fetchContents();
    } catch (err) {
      console.error('Failed to update status:', err);
    }
  };

  const handleDelete = async (id: string, title: string) => {
    if (!window.confirm(`确定要删除「${title}」吗？此操作将软删除该内容。`)) return;
    try {
      await api.adminDeleteContent(id);
      fetchContents();
    } catch (err) {
      console.error('Failed to delete content:', err);
    }
  };

  const toggleSelect = (id: string) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const toggleSelectAll = () => {
    if (selectedIds.size === contents.length) {
      setSelectedIds(new Set());
      return;
    }
    setSelectedIds(new Set(contents.map((c) => c.id)));
  };

  const handleBatchStatusChange = async (status: string) => {
    if (selectedIds.size === 0) return;
    try {
      const res = await api.adminBatchUpdateContentStatus(Array.from(selectedIds), status) as ApiResponse<{
        total: number;
        success: number;
        failed: Array<{ id: string; error: string }>;
        build_queued?: boolean;
      }>;
      const failed = res.data.failed?.length ?? 0;
      const queuedNote = res.data.build_queued === false ? '（构建未入队，线上可能仍是旧内容）' : '';
      setBatchMessage(`批量更新完成：成功 ${res.data.success}，失败 ${failed}${queuedNote}`);
      setSelectedIds(new Set());
      fetchContents();
    } catch (err) {
      setBatchMessage(`批量更新失败：${err instanceof Error ? err.message : '未知错误'}`);
    }
  };

  const handleBatchDelete = async () => {
    if (selectedIds.size === 0) return;
    if (!window.confirm(`确定要批量删除 ${selectedIds.size} 条内容吗？`)) return;
    try {
      const res = await api.adminBatchDeleteContents(Array.from(selectedIds)) as ApiResponse<{
        total: number;
        success: number;
        failed: Array<{ id: string; error: string }>;
      }>;
      const failed = res.data.failed?.length ?? 0;
      setBatchMessage(`批量删除完成：成功 ${res.data.success}，失败 ${failed}`);
      setSelectedIds(new Set());
      fetchContents();
    } catch (err) {
      setBatchMessage(`批量删除失败：${err instanceof Error ? err.message : '未知错误'}`);
    }
  };

  return (
    <div className="max-w-6xl">
      {/* Header */}
      <div className="flex items-center justify-between flex-wrap gap-3 mb-6">
        <h1 className="text-2xl font-bold text-text">内容管理</h1>
        <Link
          href="/admin/contents/new"
          className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary-hover transition-colors"
        >
          <Plus size={16} />
          新建内容
        </Link>
      </div>

      {/* Filter bar */}
      <div className="bg-white rounded-xl border border-border p-4 mb-4 flex flex-wrap items-center gap-3">
        <select
          value={statusFilter}
          onChange={(e) => { setStatusFilter(e.target.value); setPage(1); }}
          className="w-full sm:w-auto h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
        >
          {STATUS_OPTIONS.map((opt) => (
            <option key={opt.value} value={opt.value}>{opt.label}</option>
          ))}
        </select>

        <select
          value={typeFilter}
          onChange={(e) => { setTypeFilter(e.target.value); setPage(1); }}
          className="w-full sm:w-auto h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
        >
          {TYPE_OPTIONS.map((opt) => (
            <option key={opt.value} value={opt.value}>{opt.label}</option>
          ))}
        </select>

        <div className="relative flex-1 min-w-[200px]">
          <Search size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-text-muted" />
          <input
            type="text"
            placeholder="搜索标题或关键词..."
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && handleSearch()}
            className="w-full h-9 pl-9 pr-4 rounded-lg border border-border bg-white text-sm text-text placeholder:text-text-muted focus:outline-none focus:border-primary"
          />
        </div>

        <button
          onClick={handleSearch}
          className="h-9 px-4 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary-hover transition-colors"
        >
          搜索
        </button>
      </div>

      {batchMessage && (
        <div className="mb-4 rounded-lg border border-border bg-white px-4 py-2 text-sm text-text-secondary">
          {batchMessage}
        </div>
      )}

      {!loading && contents.length > 0 && (
        <div className="mb-3 flex items-center justify-between rounded-lg border border-border bg-white px-4 py-2">
          <label className="flex items-center gap-2 text-sm text-text-secondary cursor-pointer">
            <input
              type="checkbox"
              checked={selectedIds.size === contents.length && contents.length > 0}
              onChange={toggleSelectAll}
              className="w-4 h-4 rounded border-border-light text-primary accent-primary"
            />
            全选当页（{selectedIds.size}/{contents.length}）
          </label>
          {selectedIds.size > 0 && (
            <div className="flex flex-wrap gap-2">
              <button
                onClick={() => handleBatchStatusChange('published')}
                className="px-3 py-1.5 rounded text-xs font-medium bg-green-600 text-white hover:bg-green-700 transition-colors"
              >
                批量发布
              </button>
              <button
                onClick={() => handleBatchStatusChange('hidden')}
                className="px-3 py-1.5 rounded text-xs font-medium bg-amber-600 text-white hover:bg-amber-700 transition-colors"
              >
                批量隐藏
              </button>
              <button
                onClick={handleBatchDelete}
                className="px-3 py-1.5 rounded text-xs font-medium bg-red-600 text-white hover:bg-red-700 transition-colors"
              >
                批量删除
              </button>
            </div>
          )}
        </div>
      )}

      {/* Table */}
      <div className="bg-white rounded-xl border border-border overflow-hidden">
        {/* Mobile card list */}
        <div className="sm:hidden divide-y divide-border">
          {loading ? (
            [...Array(3)].map((_, i) => (
              <div key={i} className="p-4 animate-pulse space-y-2">
                <div className="h-4 w-3/4 bg-bg-tertiary rounded" />
                <div className="h-3 w-1/2 bg-bg-tertiary rounded" />
              </div>
            ))
          ) : contents.length === 0 ? (
            <p className="p-8 text-center text-text-muted text-sm">暂无内容</p>
          ) : (
            contents.map((content) => (
              <div key={content.id} className={`p-4 ${selectedIds.has(content.id) ? 'bg-primary/5' : ''}`}>
                <div className="flex items-start gap-3">
                  <input
                    type="checkbox"
                    checked={selectedIds.has(content.id)}
                    onChange={() => toggleSelect(content.id)}
                    className="mt-1 w-4 h-4 rounded border-border-light accent-primary"
                  />
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <Link
                        href={`/admin/contents/${content.id}/edit`}
                        className="text-sm font-medium text-text hover:text-primary truncate"
                      >
                        {content.title}
                      </Link>
                      <StatusBadge status={content.status} />
                      <TypeBadge type={content.type} />
                    </div>
                    <p className="text-xs text-text-muted mt-0.5">{content.slug}</p>
                    <p className="text-xs text-text-muted mt-1">
                      {content.author?.display_name || content.author?.username || '-'} · {formatDate(content.updated_at)}
                    </p>
                  </div>
                </div>
                <div className="flex items-center gap-2 mt-3 ml-7">
                  <Link
                    href={`/admin/contents/${content.id}/edit`}
                    className="inline-flex items-center gap-1 px-2 py-1 text-xs text-primary hover:bg-bg-secondary rounded transition-colors"
                  >
                    <Pencil size={13} />
                    编辑
                  </Link>
                  <div className="relative">
                    <button
                      onClick={() => setStatusDropdownId(statusDropdownId === content.id ? null : content.id)}
                      className="px-2 py-1 text-xs text-text-secondary hover:bg-bg-secondary rounded transition-colors"
                    >
                      状态 ▾
                    </button>
                    {statusDropdownId === content.id && (
                      <div className="absolute left-0 top-full mt-1 w-28 bg-white rounded-lg shadow-lg border border-border py-1 z-50">
                        {['draft', 'review', 'published', 'hidden'].map((s) => (
                          <button
                            key={s}
                            onClick={() => handleStatusChange(content.id, s)}
                            disabled={content.status === s}
                            className={`block w-full text-left px-3 py-1.5 text-xs hover:bg-bg-secondary transition-colors ${
                              content.status === s ? 'text-text-muted' : 'text-text'
                            }`}
                          >
                            {STATUS_LABELS[s]}
                          </button>
                        ))}
                      </div>
                    )}
                  </div>
                  <button
                    onClick={() => setCurationTarget(content)}
                    className="inline-flex items-center gap-1 px-2 py-1 text-xs text-amber-700 hover:bg-amber-50 rounded transition-colors"
                  >
                    <Pin size={13} />
                    平台运营
                  </button>
                  <button
                    onClick={() => handleDelete(content.id, content.title)}
                    className="inline-flex items-center gap-1 px-2 py-1 text-xs text-red-500 hover:bg-red-50 rounded transition-colors"
                  >
                    <Trash2 size={13} />
                    删除
                  </button>
                </div>
              </div>
            ))
          )}
        </div>

        {/* Desktop table */}
        <div className="hidden sm:block overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border bg-bg-secondary">
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-10">选择</th>
                <th className="text-left px-5 py-3 font-medium text-text-secondary">标题</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-20">类型</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-24">状态</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-28">作者</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-40">更新时间</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-40">操作</th>
              </tr>
            </thead>
            <tbody>
              {loading ? (
                [...Array(5)].map((_, i) => (
                  <tr key={i} className="border-b border-border-light animate-pulse">
                    <td className="px-3 py-4"><div className="h-4 w-4 bg-bg-tertiary rounded" /></td>
                    <td className="px-5 py-4"><div className="h-4 w-48 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-12 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-14 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-16 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-28 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-20 bg-bg-tertiary rounded" /></td>
                  </tr>
                ))
              ) : contents.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-5 py-12 text-center text-text-muted">
                    暂无内容
                  </td>
                </tr>
              ) : (
                contents.map((content) => (
                  <tr key={content.id} className="border-b border-border-light hover:bg-bg-secondary transition-colors">
                    <td className="px-3 py-3">
                      <input
                        type="checkbox"
                        checked={selectedIds.has(content.id)}
                        onChange={() => toggleSelect(content.id)}
                        className="w-4 h-4 rounded border-border-light text-primary accent-primary"
                      />
                    </td>
                    <td className="px-5 py-3">
                      <div>
                        <Link
                          href={`/admin/contents/${content.id}/edit`}
                          className="text-text font-medium hover:text-primary transition-colors"
                        >
                          {content.title}
                        </Link>
                        <p className="text-xs text-text-muted mt-0.5">{content.slug}</p>
                      </div>
                    </td>
                    <td className="px-3 py-3">
                      <TypeBadge type={content.type} />
                    </td>
                    <td className="px-3 py-3">
                      <StatusBadge status={content.status} />
                    </td>
                    <td className="px-3 py-3 text-text-secondary">
                      {content.author?.display_name || content.author?.username || '-'}
                    </td>
                    <td className="px-3 py-3 text-text-muted text-xs">
                      {formatDate(content.updated_at)}
                    </td>
                    <td className="px-3 py-3">
                      <div className="flex items-center gap-2">
                        <Link
                          href={`/admin/contents/${content.id}/edit`}
                          className="inline-flex items-center gap-1 px-2 py-1 text-xs text-primary hover:bg-bg-secondary rounded transition-colors"
                        >
                          <Pencil size={13} />
                          编辑
                        </Link>

                        {/* Status quick change */}
                        <div className="relative">
                          <button
                            onClick={() => setStatusDropdownId(statusDropdownId === content.id ? null : content.id)}
                            className="px-2 py-1 text-xs text-text-secondary hover:bg-bg-secondary rounded transition-colors"
                          >
                            状态 ▾
                          </button>
                          {statusDropdownId === content.id && (
                            <div className="absolute right-0 top-full mt-1 w-28 bg-white rounded-lg shadow-lg border border-border py-1 z-50">
                              {['draft', 'review', 'published', 'hidden'].map((s) => (
                                <button
                                  key={s}
                                  onClick={() => handleStatusChange(content.id, s)}
                                  disabled={content.status === s}
                                  className={`block w-full text-left px-3 py-1.5 text-xs hover:bg-bg-secondary transition-colors ${
                                    content.status === s ? 'text-text-muted' : 'text-text'
                                  }`}
                                >
                                  {STATUS_LABELS[s]}
                                </button>
                              ))}
                            </div>
                          )}
                        </div>

                        <button
                          onClick={() => setCurationTarget(content)}
                          className="inline-flex items-center gap-1 px-2 py-1 text-xs text-amber-700 hover:bg-amber-50 rounded transition-colors"
                        >
                          <Pin size={13} />
                          运营
                        </button>

                        <button
                          onClick={() => handleDelete(content.id, content.title)}
                          className="inline-flex items-center gap-1 px-2 py-1 text-xs text-red-500 hover:bg-red-50 rounded transition-colors"
                        >
                          <Trash2 size={13} />
                          删除
                        </button>
                      </div>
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
      {curationTarget && (
        <CurationModal
          ownerType="platform"
          contentId={curationTarget.id}
          contentTitle={curationTarget.title}
          onClose={() => setCurationTarget(null)}
        />
      )}
    </div>
  );
}
