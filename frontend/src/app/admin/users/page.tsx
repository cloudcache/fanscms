'use client';

import { useEffect, useState, useCallback, useRef } from 'react';
import { api } from '@/lib/api';
import type { AdminUser, ApiResponse } from '@/types';
import Avatar from '@/components/Avatar';
import {
  Search,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  MoreHorizontal,
  Shield,
  Pencil,
  KeyRound,
  X,
} from 'lucide-react';

const STATUS_OPTIONS = [
  { value: '', label: '全部状态' },
  { value: 'active', label: '正常' },
  { value: 'disabled', label: '禁用' },
  { value: 'banned', label: '封禁' },
];

const ROLE_OPTIONS = [
  { value: '', label: '全部角色' },
  { value: 'super_admin', label: '超级管理员' },
  { value: 'admin', label: '管理员' },
  { value: 'finance', label: '财务' },
  { value: 'editor', label: '编辑' },
  { value: 'creator', label: '创作者' },
  { value: 'author', label: '作者' },
  { value: 'member', label: '会员' },
];

const ALL_ROLES = [
  { value: 'super_admin', label: '超级管理员' },
  { value: 'admin', label: '管理员' },
  { value: 'finance', label: '财务' },
  { value: 'editor', label: '编辑' },
  { value: 'creator', label: '创作者' },
  { value: 'author', label: '作者' },
  { value: 'member', label: '会员' },
];

const STATUS_LABEL: Record<string, string> = {
  active: '正常',
  disabled: '已禁用',
  banned: '已封禁',
};

const STATUS_COLOR: Record<string, string> = {
  active: 'bg-green-100 text-green-700',
  disabled: 'bg-gray-100 text-gray-600',
  banned: 'bg-red-100 text-red-600',
};

const ROLE_COLORS: Record<string, string> = {
  super_admin: 'bg-purple-100 text-purple-700',
  admin: 'bg-blue-100 text-blue-700',
  finance: 'bg-emerald-100 text-emerald-700',
  editor: 'bg-cyan-100 text-cyan-700',
  author: 'bg-amber-100 text-amber-700',
  member: 'bg-gray-100 text-gray-600',
};

