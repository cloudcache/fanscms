'use client';

import { useState, useEffect, useCallback } from 'react';
import { api, ApiError } from '@/lib/api';
import { centsToYuan, yuanToCents } from '@/lib/money';
import type { VisitorPlan, ApiResponse } from '@/types';
import { Plus, Edit2, Trash2, Users, AlertCircle } from 'lucide-react';

const BILLING_LABELS: Record<string, string> = {
  free: '免费',
  monthly: '月付',
  quarterly: '季付',
  yearly: '年付',
  lifetime: '终身',
};

const STATUS_LABELS: Record<string, string> = {
  active: '启用',
  inactive: '停用',
  archived: '归档',
};

const STATUS_COLORS: Record<string, string> = {
  active: 'bg-green-100 text-green-700',
  inactive: 'bg-gray-100 text-gray-600',
  archived: 'bg-red-100 text-red-600',
};

export default function CreatorVisitorPlansPage() {
  const [plans, setPlans] = useState<VisitorPlan[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [gateError, setGateError] = useState('');
  const [showModal, setShowModal] = useState(false);
  const [editingPlan, setEditingPlan] = useState<VisitorPlan | null>(null);
  const [saving, setSaving] = useState(false);

  // Form state
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const [form, setForm] = useState<Record<string, any>>({
    name: '',
    slug: '',
    description: '',
    price: 0,
    currency: 'CNY',
    billing_cycle: 'monthly',
    trial_days: 0,
    access_scope: 'all',
    tier_level: 0,
    sort_order: 0,
    highlight: false,
  });

  const loadPlans = useCallback(async () => {
    try {
      const res = await api.creatorGetVisitorPlans() as ApiResponse<VisitorPlan[]>;
      setPlans(res.data || []);
    } catch (err) {
      setError('加载访客计划失败');
      console.error(err);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadPlans();
  }, [loadPlans]);

  const openCreate = () => {
    setEditingPlan(null);
    setForm({
      name: '', slug: '', description: '', price: 0, currency: 'CNY',
      billing_cycle: 'monthly' as const, trial_days: 0, access_scope: 'all' as const,
      tier_level: 0, sort_order: 0, highlight: false,
    });
    setGateError('');
    setShowModal(true);
  };

  const openEdit = (plan: VisitorPlan) => {
    setEditingPlan(plan);
    setForm({
      name: plan.name,
      slug: plan.slug,
      description: plan.description || '',
      price: centsToYuan(plan.price),
      currency: plan.currency,
      billing_cycle: plan.billing_cycle,
      trial_days: plan.trial_days,
      access_scope: plan.access_scope,
      tier_level: plan.tier_level || 0,
      sort_order: plan.sort_order,
      highlight: plan.highlight,
    });
    setGateError('');
    setShowModal(true);
  };

  const handleSave = async () => {
    setSaving(true);
    setGateError('');
    try {
      if (editingPlan) {
        await api.creatorUpdateVisitorPlan(editingPlan.id, { ...form, price: yuanToCents(form.price) });
      } else {
        await api.creatorCreateVisitorPlan({ ...form, price: yuanToCents(form.price) });
      }
      setShowModal(false);
      loadPlans();
    } catch (err) {
      if (err instanceof ApiError && err.code === 40310) {
        setGateError(err.message);
      } else {
        setGateError(err instanceof Error ? err.message : '保存失败');
      }
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (plan: VisitorPlan) => {
    if (!confirm(`确定删除计划「${plan.name}」吗？此操作不可撤销。`)) return;
    try {
      await api.creatorDeleteVisitorPlan(plan.id);
      loadPlans();
    } catch (err) {
      alert(err instanceof ApiError ? err.message : '删除失败');
    }
  };

  const handleStatusChange = async (plan: VisitorPlan, newStatus: string) => {
    try {
      await api.creatorUpdateVisitorPlanStatus(plan.id, newStatus);
      loadPlans();
    } catch (err) {
      alert(err instanceof Error ? err.message : '更新状态失败');
    }
  };

  if (loading) {
    return (
      <div className="p-6">
        <div className="animate-pulse space-y-4">
          <div className="h-8 w-48 bg-bg-tertiary rounded" />
          <div className="h-64 bg-bg-tertiary rounded-xl" />
        </div>
      </div>
    );
  }

  return (
    <div className="p-6 max-w-5xl">
      {/* Header */}
      <div className="flex items-center justify-between mb-6">
        <div>
          <h1 className="text-2xl font-bold text-text">订阅方案</h1>
          <p className="text-sm text-text-secondary mt-1">
            管理你的读者订阅计划，设置价格和访问权限
          </p>
        </div>
        <button
          onClick={openCreate}
          className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white rounded-lg hover:bg-primary/90 text-sm font-medium"
        >
          <Plus size={16} />
          创建计划
        </button>
      </div>

      {error && (
        <div className="mb-4 p-3 bg-red-50 text-red-600 text-sm rounded-lg">{error}</div>
      )}

      {/* Plans list */}
      {plans.length === 0 ? (
        <div className="text-center py-16 bg-bg-secondary rounded-xl">
          <Users size={40} className="mx-auto text-text-muted mb-3" />
          <h3 className="text-lg font-medium text-text mb-1">还没有访客订阅计划</h3>
          <p className="text-sm text-text-secondary mb-4">
            创建订阅计划后，你的读者可以付费订阅以访问付费内容
          </p>
          <button
            onClick={openCreate}
            className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white rounded-lg hover:bg-primary/90 text-sm"
          >
            <Plus size={16} />
            创建第一个计划
          </button>
        </div>
      ) : (
        <div className="grid gap-4">
          {plans.map((plan) => (
            <div
              key={plan.id}
              className={`bg-bg-secondary rounded-xl p-5 border ${
                plan.highlight ? 'border-primary/30 ring-1 ring-primary/10' : 'border-border-light'
              }`}
            >
              <div className="flex items-start justify-between">
                <div className="flex-1">
                  <div className="flex items-center gap-2 mb-1">
                    <h3 className="text-lg font-semibold text-text">{plan.name}</h3>
                    <span className={`px-2 py-0.5 text-xs rounded-full ${STATUS_COLORS[plan.status] || ''}`}>
                      {STATUS_LABELS[plan.status] || plan.status}
                    </span>
                    {plan.highlight && (
                      <span className="px-2 py-0.5 text-xs rounded-full bg-primary/10 text-primary">推荐</span>
                    )}
                  </div>
                  <p className="text-sm text-text-secondary mb-2">{plan.description || '暂无描述'}</p>
                  <div className="flex items-baseline gap-1">
                    <span className="text-2xl font-bold text-text">
                      {plan.price === 0 ? '免费' : `¥${centsToYuan(plan.price)}`}
                    </span>
                    {plan.price > 0 && (
                      <span className="text-sm text-text-secondary">
                        /{BILLING_LABELS[plan.billing_cycle] || plan.billing_cycle}
                      </span>
                    )}
                  </div>
                  <div className="flex gap-4 mt-2 text-xs text-text-muted">
                    <span>slug: {plan.slug}</span>
                    <span>范围: {plan.access_scope === 'all' ? '全部内容' : '指定标签'}</span>
                    {(plan.tier_level ?? 0) > 0 && <span>等级: Lv.{plan.tier_level}</span>}
                    {plan.trial_days > 0 && <span>试用: {plan.trial_days}天</span>}
                  </div>
                </div>
                <div className="flex items-center gap-2 ml-4">
                  <select
                    value={plan.status}
                    onChange={(e) => handleStatusChange(plan, e.target.value)}
                    className="text-xs border border-border rounded px-2 py-1 bg-bg"
                  >
                    <option value="active">启用</option>
                    <option value="inactive">停用</option>
                    <option value="archived">归档</option>
                  </select>
                  <button
                    onClick={() => openEdit(plan)}
                    className="p-2 text-text-secondary hover:text-primary rounded-lg hover:bg-bg-tertiary"
                    title="编辑"
                  >
                    <Edit2 size={16} />
                  </button>
                  <button
                    onClick={() => handleDelete(plan)}
                    className="p-2 text-text-secondary hover:text-red-500 rounded-lg hover:bg-bg-tertiary"
                    title="删除"
                  >
                    <Trash2 size={16} />
                  </button>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Modal */}
      {showModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50">
          <div className="bg-bg rounded-2xl shadow-xl w-full max-w-lg max-h-[90vh] overflow-y-auto p-6">
            <h2 className="text-xl font-bold text-text mb-4">
              {editingPlan ? '编辑计划' : '创建计划'}
            </h2>

            {gateError && (
              <div className="mb-4 p-3 bg-amber-50 border border-amber-200 rounded-lg flex items-start gap-2">
                <AlertCircle size={16} className="text-amber-500 mt-0.5 shrink-0" />
                <span className="text-sm text-amber-700">{gateError}</span>
              </div>
            )}

            <div className="space-y-4">
              <div>
                <label className="block text-sm font-medium text-text mb-1">计划名称</label>
                <input
                  type="text"
                  value={form.name}
                  onChange={(e) => setForm({ ...form, name: e.target.value })}
                  className="w-full px-3 py-2 border border-border rounded-lg bg-bg text-sm"
                  placeholder="月度会员"
                />
              </div>

              <div>
                <label className="block text-sm font-medium text-text mb-1">Slug</label>
                <input
                  type="text"
                  value={form.slug}
                  onChange={(e) => setForm({ ...form, slug: e.target.value })}
                  className="w-full px-3 py-2 border border-border rounded-lg bg-bg text-sm"
                  placeholder="monthly-member"
                  disabled={!!editingPlan}
                />
              </div>

              <div>
                <label className="block text-sm font-medium text-text mb-1">描述</label>
                <textarea
                  value={form.description}
                  onChange={(e) => setForm({ ...form, description: e.target.value })}
                  rows={2}
                  className="w-full px-3 py-2 border border-border rounded-lg bg-bg text-sm"
                  placeholder="解锁全部付费文章"
                />
              </div>

              <div className="grid grid-cols-3 gap-3">
                <div>
                  <label className="block text-sm font-medium text-text mb-1">价格</label>
                  <input
                    type="number"
                    min="0"
                    step="0.01"
                    value={form.price}
                    onChange={(e) => setForm({ ...form, price: parseFloat(e.target.value) || 0 })}
                    className="w-full px-3 py-2 border border-border rounded-lg bg-bg text-sm"
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-text mb-1">计费周期</label>
                  <select
                    value={form.billing_cycle}
                    onChange={(e) => setForm({ ...form, billing_cycle: e.target.value })}
                    className="w-full px-3 py-2 border border-border rounded-lg bg-bg text-sm"
                  >
                    <option value="free">免费</option>
                    <option value="monthly">月付</option>
                    <option value="quarterly">季付</option>
                    <option value="yearly">年付</option>
                    <option value="lifetime">终身</option>
                  </select>
                </div>
                <div>
                  <label className="block text-sm font-medium text-text mb-1">试用天数</label>
                  <input
                    type="number"
                    min="0"
                    value={form.trial_days}
                    onChange={(e) => setForm({ ...form, trial_days: parseInt(e.target.value) || 0 })}
                    className="w-full px-3 py-2 border border-border rounded-lg bg-bg text-sm"
                  />
                </div>
              </div>

              <div>
                <label className="block text-sm font-medium text-text mb-1">访问范围</label>
                <select
                  value={form.access_scope}
                  onChange={(e) => setForm({ ...form, access_scope: e.target.value })}
                  className="w-full px-3 py-2 border border-border rounded-lg bg-bg text-sm"
                >
                  <option value="all">全部付费内容</option>
                  <option value="tagged">指定标签/分类</option>
                </select>
              </div>

              <div>
                <label className="block text-sm font-medium text-text mb-1">会员等级</label>
                <input
                  type="number"
                  min="0"
                  value={form.tier_level}
                  onChange={(e) => setForm({ ...form, tier_level: parseInt(e.target.value) || 0 })}
                  className="w-full px-3 py-2 border border-border rounded-lg bg-bg text-sm"
                />
                <p className="text-xs text-text-muted mt-1">
                  0 = 通用订阅（无等级）。等级越高，可见低等级内容。用于在编辑器中标记「Lv.N 及以上可见」的付费段落。
                </p>
              </div>

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-sm font-medium text-text mb-1">排序</label>
                  <input
                    type="number"
                    min="0"
                    value={form.sort_order}
                    onChange={(e) => setForm({ ...form, sort_order: parseInt(e.target.value) || 0 })}
                    className="w-full px-3 py-2 border border-border rounded-lg bg-bg text-sm"
                  />
                </div>
                <div className="flex items-end pb-2">
                  <label className="flex items-center gap-2 text-sm text-text cursor-pointer">
                    <input
                      type="checkbox"
                      checked={form.highlight}
                      onChange={(e) => setForm({ ...form, highlight: e.target.checked })}
                      className="rounded border-border"
                    />
                    标记为推荐
                  </label>
                </div>
              </div>
            </div>

            <div className="flex justify-end gap-3 mt-6">
              <button
                onClick={() => setShowModal(false)}
                className="px-4 py-2 text-sm text-text-secondary border border-border rounded-lg hover:bg-bg-secondary"
              >
                取消
              </button>
              <button
                onClick={handleSave}
                disabled={saving || !form.name || !form.slug}
                className="px-4 py-2 text-sm text-white bg-primary rounded-lg hover:bg-primary/90 disabled:opacity-50"
              >
                {saving ? '保存中...' : editingPlan ? '保存' : '创建'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
