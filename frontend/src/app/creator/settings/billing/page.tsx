'use client';

import { useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { CreatorPlan, CreatorPlanInfo, PlanFeatures, ApiResponse } from '@/types';
import { Loader2, Check, X, Crown, AlertCircle } from 'lucide-react';

// ── helpers ──────────────────────────────────────────────────────────

function parseFeatures(plan: CreatorPlan): PlanFeatures {
  if (typeof plan.features === 'string') {
    return JSON.parse(plan.features) as PlanFeatures;
  }
  return plan.features as PlanFeatures;
}

function formatPrice(price: number, currency: string, cycle: string): string {
  const sym = currency === 'CNY' ? '¥' : currency;
  if (price === 0) return '免费';
  const cycleMap: Record<string, string> = {
    monthly: '/月',
    quarterly: '/季',
    yearly: '/年',
    lifetime: ' 终身',
    free: '',
  };
  return `${sym}${price}${cycleMap[cycle] ?? ''}`;
}

function formatQuota(value: number, unit?: string): string {
  if (value === -1) return '不限';
  if (value === 0) return '不支持';
  return unit ? `${value}${unit}` : String(value);
}

const NUMERIC_FEATURES: { key: keyof PlanFeatures; label: string; unit?: string }[] = [
  { key: 'storage_mb', label: '存储空间', unit: 'MB' },
  { key: 'custom_domains', label: '自定义域名', unit: '个' },
  { key: 'visitor_plans', label: '访客订阅方案', unit: '个' },
  { key: 'custom_pages', label: '自定义页面', unit: '个' },
  { key: 'collaborators', label: '协作者', unit: '人' },
];

const BOOLEAN_FEATURES: { key: keyof PlanFeatures; label: string }[] = [
  { key: 'custom_payment', label: '自定义支付' },
  { key: 'custom_ads', label: '自定义广告' },
  { key: 'custom_branding', label: '自定义品牌' },
  { key: 'paid_themes', label: '付费主题' },
  { key: 'api_access', label: 'API 访问' },
  { key: 'priority_build', label: '优先构建' },
];

// usage key → feature key mapping
const USAGE_KEYS: { usageKey: string; featureKey: keyof PlanFeatures; label: string; unit: string }[] = [
  { usageKey: 'storage_mb', featureKey: 'storage_mb', label: '存储空间', unit: 'MB' },
  { usageKey: 'custom_domains', featureKey: 'custom_domains', label: '自定义域名', unit: '个' },
  { usageKey: 'visitor_plans', featureKey: 'visitor_plans', label: '访客订阅方案', unit: '个' },
  { usageKey: 'custom_pages', featureKey: 'custom_pages', label: '自定义页面', unit: '个' },
];

// ── progress bar component ──────────────────────────────────────────

function UsageBar({ used, total, label, unit }: { used: number; total: number; label: string; unit: string }) {
  const unlimited = total === -1;
  const pct = unlimited ? 0 : total === 0 ? 100 : Math.min((used / total) * 100, 100);
  const color = pct >= 90 ? 'bg-red-500' : pct >= 70 ? 'bg-amber-500' : 'bg-primary';

  return (
    <div>
      <div className="flex items-center justify-between text-sm mb-1">
        <span className="text-text-secondary">{label}</span>
        <span className="text-text-muted">
          已使用 {used}{unit} / {unlimited ? '不限' : `${total}${unit}`}
        </span>
      </div>
      <div className="h-2 bg-bg-secondary rounded-full overflow-hidden">
        {unlimited ? (
          <div className="h-full w-full bg-primary/20 rounded-full" />
        ) : (
          <div className={`h-full rounded-full transition-all ${color}`} style={{ width: `${pct}%` }} />
        )}
      </div>
    </div>
  );
}

// ── main page ───────────────────────────────────────────────────────

export default function BillingSettingsPage() {
  const [planInfo, setPlanInfo] = useState<CreatorPlanInfo | null>(null);
  const [allPlans, setAllPlans] = useState<CreatorPlan[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  useEffect(() => {
    loadData();
  }, []);

  async function loadData() {
    try {
      const [planRes, plansRes] = await Promise.all([
        api.creatorGetPlan() as Promise<ApiResponse<CreatorPlanInfo>>,
        api.getCreatorPlans() as Promise<ApiResponse<CreatorPlan[]>>,
      ]);
      setPlanInfo(planRes.data);
      setAllPlans(
        (plansRes.data || [])
          .filter((p) => p.status === 'active')
          .sort((a, b) => a.sort_order - b.sort_order),
      );
    } catch {
      setError('加载套餐信息失败');
    } finally {
      setLoading(false);
    }
  }

  if (loading) {
    return (
      <div className="flex items-center justify-center h-64">
        <Loader2 className="w-6 h-6 animate-spin text-text-muted" />
      </div>
    );
  }

  if (error || !planInfo) {
    return (
      <div className="max-w-4xl">
        <div className="flex items-center gap-2 p-4 bg-red-50 text-red-600 rounded-lg text-sm">
          <AlertCircle className="w-4 h-4 shrink-0" />
          {error || '加载失败'}
        </div>
      </div>
    );
  }

  const currentFeatures = planInfo.features;
  const currentPlanSlug = planInfo.plan.slug;

  return (
    <div className="max-w-5xl">
      <h1 className="text-2xl font-bold text-text mb-2">套餐管理</h1>
      <p className="text-sm text-text-muted mb-6">管理你的套餐、查看用量和升级</p>

      {/* ── Current plan card ── */}
      <div className="bg-white rounded-xl border border-border p-6 mb-8">
        <div className="flex items-start justify-between mb-5">
          <div>
            <div className="flex items-center gap-2 mb-1">
              <Crown className="w-5 h-5 text-primary" />
              <h2 className="text-lg font-bold text-text">{planInfo.plan.name}</h2>
              <span className="px-2 py-0.5 text-xs font-medium rounded-full bg-primary/10 text-primary">
                当前套餐
              </span>
            </div>
            {planInfo.plan.description && (
              <p className="text-sm text-text-muted">{planInfo.plan.description}</p>
            )}
          </div>
          <div className="text-right">
            <div className="text-xl font-bold text-text">
              {formatPrice(planInfo.plan.price, planInfo.plan.currency, planInfo.plan.billing_cycle)}
            </div>
          </div>
        </div>

        {/* subscription status */}
        {planInfo.subscription && (
          <div className="mb-5 p-3 bg-bg-secondary rounded-lg text-sm space-y-1">
            <div className="flex items-center gap-2">
              <span className="text-text-secondary">订阅状态:</span>
              <span
                className={`font-medium ${
                  planInfo.subscription.status === 'active' ? 'text-green-600' : 'text-amber-600'
                }`}
              >
                {planInfo.subscription.status === 'active' ? '生效中' : planInfo.subscription.status}
              </span>
            </div>
            <div className="flex items-center gap-2">
              <span className="text-text-secondary">开始时间:</span>
              <span className="text-text">{new Date(planInfo.subscription.started_at).toLocaleDateString('zh-CN')}</span>
            </div>
            {planInfo.subscription.expires_at && (
              <div className="flex items-center gap-2">
                <span className="text-text-secondary">到期时间:</span>
                <span className="text-text">{new Date(planInfo.subscription.expires_at).toLocaleDateString('zh-CN')}</span>
              </div>
            )}
            {planInfo.subscription.canceled_at && (
              <div className="flex items-center gap-2">
                <span className="text-text-secondary">取消时间:</span>
                <span className="text-red-600">{new Date(planInfo.subscription.canceled_at).toLocaleDateString('zh-CN')}</span>
              </div>
            )}
          </div>
        )}

        {/* usage bars */}
        <div className="space-y-3">
          <h3 className="text-sm font-medium text-text">用量概览</h3>
          {USAGE_KEYS.map(({ usageKey, featureKey, label, unit }) => {
            const used = planInfo.usage?.[usageKey] ?? 0;
            const total = (currentFeatures?.[featureKey] as number) ?? 0;
            return <UsageBar key={usageKey} used={used} total={total} label={label} unit={unit} />;
          })}
        </div>
      </div>

      {/* ── All plans grid ── */}
      <h2 className="text-lg font-bold text-text mb-4">全部套餐</h2>
      <div
        className="grid gap-5 mb-8"
        style={{ gridTemplateColumns: `repeat(${Math.min(allPlans.length, 4)}, minmax(0, 1fr))` }}
      >
        {allPlans.map((plan) => {
          const isCurrent = plan.slug === currentPlanSlug;
          const features = parseFeatures(plan);

          return (
            <div
              key={plan.id}
              className={`relative rounded-xl border p-6 flex flex-col transition-all ${
                isCurrent
                  ? 'border-primary ring-2 ring-primary/20'
                  : 'border-border hover:border-text-muted'
              }`}
            >
              {plan.highlight && (
                <div className="absolute -top-3 left-1/2 -translate-x-1/2 px-3 py-0.5 bg-primary text-white text-xs font-medium rounded-full">
                  推荐
                </div>
              )}

              <h3 className="text-lg font-bold text-text">{plan.name}</h3>
              {plan.description && (
                <p className="text-xs text-text-muted mt-1">{plan.description}</p>
              )}

              <div className="mt-3 mb-4">
                <span className="text-2xl font-bold text-text">
                  {formatPrice(plan.price, plan.currency, plan.billing_cycle)}
                </span>
              </div>

              {/* numeric features */}
              <ul className="space-y-2 mb-4 flex-1">
                {NUMERIC_FEATURES.map(({ key, label, unit }) => {
                  const val = features[key] as number;
                  return (
                    <li key={key} className="flex items-center justify-between text-sm">
                      <span className="text-text-secondary">{label}</span>
                      <span className={`font-medium ${val === 0 ? 'text-text-muted' : 'text-text'}`}>
                        {formatQuota(val, unit)}
                      </span>
                    </li>
                  );
                })}
              </ul>

              {/* boolean features */}
              <ul className="space-y-1.5 mb-6 border-t border-border pt-3">
                {BOOLEAN_FEATURES.map(({ key, label }) => {
                  const enabled = features[key] as boolean;
                  return (
                    <li key={key} className="flex items-center gap-2 text-sm">
                      {enabled ? (
                        <Check className="w-4 h-4 text-green-500 shrink-0" />
                      ) : (
                        <X className="w-4 h-4 text-text-muted shrink-0" />
                      )}
                      <span className={enabled ? 'text-text-secondary' : 'text-text-muted'}>
                        {label}
                      </span>
                    </li>
                  );
                })}
              </ul>

              {isCurrent ? (
                <button
                  disabled
                  className="w-full py-2 text-sm font-medium rounded-lg bg-bg-secondary text-text-muted cursor-default"
                >
                  当前套餐
                </button>
              ) : (
                <button
                  onClick={() => {
                    alert('支付功能开发中');
                  }}
                  className={`w-full py-2 text-sm font-medium rounded-lg transition-colors ${
                    plan.highlight
                      ? 'bg-primary text-white hover:bg-primary/90'
                      : 'border border-border text-text hover:bg-bg-secondary'
                  }`}
                >
                  升级
                </button>
              )}
            </div>
          );
        })}
      </div>

      {/* footer help */}
      <div className="p-4 bg-bg-secondary rounded-lg text-sm text-text-muted">
        需要管理账单或取消订阅？请联系{' '}
        <a href="mailto:support@example.com" className="text-primary hover:underline">
          support@example.com
        </a>
      </div>
    </div>
  );
}