const ROLE_LABEL: Record<string, string> = {
  super_admin: '超级管理员',
  admin: '管理员',
  finance: '财务',
  editor: '编辑',
  author: '作者',
  member: '会员',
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

function SkeletonRow() {
  return (
    <tr className="animate-pulse">
      <td className="px-4 py-3"><div className="h-4 w-4 bg-bg-tertiary rounded" /></td>
      <td className="px-4 py-3"><div className="flex items-center gap-3"><div className="w-8 h-8 rounded-full bg-bg-tertiary" /><div className="h-4 w-20 bg-bg-tertiary rounded" /></div></td>
      <td className="px-4 py-3"><div className="h-4 w-32 bg-bg-tertiary rounded" /></td>
      <td className="px-4 py-3"><div className="h-5 w-14 bg-bg-tertiary rounded-full" /></td>
      <td className="px-4 py-3"><div className="h-5 w-12 bg-bg-tertiary rounded-full" /></td>
      <td className="px-4 py-3"><div className="h-4 w-28 bg-bg-tertiary rounded" /></td>
      <td className="px-4 py-3"><div className="h-4 w-28 bg-bg-tertiary rounded" /></td>
      <td className="px-4 py-3"><div className="h-6 w-6 bg-bg-tertiary rounded" /></td>
    </tr>
  );
}

export default function AdminUsersPage() {
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [loading, setLoading] = useState(true);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [perPage] = useState(20);
  const [statusFilter, setStatusFilter] = useState('');
  const [roleFilter, setRoleFilter] = useState('');
  const [keyword, setKeyword] = useState('');
  const [searchInput, setSearchInput] = useState('');
  const [actionMenuId, setActionMenuId] = useState<string | null>(null);
  const [roleModalUser, setRoleModalUser] = useState<AdminUser | null>(null);
  const [selectedRoles, setSelectedRoles] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  const actionMenuRef = useRef<HTMLDivElement>(null);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [batchMessage, setBatchMessage] = useState('');
  const [batchWorking, setBatchWorking] = useState(false);

  // Edit user modal state
  const [editModalUser, setEditModalUser] = useState<AdminUser | null>(null);
  const [editForm, setEditForm] = useState({ display_name: '', avatar_url: '', email: '', username: '' });
  const [editSaving, setEditSaving] = useState(false);

  // Reset password modal state
  const [passwordModalUser, setPasswordModalUser] = useState<AdminUser | null>(null);
  const [newPassword, setNewPassword] = useState('');
  const [passwordSaving, setPasswordSaving] = useState(false);

  const fetchUsers = useCallback(async () => {
    setLoading(true);
    try {
      const params: Record<string, string> = {
        page: String(page),
        per_page: String(perPage),
      };
      if (statusFilter) params.status = statusFilter;
      if (roleFilter) params.role = roleFilter;
      if (keyword) params.keyword = keyword;

      const res = (await api.adminGetUsers(params)) as ApiResponse<AdminUser[]>;
      setUsers(res.data || []);
      setTotal(res.meta?.total || 0);
    } catch (err) {
      console.error('Failed to load users:', err);
    } finally {
      setLoading(false);
    }
  }, [page, perPage, statusFilter, roleFilter, keyword]);

  useEffect(() => {
    fetchUsers();
  }, [fetchUsers]);

  useEffect(() => {
    setSelectedIds(new Set());
  }, [page, statusFilter, roleFilter, keyword]);

  useEffect(() => {
    function handleClickOutside(e: MouseEvent) {
      if (actionMenuRef.current && !actionMenuRef.current.contains(e.target as Node)) {
        setActionMenuId(null);
      }
    }
    document.addEventListener('mousedown', handleClickOutside);
    return () => document.removeEventListener('mousedown', handleClickOutside);
  }, []);

  const totalPages = Math.ceil(total / perPage);

  const handleSearch = (e: React.FormEvent) => {
    e.preventDefault();
    setPage(1);
    setKeyword(searchInput);
  };

  const handleStatusChange = async (user: AdminUser, newStatus: string) => {
    const statusLabels: Record<string, string> = { active: '启用', disabled: '禁用', banned: '封禁' };
    if (!confirm(`确定要将用户 "${user.display_name || user.username}" ${statusLabels[newStatus]}吗？`)) return;
    try {
      await api.adminUpdateUserStatus(user.id, newStatus);
      setActionMenuId(null);
      fetchUsers();
    } catch (err) {
      console.error('Failed to update user status:', err);
      alert('操作失败，请重试');
    }
  };

  const openRoleModal = (user: AdminUser) => {
    setRoleModalUser(user);
    setSelectedRoles([...user.roles]);
    setActionMenuId(null);
  };

  const openEditModal = (user: AdminUser) => {
    setEditModalUser(user);
    setEditForm({
      display_name: user.display_name || '',
      avatar_url: user.avatar_url || '',
      email: user.email || '',
      username: user.username || '',
    });
    setActionMenuId(null);
  };

  const saveEditUser = async () => {
    if (!editModalUser) return;
    setEditSaving(true);
    try {
      await api.adminUpdateUser(editModalUser.id, editForm);
      setEditModalUser(null);
      fetchUsers();
    } catch (err) {
      console.error('Failed to update user:', err);
      alert('保存失败，请重试');
    } finally {
      setEditSaving(false);
    }
  };

  const openPasswordModal = (user: AdminUser) => {
    setPasswordModalUser(user);
    setNewPassword('');
    setActionMenuId(null);
  };

  const savePassword = async () => {
    if (!passwordModalUser) return;
    if (newPassword.length < 6) {
      alert('密码长度不能少于6位');
      return;
    }
    setPasswordSaving(true);
    try {
      await api.adminResetPassword(passwordModalUser.id, newPassword);
      setPasswordModalUser(null);
      alert('密码重置成功');
    } catch (err) {
      console.error('Failed to reset password:', err);
      alert('重置密码失败，请重试');
    } finally {
      setPasswordSaving(false);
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
    if (selectedIds.size === users.length) {
      setSelectedIds(new Set());
      return;
    }
    setSelectedIds(new Set(users.map((u) => String(u.id))));
  };

  const handleBatchUpdateStatus = async (status: string) => {
    if (selectedIds.size === 0) return;
    setBatchWorking(true);
    try {
      const res = await api.adminBatchUpdateUserStatus(Array.from(selectedIds), status) as ApiResponse<{
        total: number;
        success: number;
        failed: Array<{ id: string; error: string }>;
      }>;
      const failed = res.data.failed?.length ?? 0;
      setBatchMessage(`批量更新完成：成功 ${res.data.success}，失败 ${failed}`);
      setSelectedIds(new Set());
      fetchUsers();
    } catch (err) {
      setBatchMessage(`批量更新失败：${err instanceof Error ? err.message : '未知错误'}`);
    } finally {
      setBatchWorking(false);
      setTimeout(() => setBatchMessage(''), 6000);
    }
  };

  const toggleRole = (role: string) => {
    setSelectedRoles((prev) =>
      prev.includes(role) ? prev.filter((r) => r !== role) : [...prev, role]
    );
  };

  const saveRoles = async () => {
    if (!roleModalUser) return;
    setSaving(true);
    try {
      await api.adminUpdateUserRoles(roleModalUser.id, selectedRoles);
      setRoleModalUser(null);
      fetchUsers();
    } catch (err) {
      console.error('Failed to update roles:', err);
      alert('保存失败，请重试');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="max-w-6xl">
      <h1 className="text-2xl font-bold text-text mb-6">用户管理</h1>

      {/* Filter bar */}
      <div className="bg-white rounded-xl border border-border p-4 mb-4 flex flex-wrap items-center gap-3">
        <div className="relative">
          <select
            value={statusFilter}
            onChange={(e) => { setStatusFilter(e.target.value); setPage(1); }}
            className="h-9 pl-3 pr-8 rounded-lg border border-border-light bg-white text-sm text-text appearance-none cursor-pointer focus:outline-none focus:border-primary"
          >
            {STATUS_OPTIONS.map((o) => (
              <option key={o.value} value={o.value}>{o.label}</option>
            ))}
          </select>
          <ChevronDown size={14} className="absolute right-2.5 top-1/2 -translate-y-1/2 text-text-muted pointer-events-none" />
        </div>

        <div className="relative">
          <select
            value={roleFilter}
            onChange={(e) => { setRoleFilter(e.target.value); setPage(1); }}
            className="h-9 pl-3 pr-8 rounded-lg border border-border-light bg-white text-sm text-text appearance-none cursor-pointer focus:outline-none focus:border-primary"
          >
            {ROLE_OPTIONS.map((o) => (
              <option key={o.value} value={o.value}>{o.label}</option>
            ))}
          </select>
          <ChevronDown size={14} className="absolute right-2.5 top-1/2 -translate-y-1/2 text-text-muted pointer-events-none" />
        </div>

        <form onSubmit={handleSearch} className="relative flex-1 min-w-[200px]">
          <Search size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-text-muted" />
          <input
            type="text"
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            placeholder="搜索用户名、邮箱..."
            className="w-full h-9 pl-9 pr-4 rounded-lg border border-border-light bg-white text-sm text-text placeholder:text-text-muted focus:outline-none focus:border-primary transition-colors"
          />
        </form>
      </div>

      {batchMessage && (
        <div className="mb-4 rounded-lg border border-border bg-white px-4 py-2 text-sm text-text-secondary">
          {batchMessage}
        </div>
      )}

      {!loading && users.length > 0 && (
        <div className="mb-3 flex items-center justify-between rounded-lg border border-border bg-white px-4 py-2">
          <label className="flex items-center gap-2 text-sm text-text-secondary cursor-pointer">
            <input
              type="checkbox"
              checked={selectedIds.size === users.length && users.length > 0}
              onChange={toggleSelectAll}
              className="w-4 h-4 rounded border-border-light text-primary accent-primary"
            />
            全选当页（{selectedIds.size}/{users.length}）
          </label>
          {selectedIds.size > 0 && (
            <div className="flex items-center gap-2">
              <button
                onClick={() => handleBatchUpdateStatus('disabled')}
                disabled={batchWorking}
                className="px-3 py-1.5 rounded text-xs font-medium bg-amber-600 text-white hover:bg-amber-700 transition-colors disabled:opacity-60"
              >
                批量禁用
              </button>
              <button
                onClick={() => handleBatchUpdateStatus('active')}
                disabled={batchWorking}
                className="px-3 py-1.5 rounded text-xs font-medium bg-green-600 text-white hover:bg-green-700 transition-colors disabled:opacity-60"
              >
                批量解禁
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
                <div className="flex items-center gap-3">
                  <div className="w-9 h-9 rounded-full bg-bg-tertiary shrink-0" />
                  <div className="flex-1 space-y-1.5">
                    <div className="h-4 w-32 bg-bg-tertiary rounded" />
                    <div className="h-3 w-24 bg-bg-tertiary rounded" />
                  </div>
                </div>
              </div>
            ))
          ) : users.length === 0 ? (
            <p className="p-10 text-center text-text-muted text-sm">暂无用户数据</p>
          ) : (
            users.map((user) => (
              <div key={`m-${user.id}`} className="p-4">
                <div className="flex items-start gap-3">
                  <input
                    type="checkbox"
                    checked={selectedIds.has(String(user.id))}
                    onChange={() => toggleSelect(String(user.id))}
                    className="mt-1 w-4 h-4 rounded border-border-light accent-primary shrink-0"
                  />
                  <Avatar src={user.avatar_url} name={user.display_name || user.username} size="sm" />
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <p className="font-medium text-sm text-text">{user.display_name || user.username}</p>
                      <span className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${STATUS_COLOR[user.status] || 'bg-gray-100 text-gray-600'}`}>
                        {STATUS_LABEL[user.status] || user.status}
                      </span>
                    </div>
                    <p className="text-xs text-text-muted mt-0.5">@{user.username} · {user.email}</p>
                    <div className="flex flex-wrap gap-1 mt-1.5">
                      {user.roles.map((role) => (
                        <span key={role} className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${ROLE_COLORS[role] || 'bg-gray-100 text-gray-600'}`}>
                          {ROLE_LABEL[role] || role}
                        </span>
                      ))}
                    </div>
                    <p className="text-xs text-text-muted mt-1">注册于 {formatDate(user.created_at)}</p>
                  </div>
                </div>
                <div className="flex items-center gap-2 mt-2 ml-[3.5rem]">
                  <button
                    onClick={() => openEditModal(user)}
                    className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs text-primary bg-primary/5 hover:bg-primary/10 rounded-lg transition-colors"
                  >
                    <Pencil size={12} />编辑
                  </button>
                  <button
                    onClick={() => openRoleModal(user)}
                    className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs text-text-secondary bg-bg-secondary hover:bg-bg-tertiary rounded-lg transition-colors"
                  >
                    <Shield size={12} />角色
                  </button>
                  {user.status === 'active' ? (
                    <button
                      onClick={() => handleStatusChange(user, 'disabled')}
                      className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs text-amber-600 bg-amber-50 hover:bg-amber-100 rounded-lg transition-colors"
                    >
                      禁用
                    </button>
                  ) : (
                    <button
                      onClick={() => handleStatusChange(user, 'active')}
                      className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs text-green-600 bg-green-50 hover:bg-green-100 rounded-lg transition-colors"
                    >
                      启用
                    </button>
                  )}
                </div>
              </div>
            ))
          )}
        </div>

        {/* ── Desktop table (≥ sm) ── */}
        <div className="hidden sm:block overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border bg-bg-secondary">
                <th className="px-4 py-3 text-left font-medium text-text-secondary w-10">选择</th>
                <th className="px-4 py-3 text-left font-medium text-text-secondary">用户名</th>
                <th className="px-4 py-3 text-left font-medium text-text-secondary">邮箱</th>
                <th className="px-4 py-3 text-left font-medium text-text-secondary">角色</th>
                <th className="px-4 py-3 text-left font-medium text-text-secondary">状态</th>
                <th className="px-4 py-3 text-left font-medium text-text-secondary">最后登录</th>
                <th className="px-4 py-3 text-left font-medium text-text-secondary">注册时间</th>
                <th className="px-4 py-3 text-left font-medium text-text-secondary w-12">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border-light">
              {loading ? (
                [...Array(8)].map((_, i) => <SkeletonRow key={i} />)
              ) : users.length === 0 ? (
                <tr>
                  <td colSpan={8} className="px-4 py-16 text-center text-text-muted">
                    暂无用户数据
                  </td>
                </tr>
              ) : (
                users.map((user) => (
                  <tr key={user.id} className="hover:bg-bg-secondary transition-colors">
                    <td className="px-4 py-3">
                      <input
                        type="checkbox"
                        checked={selectedIds.has(String(user.id))}
                        onChange={() => toggleSelect(String(user.id))}
                        className="w-4 h-4 rounded border-border-light text-primary accent-primary"
                      />
                    </td>
                    <td className="px-4 py-3">
                      <div className="flex items-center gap-3">
                        <Avatar src={user.avatar_url} name={user.display_name || user.username} size="sm" />
                        <div>
                          <p className="font-medium text-text">{user.display_name || user.username}</p>
                          <p className="text-xs text-text-muted">@{user.username}</p>
                        </div>
                      </div>
                    </td>
                    <td className="px-4 py-3 text-text-secondary">{user.email}</td>
                    <td className="px-4 py-3">
                      <div className="flex flex-wrap gap-1">
                        {user.roles.map((role) => (
                          <span
                            key={role}
                            className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${ROLE_COLORS[role] || 'bg-gray-100 text-gray-600'}`}
                          >
                            {ROLE_LABEL[role] || role}
                          </span>
                        ))}
                      </div>
                    </td>
                    <td className="px-4 py-3">
                      <span className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${STATUS_COLOR[user.status] || 'bg-gray-100 text-gray-600'}`}>
                        {STATUS_LABEL[user.status] || user.status}
                      </span>
                    </td>
                    <td className="px-4 py-3 text-text-secondary text-xs whitespace-nowrap">
                      {formatDate(user.last_login_at)}
                    </td>
                    <td className="px-4 py-3 text-text-secondary text-xs whitespace-nowrap">
                      {formatDate(user.created_at)}
                    </td>
                    <td className="px-4 py-3 relative">
                      <button
                        onClick={() => setActionMenuId(actionMenuId === user.id ? null : user.id)}
                        className="p-1 rounded hover:bg-bg-tertiary transition-colors text-text-muted"
                      >
                        <MoreHorizontal size={16} />
                      </button>
                      {actionMenuId === user.id && (
                        <div ref={actionMenuRef} className="absolute right-4 top-full mt-1 w-36 bg-white rounded-lg shadow-lg border border-border py-1 z-50">
                          {user.status === 'active' ? (
                            <>
                              <button
                                onClick={() => handleStatusChange(user, 'disabled')}
                                className="w-full text-left px-3 py-1.5 text-sm text-text-secondary hover:bg-bg-secondary transition-colors"
                              >
                                禁用
                              </button>
                              <button
                                onClick={() => handleStatusChange(user, 'banned')}
                                className="w-full text-left px-3 py-1.5 text-sm text-red-600 hover:bg-bg-secondary transition-colors"
                              >
                                封禁
                              </button>
                            </>
                          ) : (
                            <button
                              onClick={() => handleStatusChange(user, 'active')}
                              className="w-full text-left px-3 py-1.5 text-sm text-green-600 hover:bg-bg-secondary transition-colors"
                            >
                              启用
                            </button>
                          )}
                          <div className="border-t border-border-light my-1" />
                          <button
                            onClick={() => openEditModal(user)}
                            className="w-full text-left px-3 py-1.5 text-sm text-text-secondary hover:bg-bg-secondary transition-colors flex items-center gap-2"
                          >
                            <Pencil size={14} />
                            编辑用户
                          </button>
                          <button
                            onClick={() => openRoleModal(user)}
                            className="w-full text-left px-3 py-1.5 text-sm text-text-secondary hover:bg-bg-secondary transition-colors flex items-center gap-2"
                          >
                            <Shield size={14} />
                            修改角色
                          </button>
                          <button
                            onClick={() => openPasswordModal(user)}
                            className="w-full text-left px-3 py-1.5 text-sm text-text-secondary hover:bg-bg-secondary transition-colors flex items-center gap-2"
                          >
                            <KeyRound size={14} />
                            重置密码
                          </button>
                        </div>
                      )}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>{/* end desktop table */}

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

      {/* Role Edit Modal */}
      {roleModalUser && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50" onClick={() => setRoleModalUser(null)}>
          <div
            className="bg-white rounded-xl border border-border shadow-xl w-full max-w-md mx-4"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between px-5 py-4 border-b border-border">
              <h3 className="text-base font-semibold text-text">
                修改角色 - {roleModalUser.display_name || roleModalUser.username}
              </h3>
              <button
                onClick={() => setRoleModalUser(null)}
                className="p-1 rounded hover:bg-bg-secondary transition-colors text-text-muted"
              >
                <X size={18} />
              </button>
            </div>
            <div className="p-5 space-y-3">
              {ALL_ROLES.map((role) => (
                <label
                  key={role.value}
                  className="flex items-center gap-3 p-2.5 rounded-lg hover:bg-bg-secondary cursor-pointer transition-colors"
                >
                  <input
                    type="checkbox"
                    checked={selectedRoles.includes(role.value)}
                    onChange={() => toggleRole(role.value)}
                    className="w-4 h-4 rounded border-border-light text-primary focus:ring-primary accent-primary"
                  />
                  <span className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${ROLE_COLORS[role.value]}`}>
                    {role.label}
                  </span>
                </label>
              ))}
            </div>
            <div className="flex items-center justify-end gap-3 px-5 py-4 border-t border-border">
              <button
                onClick={() => setRoleModalUser(null)}
                className="px-4 py-2 text-sm font-medium text-text-secondary rounded-lg hover:bg-bg-secondary transition-colors"
              >
                取消
              </button>
              <button
                onClick={saveRoles}
                disabled={saving}
                className="px-4 py-2 text-sm font-medium text-white bg-primary rounded-lg hover:opacity-90 transition-opacity disabled:opacity-60"
              >
                {saving ? '保存中...' : '保存'}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Edit User Modal */}
      {editModalUser && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50" onClick={() => setEditModalUser(null)}>
          <div
            className="bg-white rounded-xl border border-border shadow-xl w-full max-w-md mx-4"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between px-5 py-4 border-b border-border">
              <h3 className="text-base font-semibold text-text">
                编辑用户 - {editModalUser.display_name || editModalUser.username}
              </h3>
              <button
                onClick={() => setEditModalUser(null)}
                className="p-1 rounded hover:bg-bg-secondary transition-colors text-text-muted"
              >
                <X size={18} />
              </button>
            </div>
            <div className="p-5 space-y-4">
              <div>
                <label className="block text-sm font-medium text-text-secondary mb-1.5">用户名</label>
                <input
                  type="text"
                  value={editForm.username}
                  onChange={(e) => setEditForm({ ...editForm, username: e.target.value })}
                  className="w-full h-9 px-3 rounded-lg border border-border-light bg-white text-sm text-text focus:outline-none focus:border-primary transition-colors"
                  placeholder="用户名"
                />
              </div>
              <div>
                <label className="block text-sm font-medium text-text-secondary mb-1.5">显示名称</label>
                <input
                  type="text"
                  value={editForm.display_name}
                  onChange={(e) => setEditForm({ ...editForm, display_name: e.target.value })}
                  className="w-full h-9 px-3 rounded-lg border border-border-light bg-white text-sm text-text focus:outline-none focus:border-primary transition-colors"
                  placeholder="显示名称"
                />
              </div>
              <div>
                <label className="block text-sm font-medium text-text-secondary mb-1.5">邮箱</label>
                <input
                  type="email"
                  value={editForm.email}
                  onChange={(e) => setEditForm({ ...editForm, email: e.target.value })}
                  className="w-full h-9 px-3 rounded-lg border border-border-light bg-white text-sm text-text focus:outline-none focus:border-primary transition-colors"
                  placeholder="邮箱地址"
                />
              </div>
              <div>
                <label className="block text-sm font-medium text-text-secondary mb-1.5">头像 URL</label>
                <input
                  type="text"
                  value={editForm.avatar_url}
                  onChange={(e) => setEditForm({ ...editForm, avatar_url: e.target.value })}
                  className="w-full h-9 px-3 rounded-lg border border-border-light bg-white text-sm text-text focus:outline-none focus:border-primary transition-colors"
                  placeholder="https://..."
                />
              </div>
            </div>
            <div className="flex items-center justify-end gap-3 px-5 py-4 border-t border-border">
              <button
                onClick={() => setEditModalUser(null)}
                className="px-4 py-2 text-sm font-medium text-text-secondary rounded-lg hover:bg-bg-secondary transition-colors"
              >
                取消
              </button>
              <button
                onClick={saveEditUser}
                disabled={editSaving}
                className="px-4 py-2 text-sm font-medium text-white bg-primary rounded-lg hover:opacity-90 transition-opacity disabled:opacity-60"
              >
                {editSaving ? '保存中...' : '保存'}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Reset Password Modal */}
      {passwordModalUser && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50" onClick={() => setPasswordModalUser(null)}>
          <div
            className="bg-white rounded-xl border border-border shadow-xl w-full max-w-md mx-4"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between px-5 py-4 border-b border-border">
              <h3 className="text-base font-semibold text-text">
                重置密码 - {passwordModalUser.display_name || passwordModalUser.username}
              </h3>
              <button
                onClick={() => setPasswordModalUser(null)}
                className="p-1 rounded hover:bg-bg-secondary transition-colors text-text-muted"
              >
                <X size={18} />
              </button>
            </div>
            <div className="p-5 space-y-4">
              <div>
                <label className="block text-sm font-medium text-text-secondary mb-1.5">新密码</label>
                <input
                  type="password"
                  value={newPassword}
                  onChange={(e) => setNewPassword(e.target.value)}
                  className="w-full h-9 px-3 rounded-lg border border-border-light bg-white text-sm text-text focus:outline-none focus:border-primary transition-colors"
                  placeholder="至少6位字符"
                  minLength={6}
                />
              </div>
              <p className="text-xs text-text-muted">
                重置后用户需要使用新密码登录，同时会清除登录失败计数和锁定状态。
              </p>
            </div>
            <div className="flex items-center justify-end gap-3 px-5 py-4 border-t border-border">
              <button
                onClick={() => setPasswordModalUser(null)}
                className="px-4 py-2 text-sm font-medium text-text-secondary rounded-lg hover:bg-bg-secondary transition-colors"
              >
                取消
              </button>
              <button
                onClick={savePassword}
                disabled={passwordSaving || newPassword.length < 6}
                className="px-4 py-2 text-sm font-medium text-white bg-primary rounded-lg hover:opacity-90 transition-opacity disabled:opacity-60"
              >
                {passwordSaving ? '重置中...' : '确认重置'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
