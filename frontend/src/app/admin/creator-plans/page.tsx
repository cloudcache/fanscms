'use client';

import { useState, useEffect, useCallback } from 'react';
import { api } from '@/lib/api';
import { centsToYuan, yuanToCents } from '@/lib/money';
import type { CreatorPlan, PlanFeatures, ApiResponse, CapabilityCatalog } from '@/types';
import {
  CreditCard,
  Loader2,
  Plus,
  Pencil,
  X,
  Check,
  AlertTriangle,
  Star,
  Sparkles,
} from 'lucide-react';

type ModalMode = 'none' | 'create' | 'edit';
type CapabilityEffect = 'inherit' | 'allow' | 'deny';

const STATUS_STYLES: Record<string, string> = {
  active: 'bg-green-100 text-green-700',
  inactive: 'bg-gray-100 text-gray-600',
  archived: 'bg-red-100 text-red-700',
};

const STATUS_LABELS: Record<string, string> = {
  active: '启用',
  inactive: '停用',
  archived: '归档',
};

const BILLING_LABELS: Record<string, string> = {
  free: '免费',
  monthly: '月付',
  quarterly: '季付',
  yearly: '年付',
  lifetime: '终身',
};

const DEFAULT_FEATURES: PlanFeatures = {
  storage_mb: 0,
  custom_domains: 0,
  visitor_plans: 0,
  custom_pages: 0,
  collaborators: 0,
  max_import_size_mb: 0,
  max_media_size_mb: 0,
  custom_payment: false,
  custom_ads: false,
  custom_branding: false,
  paid_themes: false,
  api_access: false,
  priority_build: false,
  multi_language: false,
};

function parseFeatures(features: string | PlanFeatures): PlanFeatures {
  if (typeof features === 'string') {
    try {
      return { ...DEFAULT_FEATURES, ...JSON.parse(features) };
    } catch {
      return { ...DEFAULT_FEATURES };
    }
  }
  return { ...DEFAULT_FEATURES, ...features };
}

function formatQuota(val: number): string {
  if (val === -1) return '∞';
  return String(val);
}

function featuresSummary(features: string | PlanFeatures): string {
  const f = parseFeatures(features);
  const parts: string[] = [];
  parts.push(`${formatQuota(f.storage_mb)}MB`);
  parts.push(`${formatQuota(f.custom_domains)}域名`);
  parts.push(`${formatQuota(f.visitor_plans)}方案`);
  const boolCount = [f.custom_payment, f.custom_ads, f.custom_branding, f.paid_themes, f.api_access, f.priority_build].filter(Boolean).length;
  if (boolCount > 0) parts.push(`${boolCount}项高级`);
  return parts.join(' / ');
}

const CAPABILITY_LAYER_LABELS: Record<string, string> = {
  menu: '后台菜单',
  action: '后台操作',
  data: '数据范围',
};

const CAPABILITY_EFFECT_LABELS: Record<CapabilityEffect, string> = {
  inherit: '跟随套餐',
  allow: '强制开启',
  deny: '强制关闭',
};

interface FormData {
  name: string;
  slug: string;
  description: string;
  price: number;
  currency: string;
  billing_cycle: 'free' | 'monthly' | 'quarterly' | 'yearly' | 'lifetime';
  trial_days: number;
  features: PlanFeatures;
  sort_order: number;
  is_default: boolean;
  highlight: boolean;
}

const EMPTY_FORM: FormData = {
  name: '',
  slug: '',
  description: '',
  price: 0,
  currency: 'CNY',
  billing_cycle: 'monthly',
  trial_days: 0,
  features: { ...DEFAULT_FEATURES },
  sort_order: 0,
  is_default: false,
  highlight: false,
};

