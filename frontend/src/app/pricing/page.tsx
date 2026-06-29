'use client';

import { useState, useEffect } from 'react';
import Link from 'next/link';
import { Check, X, Crown, Sparkles } from 'lucide-react';
import Header from '@/components/Header';
import Footer from '@/components/Footer';
import { api } from '@/lib/api';
import { centsToYuan } from '@/lib/money';
import type { CreatorPlan, PlanFeatures, ApiResponse } from '@/types';

const BILLING_CYCLE_LABELS: Record<string, string> = {
  free: '免费',
  monthly: '/ 月',
  quarterly: '/ 季',
  yearly: '/ 年',
  lifetime: '永久',
};

const FEATURE_LABELS: Record<string, string> = {
  storage_mb: '存储空间',
  custom_domains: '自定义域名',
  visitor_plans: '访客订阅计划',
  custom_pages: '自定义页面',
  collaborators: '协作者',
  custom_payment: '自定义支付渠道',
  custom_ads: '自定义广告',
  custom_branding: '自定义品牌',
  paid_themes: '付费主题',
  api_access: 'API 访问',
  priority_build: '优先构建',
};

const NUMERIC_FEATURES = ['storage_mb', 'custom_domains', 'visitor_plans', 'custom_pages', 'collaborators'] as const;
const BOOLEAN_FEATURES = ['custom_payment', 'custom_ads', 'custom_branding', 'paid_themes', 'api_access', 'priority_build'] as const;

function parseFeatures(raw: string | PlanFeatures): PlanFeatures | null {
  if (typeof raw === 'object') return raw;
  try {
    return JSON.parse(raw) as PlanFeatures;
  } catch {
    return null;
  }
}

function formatStorage(mb: number): string {
  if (mb === -1) return '不限';
  if (mb === 0) return '不支持';
  if (mb >= 1024) return `${(mb / 1024).toFixed(mb % 1024 === 0 ? 0 : 1)} GB`;
  return `${mb} MB`;
}

function formatNumericValue(key: string, value: number): string {
  if (value === -1) return '不限';
  if (value === 0) return '不支持';
  if (key === 'storage_mb') return formatStorage(value);
  return String(value);
}

