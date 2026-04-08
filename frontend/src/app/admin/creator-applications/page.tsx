'use client';

import { useEffect, useState, useCallback } from 'react';
import { api } from '@/lib/api';
import type { CreatorApplication, ApiResponse } from '@/types';
import Avatar from '@/components/Avatar';
import {
  Check,
  X,
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  ChevronUp,
  ClipboardList,
  ExternalLink,
} from 'lucide-react';

const TABS = [
  { key: '', label: '全部' },
  { key: 'pending', label: '待审核' },
  { key: 'approved', label: '已通过' },
  { key: 'rejected', label: '已拒绝' },
];

const STATUS_BADGE: Record<string, { label: string; className: string }> = {
  pending: { label: '待审核', className: 'bg-yellow-100 text-yellow-700' },
  approved: { label: '已通过', className: 'bg-green-100 text-green-700' },
  rejected: { label: '已拒绝', className: 'bg-red-100 text-red-600' },
};

function formatDate(dateStr?: string) {
  if (!dateStr) return '-';
  return new Date(dateStr).toLocaleDateString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function normalizePortfolioUrls(input: unknown): string[] {
  if (Array.isArray(input)) {
    return input.filter((url): url is string => typeof url === 'string' && url.trim().length > 0);
  }

  if (typeof input !== 'string') {
    return [];
  }

  const raw = input.trim();
  if (!raw) return [];

  try {
    const parsed = JSON.parse(raw);
    if (Array.isArray(parsed)) {
      return parsed.filter((url): url is string => typeof url === 'string' && url.trim().length > 0);
    }
  } catch {
    // fallback to plain text split
  }

  return raw
    .split(/[\n,]/)
    .map((url) => url.trim())
    .filter((url) => url.length > 0);
}

function SkeletonCard() {
  return (
    <div className="bg-white rounded-xl border border-border p-5 animate-pulse">
      <div className="flex items-center gap-3 mb-4">
        <div className="w-10 h-10 rounded-full bg-bg-tertiary" />
        <div className="flex-1">
          <div className="h-4 w-28 bg-bg-tertiary rounded mb-1.5" />
          <div className="h-3 w-20 bg-bg-tertiary rounded" />
        </div>
        <div className="h-5 w-14 bg-bg-tertiary rounded-full" />
      </div>
      <div className="h-4 w-full bg-bg-tertiary rounded mb-2" />
      <div className="h-4 w-2/3 bg-bg-tertiary rounded mb-3" />
      <div className="h-3 w-40 bg-bg-tertiary rounded" />
    </div>
  );
}

export default function AdminCreatorApplicationsPage() {
  const [applications, setApplications] = useState<CreatorApplication[]>([]);
  const [loading, setLoading] = useState(true);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [perPage] = useState(10);
  const [activeTab, setActiveTab] = useState('');
  const [tabCounts, setTabCounts] = useState<Record<string, number>>({});
  const [expandedIds, setExpandedIds] = useState<Set<number>>(new Set());

  // Review dialog state
  const [reviewTarget, setReviewTarget] = useState<{ id: number; approved: boolean } | null>(null);
  const [reviewNote, setReviewNote] = useState('');
  const [reviewing, setReviewing] = useState(false);

  const fetchApplications = useCallback(async () => {
    setLoading(true);
    try {
      const params: Record<string, string> = {
        page: String(page),
        per_page: String(perPage),
      };
      if (activeTab) params.status = activeTab;

      const res = (await api.adminGetCreatorApplications(params)) as ApiResponse<CreatorApplication[]> & { counts?: Record<string, number> };
      setApplications(res.data || []);
      setTotal(res.meta?.total || 0);
      if (res.counts) setTabCounts(res.counts);
    } catch (err) {
      console.error('Failed to load creator applications:', err);
    } finally {
      setLoading(false);
    }
  }, [page, perPage, activeTab]);

  useEffect(() => {
    fetchApplications();
  }, [fetchApplications]);

  const totalPages = Math.ceil(total / perPage);

  const toggleExpand = (id: number) => {
    setExpandedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const openReviewDialog = (id: number, approved: boolean) => {
    setReviewTarget({ id, approved });
    setReviewNote('');
  };

  const handleReview = async () => {
    if (!reviewTarget) return;
    setReviewing(true);
    try {
      await api.adminReviewCreatorApplication(reviewTarget.id, reviewTarget.approved, reviewNote);
      setReviewTarget(null);
      setReviewNote('');
      fetchApplications();
    } catch (err) {
      console.error('Failed to review application:', err);
      alert('操作失败，请重试');
    } finally {
      setReviewing(false);
    }
  };

  return (
    <div className="max-w-4xl">
      <h1 className="text-2xl font-bold text-text mb-6">创作者申请审批</h1>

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

      {/* Application cards */}
      <div className="space-y-3">
        {loading ? (
          [...Array(4)].map((_, i) => <SkeletonCard key={i} />)
        ) : applications.length === 0 ? (
          <div className="bg-white rounded-xl border border-border py-16 flex flex-col items-center gap-3">
            <ClipboardList size={40} className="text-text-muted" strokeWidth={1} />
            <p className="text-sm text-text-muted">
              {activeTab === 'pending' ? '暂无待审核的申请' : '暂无申请数据'}
            </p>
          </div>
        ) : (
          applications.map((app) => {
            const badge = STATUS_BADGE[app.status] || STATUS_BADGE.pending;
            const isExpanded = expandedIds.has(app.id);
            const textTruncated = app.application_text && app.application_text.length > 120;
            const portfolioUrls = normalizePortfolioUrls(app.portfolio_urls);

            return (
              <div
                key={app.id}
                className="bg-white rounded-xl border border-border p-5"
              >
                {/* Header: user info + status */}
                <div className="flex items-start gap-3">
                  <Avatar
                    src={app.user?.avatar_url}
                    name={app.user?.display_name || app.user?.username || '用户'}
                    size="md"
                  />
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="text-sm font-semibold text-text">
                        {app.user?.display_name || '未知用户'}
                      </span>
                      <span className="text-xs text-text-muted">
                        @{app.user?.username || 'unknown'}
                      </span>
                      <span className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${badge.className}`}>
                        {badge.label}
                      </span>
                    </div>
                    <p className="text-xs text-text-muted mt-0.5">
                      注册时间：{formatDate(app.created_at)}
                    </p>
                  </div>
                </div>

                {/* Application text */}
                {app.application_text && (
                  <div className="mt-3">
                    <p className="text-sm text-text leading-relaxed whitespace-pre-wrap break-words">
                      {isExpanded || !textTruncated
                        ? app.application_text
                        : app.application_text.slice(0, 120) + '...'}
                    </p>
                    {textTruncated && (
                      <button
                        onClick={() => toggleExpand(app.id)}
                        className="inline-flex items-center gap-1 mt-1 text-xs text-primary hover:underline"
                      >
                        {isExpanded ? (
                          <>收起 <ChevronUp size={12} /></>
                        ) : (
                          <>展开全文 <ChevronDown size={12} /></>
                        )}
                      </button>
                    )}
                  </div>
                )}

                {/* Portfolio URLs */}
                {portfolioUrls.length > 0 && (
                  <div className="mt-3 flex flex-wrap gap-2">
                    {portfolioUrls.map((url, idx) => (
                      <a
                        key={idx}
                        href={url}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="inline-flex items-center gap-1 px-2.5 py-1 text-xs font-medium text-primary bg-blue-50 rounded-lg hover:bg-blue-100 transition-colors truncate max-w-[300px]"
                      >
                        <ExternalLink size={12} />
                        {url}
                      </a>
                    ))}
                  </div>
                )}

                {/* Review info (for approved/rejected) */}
                {app.status !== 'pending' && (app.reviewer || app.review_note || app.reviewed_at) && (
                  <div className="mt-3 p-3 rounded-lg bg-bg-secondary text-xs text-text-secondary">
                    <div className="flex items-center gap-2 flex-wrap">
                      {app.reviewer && (
                        <span className="flex items-center gap-1">
                          <Avatar
                            src={app.reviewer.avatar_url}
                            name={app.reviewer.display_name || app.reviewer.username}
                            size="sm"
                          />
                          <span className="font-medium text-text">
                            {app.reviewer.display_name || app.reviewer.username}
                          </span>
                          审核于
                        </span>
                      )}
                      {app.reviewed_at && (
                        <span>{formatDate(app.reviewed_at)}</span>
                      )}
                    </div>
                    {app.review_note && (
                      <p className="mt-1.5 text-text-secondary whitespace-pre-wrap">{app.review_note}</p>
                    )}
                  </div>
                )}

                {/* Action buttons for pending */}
                {app.status === 'pending' && (
                  <div className="flex items-center gap-2 mt-4">
                    <button
                      onClick={() => openReviewDialog(app.id, true)}
                      className="inline-flex items-center gap-1 px-3 py-1.5 text-xs font-medium text-white bg-green-600 rounded-lg hover:bg-green-700 transition-colors"
                    >
                      <Check size={14} />
                      通过
                    </button>
                    <button
                      onClick={() => openReviewDialog(app.id, false)}
                      className="inline-flex items-center gap-1 px-3 py-1.5 text-xs font-medium text-white bg-red-600 rounded-lg hover:bg-red-700 transition-colors"
                    >
                      <X size={14} />
                      拒绝
                    </button>
                  </div>
                )}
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

      {/* Review Confirmation Dialog */}
      {reviewTarget && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50" onClick={() => setReviewTarget(null)}>
          <div
            className="bg-white rounded-xl border border-border shadow-xl w-full max-w-md mx-4"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between px-5 py-4 border-b border-border">
              <h3 className="text-base font-semibold text-text">
                {reviewTarget.approved ? '通过申请' : '拒绝申请'}
              </h3>
              <button
                onClick={() => setReviewTarget(null)}
                className="p-1 rounded hover:bg-bg-secondary transition-colors text-text-muted"
              >
                <X size={18} />
              </button>
            </div>
            <div className="p-5">
              <label className="block text-sm font-medium text-text mb-2">
                审核备注 {!reviewTarget.approved && <span className="text-red-500">*</span>}
              </label>
              <textarea
                value={reviewNote}
                onChange={(e) => setReviewNote(e.target.value)}
                placeholder={reviewTarget.approved ? '可选填写审核备注...' : '请填写拒绝原因...'}
                rows={3}
                className="w-full px-3 py-2 rounded-lg border border-border-light text-sm text-text placeholder:text-text-muted focus:outline-none focus:border-primary transition-colors resize-none"
              />
            </div>
            <div className="flex items-center justify-end gap-3 px-5 py-4 border-t border-border">
              <button
                onClick={() => setReviewTarget(null)}
                className="px-4 py-2 text-sm font-medium text-text-secondary rounded-lg hover:bg-bg-secondary transition-colors"
              >
                取消
              </button>
              <button
                onClick={handleReview}
                disabled={reviewing || (!reviewTarget.approved && !reviewNote.trim())}
                className={`px-4 py-2 text-sm font-medium text-white rounded-lg transition-opacity disabled:opacity-60 ${
                  reviewTarget.approved
                    ? 'bg-green-600 hover:bg-green-700'
                    : 'bg-red-600 hover:bg-red-700'
                }`}
              >
                {reviewing ? '处理中...' : reviewTarget.approved ? '确认通过' : '确认拒绝'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