export default function CreatorPlansPage() {
  const [plans, setPlans] = useState<CreatorPlan[]>([]);
  const [capabilities, setCapabilities] = useState<CapabilityCatalog[]>([]);
  const [loading, setLoading] = useState(true);
  const [statusFilter, setStatusFilter] = useState('');

  // Modal state
  const [modalMode, setModalMode] = useState<ModalMode>('none');
  const [editingPlan, setEditingPlan] = useState<CreatorPlan | null>(null);
  const [form, setForm] = useState<FormData>({ ...EMPTY_FORM });
  const [saving, setSaving] = useState(false);
  const [feedback, setFeedback] = useState<string | null>(null);
  const [capabilitiesLoading, setCapabilitiesLoading] = useState(false);
  const [capabilityEffects, setCapabilityEffects] = useState<Record<string, CapabilityEffect>>({});

  const fetchPlans = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.adminGetCreatorPlans(statusFilter || undefined) as ApiResponse<CreatorPlan[]>;
      setPlans(res.data || []);
    } catch (err) {
      console.error('Failed to load creator plans:', err);
    } finally {
      setLoading(false);
    }
  }, [statusFilter]);

  const loadCapabilityEditor = useCallback(async (planID?: number) => {
    setCapabilitiesLoading(true);
    try {
      const [capRes, mapRes] = await Promise.all([
        api.adminGetCapabilities({ page: 1, per_page: 200, status: 'active' }) as Promise<ApiResponse<CapabilityCatalog[]>>,
        planID
          ? api.adminGetCreatorPlanCapabilities(planID)
          : Promise.resolve({
              code: 0,
              message: 'ok',
              data: { allows: [] as string[], denies: [] as string[] },
            } as ApiResponse<{ allows: string[]; denies: string[] }>),
      ]);

      const allCaps = (capRes.data || []).slice().sort((a, b) => {
        if (a.layer !== b.layer) return a.layer.localeCompare(b.layer);
        return a.name.localeCompare(b.name);
      });
      setCapabilities(allCaps);

      const allows = new Set(mapRes.data.allows || []);
      const denies = new Set(mapRes.data.denies || []);
      const nextEffects: Record<string, CapabilityEffect> = {};
      allCaps.forEach((cap) => {
        if (denies.has(cap.code)) nextEffects[cap.code] = 'deny';
        else if (allows.has(cap.code)) nextEffects[cap.code] = 'allow';
        else nextEffects[cap.code] = 'inherit';
      });
      setCapabilityEffects(nextEffects);
    } catch (err) {
      console.error('Failed to load creator plan capabilities:', err);
      setFeedback('计划能力加载失败，请稍后重试');
    } finally {
      setCapabilitiesLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchPlans();
  }, [fetchPlans]);

  const openCreate = async () => {
    setEditingPlan(null);
    setForm({ ...EMPTY_FORM });
    setModalMode('create');
    setFeedback(null);
    await loadCapabilityEditor();
  };

  const openEdit = async (plan: CreatorPlan) => {
    setEditingPlan(plan);
    setForm({
      name: plan.name,
      slug: plan.slug,
      description: plan.description || '',
      price: centsToYuan(plan.price),
      currency: plan.currency,
      billing_cycle: plan.billing_cycle,
      trial_days: plan.trial_days,
      features: parseFeatures(plan.features),
      sort_order: plan.sort_order,
      is_default: plan.is_default,
      highlight: plan.highlight,
    });
    setModalMode('edit');
    setFeedback(null);
    await loadCapabilityEditor(plan.id);
  };

  const closeModal = () => {
    setModalMode('none');
    setEditingPlan(null);
    setFeedback(null);
    setCapabilityEffects({});
  };

  const handleSave = async () => {
    if (!form.name.trim() || !form.slug.trim()) {
      setFeedback('名称和标识不能为空');
      return;
    }
    setSaving(true);
    try {
      const payload = {
        name: form.name,
        slug: form.slug,
        description: form.description,
        price: yuanToCents(form.price),
        currency: form.currency,
        billing_cycle: form.billing_cycle,
        trial_days: Number(form.trial_days),
        features: form.features, // send as object, not string
        sort_order: Number(form.sort_order),
        is_default: form.is_default,
        highlight: form.highlight,
      };

      let savedPlanID = editingPlan?.id ?? 0;

      if (modalMode === 'create') {
        const res = await api.adminCreateCreatorPlan(payload);
        savedPlanID = res.data.id;
        setFeedback('计划已创建');
      } else if (editingPlan) {
        await api.adminUpdateCreatorPlan(editingPlan.id, payload);
        savedPlanID = editingPlan.id;
        setFeedback('计划已更新');
      }

      if (savedPlanID > 0) {
        const allows = Object.entries(capabilityEffects)
          .filter(([, effect]) => effect === 'allow')
          .map(([code]) => code);
        const denies = Object.entries(capabilityEffects)
          .filter(([, effect]) => effect === 'deny')
          .map(([code]) => code);
        await api.adminUpdateCreatorPlanCapabilities(savedPlanID, allows, denies);
      }

      await fetchPlans();
      setTimeout(closeModal, 800);
    } catch {
      setFeedback('保存失败，请重试');
    } finally {
      setSaving(false);
    }
  };

  const handleStatusChange = async (plan: CreatorPlan, newStatus: string) => {
    try {
      await api.adminUpdateCreatorPlanStatus(plan.id, newStatus);
      await fetchPlans();
    } catch {
      alert('状态更新失败');
    }
  };

  const updateFeature = (key: keyof PlanFeatures, value: number | boolean) => {
    setForm((prev) => ({
      ...prev,
      features: { ...prev.features, [key]: value },
    }));
  };

  const updateCapabilityEffect = (code: string, effect: CapabilityEffect) => {
    setCapabilityEffects((prev) => ({ ...prev, [code]: effect }));
  };

  const capabilityGroups = capabilities.reduce<Record<string, CapabilityCatalog[]>>((acc, cap) => {
    const layer = cap.layer || 'action';
    if (!acc[layer]) acc[layer] = [];
    acc[layer].push(cap);
    return acc;
  }, {});

  return (
    <div className="max-w-full">
      <div className="flex items-center justify-between mb-8">
        <div>
          <h1 className="text-2xl font-bold text-text">创作者计划</h1>
          <p className="text-sm text-text-muted mt-1">统一管理创作者套餐、配额、功能开关和高级权限覆盖</p>
        </div>
        <button
          onClick={() => void openCreate()}
          className="inline-flex items-center gap-1.5 px-4 py-2 text-sm font-medium rounded-lg bg-primary text-white hover:bg-primary/90 transition-colors"
        >
          <Plus size={16} />
          创建计划
        </button>
      </div>

      {/* Filters */}
      <div className="flex items-center gap-3 mb-6">
        <span className="text-sm text-text-secondary">状态筛选：</span>
        {['', 'active', 'inactive', 'archived'].map((s) => (
          <button
            key={s || 'all'}
            onClick={() => setStatusFilter(s)}
            className={`px-3 py-1.5 text-sm rounded-lg border transition-colors ${
              statusFilter === s
                ? 'border-primary bg-primary/10 text-primary font-medium'
                : 'border-border text-text-secondary hover:bg-bg-secondary'
            }`}
          >
            {s === '' ? '全部' : STATUS_LABELS[s] || s}
          </button>
        ))}
      </div>

      {/* Table */}
      <div className="bg-white rounded-xl border border-border overflow-x-auto shadow-sm">
        <table className="w-full">
          <thead>
            <tr className="border-b border-border bg-bg-secondary">
              <th className="px-4 py-3 text-left text-xs font-semibold text-text-secondary whitespace-nowrap">计划名称</th>
              <th className="px-4 py-3 text-left text-xs font-semibold text-text-secondary whitespace-nowrap">价格</th>
              <th className="px-4 py-3 text-left text-xs font-semibold text-text-secondary whitespace-nowrap">周期</th>
              <th className="px-4 py-3 text-left text-xs font-semibold text-text-secondary whitespace-nowrap">状态</th>
              <th className="px-4 py-3 text-left text-xs font-semibold text-text-secondary whitespace-nowrap">标记</th>
              <th className="px-4 py-3 text-left text-xs font-semibold text-text-secondary whitespace-nowrap">功能概要</th>
              <th className="px-4 py-3 text-right text-xs font-semibold text-text-secondary whitespace-nowrap w-40">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border-light">
            {loading ? (
              [...Array(4)].map((_, i) => (
                <tr key={i} className="animate-pulse">
                  <td className="px-4 py-4"><div className="h-4 w-28 bg-bg-tertiary rounded" /></td>
                  <td className="px-4 py-4"><div className="h-4 w-16 bg-bg-tertiary rounded" /></td>
                  <td className="px-4 py-4"><div className="h-4 w-12 bg-bg-tertiary rounded" /></td>
                  <td className="px-4 py-4"><div className="h-5 w-14 bg-bg-tertiary rounded-full" /></td>
                  <td className="px-4 py-4"><div className="h-4 w-16 bg-bg-tertiary rounded" /></td>
                  <td className="px-4 py-4"><div className="h-4 w-32 bg-bg-tertiary rounded" /></td>
                  <td className="px-4 py-4"><div className="h-4 w-20 bg-bg-tertiary rounded ml-auto" /></td>
                </tr>
              ))
            ) : plans.length === 0 ? (
              <tr>
                <td colSpan={7} className="py-16 text-center">
                  <CreditCard size={36} className="mx-auto text-text-muted mb-3" />
                  <p className="text-text-muted text-sm">暂无计划</p>
                </td>
              </tr>
            ) : (
              plans.map((plan) => (
                <tr key={plan.id} className="hover:bg-bg-secondary/30 transition-colors">
                  <td className="px-4 py-3">
                    <div>
                      <div className="text-sm font-medium text-text">{plan.name}</div>
                      <div className="text-xs text-text-muted mt-0.5">{plan.slug}</div>
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <span className="text-sm text-text">
                      {plan.price === 0 ? '免费' : `${centsToYuan(plan.price)} ${plan.currency}`}
                    </span>
                  </td>
                  <td className="px-4 py-3">
                    <span className="text-sm text-text-secondary">
                      {BILLING_LABELS[plan.billing_cycle] || plan.billing_cycle}
                    </span>
                  </td>
                  <td className="px-4 py-3">
                    <select
                      value={plan.status}
                      onChange={(e) => handleStatusChange(plan, e.target.value)}
                      className={`px-2 py-0.5 rounded-full text-xs font-medium border-0 cursor-pointer ${
                        STATUS_STYLES[plan.status] || 'bg-gray-100 text-gray-600'
                      }`}
                    >
                      <option value="active">启用</option>
                      <option value="inactive">停用</option>
                      <option value="archived">归档</option>
                    </select>
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex items-center gap-2">
                      {plan.is_default && (
                        <span className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded text-xs bg-blue-100 text-blue-700">
                          <Star size={10} />默认
                        </span>
                      )}
                      {plan.highlight && (
                        <span className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded text-xs bg-amber-100 text-amber-700">
                          <Sparkles size={10} />推荐
                        </span>
                      )}
                    </div>
                  </td>
                  <td className="px-4 py-3">
                    <span className="text-xs text-text-muted">{featuresSummary(plan.features)}</span>
                  </td>
                  <td className="px-4 py-3 text-right">
                    <div className="inline-flex items-center gap-2">
                      <button
                        onClick={() => void openEdit(plan)}
                        className="inline-flex items-center gap-1 px-2.5 py-1.5 text-xs font-medium rounded-lg border border-border text-text-secondary hover:bg-bg-secondary transition-colors"
                      >
                        <Pencil size={14} />
                        编辑计划
                      </button>
                    </div>
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      {/* Create / Edit Modal */}
      {modalMode !== 'none' && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50" onClick={closeModal}>
          <div
            className="bg-white rounded-xl border border-border shadow-xl w-full max-w-2xl mx-4 max-h-[90vh] overflow-y-auto"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="px-6 py-4 border-b border-border flex items-center justify-between sticky top-0 bg-white rounded-t-xl z-10">
              <h3 className="text-base font-semibold text-text">
                {modalMode === 'create' ? '创建计划' : `编辑计划 - ${editingPlan?.name}`}
              </h3>
              <button onClick={closeModal} className="text-text-muted hover:text-text"><X size={18} /></button>
            </div>

            <div className="px-6 py-5 space-y-5">
              {/* Basic Info */}
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label className="block text-sm font-medium text-text mb-1.5">名称</label>
                  <input
                    type="text"
                    value={form.name}
                    onChange={(e) => setForm({ ...form, name: e.target.value })}
                    placeholder="例如：专业版"
                    className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-text mb-1.5">标识 (Slug)</label>
                  <input
                    type="text"
                    value={form.slug}
                    onChange={(e) => setForm({ ...form, slug: e.target.value })}
                    placeholder="例如：pro"
                    className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
                  />
                </div>
              </div>

              <div>
                <label className="block text-sm font-medium text-text mb-1.5">描述</label>
                <textarea
                  value={form.description}
                  onChange={(e) => setForm({ ...form, description: e.target.value })}
                  rows={2}
                  placeholder="计划描述"
                  className="w-full px-3 py-2 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary resize-none"
                />
              </div>

              {/* Pricing */}
              <div className="grid grid-cols-3 gap-4">
                <div>
                  <label className="block text-sm font-medium text-text mb-1.5">价格</label>
                  <input
                    type="number"
                    min={0}
                    step={0.01}
                    value={form.price}
                    onChange={(e) => setForm({ ...form, price: parseFloat(e.target.value) || 0 })}
                    className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-text mb-1.5">货币</label>
                  <input
                    type="text"
                    value={form.currency}
                    onChange={(e) => setForm({ ...form, currency: e.target.value })}
                    className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-text mb-1.5">计费周期</label>
                  <select
                    value={form.billing_cycle}
                    onChange={(e) => setForm({ ...form, billing_cycle: e.target.value as FormData['billing_cycle'] })}
                    className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
                  >
                    <option value="free">免费</option>
                    <option value="monthly">月付</option>
                    <option value="quarterly">季付</option>
                    <option value="yearly">年付</option>
                    <option value="lifetime">终身</option>
                  </select>
                </div>
              </div>

              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label className="block text-sm font-medium text-text mb-1.5">试用天数</label>
                  <input
                    type="number"
                    min={0}
                    value={form.trial_days}
                    onChange={(e) => setForm({ ...form, trial_days: parseInt(e.target.value) || 0 })}
                    className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-text mb-1.5">排序</label>
                  <input
                    type="number"
                    min={0}
                    value={form.sort_order}
                    onChange={(e) => setForm({ ...form, sort_order: parseInt(e.target.value) || 0 })}
                    className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
                  />
                </div>
              </div>

              {/* Features - numeric (creator management limits) */}
              <div>
                <label className="block text-sm font-semibold text-text mb-1">创作者管理配额</label>
                <p className="text-xs text-text-muted mb-3">限制创作者可创建/使用的资源数量，不影响访客浏览和访问。0 = 不可用，-1 = 不限。</p>
                <div className="grid grid-cols-3 gap-3">
                  {([
                    ['storage_mb', '存储空间 (MB)', '创作者可上传的文件存储总量'],
                    ['custom_domains', '自定义域名', '创作者可绑定的自有域名数'],
                    ['visitor_plans', '变现方案数', '创作者可创建的收费订阅方案数'],
                    ['custom_pages', '自定义页面', '创作者可创建的独立页面数'],
                    ['collaborators', '协作者', '创作者可邀请的协作者人数'],
                    ['max_import_size_mb', '导入文件上限 (MB)', '0=继承全局配置，-1=不限，N=覆盖上限(MB)'],
                    ['max_media_size_mb', '媒体上传上限 (MB)', '媒体库/编辑器图片单文件上限；0=继承全局配置，-1=不限'],
                  ] as [keyof PlanFeatures, string, string][]).map(([key, label, hint]) => (
                    <div key={key}>
                      <label className="block text-xs text-text-secondary mb-1" title={hint}>{label}</label>
                      <input
                        type="number"
                        min={-1}
                        value={form.features[key] as number}
                        onChange={(e) => updateFeature(key, parseInt(e.target.value) || 0)}
                        className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary"
                      />
                      <span className="block text-[10px] text-text-muted mt-0.5">{hint}</span>
                    </div>
                  ))}
                </div>
              </div>

              {/* Features - boolean (creator capability flags) */}
              <div>
                <label className="block text-sm font-semibold text-text mb-1">创作者高级功能</label>
                <p className="text-xs text-text-muted mb-3">控制创作者后台可使用的功能开关。访客访问站点内容、在线浏览等行为不受这些限制。</p>
                <div className="grid grid-cols-2 gap-2">
                  {([
                    ['custom_payment', '自定义支付渠道', '创作者绑定自有 Stripe/PayPal/x402'],
                    ['custom_ads', '自定义广告', '创作者在站点放置自有广告'],
                    ['custom_branding', '自定义品牌', '创作者移除平台标识、自定义 CSS'],
                    ['paid_themes', '付费主题', '创作者使用市场付费主题'],
                    ['api_access', 'API 访问', '创作者通过 API 管理内容'],
                    ['priority_build', '优先构建', '创作者站点构建任务优先队列'],
                    ['multi_language', '多语言站点', '创作者开启站点多语言支持'],
                  ] as [keyof PlanFeatures, string, string][]).map(([key, label, hint]) => (
                    <label key={key} className="flex items-center gap-2 px-3 py-2 rounded-lg border border-border hover:bg-bg-secondary cursor-pointer transition-colors" title={hint}>
                      <input
                        type="checkbox"
                        checked={form.features[key] as boolean}
                        onChange={(e) => updateFeature(key, e.target.checked)}
                        className="rounded border-border text-primary focus:ring-primary/30"
                      />
                      <div>
                        <span className="text-sm text-text">{label}</span>
                        <span className="block text-[10px] text-text-muted">{hint}</span>
                      </div>
                    </label>
                  ))}
                </div>
              </div>

              <div>
                <label className="block text-sm font-semibold text-text mb-1">高级权限覆盖</label>
                <p className="text-xs text-text-muted mb-3">
                  默认情况下，创作者菜单、操作和数据权限跟随上面的套餐配额与功能开关。只有当某个计划需要“单独例外”时，才在这里强制开启或关闭。
                </p>

                <div className="rounded-xl border border-border overflow-hidden">
                  {capabilitiesLoading ? (
                    <div className="px-4 py-8 text-sm text-text-muted flex items-center justify-center gap-2">
                      <Loader2 size={16} className="animate-spin" />
                      正在加载权限覆盖项...
                    </div>
                  ) : capabilities.length === 0 ? (
                    <div className="px-4 py-8 text-sm text-text-muted text-center">当前没有可配置的权限覆盖项</div>
                  ) : (
                    Object.entries(capabilityGroups).map(([layer, items]) => (
                      <div key={layer} className="border-t border-border first:border-t-0">
                        <div className="px-4 py-3 bg-bg-secondary/70 text-sm font-medium text-text">
                          {CAPABILITY_LAYER_LABELS[layer] || layer}
                        </div>
                        <div className="divide-y divide-border-light">
                          {items.map((cap) => {
                            const effect = capabilityEffects[cap.code] || 'inherit';
                            return (
                              <div key={cap.code} className="px-4 py-3 flex items-start justify-between gap-4">
                                <div className="min-w-0">
                                  <div className="text-sm font-medium text-text">{cap.name}</div>
                                  <div className="text-xs text-text-muted mt-0.5">
                                    <span className="font-mono">{cap.code}</span>
                                    {cap.quota_key ? ` · 默认跟随 ${cap.quota_key}` : ''}
                                  </div>
                                  {cap.description && (
                                    <div className="text-xs text-text-muted mt-1">{cap.description}</div>
                                  )}
                                </div>
                                <div className="shrink-0 inline-flex rounded-lg border border-border overflow-hidden">
                                  {(['inherit', 'allow', 'deny'] as CapabilityEffect[]).map((option) => (
                                    <button
                                      key={option}
                                      type="button"
                                      onClick={() => updateCapabilityEffect(cap.code, option)}
                                      className={`px-3 py-2 text-xs font-medium border-l border-border first:border-l-0 transition-colors ${
                                        effect === option
                                          ? option === 'allow'
                                            ? 'bg-green-50 text-green-700'
                                            : option === 'deny'
                                              ? 'bg-red-50 text-red-700'
                                              : 'bg-blue-50 text-blue-700'
                                          : 'bg-white text-text-secondary hover:bg-bg-secondary'
                                      }`}
                                    >
                                      {CAPABILITY_EFFECT_LABELS[option]}
                                    </button>
                                  ))}
                                </div>
                              </div>
                            );
                          })}
                        </div>
                      </div>
                    ))
                  )}
                </div>
              </div>

              {/* Clarification note */}
              <div className="p-3 bg-blue-50 rounded-lg text-xs text-blue-700">
                <strong>注意：</strong>以上限制仅针对创作者的管理操作。访客浏览站点内容、在线用户数、并发访问等均不受套餐限制。
              </div>

              {/* Flags */}
              <div className="flex items-center gap-6">
                <label className="flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={form.is_default}
                    onChange={(e) => setForm({ ...form, is_default: e.target.checked })}
                    className="rounded border-border text-primary focus:ring-primary/30"
                  />
                  <span className="text-sm text-text">默认计划</span>
                </label>
                <label className="flex items-center gap-2 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={form.highlight}
                    onChange={(e) => setForm({ ...form, highlight: e.target.checked })}
                    className="rounded border-border text-primary focus:ring-primary/30"
                  />
                  <span className="text-sm text-text">推荐高亮</span>
                </label>
              </div>

              {feedback && (
                <p className={`text-sm flex items-center gap-1.5 ${
                  feedback.includes('失败') || feedback.includes('不能') ? 'text-red-600' : 'text-green-600'
                }`}>
                  {feedback.includes('失败') || feedback.includes('不能') ? <AlertTriangle size={14} /> : <Check size={14} />}
                  {feedback}
                </p>
              )}
            </div>

            <div className="px-6 py-4 border-t border-border flex justify-end gap-3 sticky bottom-0 bg-white rounded-b-xl">
              <button onClick={closeModal} className="px-4 py-2 text-sm rounded-lg border border-border text-text-secondary hover:bg-bg-secondary transition-colors">
                取消
              </button>
              <button
                onClick={handleSave}
                disabled={saving}
                className="inline-flex items-center gap-1.5 px-4 py-2 text-sm font-medium rounded-lg bg-primary text-white hover:bg-primary/90 disabled:opacity-50 transition-colors"
              >
                {saving ? <Loader2 size={14} className="animate-spin" /> : <Check size={14} />}
                {modalMode === 'create' ? '创建' : '保存'}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
