'use client';

import { useState, useEffect, useCallback } from 'react';
import Link from 'next/link';
import { api } from '@/lib/api';
import type { Content, ApiResponse } from '@/types';
import { Plus, Search, ChevronLeft, ChevronRight, Trash2, Pencil, Eye, Heart, MessageCircle } from 'lucide-react';

const STATUS_OPTIONS = [
  { value: '', label: '全部状态' },
  { value: 'draft', label: '草稿' },
  { value: 'review', label: '审核中' },
  { value: 'published', label: '已发布' },
  { value: 'hidden', label: '已隐藏' },
];

const STATUS_LABELS: Record<string, string> = {
  draft: '草稿',
  review: '审核中',
  published: '已发布',
  hidden: '已隐藏',
  deleted: '已删除',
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

export default function CreatorContentsPage() {
  const [contents, setContents] = useState<Content[]>([]);
  const [loading, setLoading] = useState(true);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [perPage] = useState(20);
  const [statusFilter, setStatusFilter] = useState('');
  const [keyword, setKeyword] = useState('');
  const [searchInput, setSearchInput] = useState('');

  const fetchContents = useCallback(async () => {
    setLoading(true);
    try {
      const params: Record<string, string> = {
        page: String(page),
        per_page: String(perPage),
      };
      if (statusFilter) params.status = statusFilter;
      if (keyword) params.keyword = keyword;

      const res = (await api.creatorGetContents(params)) as ApiResponse<Content[]>;
      setContents(res.data || []);
      setTotal(res.meta?.total || 0);
    } catch (err) {
      console.error('Failed to load contents:', err);
    } finally {
      setLoading(false);
    }
  }, [page, perPage, statusFilter, keyword]);

  useEffect(() => {
    fetchContents();
  }, [fetchContents]);

  const totalPages = Math.ceil(total / perPage);

  const handleSearch = () => {
    setPage(1);
    setKeyword(searchInput);
  };

  const handleDelete = async (id: string, title: string) => {
    if (!window.confirm(`确定要删除「${title}」吗？`)) return;
    try {
      await api.creatorDeleteContent(id);
      fetchContents();
    } catch (err) {
      console.error('Failed to delete content:', err);
    }
  };

  return (
    <div className="max-w-5xl">
      {/* Header */}
      <div className="flex items-center justify-between mb-6">
        <h1 className="text-2xl font-bold text-text">我的内容</h1>
        <Link
          href="/creator/contents/new"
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
          className="h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
        >
          {STATUS_OPTIONS.map((opt) => (
            <option key={opt.value} value={opt.value}>{opt.label}</option>
          ))}
        </select>

        <div className="relative flex-1 min-w-[200px]">
          <Search size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-text-muted" />
          <input
            type="text"
            placeholder="搜索标题..."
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

      {/* Table */}
      <div className="bg-white rounded-xl border border-border overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border bg-bg-secondary">
                <th className="text-left px-5 py-3 font-medium text-text-secondary">标题</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-24">状态</th>
                <th className="text-center px-3 py-3 font-medium text-text-secondary w-20">浏览</th>
                <th className="text-center px-3 py-3 font-medium text-text-secondary w-16">赞</th>
                <th className="text-center px-3 py-3 font-medium text-text-secondary w-16">评论</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-40">更新时间</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-28">操作</th>
              </tr>
            </thead>
            <tbody>
              {loading ? (
                [...Array(5)].map((_, i) => (
                  <tr key={i} className="border-b border-border-light animate-pulse">
                    <td className="px-5 py-4"><div className="h-4 w-48 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-14 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-10 bg-bg-tertiary rounded mx-auto" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-8 bg-bg-tertiary rounded mx-auto" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-8 bg-bg-tertiary rounded mx-auto" /></td>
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
                    <td className="px-5 py-3">
                      <Link
                        href={`/creator/contents/${content.id}/edit`}
                        className="text-text font-medium hover:text-primary transition-colors"
                      >
                        {content.title}
                      </Link>
                    </td>
                    <td className="px-3 py-3">
                      <StatusBadge status={content.status} />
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
                      {formatDate(content.updated_at)}
                    </td>
                    <td className="px-3 py-3">
                      <div className="flex items-center gap-2">
                        <Link
                          href={`/creator/contents/${content.id}/edit`}
                          className="inline-flex items-center gap-1 px-2 py-1 text-xs text-primary hover:bg-bg-secondary rounded transition-colors"
                        >
                          <Pencil size={13} />
                          编辑
                        </Link>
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
    </div>
  );
}
