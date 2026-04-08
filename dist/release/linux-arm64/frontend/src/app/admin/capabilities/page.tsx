'use client';

import { useEffect, useMemo, useState } from 'react';
import { api, ApiError } from '@/lib/api';
import { useAuth } from '@/lib/auth-context';
import type { ApiResponse, CapabilityCatalog } from '@/types';
import { Loader2, Plus, Pencil, Save, ShieldAlert } from 'lucide-react';

type Effect = 'inherit' | 'allow' | 'deny';
type Mode = 'none' | 'create' | 'edit';

const ROLE_OPTIONS = ['creator', 'editor', 'author', 'member', 'admin', 'super_admin'];

const EMPTY_FORM = {
  code: '',
  name: '',
  layer: 'action' as 'menu' | 'data' | 'action',
  resource: '',
  operation: '',
  scope: 'tenant' as 'self' | 'tenant' | 'global' | 'all',
  quota_key: '',
  description: '',
  status: 'active' as 'active' | 'inactive',
};

export default function CapabilitiesPage() {
  const { user } = useAuth();
  const isSuperAdmin = !!user?.roles?.includes('super_admin');

  const [loading, setLoading] = useState(true);
  const [savingRole, setSavingRole] = useState(false);
  const [savingCap, setSavingCap] = useState(false);
  const [feedback, setFeedback] = useState<string | null>(null);
  const [modalFeedback, setModalFeedback] = useState<string | null>(null);
  const [toast, setToast] = useState<{ type: 'success' | 'error'; message: string } | null>(null);

  const [caps, setCaps] = useState<CapabilityCatalog[]>([]);
  const [layerFilter, setLayerFilter] = useState('');
  const [statusFilter, setStatusFilter] = useState('');
  const [keyword, setKeyword] = useState('');

  const [selectedRole, setSelectedRole] = useState('creator');
  const [roleEffects, setRoleEffects] = useState<Record<string, Effect>>({});

  const [mode, setMode] = useState<Mode>('none');
  const [editingCode, setEditingCode] = useState<string | null>(null);
  const [form, setForm] = useState({ ...EMPTY_FORM });

  useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(null), 2200);
    return () => window.clearTimeout(timer);
  }, [toast]);

  const showToast = (type: 'success' | 'error', message: string) => {
    setToast({ type, message });
  };

  async function loadCapabilities() {
    setLoading(true);
    try {
      const res = (await api.adminGetCapabilities({
        page: 1,
        per_page: 200,
        layer: layerFilter || undefined,
        status: statusFilter || undefined,
      })) as ApiResponse<CapabilityCatalog[]>;
      setCaps(res.data || []);
    } catch (err) {
      console.error('load capabilities failed', err);
      setFeedback('能力字典加载失败');
      showToast('error', '能力字典加载失败');
    } finally {
      setLoading(false);
    }
  }

  async function loadRoleEffects(role: string) {
    try {
      const res = await api.adminGetRoleCapabilities(role);
      const allows = new Set(res.data.allows || []);
      const denies = new Set(res.data.denies || []);
      const next: Record<string, Effect> = {};
      (caps || []).forEach((c) => {
        if (denies.has(c.code)) next[c.code] = 'deny';
        else if (allows.has(c.code)) next[c.code] = 'allow';
        else next[c.code] = 'inherit';
      });
      setRoleEffects(next);
    } catch (err) {
      console.error('load role effects failed', err);
      setFeedback('角色能力加载失败');
      showToast('error', '角色能力加载失败');
    }
  }

  useEffect(() => {
    loadCapabilities();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [layerFilter, statusFilter]);

  useEffect(() => {
    if (caps.length > 0) {
      loadRoleEffects(selectedRole);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [caps, selectedRole]);

  const filteredCaps = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    if (!q) return caps;
    return caps.filter((c) => c.code.toLowerCase().includes(q) || c.name.toLowerCase().includes(q) || c.resource.toLowerCase().includes(q));
  }, [caps, keyword]);

  const openCreate = () => {
    setMode('create');
    setEditingCode(null);
    setForm({ ...EMPTY_FORM });
    setFeedback(null);
    setModalFeedback(null);
  };

  const openEdit = (item: CapabilityCatalog) => {
    setMode('edit');
    setEditingCode(item.code);
    setForm({
      code: item.code,
      name: item.name,
      layer: item.layer,
      resource: item.resource,
      operation: item.operation,
      scope: item.scope || 'tenant',
      quota_key: item.quota_key || '',
      description: item.description || '',
      status: item.status,
    });
    setFeedback(null);
    setModalFeedback(null);
  };

  const closeModal = () => {
    setMode('none');
    setEditingCode(null);
    setModalFeedback(null);
  };

  async function saveCapability() {
    if (!isSuperAdmin) return;
    if (!form.code.trim() || !form.name.trim()) {
      setModalFeedback('编码和名称不能为空');
      showToast('error', '编码和名称不能为空');
      return;
    }
    setSavingCap(true);
    setModalFeedback(null);
    try {
      const payload = {
        code: form.code.trim(),
        name: form.name.trim(),
        layer: form.layer,
        resource: form.resource.trim(),
        operation: form.operation.trim(),
        scope: form.scope,
        quota_key: form.quota_key.trim() || undefined,
        description: form.description.trim() || undefined,
        status: form.status,
      };
      if (mode === 'create') {
        await api.adminCreateCapability(payload);
      } else if (editingCode) {
        await api.adminUpdateCapability(editingCode, payload);
      }
      await loadCapabilities();
      const successText = mode === 'create' ? '能力创建成功' : '能力更新成功';
      setModalFeedback(successText);
      setFeedback(successText);
      showToast('success', successText);
      setTimeout(closeModal, 500);
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : '能力保存失败';
      setModalFeedback(msg);
      showToast('error', msg);
    } finally {
      setSavingCap(false);
    }
  }

  function setRoleEffect(code: string, effect: Effect) {
    setRoleEffects((prev) => ({ ...prev, [code]: effect }));
  }

  async function saveRoleEffects() {
    if (!isSuperAdmin) return;
    setSavingRole(true);
    setFeedback(null);
    try {
      const allows = Object.entries(roleEffects)
        .filter(([, e]) => e === 'allow')
        .map(([code]) => code);
      const denies = Object.entries(roleEffects)
        .filter(([, e]) => e === 'deny')
        .map(([code]) => code);
      await api.adminUpdateRoleCapabilities(selectedRole, { allows, denies });
      setFeedback(`角色 ${selectedRole} 能力已更新`);
      showToast('success', `角色 ${selectedRole} 能力已更新`);
    } catch (err) {
      const msg = err instanceof ApiError ? err.message : '角色能力保存失败';
      setFeedback(msg);
      showToast('error', msg);
    } finally {
      setSavingRole(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold text-text">能力权限配置</h1>
          <p className="text-sm text-text-muted mt-1">管理能力字典、角色基线权限，并用于创作者计划能力联动。</p>
        </div>
        <button
          onClick={openCreate}
          disabled={!isSuperAdmin}
          className="inline-flex items-center gap-1.5 px-4 py-2 text-sm font-medium rounded-lg bg-primary text-white hover:bg-primary/90 disabled:opacity-50"
        >
          <Plus size={16} />
          新建能力
        </button>
      </div>

      {!isSuperAdmin && (
        <div className="rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-700 flex items-center gap-2">
          <ShieldAlert size={16} />
          你当前不是 `super_admin`，可查看配置，但无法执行写入操作。
        </div>
      )}

      <div className="bg-white border border-border rounded-xl p-4">
        <div className="flex flex-wrap items-center gap-3 mb-4">
          <input
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            placeholder="搜索 code / 名称 / resource"
            className="h-9 px-3 rounded-lg border border-border text-sm"
          />
          <select value={layerFilter} onChange={(e) => setLayerFilter(e.target.value)} className="h-9 px-3 rounded-lg border border-border text-sm">
            <option value="">全部层级</option>
            <option value="menu">menu</option>
            <option value="data">data</option>
            <option value="action">action</option>
          </select>
          <select value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)} className="h-9 px-3 rounded-lg border border-border text-sm">
            <option value="">全部状态</option>
            <option value="active">active</option>
            <option value="inactive">inactive</option>
          </select>
        </div>

        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left border-b border-border">
                <th className="py-2 pr-3">Code</th>
                <th className="py-2 pr-3">名称</th>
                <th className="py-2 pr-3">层级</th>
                <th className="py-2 pr-3">资源/操作</th>
                <th className="py-2 pr-3">状态</th>
                <th className="py-2 text-right">操作</th>
              </tr>
            </thead>
            <tbody>
              {loading ? (
                <tr>
                  <td colSpan={6} className="py-6 text-center text-text-muted">
                    <Loader2 size={16} className="animate-spin inline mr-2" />
                    加载中...
                  </td>
                </tr>
              ) : filteredCaps.length === 0 ? (
                <tr>
                  <td colSpan={6} className="py-6 text-center text-text-muted">暂无能力项</td>
                </tr>
              ) : (
                filteredCaps.map((c) => (
                  <tr key={c.code} className="border-b border-border-light">
                    <td className="py-2 pr-3 font-mono text-xs">{c.code}</td>
                    <td className="py-2 pr-3">{c.name}</td>
                    <td className="py-2 pr-3">{c.layer}</td>
                    <td className="py-2 pr-3">{c.resource}.{c.operation}</td>
                    <td className="py-2 pr-3">{c.status}</td>
                    <td className="py-2 text-right">
                      <button
                        onClick={() => openEdit(c)}
                        disabled={!isSuperAdmin}
                        className="inline-flex items-center gap-1 px-2.5 py-1 rounded border border-border text-xs disabled:opacity-50"
                      >
                        <Pencil size={12} />
                        编辑
                      </button>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      <div className="bg-white border border-border rounded-xl p-4">
        <div className="flex items-center justify-between mb-3">
          <h2 className="text-base font-semibold text-text">角色基线能力</h2>
          <div className="flex items-center gap-2">
            <select value={selectedRole} onChange={(e) => setSelectedRole(e.target.value)} className="h-9 px-3 rounded-lg border border-border text-sm">
              {ROLE_OPTIONS.map((r) => (
                <option key={r} value={r}>{r}</option>
              ))}
            </select>
            <button
              onClick={saveRoleEffects}
              disabled={!isSuperAdmin || savingRole}
              className="inline-flex items-center gap-1.5 px-3 py-2 text-sm rounded-lg bg-primary text-white disabled:opacity-50"
            >
              {savingRole ? <Loader2 size={14} className="animate-spin" /> : <Save size={14} />}
              保存角色能力
            </button>
          </div>
        </div>
        <p className="text-xs text-text-muted mb-3">每项选择 `allow / deny / inherit`。`inherit` 表示不显式覆盖。</p>
        <div className="max-h-[420px] overflow-y-auto border border-border rounded-lg">
          <table className="w-full text-sm">
            <thead className="sticky top-0 bg-bg-secondary">
              <tr className="text-left border-b border-border">
                <th className="py-2 px-3">能力</th>
                <th className="py-2 px-3">allow</th>
                <th className="py-2 px-3">deny</th>
                <th className="py-2 px-3">inherit</th>
              </tr>
            </thead>
            <tbody>
              {filteredCaps.map((c) => {
                const v = roleEffects[c.code] || 'inherit';
                return (
                  <tr key={`role-${selectedRole}-${c.code}`} className="border-b border-border-light">
                    <td className="py-2 px-3">
                      <div className="font-mono text-xs">{c.code}</div>
                      <div className="text-xs text-text-muted">{c.name}</div>
                    </td>
                    <td className="py-2 px-3">
                      <input type="radio" checked={v === 'allow'} onChange={() => setRoleEffect(c.code, 'allow')} disabled={!isSuperAdmin} />
                    </td>
                    <td className="py-2 px-3">
                      <input type="radio" checked={v === 'deny'} onChange={() => setRoleEffect(c.code, 'deny')} disabled={!isSuperAdmin} />
                    </td>
                    <td className="py-2 px-3">
                      <input type="radio" checked={v === 'inherit'} onChange={() => setRoleEffect(c.code, 'inherit')} disabled={!isSuperAdmin} />
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </div>

      {feedback && (
        <p className={`text-sm ${feedback.includes('失败') ? 'text-red-600' : 'text-green-600'}`}>{feedback}</p>
      )}

      {mode !== 'none' && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50" onClick={closeModal}>
          <div className="bg-white w-full max-w-2xl rounded-xl border border-border p-5" onClick={(e) => e.stopPropagation()}>
            <h3 className="text-base font-semibold mb-4">{mode === 'create' ? '新建能力' : `编辑能力：${editingCode}`}</h3>
            <div className="grid grid-cols-2 gap-3">
              <input value={form.code} onChange={(e) => setForm({ ...form, code: e.target.value })} placeholder="code" className="h-10 px-3 rounded-lg border border-border text-sm" disabled={mode === 'edit'} />
              <input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder="name" className="h-10 px-3 rounded-lg border border-border text-sm" />
              <select value={form.layer} onChange={(e) => setForm({ ...form, layer: e.target.value as 'menu' | 'data' | 'action' })} className="h-10 px-3 rounded-lg border border-border text-sm">
                <option value="menu">menu</option>
                <option value="data">data</option>
                <option value="action">action</option>
              </select>
              <input value={form.resource} onChange={(e) => setForm({ ...form, resource: e.target.value })} placeholder="resource" className="h-10 px-3 rounded-lg border border-border text-sm" />
              <input value={form.operation} onChange={(e) => setForm({ ...form, operation: e.target.value })} placeholder="operation" className="h-10 px-3 rounded-lg border border-border text-sm" />
              <select value={form.scope} onChange={(e) => setForm({ ...form, scope: e.target.value as 'self' | 'tenant' | 'global' | 'all' })} className="h-10 px-3 rounded-lg border border-border text-sm">
                <option value="self">self</option>
                <option value="tenant">tenant</option>
                <option value="global">global</option>
                <option value="all">all</option>
              </select>
              <input value={form.quota_key} onChange={(e) => setForm({ ...form, quota_key: e.target.value })} placeholder="quota_key (optional)" className="h-10 px-3 rounded-lg border border-border text-sm" />
              <select value={form.status} onChange={(e) => setForm({ ...form, status: e.target.value as 'active' | 'inactive' })} className="h-10 px-3 rounded-lg border border-border text-sm">
                <option value="active">active</option>
                <option value="inactive">inactive</option>
              </select>
              <textarea
                value={form.description}
                onChange={(e) => setForm({ ...form, description: e.target.value })}
                placeholder="description"
                rows={3}
                className="col-span-2 px-3 py-2 rounded-lg border border-border text-sm"
              />
            </div>
            {modalFeedback && (
              <div className={`mt-3 rounded-lg px-3 py-2 text-sm ${
                modalFeedback.includes('失败') || modalFeedback.includes('不能为空')
                  ? 'bg-red-50 text-red-600 border border-red-200'
                  : 'bg-green-50 text-green-700 border border-green-200'
              }`}>
                {modalFeedback}
              </div>
            )}
            <div className="mt-4 flex justify-end gap-2">
              <button onClick={closeModal} className="px-4 py-2 text-sm rounded-lg border border-border">取消</button>
              <button onClick={saveCapability} disabled={!isSuperAdmin || savingCap} className="px-4 py-2 text-sm rounded-lg bg-primary text-white disabled:opacity-50 inline-flex items-center gap-1.5">
                {savingCap ? <Loader2 size={14} className="animate-spin" /> : <Save size={14} />}
                保存
              </button>
            </div>
          </div>
        </div>
      )}
      {toast && (
        <div className={`fixed right-5 bottom-5 z-[60] rounded-lg px-4 py-2 text-sm shadow-lg border ${
          toast.type === 'error'
            ? 'bg-red-50 text-red-600 border-red-200'
            : 'bg-green-50 text-green-700 border-green-200'
        }`}>
          {toast.message}
        </div>
      )}
    </div>
  );
}