export default function PricingPage() {
  const [plans, setPlans] = useState<CreatorPlan[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    async function fetchPlans() {
      try {
        const res = (await api.getCreatorPlans()) as ApiResponse<CreatorPlan[]>;
        const active = (res.data || [])
          .filter((p) => p.status === 'active')
          .sort((a, b) => a.sort_order - b.sort_order);
        setPlans(active);
      } catch (err) {
        console.error('Failed to load plans:', err);
      } finally {
        setLoading(false);
      }
    }
    fetchPlans();
  }, []);

  const gridCols =
    plans.length === 1
      ? 'grid-cols-1 max-w-md mx-auto'
      : plans.length === 2
        ? 'grid-cols-1 md:grid-cols-2 max-w-3xl mx-auto'
        : plans.length === 3
          ? 'grid-cols-1 md:grid-cols-2 lg:grid-cols-3'
          : 'grid-cols-1 md:grid-cols-2 lg:grid-cols-4';

  return (
    <div className="min-h-screen flex flex-col bg-bg">
      <Header />

      <main className="flex-1 pt-14">
        {/* Hero */}
        <section className="relative overflow-hidden">
          <div className="absolute inset-0 bg-gradient-to-b from-bg-secondary to-bg" />
          <div className="relative max-w-4xl mx-auto px-4 pt-16 pb-12 text-center">
            <div className="inline-flex items-center gap-2 rounded-full bg-primary/10 px-4 py-1.5 text-sm font-medium text-primary mb-6">
              <Sparkles className="w-4 h-4" />
              创作者计划
            </div>
            <h1 className="text-4xl sm:text-5xl font-extrabold text-text tracking-tight mb-4">
              选择适合你的计划
            </h1>
            <p className="text-lg text-text-secondary max-w-2xl mx-auto leading-relaxed">
              从免费开始，随时升级。解锁更多存储空间、自定义域名、高级主题等强大功能，打造你的专属创作站点。
            </p>
          </div>
        </section>

        {/* Plans Grid */}
        <section className="max-w-7xl mx-auto px-4 pb-20">
          {loading ? (
            <div className={`grid gap-6 lg:gap-8 grid-cols-1 md:grid-cols-2 lg:grid-cols-3`}>
              {[1, 2, 3].map((i) => (
                <div key={i} className="rounded-2xl border border-border p-8 animate-pulse">
                  <div className="h-6 w-20 bg-bg-tertiary rounded-full mb-4" />
                  <div className="h-8 w-32 bg-bg-tertiary rounded mb-2" />
                  <div className="h-10 w-24 bg-bg-tertiary rounded mb-6" />
                  <div className="space-y-3">
                    {[1, 2, 3, 4, 5].map((j) => (
                      <div key={j} className="h-4 w-3/4 bg-bg-tertiary rounded" />
                    ))}
                  </div>
                  <div className="h-12 w-full bg-bg-tertiary rounded-full mt-8" />
                </div>
              ))}
            </div>
          ) : plans.length === 0 ? (
            <div className="text-center py-16">
              <p className="text-text-secondary text-lg">暂无可用的创作者计划</p>
            </div>
          ) : (
            <div className={`grid gap-6 lg:gap-8 ${gridCols}`}>
              {plans.map((plan) => {
                const features = parseFeatures(plan.features);
                const isFree = plan.billing_cycle === 'free' || plan.price === 0;

                return (
                  <div
                    key={plan.id}
                    className={`relative rounded-2xl border p-8 flex flex-col transition-shadow ${
                      plan.highlight
                        ? 'border-primary ring-2 ring-primary/20 shadow-lg'
                        : 'border-border hover:shadow-md'
                    }`}
                  >
                    {/* Badges */}
                    <div className="flex items-center gap-2 mb-4">
                      {plan.highlight && (
                        <span className="inline-flex items-center gap-1 rounded-full bg-primary/10 px-3 py-1 text-xs font-semibold text-primary">
                          <Crown className="w-3 h-3" />
                          推荐
                        </span>
                      )}
                      {plan.is_default && (
                        <span className="inline-flex rounded-full bg-bg-tertiary px-3 py-1 text-xs font-medium text-text-secondary">
                          默认
                        </span>
                      )}
                    </div>

                    {/* Name & Description */}
                    <h3 className="text-xl font-bold text-text mb-1">{plan.name}</h3>
                    {plan.description && (
                      <p className="text-sm text-text-secondary mb-4 leading-relaxed">{plan.description}</p>
                    )}

                    {/* Price */}
                    <div className="mb-6">
                      {isFree ? (
                        <span className="text-4xl font-extrabold text-text">免费</span>
                      ) : (
                        <div className="flex items-baseline gap-1">
                          <span className="text-sm text-text-secondary">
                            {plan.currency === 'CNY' ? '¥' : plan.currency === 'USD' ? '$' : plan.currency}
                          </span>
                          <span className="text-4xl font-extrabold text-text">{centsToYuan(plan.price)}</span>
                          <span className="text-sm text-text-secondary">
                            {BILLING_CYCLE_LABELS[plan.billing_cycle] || plan.billing_cycle}
                          </span>
                        </div>
                      )}
                    </div>

                    {/* Features */}
                    {features && (
                      <ul className="space-y-3 flex-1 mb-8">
                        {NUMERIC_FEATURES.map((key) => {
                          const val = features[key];
                          const isUnsupported = val === 0;
                          return (
                            <li key={key} className="flex items-center gap-2.5 text-sm">
                              {isUnsupported ? (
                                <X className="w-4 h-4 text-text-muted shrink-0" />
                              ) : (
                                <Check className="w-4 h-4 text-green-500 shrink-0" />
                              )}
                              <span className={isUnsupported ? 'text-text-muted' : 'text-text'}>
                                <span className="font-medium">{formatNumericValue(key, val)}</span>{' '}
                                {FEATURE_LABELS[key]}
                              </span>
                            </li>
                          );
                        })}
                        {BOOLEAN_FEATURES.map((key) => {
                          const enabled = features[key];
                          return (
                            <li key={key} className="flex items-center gap-2.5 text-sm">
                              {enabled ? (
                                <Check className="w-4 h-4 text-green-500 shrink-0" />
                              ) : (
                                <X className="w-4 h-4 text-text-muted shrink-0" />
                              )}
                              <span className={enabled ? 'text-text' : 'text-text-muted'}>
                                {FEATURE_LABELS[key]}
                              </span>
                            </li>
                          );
                        })}
                      </ul>
                    )}

                    {/* CTA Button */}
                    {isFree ? (
                      <Link
                        href="/register"
                        className={`block w-full text-center py-3 px-6 rounded-full text-sm font-semibold transition-colors ${
                          plan.highlight
                            ? 'bg-primary text-white hover:bg-primary/90'
                            : 'border border-border text-text hover:bg-bg-secondary'
                        }`}
                      >
                        开始使用
                      </Link>
                    ) : (
                      <button
                        onClick={() => alert('支付功能即将上线')}
                        className={`w-full py-3 px-6 rounded-full text-sm font-semibold transition-colors cursor-pointer ${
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
          )}
        </section>
      </main>

      <Footer />
    </div>
  );
}
