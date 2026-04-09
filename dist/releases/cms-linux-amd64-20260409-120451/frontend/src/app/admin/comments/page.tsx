'use client';

import { useEffect, useState, useCallback } from 'react';
import { api } from '@/lib/api';
import type { AdminComment, ApiResponse } from '@/types';
import Avatar from '@/components/Avatar';
import {
  Check,
  X,
  Trash2,
  ChevronLeft,
  ChevronRight,
  MessageSquare,
} from 'lucide-react';

const TABS = [
  { key: '', label: '全部' },
  { key: 'pending', label: '待审核' },
  { key: 'approved', label: '已通过' },
  { key: 'rejected', label: '已拒绝' },
];

function formatDate(dateStr: string) {
  return new Date(dateStr).toLocaleDateString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function SkeletonCard() {
  return (
    <div className="bg-white rounded-xl border border-border p-5 animate-pulse">
      <div className="flex items-center gap-3 mb-3">
        <div className="w-8 h-8 rounded-full bg-bg-tertiary" />
        <div className="h-4 w-24 bg-bg-tertiary rounded" />
        <div className="h-3 w-32 bg-bg-tertiary rounded ml-auto" />
      </div>
      <div className="h-4 w-full bg-bg-tertiary rounded mb-2" />
      <div className="h-4 w-2/3 bg-bg-tertiary rounded mb-3" />
      <div className="h-3 w-40 bg-bg-tertiary rounded" />
    </div>
  );
}

export default function AdminCommentsPage() {
  const [comments, setComments] = useState<AdminComment[]>([]);
  const [loading, setLoading] = useState(true);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [perPage] = useState(20);
  const [activeTab, setActiveTab] = useState('');
  const [tabCounts, setTabCounts] = useState<Record<string, number>>({});
  const [selectedIds, setSelectedIds] = useState<Set<number>>(new Set());
  const [feedback, setFeedback] = useState<string>('');

  const fetchComments = useCallback(async () => {
    setLoading(true);
    try {
      const params: Record<string, string> = {
        page: String(page),
        per_page: String(perPage),
      };
      if (activeTab) params.status = activeTab;

      const res = (await api.adminGetComments(params)) as ApiResponse<AdminComment[]> & { counts?: Record<string, number> };
      setComments(res.data || []);
      setTotal(res.meta?.total || 0);
      if (res.counts) setTabCounts(res.counts);
    } catch (err) {
      console.error('Failed to load comments:', err);
    } finally {
      setLoading(false);
    }
  }, [page, perPage, activeTab]);

  useEffect(() => {
    fetchComments();
  }, [fetchComments]);

  useEffect(() => {
    setSelectedIds(new Set());
  }, [activeTab, page]);

  const totalPages = Math.ceil(total / perPage);

  const handleApprove = async (id: number) => {
    try {
      await api.adminUpdateCommentStatus(id, 'approved');
      fetchComments();
    } catch (err) {
      console.error('Failed to approve comment:', err);
    }
  };

  const handleReject = async (id: number) => {
    try {
      await api.adminUpdateCommentStatus(id, 'rejected');
      fetchComments();
    } catch (err) {
      console.error('Failed to reject comment:', err);
    }
  };

  const handleDelete = async (id: number) => {
    if (!confirm('确定要删除这条评论吗？此操作不可撤销。')) return;
    try {
      await api.adminDeleteComment(id);
      fetchComments();
    } catch (err) {
      console.error('Failed to delete comment:', err);
    }
  };

  const toggleSelect = (id: number) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const toggleSelectAll = () => {
    if (selectedIds.size === comments.length) {
      setSelectedIds(new Set());
    } else {
      setSelectedIds(new Set(comments.map((c) => c.id)));
    }
  };

  const batchAction = async (action: 'approved' | 'rejected') => {
    if (selectedIds.size === 0) return;
    const label = action === 'approved' ? '通过' : '拒绝';
    if (!confirm(`确定要批量${label} ${selectedIds.size} 条评论吗？`)) return;
    try {
      const res = await api.adminBatchUpdateCommentStatus(Array.from(selectedIds), action) as ApiResponse<{
        total: number;
        success: number;
        failed: Array<{ id: number; error: string }>;
      }>;
      const failedCount = res.data.failed?.length ?? 0;
      setFeedback(`批量${label}完成：成功 ${res.data.success}，失败 ${failedCount}`);
      setSelectedIds(new Set());
      fetchComments();
    } catch (err) {
      console.error('Batch action failed:', err);
      setFeedback(`批量${label}失败，请重试`);
    }
  };

  const batchDelete = async () => {
    if (selectedIds.size === 0) return;
    if (!confirm(`确定要批量删除 ${selectedIds.size} 条评论吗？此操作不可撤销。`)) return;
    try {
      const res = await api.adminBatchDeleteComments(Array.from(selectedIds)) as ApiResponse<{
        total: number;
        success: number;
        failed: Array<{ id: number; error: string }>;
      }>;
      const failedCount = res.data.failed?.length ?? 0;
      setFeedback(`批量删除完成：成功 ${res.data.success}，失败 ${failedCount}`);
      setSelectedIds(new Set());
      fetchComments();
    } catch (err) {
      console.error('Batch delete failed:', err);
      setFeedback('批量删除失败，请重试');
    }
  };

  return (
    <div className="max-w-4xl">
      <h1 className="text-2xl font-bold text-text mb-6">评论审核</h1>

      {/* Tab bar */}
      <div className="flex items-center gap-1 mb-4 bg-white rounded-xl border border-border p-1">
        {TABS.map((tab) => {
          const count = tab.key ? tabCounts[tab.key] : undefined;
          const isActive = activeTab === tab.key;
          return (
            <button
              key={tab.key}
              onClick={() => { setActiveTab(tab.key); setPage(1); }}
              className={`flex items-center gap-1.5 px-4 py-2 rounded-lg text-sm font-medium transition-colors ${
                isActive
                  ? 'bg-primary text-white'
                  : 'text-text-secondary hover:bg-bg-secondary'
              }`}
            >
              {tab.label}
              {count !== undefined && (
                <span className={`text-xs px-1.5 py-0.5 rounded-full ${
                  isActive ? 'bg-white/20 text-white' : 'bg-bg-tertiary text-text-muted'
                }`}>
                  {count}
                </span>
              )}
            </button>
          );
        })}
      </div>

      {/* Batch actions */}
      {selectedIds.size > 0 && (
        <div className="flex items-center gap-3 mb-4 bg-blue-50 border border-blue-200 rounded-xl px-4 py-3">
          <span className="text-sm text-blue-700 font-medium">
            已选择 {selectedIds.size} 条评论
          </span>
          <div className="flex items-center gap-2 ml-auto">
            <button
              onClick={() => batchAction('approved')}
              className="px-3 py-1.5 text-xs font-medium text-white bg-green-600 rounded-lg hover:bg-green-700 transition-colors"
            >
              批量通过
            </button>
            <button
              onClick={() => batchAction('rejected')}
              className="px-3 py-1.5 text-xs font-medium text-white bg-red-600 rounded-lg hover:bg-red-700 transition-colors"
            >
              批量拒绝
            </button>
            <button
              onClick={batchDelete}
              className="px-3 py-1.5 text-xs font-medium text-white bg-gray-700 rounded-lg hover:bg-gray-800 transition-colors"
            >
              批量删除
            </button>
            <button
              onClick={() => setSelectedIds(new Set())}
              className="px-3 py-1.5 text-xs font-medium text-text-secondary bg-white border border-border rounded-lg hover:bg-bg-secondary transition-colors"
            >
              取消选择
            </button>
          </div>
        </div>
      )}

      {feedback && (
        <div className="mb-4 px-4 py-2 rounded-lg text-sm bg-white border border-border text-text-secondary">
          {feedback}
        </div>
      )}

      {/* Select all toggle */}
      {!loading && comments.length > 0 && (
        <div className="flex items-center gap-2 mb-3">
          <label className="flex items-center gap-2 text-sm text-text-secondary cursor-pointer">
            <input
              type="checkbox"
              checked={selectedIds.size === comments.length && comments.length > 0}
              onChange={toggleSelectAll}
              className="w-4 h-4 rounded border-border-light text-primary accent-primary"
            />
            全选当页
          </label>
        </div>
      )}

      {/* Comment cards */}
      <div className="space-y-3">
        {loading ? (
          [...Array(5)].map((_, i) => <SkeletonCard key={i} />)
        ) : comments.length === 0 ? (
          <div className="bg-white rounded-xl border border-border py-16 flex flex-col items-center gap-3">
            <MessageSquare size={40} className="text-text-muted" strokeWidth={1} />
            <p className="text-sm text-text-muted">
              {activeTab === 'pending' ? '暂无待审核的评论' : '暂无评论数据'}
            </p>
          </div>
        ) : (
          comments.map((comment) => {
            const isSelected = selectedIds.has(comment.id);
            const authorName = comment.author?.display_name || comment.guest_name || '匿名';
            return (
              <div
                key={comment.id}
                className={`bg-white rounded-xl border p-5 transition-colors ${
                  isSelected ? 'border-primary bg-green-50/30' : 'border-border'
                }`}
              >
                <div className="flex items-start gap-3">
                  <input
                    type="checkbox"
                    checked={isSelected}
                    onChange={() => toggleSelect(comment.id)}
                    className="w-4 h-4 mt-1 rounded border-border-light text-primary accent-primary shrink-0"
                  />
                  <Avatar
                    src={comment.author?.avatar_url}
                    name={authorName}
                    size="sm"
                  />
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="text-sm font-medium text-text">{authorName}</span>
                      <span className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${
                        comment.status === 'pending'
                          ? 'bg-yellow-100 text-yellow-700'
                          : comment.status === 'approved'
                          ? 'bg-green-100 text-green-700'
                          : 'bg-red-100 text-red-600'
                      }`}>
                        {comment.status === 'pending' ? '待审核' : comment.status === 'approved' ? '已通过' : '已拒绝'}
                      </span>
                      <span className="text-xs text-text-muted ml-auto whitespace-nowrap">
                        {formatDate(comment.created_at)}
                      </span>
                    </div>

                    <p className="text-sm text-text mt-2 leading-relaxed whitespace-pre-wrap break-words">
                      {comment.body}
                    </p>

                    <div className="flex items-center gap-4 mt-3 flex-wrap">
                      {comment.content_title && (
                        <a
                          href={comment.content_slug ? `/${comment.content_slug}` : '#'}
                          className="text-xs text-primary hover:underline truncate max-w-[300px]"
                          target="_blank"
                          rel="noopener noreferrer"
                        >
                          {comment.content_title}
                        </a>
                      )}
                      {comment.ip && (
                        <span className="text-xs text-text-muted">IP: {comment.ip}</span>
                      )}
                    </div>

                    {/* Action buttons */}
                    <div className="flex items-center gap-2 mt-3">
                      {comment.status !== 'approved' && (
                        <button
                          onClick={() => handleApprove(comment.id)}
                          className="inline-flex items-center gap-1 px-2.5 py-1 text-xs font-medium text-green-700 bg-green-50 rounded-lg hover:bg-green-100 transition-colors"
                        >
                          <Check size={14} />
                          通过
                        </button>
                      )}
                      {comment.status !== 'rejected' && (
                        <button
                          onClick={() => handleReject(comment.id)}
                          className="inline-flex items-center gap-1 px-2.5 py-1 text-xs font-medium text-red-600 bg-red-50 rounded-lg hover:bg-red-100 transition-colors"
                        >
                          <X size={14} />
                          拒绝
                        </button>
                      )}
                      <button
                        onClick={() => handleDelete(comment.id)}
                        className="inline-flex items-center gap-1 px-2.5 py-1 text-xs font-medium text-text-secondary border border-border-light rounded-lg hover:bg-bg-secondary transition-colors"
                      >
                        <Trash2 size={14} />
                        删除
                      </button>
                    </div>
                  </div>
                </div>
              </div>
            );
          })
        )}
      </div>

      {/* Pagination */}
      {!loading && totalPages > 1 && (
        <div className="flex items-center justify-between mt-6">
          <p className="text-xs text-text-muted">
            共 {total} 条记录，第 {page}/{totalPages} 页
          </p>
          <div className="flex items-center gap-1">
            <button
              onClick={() => setPage((p) => Math.max(1, p - 1))}
              disabled={page === 1}
              className="p-1.5 rounded hover:bg-bg-secondary disabled:opacity-40 disabled:cursor-not-allowed transition-colors text-text-secondary"
            >
              <ChevronLeft size={16} />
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
                  className={`min-w-[32px] h-8 px-2 rounded text-sm font-medium transition-colors ${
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
              className="p-1.5 rounded hover:bg-bg-secondary disabled:opacity-40 disabled:cursor-not-allowed transition-colors text-text-secondary"
            >
              <ChevronRight size={16} />
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
