'use client';

import { useEffect, useState, useCallback } from 'react';
import { api } from '@/lib/api';
import type { CreatorInvitation, ApiResponse } from '@/types';
import Avatar from '@/components/Avatar';
import {
  Plus,
  Copy,
  Check,
  X,
  ChevronLeft,
  ChevronRight,
  Ticket,
} from 'lucide-react';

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

function getInvitationStatus(inv: CreatorInvitation): { label: string; className: string } {
  if (inv.expires_at && new Date(inv.expires_at) < new Date()) {
    return { label: '已过期', className: 'bg-red-100 text-red-600' };
  }
  if (inv.use_count >= inv.max_uses) {
    return { label: '已用完', className: 'bg-gray-100 text-gray-600' };
  }
  return { label: '可用', className: 'bg-green-100 text-green-700' };
}

function SkeletonRow() {
  return (
    <tr className="animate-pulse">
      <td className="px-4 py-3"><div className="h-4 w-28 bg-bg-tertiary rounded" /></td>
      <td className="px-4 py-3"><div className="flex items-center gap-2"><div className="w-6 h-6 rounded-full bg-bg-tertiary" /><div className="h-4 w-16 bg-bg-tertiary rounded" /></div></td>
      <td className="px-4 py-3"><div className="h-4 w-16 bg-bg-tertiary rounded" /></td>
      <td className="px-4 py-3"><div className="h-5 w-12 bg-bg-tertiary rounded-full" /></td>
      <td className="px-4 py-3"><div className="h-4 w-24 bg-bg-tertiary rounded" /></td>
      <td className="px-4 py-3"><div className="h-4 w-24 bg-bg-tertiary rounded" /></td>
      <td className="px-4 py-3"><div className="h-4 w-16 bg-bg-tertiary rounded" /></td>
    </tr>
  );
}

function CopyButton({ text }: { text: string }) {
  const [copied, setCopied] = useState(false);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      // fallback
      const textarea = document.createElement('textarea');
      textarea.value = text;
      document.body.appendChild(textarea);
      textarea.select();
      document.execCommand('copy');
      document.body.removeChild(textarea);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    }
  };

  return (
    <button
      onClick={handleCopy}
      className="p-1 rounded hover:bg-bg-secondary transition-colors text-text-muted"
      title="复制"
    >
      {copied ? <Check size={14} className="text-green-600" /> : <Copy size={14} />}
    </button>
  );
}

