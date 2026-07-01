'use client';

import { useState, useEffect, useCallback } from 'react';
import Link from 'next/link';
import { api } from '@/lib/api';
import type { Content, Category, ApiResponse } from '@/types';
import { Plus, Search, ChevronLeft, ChevronRight, Trash2, Pencil, Heart, MessageCircle, FolderOpen, Star } from 'lucide-react';
import CurationModal from '@/components/CurationModal';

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

const KIND_OPTIONS = [
  { value: '', label: '全部' },
  { value: 'article', label: '文章' },
  { value: 'text_post', label: '帖子' },
  { value: 'photo', label: '图片' },
  { value: 'video', label: '视频' },
];

const KIND_LABELS: Record<string, string> = {
  article: '文章',
  text_post: '帖子',
  photo: '图片',
  video: '视频',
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

function KindBadge({ kind }: { kind?: string }) {
  const safeKind = kind || 'article';
  return (
    <span className="inline-block rounded-full bg-bg-secondary px-2 py-0.5 text-xs font-medium text-text-secondary">
      {KIND_LABELS[safeKind] || safeKind}
    </span>
  );
}

function CategoryBadges({ categories }: { categories?: Category[] }) {
  if (!categories || categories.length === 0) return null;
  return (
    <span className="inline-flex flex-wrap gap-1 ml-2">
      {categories.map((cat) => (
        <span
          key={cat.id}
          className="inline-flex items-center px-1.5 py-0.5 rounded text-[10px] font-medium bg-blue-50 text-blue-600 border border-blue-100"
        >
          {cat.name}
        </span>
      ))}
    </span>
  );
}

function flattenCategories(cats: Category[], depth = 0): Array<Category & { depth: number }> {
  const result: Array<Category & { depth: number }> = [];
  for (const cat of cats) {
    result.push({ ...cat, depth });
    if (cat.children && cat.children.length > 0) {
      result.push(...flattenCategories(cat.children, depth + 1));
    }
  }
  return result;
}

function formatDate(dateStr: string) {
  const d = new Date(dateStr);
  return d.toLocaleDateString('zh-CN', {
    year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit',
  });
}

type BatchResult = { total: number; success: number; failed: Array<{ id: string; error: string }> };

export default function CreatorContentsPage() {
  const [contents, setContents] = useState<Content[]>([]);
  const [loading, setLoading] = useState(true);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [perPage] = useState(20);
  const [statusFilter, setStatusFilter] = useState('');
  const [kindFilter, setKindFilter] = useState('');
  const [categoryFilter, setCategoryFilter] = useState('');
  const [keyword, setKeyword] = useState('');
  const [searchInput, setSearchInput] = useState('');
  const [categories, setCategories] = useState<Category[]>([]);

  // bulk selection
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [batchMessage, setBatchMessage] = useState('');
  const [batchWorking, setBatchWorking] = useState(false);
  const [curationTarget, setCurationTarget] = useState<Content | null>(null);

  // Load categories once
  useEffect(() => {
    api.getCategories()
      .then((res) => {
        const data = res as ApiResponse<Category[]>;
        setCategories(data.data || []);
      })
      .catch(() => {});
  }, []);

  const fetchContents = useCallback(async () => {
    setLoading(true);
    try {
      const params: Record<string, string> = {
        page: String(page),
        per_page: String(perPage),
      };
      if (statusFilter) params.status = statusFilter;
      if (kindFilter) params.kind = kindFilter;
      if (categoryFilter) params.category_id = categoryFilter;
      if (keyword) params.keyword = keyword;
      const res = (await api.creatorGetContents(params)) as ApiResponse<Content[]>;
      setContents(res.data || []);
      setTotal(res.meta?.total || 0);
    } catch (err) {
      console.error('Failed to load contents:', err);
    } finally {
      setLoading(false);
    }
  }, [page, perPage, statusFilter, kindFilter, categoryFilter, keyword]);

  useEffect(() => { fetchContents(); }, [fetchContents]);

  // clear selection on filter/page change
  useEffect(() => { setSelectedIds(new Set()); }, [page, statusFilter, kindFilter, categoryFilter, keyword]);

  const totalPages = Math.ceil(total / perPage);

  const handleSearch = () => { setPage(1); setKeyword(searchInput); };

  // single delete
  const handleDelete = async (id: string, title: string) => {
    if (!window.confirm(`确定要删除「${title}」吗？`)) return;
    try {
      await api.creatorDeleteContent(id);
      fetchContents();
    } catch (err) {
      console.error('Failed to delete content:', err);
    }
  };

  // selection helpers
  const toggleSelect = (id: string) =>
    setSelectedIds((prev) => { const s = new Set(prev); s.has(id) ? s.delete(id) : s.add(id); return s; });

  const toggleSelectAll = () =>
    setSelectedIds(selectedIds.size === contents.length ? new Set() : new Set(contents.map((c) => c.id)));

  // batch helpers
  const showBatchResult = (label: string, res: BatchResult) => {
    const failed = res.failed?.length ?? 0;
    setBatchMessage(`${label}完成：成功 ${res.success}，失败 ${failed}${failed > 0 ? `（${res.failed.map(f => f.error).join('；')}）` : ''}`);
    setTimeout(() => setBatchMessage(''), 6000);
  };

  const handleBatchStatus = async (status: string, label: string) => {
    if (selectedIds.size === 0 || batchWorking) return;
    setBatchWorking(true);
    try {
      const res = (await api.creatorBatchUpdateContentStatus(Array.from(selectedIds), status)) as ApiResponse<BatchResult>;
      showBatchResult(label, res.data);
      setSelectedIds(new Set());
      fetchContents();
    } catch (err) {
      setBatchMessage(`操作失败：${err instanceof Error ? err.message : '未知错误'}`);
    } finally {
      setBatchWorking(false);
    }
  };

  const handleBatchDelete = async () => {
    if (selectedIds.size === 0 || batchWorking) return;
    if (!window.confirm(`确定要批量删除 ${selectedIds.size} 条内容吗？此操作不可撤销。`)) return;
    setBatchWorking(true);
    try {
      const res = (await api.creatorBatchDeleteContents(Array.from(selectedIds))) as ApiResponse<BatchResult>;
      showBatchResult('批量删除', res.data);
      setSelectedIds(new Set());
      fetchContents();
    } catch (err) {
      setBatchMessage(`操作失败：${err instanceof Error ? err.message : '未知错误'}`);
    } finally {
      setBatchWorking(false);
    }
  };

  const allSelected = contents.length > 0 && selectedIds.size === contents.length;
  const someSelected = selectedIds.size > 0;
  const flatCats = flattenCategories(categories);

  return (
    <div className="max-w-5xl">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3 mb-6">
        <h1 className="text-2xl font-bold text-text">我的内容</h1>
        <Link
          href="/creator/contents/new/article"
          className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary-hover transition-colors"
        >
          <Plus size={16} />
          写文章
        </Link>
      </div>

      {/* Filter bar */}
      <div className="bg-white rounded-xl border border-border p-4 mb-4 flex flex-wrap items-center gap-3">
        <select
          value={statusFilter}
          onChange={(e) => { setStatusFilter(e.target.value); setPage(1); }}
          className="h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary sm:w-auto w-full"
        >
          {STATUS_OPTIONS.map((opt) => (
            <option key={opt.value} value={opt.value}>{opt.label}</option>
          ))}
        </select>

        <div className="flex rounded-lg border border-border bg-white p-0.5">
          {KIND_OPTIONS.map((opt) => (
            <button
              key={opt.value || 'all'}
              type="button"
              onClick={() => { setKindFilter(opt.value); setPage(1); }}
              className={`h-8 rounded-md px-3 text-xs font-medium transition ${
                kindFilter === opt.value
                  ? 'bg-primary text-white'
                  : 'text-text-secondary hover:bg-bg-secondary'
              }`}
            >
              {opt.label}
            </button>
          ))}
        </div>

        <select
          value={categoryFilter}
          onChange={(e) => { setCategoryFilter(e.target.value); setPage(1); }}
          className="h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary sm:w-auto w-full"
        >
          <option value="">全部分类</option>
          {flatCats.map((cat) => (
            <option key={cat.id} value={String(cat.id)}>
              {'　'.repeat(cat.depth)}{cat.name}
            </option>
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
          className="h-9 px-4 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary-hover transition-colors sm:w-auto w-full"
        >
          搜索
        </button>
      </div>

      {/* Active filter hint */}
      {categoryFilter && (
        <div className="mb-3 flex items-center gap-2 text-sm text-text-secondary">
          <FolderOpen size={14} />
          <span>
            筛选分类：
            <strong className="text-text">{flatCats.find((c) => String(c.id) === categoryFilter)?.name || categoryFilter}</strong>
          </span>
          <button
            onClick={() => { setCategoryFilter(''); setPage(1); }}
            className="text-xs text-primary hover:underline"
          >
            清除筛选
          </button>
        </div>
      )}

      {/* Batch message */}
      {batchMessage && (
        <div className="mb-4 rounded-lg border border-border bg-white px-4 py-2 text-sm text-text-secondary">
          {batchMessage}
        </div>
      )}

      {/* Batch toolbar — appears when items are selected */}
      {!loading && contents.length > 0 && (
        <div className="mb-3 flex items-center justify-between rounded-lg border border-border bg-white px-4 py-2">
          <label className="flex items-center gap-2 text-sm text-text-secondary cursor-pointer select-none">
            <input
              type="checkbox"
              checked={allSelected}
              ref={(el) => { if (el) el.indeterminate = someSelected && !allSelected; }}
              onChange={toggleSelectAll}
              className="w-4 h-4 rounded border-border-light text-primary accent-primary"
            />
            全选当页（{selectedIds.size}/{contents.length}）
          </label>

          {someSelected && (
            <div className="flex flex-wrap items-center gap-2">
              <button
                onClick={() => handleBatchStatus('published', '批量发布')}
                disabled={batchWorking}
                className="px-3 py-1.5 rounded text-xs font-medium bg-green-600 text-white hover:bg-green-700 disabled:opacity-50 transition-colors"
              >
                批量发布
              </button>
              <button
                onClick={() => handleBatchStatus('hidden', '批量隐藏')}
                disabled={batchWorking}
                className="px-3 py-1.5 rounded text-xs font-medium bg-amber-600 text-white hover:bg-amber-700 disabled:opacity-50 transition-colors"
              >
                批量隐藏
              </button>
              <button
                onClick={() => handleBatchStatus('draft', '撤回草稿')}
                disabled={batchWorking}
                className="px-3 py-1.5 rounded text-xs font-medium bg-gray-500 text-white hover:bg-gray-600 disabled:opacity-50 transition-colors"
              >
                撤回草稿
              </button>
              <button
                onClick={handleBatchDelete}
                disabled={batchWorking}
                className="px-3 py-1.5 rounded text-xs font-medium bg-red-600 text-white hover:bg-red-700 disabled:opacity-50 transition-colors"
              >
                批量删除
              </button>
            </div>
          )}
        </div>
      )}

      {/* Table */}
      <div className="bg-white rounded-xl border border-border overflow-hidden">

        {/* ── Mobile card list (< sm) ── */}
        <div className="sm:hidden divide-y divide-border-light">
          {loading ? (
            [...Array(4)].map((_, i) => (
              <div key={i} className="p-4 animate-pulse space-y-2">
                <div className="h-4 w-3/4 bg-bg-tertiary rounded" />
                <div className="h-3 w-1/2 bg-bg-tertiary rounded" />
                <div className="h-3 w-1/3 bg-bg-tertiary rounded" />
              </div>
            ))
          ) : contents.length === 0 ? (
            <p className="p-10 text-center text-text-muted text-sm">暂无内容</p>
          ) : (
            contents.map((content) => (
              <div
                key={`m-${content.id}`}
                className={`p-4 ${selectedIds.has(content.id) ? 'bg-primary/5' : ''}`}
              >
                <div className="flex items-start gap-3">
                  <input
                    type="checkbox"
                    checked={selectedIds.has(content.id)}
                    onChange={() => toggleSelect(content.id)}
                    className="mt-0.5 w-4 h-4 rounded border-border-light accent-primary shrink-0"
                  />
                  <div className="flex-1 min-w-0">
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <Link
                          href={`/creator/contents/${content.id}/edit`}
                          className="text-sm font-medium text-text hover:text-primary leading-snug"
                        >
                          {content.title}
                        </Link>
                        <span className="ml-2">
                          <KindBadge kind={content.content_kind} />
                        </span>
                        <CategoryBadges categories={content.categories} />
                      </div>
                      <StatusBadge status={content.status} />
                    </div>
                    {content.slug && (
                      <p className="text-xs text-text-muted mt-0.5 truncate">{content.slug}</p>
                    )}
                    <div className="flex items-center gap-3 mt-1.5 text-xs text-text-muted">
                      <span className="inline-flex items-center gap-1">
                        <Heart size={11} />
                        {content.reaction_counts?.like ?? 0}
                      </span>
                      <span className="inline-flex items-center gap-1">
                        <MessageCircle size={11} />
                        {content.comment_count ?? 0}
                      </span>
                      <span>{formatDate(content.updated_at)}</span>
                    </div>
                  </div>
                </div>
                <div className="flex items-center gap-2 mt-2 ml-7">
                  <Link
                    href={`/creator/contents/${content.id}/edit`}
                    className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs text-primary bg-primary/5 hover:bg-primary/10 rounded-lg transition-colors"
                  >
                    <Pencil size={12} />编辑
                  </Link>
                  <button
                    onClick={() => setCurationTarget(content)}
                    className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs text-amber-600 bg-amber-50 hover:bg-amber-100 rounded-lg transition-colors"
                  >
                    <Star size={12} />运营
                  </button>
                  <button
                    onClick={() => handleDelete(content.id, content.title)}
                    className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs text-red-500 bg-red-50 hover:bg-red-100 rounded-lg transition-colors"
                  >
                    <Trash2 size={12} />删除
                  </button>
                </div>
              </div>
            ))
          )}
        </div>

        {/* ── Desktop table (>= sm) ── */}
        <div className="hidden sm:block overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border bg-bg-secondary">
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-10">
                  <input
                    type="checkbox"
                    checked={allSelected}
                    onChange={toggleSelectAll}
                    className="w-4 h-4 rounded border-border-light text-primary accent-primary"
                  />
                </th>
                <th className="text-left px-4 py-3 font-medium text-text-secondary">标题</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-20">类型</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-28">分类</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-20">状态</th>
                <th className="text-center px-3 py-3 font-medium text-text-secondary w-16">赞</th>
                <th className="text-center px-3 py-3 font-medium text-text-secondary w-16">评论</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-40">更新时间</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-24">操作</th>
              </tr>
            </thead>
            <tbody>
              {loading ? (
                [...Array(5)].map((_, i) => (
                  <tr key={i} className="border-b border-border-light animate-pulse">
                    <td className="px-3 py-4"><div className="h-4 w-4 bg-bg-tertiary rounded" /></td>
                    <td className="px-4 py-4"><div className="h-4 w-48 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-14 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-14 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-8 bg-bg-tertiary rounded mx-auto" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-8 bg-bg-tertiary rounded mx-auto" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-28 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-16 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-16 bg-bg-tertiary rounded" /></td>
                  </tr>
                ))
              ) : contents.length === 0 ? (
                <tr>
                  <td colSpan={9} className="px-5 py-12 text-center text-text-muted">
                    暂无内容
                  </td>
                </tr>
              ) : (
                contents.map((content) => (
                  <tr
                    key={content.id}
                    className={`border-b border-border-light transition-colors ${
                      selectedIds.has(content.id) ? 'bg-primary/5' : 'hover:bg-bg-secondary'
                    }`}
                  >
                    <td className="px-3 py-3">
                      <input
                        type="checkbox"
                        checked={selectedIds.has(content.id)}
                        onChange={() => toggleSelect(content.id)}
                        className="w-4 h-4 rounded border-border-light text-primary accent-primary"
                      />
                    </td>
                    <td className="px-4 py-3">
                      <div>
                        <Link
                          href={`/creator/contents/${content.id}/edit`}
                          className="text-text font-medium hover:text-primary transition-colors"
                        >
                          {content.title}
                        </Link>
                        {content.slug && (
                          <p className="text-xs text-text-muted mt-0.5">{content.slug}</p>
                        )}
                      </div>
                    </td>
                    <td className="px-3 py-3">
                      <KindBadge kind={content.content_kind} />
                    </td>
                    <td className="px-3 py-3">
                      {content.categories && content.categories.length > 0 ? (
                        <div className="flex flex-wrap gap-1">
                          {content.categories.map((cat) => (
                            <button
                              key={cat.id}
                              onClick={() => { setCategoryFilter(String(cat.id)); setPage(1); }}
                              className="inline-flex items-center px-1.5 py-0.5 rounded text-[10px] font-medium bg-blue-50 text-blue-600 border border-blue-100 hover:bg-blue-100 transition-colors cursor-pointer"
                              title={`筛选分类：${cat.name}`}
                            >
                              {cat.name}
                            </button>
                          ))}
                        </div>
                      ) : (
                        <span className="text-xs text-text-muted">-</span>
                      )}
                    </td>
                    <td className="px-3 py-3">
                      <StatusBadge status={content.status} />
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
                      <div className="flex items-center gap-1">
                        <Link
                          href={`/creator/contents/${content.id}/edit`}
                          className="inline-flex items-center gap-1 px-2 py-1 text-xs text-primary hover:bg-bg-secondary rounded transition-colors"
                        >
                          <Pencil size={13} />
                          编辑
                        </Link>
                        <button
                          onClick={() => setCurationTarget(content)}
                          className="inline-flex items-center gap-1 px-2 py-1 text-xs text-amber-600 hover:bg-amber-50 rounded transition-colors"
                          title="精华 / 推荐 / 置顶"
                        >
                          <Star size={13} />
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
        </div>{/* end desktop table */}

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
                if (totalPages <= 7) pageNum = i + 1;
                else if (page <= 4) pageNum = i + 1;
                else if (page >= totalPages - 3) pageNum = totalPages - 6 + i;
                else pageNum = page - 3 + i;
                return (
                  <button
                    key={pageNum}
                    onClick={() => setPage(pageNum)}
                    className={`w-8 h-8 rounded text-xs font-medium transition-colors ${
                      page === pageNum ? 'bg-primary text-white' : 'text-text-secondary hover:bg-bg-secondary'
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
          contentId={curationTarget.id}
          contentTitle={curationTarget.title}
          onClose={() => setCurationTarget(null)}
        />
      )}
    </div>
  );
}
