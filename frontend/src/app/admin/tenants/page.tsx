'use client';

import { useState, useEffect, useCallback } from 'react';
import { api } from '@/lib/api';
import type { Tenant, ApiResponse } from '@/types';
import {
  Globe,
  Loader2,
  Palette,
  ShieldAlert,
  ShieldCheck,
  Settings2,
  X,
  Check,
  AlertTriangle,
  ExternalLink,
} from 'lucide-react';

type ModalType = 'moderation' | 'theme' | 'suspend' | 'none';

const STATUS_STYLES: Record<string, string> = {
  active: 'bg-green-100 text-green-700',
  suspended: 'bg-red-100 text-red-700',
  closed: 'bg-gray-100 text-gray-600',
};

const MODERATION_LABELS: Record<string, string> = {
  inherit: '继承',
  required: '强制',
  off: '关闭',
};

const MODERATION_STYLES: Record<string, string> = {
  inherit: 'text-text-muted',
  required: 'text-amber-600 font-medium',
  off: 'text-green-600',
};

export default function TenantsPage() {
  const [tenants, setTenants] = useState<Tenant[]>([]);
  const [themeOptions, setThemeOptions] = useState<Array<{ dir_name: string; name: string; description?: string; source?: string; engine_type?: string }>>([]);
  const [loading, setLoading] = useState(true);
  const [statusFilter, setStatusFilter] = useState('');
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const perPage = 20;

  // Modal state
  const [modalType, setModalType] = useState<ModalType>('none');
  const [activeTenant, setActiveTenant] = useState<Tenant | null>(null);
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<string | null>(null);

  // Moderation form
  const [contentMod, setContentMod] = useState('inherit');
  const [commentMod, setCommentMod] = useState('inherit');

  // Suspend form
  const [suspendReason, setSuspendReason] = useState('');
  const [suspendMessage, setSuspendMessage] = useState('');

  // Theme form
  const [themeMode, setThemeMode] = useState<'platform' | 'marketplace' | 'custom'>('platform');
  const [themeEngine, setThemeEngine] = useState<'go' | 'hugo'>('go');
  const [themeName, setThemeName] = useState('');

  const fetchTenants = useCallback(async () => {
    setLoading(true);
    try {
      const params: Record<string, string> = {
        page: String(page),
        per_page: String(perPage),
      };
      if (statusFilter) params.status = statusFilter;
      const res = await api.adminGetTenants(params) as ApiResponse<Tenant[]>;
      setTenants(res.data || []);
      setTotal(res.meta?.total ?? 0);
    } catch (err) {
      console.error('Failed to load tenants:', err);
    } finally {
      setLoading(false);
    }
  }, [page, statusFilter]);

  const fetchThemeOptions = useCallback(async () => {
    try {
      const res = await api.adminGetThemes();
      const list = Array.isArray(res.data)
        ? (res.data as Array<{ dir_name?: string; name: string; description?: string; source?: string; engine_type?: string }>).map((t) => ({
            dir_name: t.dir_name || t.name,
            name: t.name,
            description: t.description,
            source: t.source,
            engine_type: t.engine_type,
          }))
        : [];
      setThemeOptions(list);
    } catch (err) {
      console.error('Failed to load themes:', err);
      setThemeOptions([]);
    }
  }, []);

  useEffect(() => {
    fetchTenants();
  }, [fetchTenants]);

  useEffect(() => {
    fetchThemeOptions();
  }, [fetchThemeOptions]);

  const openModeration = (t: Tenant) => {
    setActiveTenant(t);
    setContentMod(t.content_moderation || 'inherit');
    setCommentMod(t.comment_moderation || 'inherit');
    setModalType('moderation');
    setFeedback(null);
  };

  const openSuspend = (t: Tenant) => {
    setActiveTenant(t);
    setSuspendReason('');
    setSuspendMessage('');
    setModalType('suspend');
    setFeedback(null);
  };

  const openTheme = (t: Tenant) => {
    setActiveTenant(t);
    setThemeMode(t.theme_mode || 'platform');
    setThemeEngine(t.theme_engine || 'go');
    setThemeName(t.theme_name || 'default');
    setModalType('theme');
    setFeedback(null);
  };

  const closeModal = () => {
    setModalType('none');
    setActiveTenant(null);
    setFeedback(null);
  };

  const handleSaveModeration = async () => {
    if (!activeTenant) return;
    setSaving(true);
    try {
      await api.adminUpdateTenantModeration(activeTenant.id, {
        content_moderation: contentMod,
        comment_moderation: commentMod,
      });
      setFeedback('审核策略已更新');
      await fetchTenants();
      setTimeout(closeModal, 1000);
    } catch {
      setFeedback('保存失败，请重试');
    } finally {
      setSaving(false);
    }
  };

  const handleSuspend = async () => {
    if (!activeTenant || !suspendReason.trim() || !suspendMessage.trim()) return;
    setSaving(true);
    try {
      await api.adminSuspendTenant(activeTenant.id, suspendReason, suspendMessage);
      setFeedback('站点已暂停');
      await fetchTenants();
      setTimeout(closeModal, 1000);
    } catch {
      setFeedback('操作失败，请重试');
    } finally {
      setSaving(false);
    }
  };

  const handleSaveTheme = async () => {
    if (!activeTenant || !themeName.trim()) return;
    setSaving(true);
    try {
      await api.adminUpdateTenantTheme(activeTenant.id, {
        theme_mode: themeMode,
        theme_engine: themeEngine,
        theme_name: themeName.trim(),
      });
      setFeedback('主题已更新，构建任务已触发');
      await fetchTenants();
      setTimeout(closeModal, 1000);
    } catch {
      setFeedback('更新主题失败，请重试');
    } finally {
      setSaving(false);
    }
  };

  const handleUnsuspend = async (t: Tenant) => {
    if (!confirm(`确定要恢复站点「${t.name}」吗？`)) return;
    try {
      await api.adminUnsuspendTenant(t.id);
      await fetchTenants();
    } catch {
      alert('恢复站点失败');
    }
  };

  const totalPages = Math.ceil(total / perPage) || 1;

  return (
    <div className="max-w-full">
      <div className="flex items-center justify-between mb-8">
        <div>
          <h1 className="text-2xl font-bold text-text">站点管理</h1>
          <p className="text-sm text-text-muted mt-1">管理创作者站点的审核策略与运营状态</p>
        </div>
      </div>

      {/* Filters */}
      <div className="flex items-center gap-3 mb-6">
        <span className="text-sm text-text-secondary">状态筛选：</span>
        {['', 'active', 'suspended', 'closed'].map((s) => (
          <button
            key={s || 'all'}
            onClick={() => { setStatusFilter(s); setPage(1); }}
            className={`px-3 py-1.5 text-sm rounded-lg border transition-colors ${
              statusFilter === s
                ? 'border-primary bg-primary/10 text-primary font-medium'
                : 'border-border text-text-secondary hover:bg-bg-secondary'
            }`}
          >
            {s === '' ? '全部' : s === 'active' ? '正常' : s === 'suspended' ? '已暂停' : '已关闭'}
          </button>
        ))}
      </div>

      {/* Table */}
      <div className="bg-white rounded-xl border border-border overflow-x-auto shadow-sm">
        <table className="w-full">
          <thead>
            <tr className="border-b border-border bg-bg-secondary">
              <th className="px-4 py-3 text-left text-xs font-semibold text-text-secondary whitespace-nowrap">站点</th>
              <th className="px-4 py-3 text-left text-xs font-semibold text-text-secondary whitespace-nowrap w-16">状态</th>
              <th className="px-4 py-3 text-left text-xs font-semibold text-text-secondary whitespace-nowrap">主题</th>
              <th className="px-4 py-3 text-left text-xs font-semibold text-text-secondary whitespace-nowrap w-16">内容</th>
              <th className="px-4 py-3 text-left text-xs font-semibold text-text-secondary whitespace-nowrap w-16">评论</th>
              <th className="px-4 py-3 text-right text-xs font-semibold text-text-secondary whitespace-nowrap w-40">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border-light">
            {loading ? (
              [...Array(5)].map((_, i) => (
                <tr key={i} className="animate-pulse">
                  <td className="px-6 py-4"><div className="h-4 w-32 bg-bg-tertiary rounded" /></td>
                  <td className="px-6 py-4"><div className="h-5 w-16 bg-bg-tertiary rounded-full" /></td>
                  <td className="px-6 py-4"><div className="h-4 w-24 bg-bg-tertiary rounded" /></td>
                  <td className="px-6 py-4"><div className="h-4 w-20 bg-bg-tertiary rounded" /></td>
                  <td className="px-6 py-4"><div className="h-4 w-20 bg-bg-tertiary rounded" /></td>
                  <td className="px-6 py-4"><div className="h-4 w-16 bg-bg-tertiary rounded ml-auto" /></td>
                </tr>
              ))
            ) : tenants.length === 0 ? (
              <tr>
                <td colSpan={6} className="py-16 text-center">
                  <Globe size={36} className="mx-auto text-text-muted mb-3" />
                  <p className="text-text-muted text-sm">暂无站点</p>
                </td>
              </tr>
            ) : (
              tenants.map((t) => (
                <tr key={t.id} className="hover:bg-bg-secondary/30 transition-colors">
                  <td className="px-4 py-3">
                    <div>
                      <div className="text-sm font-medium text-text">{t.name}</div>
                      <div className="text-xs text-text-muted mt-0.5">{t.slug}</div>
                      <div className="mt-1.5">
                        <a
                          href={t.default_site_url || `/u/${t.slug}`}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex items-center gap-1 text-xs text-primary hover:underline"
                        >
                          访问站点
                          <ExternalLink size={12} />
                        </a>
                      </div>
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <span className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${
                      STATUS_STYLES[t.status] || 'bg-gray-100 text-gray-600'
                    }`}>
                      {t.status === 'active' ? '正常' : t.status === 'suspended' ? '已暂停' : '已关闭'}
                    </span>
                  </td>
                  <td className="px-4 py-3">
                    <div className="text-xs">
                      <span className="font-medium text-text">{t.theme_name || 'default'}</span>
                      <span className="text-text-muted"> ({t.theme_mode || 'platform'})</span>
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <span className={`text-xs ${MODERATION_STYLES[t.content_moderation] || 'text-text-secondary'}`}>
                      {MODERATION_LABELS[t.content_moderation] || t.content_moderation}
                    </span>
                  </td>
                  <td className="px-4 py-3">
                    <span className={`text-xs ${MODERATION_STYLES[t.comment_moderation] || 'text-text-secondary'}`}>
                      {MODERATION_LABELS[t.comment_moderation] || t.comment_moderation}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-right">
                    <div className="flex items-center justify-end gap-1.5">
                      <button
                        onClick={() => openModeration(t)}
                        className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs font-medium rounded-lg border border-border text-text-secondary hover:bg-bg-secondary transition-colors"
                        title="审核策略"
                      >
                        <Settings2 size={14} />
                        审核
                      </button>
                      <button
                        onClick={() => openTheme(t)}
                        className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs font-medium rounded-lg border border-border text-text-secondary hover:bg-bg-secondary transition-colors"
                        title="主题设置"
                      >
                        <Palette size={14} />
                        主题
                      </button>
                      {t.status === 'active' ? (
                        <button
                          onClick={() => openSuspend(t)}
                          className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs font-medium rounded-lg border border-red-200 text-red-600 hover:bg-red-50 transition-colors"
                          title="暂停站点"
                        >
                          <ShieldAlert size={14} />
                          暂停
                        </button>
                      ) : t.status === 'suspended' ? (
                        <button
                          onClick={() => handleUnsuspend(t)}
                          className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs font-medium rounded-lg border border-green-200 text-green-600 hover:bg-green-50 transition-colors"
                          title="恢复站点"
                        >
                          <ShieldCheck size={14} />
                          恢复
                        </button>
                      ) : null}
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
        <div className="flex items-center justify-center gap-2 mt-6">
          <button
            onClick={() => setPage((p) => Math.max(1, p - 1))}
            disabled={page <= 1}
            className="px-3 py-1.5 text-sm rounded-lg border border-border text-text-secondary hover:bg-bg-secondary disabled:opacity-50 transition-colors"
          >
            上一页
          </button>
          <span className="text-sm text-text-muted">
            {page} / {totalPages}
          </span>
          <button
            onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
            disabled={page >= totalPages}
            className="px-3 py-1.5 text-sm rounded-lg border border-border text-text-secondary hover:bg-bg-secondary disabled:opacity-50 transition-colors"
          >
            下一页
          </button>
        </div>
      )}

      {/* Modals */}
      {modalType !== 'none' && activeTenant && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50" onClick={closeModal}>
          <div
            className="bg-white rounded-xl border border-border shadow-xl w-full max-w-md mx-4"
            onClick={(e) => e.stopPropagation()}
          >
            {/* Moderation Modal */}
            {modalType === 'moderation' && (
              <>
                <div className="px-6 py-4 border-b border-border flex items-center justify-between">
                  <h3 className="text-base font-semibold text-text">审核策略 - {activeTenant.name}</h3>
                  <button onClick={closeModal} className="text-text-muted hover:text-text"><X size={18} /></button>
                </div>
                <div className="px-6 py-5 space-y-5">
                  <div>
                    <label className="block text-sm font-medium text-text mb-2">内容发布审核</label>
                    <select
                      value={contentMod}
                      onChange={(e) => setContentMod(e.target.value)}
                      className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
                    >
                      <option value="inherit">继承平台默认</option>
                      <option value="required">强制审核</option>
                      <option value="off">无需审核</option>
                    </select>
                    <p className="text-xs text-text-muted mt-1.5">
                      "继承"表示使用全局配置中的创作者默认值
                    </p>
                  </div>
                  <div>
                    <label className="block text-sm font-medium text-text mb-2">评论审核</label>
                    <select
                      value={commentMod}
                      onChange={(e) => setCommentMod(e.target.value)}
                      className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
                    >
                      <option value="inherit">继承平台默认</option>
                      <option value="required">强制审核</option>
                      <option value="off">无需审核</option>
                    </select>
                  </div>
                  {feedback && (
                    <p className={`text-sm flex items-center gap-1.5 ${
                      feedback.includes('失败') ? 'text-red-600' : 'text-green-600'
                    }`}>
                      {feedback.includes('失败') ? <AlertTriangle size={14} /> : <Check size={14} />}
                      {feedback}
                    </p>
                  )}
                </div>
                <div className="px-6 py-4 border-t border-border flex justify-end gap-3">
                  <button onClick={closeModal} className="px-4 py-2 text-sm rounded-lg border border-border text-text-secondary hover:bg-bg-secondary transition-colors">
                    取消
                  </button>
                  <button
                    onClick={handleSaveModeration}
                    disabled={saving}
                    className="inline-flex items-center gap-1.5 px-4 py-2 text-sm font-medium rounded-lg bg-primary text-white hover:bg-primary/90 disabled:opacity-50 transition-colors"
                  >
                    {saving ? <Loader2 size={14} className="animate-spin" /> : <Check size={14} />}
                    保存
                  </button>
                </div>
              </>
            )}

            {/* Theme Modal */}
            {modalType === 'theme' && (
              <>
                <div className="px-6 py-4 border-b border-border flex items-center justify-between">
                  <h3 className="text-base font-semibold text-text">主题设置 - {activeTenant.name}</h3>
                  <button onClick={closeModal} className="text-text-muted hover:text-text"><X size={18} /></button>
                </div>
                <div className="px-6 py-5 space-y-5">
                  <div>
                    <label className="block text-sm font-medium text-text mb-2">主题模式</label>
                    <select
                      value={themeMode}
                      onChange={(e) => setThemeMode(e.target.value as 'platform' | 'marketplace' | 'custom')}
                      className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
                    >
                      <option value="platform">平台主题</option>
                      <option value="custom">自定义主题</option>
                      <option value="marketplace">主题市场</option>
                    </select>
                  </div>
                  <div>
                    <label className="block text-sm font-medium text-text mb-2">渲染引擎</label>
                    <select
                      value={themeEngine}
                      onChange={(e) => setThemeEngine(e.target.value as 'go' | 'hugo')}
                      className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
                    >
                      <option value="go">Go Template</option>
                      <option value="hugo">Hugo</option>
                    </select>
                  </div>
                  <div>
                    <label className="block text-sm font-medium text-text mb-2">主题名称</label>
                    {themeOptions.filter((t) => t.source === 'platform' || !t.source).length > 0 && (themeMode === 'platform' || themeMode === 'custom') ? (
                      <select
                        value={themeName}
                        onChange={(e) => {
                          const selected = themeOptions.find((t) => t.dir_name === e.target.value);
                          setThemeName(e.target.value);
                          // Auto-set engine when a theme with known engine_type is selected
                          if (selected?.engine_type === 'hugo' || selected?.engine_type === 'go') {
                            setThemeEngine(selected.engine_type);
                          }
                        }}
                        className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
                      >
                        {themeOptions
                          .filter((t) => t.source === 'platform' || !t.source)
                          .map((item) => (
                            <option key={item.dir_name} value={item.dir_name}>
                              {item.name}{item.dir_name !== item.name ? ` (${item.dir_name})` : ''}
                              {item.engine_type === 'hugo' ? ' [Hugo]' : ''}
                              {item.description ? ` — ${item.description}` : ''}
                            </option>
                          ))}
                      </select>
                    ) : (
                      <input
                        value={themeName}
                        onChange={(e) => setThemeName(e.target.value)}
                        placeholder="例如: platform-docs"
                        className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
                      />
                    )}
                    <p className="text-xs text-text-muted mt-1.5">
                      主题名称使用目录 slug（如 platform-docs），保存后会自动触发该租户全量构建。
                    </p>
                  </div>
                  {feedback && (
                    <p className={`text-sm flex items-center gap-1.5 ${
                      feedback.includes('失败') ? 'text-red-600' : 'text-green-600'
                    }`}>
                      {feedback.includes('失败') ? <AlertTriangle size={14} /> : <Check size={14} />}
                      {feedback}
                    </p>
                  )}
                </div>
                <div className="px-6 py-4 border-t border-border flex justify-end gap-3">
                  <button onClick={closeModal} className="px-4 py-2 text-sm rounded-lg border border-border text-text-secondary hover:bg-bg-secondary transition-colors">
                    取消
                  </button>
                  <button
                    onClick={handleSaveTheme}
                    disabled={saving || !themeName.trim()}
                    className="inline-flex items-center gap-1.5 px-4 py-2 text-sm font-medium rounded-lg bg-primary text-white hover:bg-primary/90 disabled:opacity-50 transition-colors"
                  >
                    {saving ? <Loader2 size={14} className="animate-spin" /> : <Check size={14} />}
                    保存
                  </button>
                </div>
              </>
            )}

            {/* Suspend Modal */}
            {modalType === 'suspend' && (
              <>
                <div className="px-6 py-4 border-b border-border flex items-center justify-between">
                  <h3 className="text-base font-semibold text-red-600">暂停站点 - {activeTenant.name}</h3>
                  <button onClick={closeModal} className="text-text-muted hover:text-text"><X size={18} /></button>
                </div>
                <div className="px-6 py-5 space-y-5">
                  <div className="bg-yellow-50 border border-yellow-200 rounded-lg p-3 flex items-start gap-2.5">
                    <AlertTriangle size={16} className="text-yellow-600 mt-0.5 shrink-0" />
                    <p className="text-xs text-yellow-700">
                      暂停后，该站点的所有公开页面将显示提示信息，创作者仍可登录后台但无法发布新内容。
                    </p>
                  </div>
                  <div>
                    <label className="block text-sm font-medium text-text mb-2">暂停理由（创作者可见）</label>
                    <textarea
                      value={suspendReason}
                      onChange={(e) => setSuspendReason(e.target.value)}
                      rows={2}
                      placeholder="例如：违反社区内容规范第3条"
                      className="w-full px-3 py-2 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary resize-none"
                    />
                  </div>
                  <div>
                    <label className="block text-sm font-medium text-text mb-2">访客提示信息</label>
                    <textarea
                      value={suspendMessage}
                      onChange={(e) => setSuspendMessage(e.target.value)}
                      rows={2}
                      placeholder="例如：该站点因违规暂时关闭，如有疑问请联系平台客服"
                      className="w-full px-3 py-2 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary resize-none"
                    />
                  </div>
                  {feedback && (
                    <p className={`text-sm flex items-center gap-1.5 ${
                      feedback.includes('失败') ? 'text-red-600' : 'text-green-600'
                    }`}>
                      {feedback.includes('失败') ? <AlertTriangle size={14} /> : <Check size={14} />}
                      {feedback}
                    </p>
                  )}
                </div>
                <div className="px-6 py-4 border-t border-border flex justify-end gap-3">
                  <button onClick={closeModal} className="px-4 py-2 text-sm rounded-lg border border-border text-text-secondary hover:bg-bg-secondary transition-colors">
                    取消
                  </button>
                  <button
                    onClick={handleSuspend}
                    disabled={saving || !suspendReason.trim() || !suspendMessage.trim()}
                    className="inline-flex items-center gap-1.5 px-4 py-2 text-sm font-medium rounded-lg bg-red-600 text-white hover:bg-red-700 disabled:opacity-50 transition-colors"
                  >
                    {saving ? <Loader2 size={14} className="animate-spin" /> : <ShieldAlert size={14} />}
                    确认暂停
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