export default function AdminCreatorInvitationsPage() {
  const [invitations, setInvitations] = useState<CreatorInvitation[]>([]);
  const [loading, setLoading] = useState(true);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [perPage] = useState(20);

  // Create modal state
  const [showCreateModal, setShowCreateModal] = useState(false);
  const [maxUses, setMaxUses] = useState(1);
  const [expiresAt, setExpiresAt] = useState('');
  const [creating, setCreating] = useState(false);
  const [createdCode, setCreatedCode] = useState('');

  const fetchInvitations = useCallback(async () => {
    setLoading(true);
    try {
      const params: Record<string, string> = {
        page: String(page),
        per_page: String(perPage),
      };
      const res = (await api.adminGetCreatorInvitations(params)) as ApiResponse<CreatorInvitation[]>;
      setInvitations(res.data || []);
      setTotal(res.meta?.total || 0);
    } catch (err) {
      console.error('Failed to load invitations:', err);
    } finally {
      setLoading(false);
    }
  }, [page, perPage]);

  useEffect(() => {
    fetchInvitations();
  }, [fetchInvitations]);

  const totalPages = Math.ceil(total / perPage);

  const handleCreate = async () => {
    setCreating(true);
    try {
      const res = await api.adminCreateCreatorInvitation(maxUses, expiresAt || undefined);
      setCreatedCode(res.data.code);
      fetchInvitations();
    } catch (err) {
      console.error('Failed to create invitation:', err);
      alert('创建失败，请重试');
    } finally {
      setCreating(false);
    }
  };

  const closeCreateModal = () => {
    setShowCreateModal(false);
    setMaxUses(1);
    setExpiresAt('');
    setCreatedCode('');
  };

  return (
    <div className="max-w-6xl">
      <div className="flex items-center justify-between mb-6">
        <h1 className="text-2xl font-bold text-text">邀请码管理</h1>
        <button
          onClick={() => setShowCreateModal(true)}
          className="inline-flex items-center gap-1.5 px-4 py-2 text-sm font-medium text-white bg-primary rounded-lg hover:opacity-90 transition-opacity"
        >
          <Plus size={16} />
          生成邀请码
        </button>
      </div>

      {/* Table */}
      <div className="bg-white rounded-xl border border-border overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border bg-bg-secondary">
                <th className="px-4 py-3 text-left font-medium text-text-secondary">邀请码</th>
                <th className="px-4 py-3 text-left font-medium text-text-secondary">创建者</th>
                <th className="px-4 py-3 text-left font-medium text-text-secondary">使用次数</th>
                <th className="px-4 py-3 text-left font-medium text-text-secondary">状态</th>
                <th className="px-4 py-3 text-left font-medium text-text-secondary">过期时间</th>
                <th className="px-4 py-3 text-left font-medium text-text-secondary">创建时间</th>
                <th className="px-4 py-3 text-left font-medium text-text-secondary">使用者</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border-light">
              {loading ? (
                [...Array(8)].map((_, i) => <SkeletonRow key={i} />)
              ) : invitations.length === 0 ? (
                <tr>
                  <td colSpan={7} className="px-4 py-16 text-center">
                    <div className="flex flex-col items-center gap-3">
                      <Ticket size={40} className="text-text-muted" strokeWidth={1} />
                      <p className="text-sm text-text-muted">暂无邀请码数据</p>
                    </div>
                  </td>
                </tr>
              ) : (
                invitations.map((inv) => {
                  const status = getInvitationStatus(inv);
                  return (
                    <tr key={inv.id} className="hover:bg-bg-secondary transition-colors">
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-1.5">
                          <code className="text-sm font-mono text-text bg-bg-secondary px-2 py-0.5 rounded">
                            {inv.code}
                          </code>
                          <CopyButton text={inv.code} />
                        </div>
                      </td>
                      <td className="px-4 py-3">
                        {inv.creator ? (
                          <div className="flex items-center gap-2">
                            <Avatar src={inv.creator.avatar_url} name={inv.creator.display_name || inv.creator.username} size="sm" />
                            <span className="text-text-secondary text-xs">{inv.creator.display_name || inv.creator.username}</span>
                          </div>
                        ) : (
                          <span className="text-text-muted text-xs">-</span>
                        )}
                      </td>
                      <td className="px-4 py-3 text-text-secondary">
                        {inv.use_count} / {inv.max_uses}
                      </td>
                      <td className="px-4 py-3">
                        <span className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${status.className}`}>
                          {status.label}
                        </span>
                      </td>
                      <td className="px-4 py-3 text-text-secondary text-xs whitespace-nowrap">
                        {formatDate(inv.expires_at)}
                      </td>
                      <td className="px-4 py-3 text-text-secondary text-xs whitespace-nowrap">
                        {formatDate(inv.created_at)}
                      </td>
                      <td className="px-4 py-3">
                        {inv.used_by_user ? (
                          <div className="flex items-center gap-2">
                            <Avatar src={inv.used_by_user.avatar_url} name={inv.used_by_user.display_name || inv.used_by_user.username} size="sm" />
                            <span className="text-text-secondary text-xs">{inv.used_by_user.display_name || inv.used_by_user.username}</span>
                          </div>
                        ) : (
                          <span className="text-text-muted text-xs">-</span>
                        )}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        {/* Pagination */}
        {!loading && totalPages > 1 && (
          <div className="flex items-center justify-between px-4 py-3 border-t border-border">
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

      {/* Create Invitation Modal */}
      {showCreateModal && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50" onClick={closeCreateModal}>
          <div
            className="bg-white rounded-xl border border-border shadow-xl w-full max-w-md mx-4"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between px-5 py-4 border-b border-border">
              <h3 className="text-base font-semibold text-text">生成邀请码</h3>
              <button
                onClick={closeCreateModal}
                className="p-1 rounded hover:bg-bg-secondary transition-colors text-text-muted"
              >
                <X size={18} />
              </button>
            </div>

            {createdCode ? (
              /* Success state — show the generated code */
              <div className="p-5">
                <p className="text-sm text-text-secondary mb-3">邀请码已生成，请复制分享给目标用户：</p>
                <div className="flex items-center gap-2 p-4 bg-bg-secondary rounded-lg border border-border">
                  <code className="flex-1 text-lg font-mono font-bold text-text text-center tracking-wider">
                    {createdCode}
                  </code>
                  <CopyButton text={createdCode} />
                </div>
                <div className="flex justify-end mt-4">
                  <button
                    onClick={closeCreateModal}
                    className="px-4 py-2 text-sm font-medium text-white bg-primary rounded-lg hover:opacity-90 transition-opacity"
                  >
                    完成
                  </button>
                </div>
              </div>
            ) : (
              /* Form state */
              <>
                <div className="p-5 space-y-4">
                  <div>
                    <label className="block text-sm font-medium text-text mb-1.5">最大使用次数</label>
                    <input
                      type="number"
                      min={1}
                      max={100}
                      value={maxUses}
                      onChange={(e) => setMaxUses(Math.max(1, parseInt(e.target.value) || 1))}
                      className="w-full h-9 px-3 rounded-lg border border-border-light bg-white text-sm text-text focus:outline-none focus:border-primary transition-colors"
                    />
                    <p className="text-xs text-text-muted mt-1">该邀请码最多可被使用的次数</p>
                  </div>
                  <div>
                    <label className="block text-sm font-medium text-text mb-1.5">过期时间（可选）</label>
                    <input
                      type="datetime-local"
                      value={expiresAt}
                      onChange={(e) => setExpiresAt(e.target.value)}
                      className="w-full h-9 px-3 rounded-lg border border-border-light bg-white text-sm text-text focus:outline-none focus:border-primary transition-colors"
                    />
                    <p className="text-xs text-text-muted mt-1">留空表示永不过期</p>
                  </div>
                </div>
                <div className="flex items-center justify-end gap-3 px-5 py-4 border-t border-border">
                  <button
                    onClick={closeCreateModal}
                    className="px-4 py-2 text-sm font-medium text-text-secondary rounded-lg hover:bg-bg-secondary transition-colors"
                  >
                    取消
                  </button>
                  <button
                    onClick={handleCreate}
                    disabled={creating}
                    className="px-4 py-2 text-sm font-medium text-white bg-primary rounded-lg hover:opacity-90 transition-opacity disabled:opacity-60"
                  >
                    {creating ? '生成中...' : '生成'}
                  </button>
                </div>
              </>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
