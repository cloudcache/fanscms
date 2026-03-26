'use client';

import { useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { Tenant, ApiResponse } from '@/types';
import { Loader2, Check, Crown, Zap, Building2 } from 'lucide-react';

const PLANS = [
  {
    key: 'free',
    name: '免费版',
    price: '¥0',
    period: '',
    icon: Zap,
    color: 'text-gray-600',
    bg: 'bg-gray-50',
    features: [
      '独立子站 /@username',
      '3 个平台内置主题',
      '基础配色自定义',
      '独立语言设置',
    ],
  },
  {
    key: 'creator_pro',
    name: 'Creator Pro',
    price: '¥29',
    period: '/月',
    icon: Crown,
    color: 'text-primary',
    bg: 'bg-primary/5',
    popular: true,
    features: [
      '所有免费版功能',
      '全部平台内置主题',
      '主题市场购买与安装',
      'Ghost/Hugo 主题导入',
      '完全自定义模板上传',
      '全部参数自定义',
      '自定义 CSS',
      '1 个自定义域名绑定',
      'Git Repo 绑定（未来）',
    ],
  },
  {
    key: 'enterprise',
    name: 'Enterprise',
    price: '¥199',
    period: '/月',
    icon: Building2,
    color: 'text-amber-600',
    bg: 'bg-amber-50',
    features: [
      '所有 Pro 功能',
      '5 个自定义域名绑定',
      '移除平台品牌标识',
      '多人协作（多 Editor）',
      '自定义上传端点（未来）',
      '优先技术支持',
    ],
  },
];

export default function BillingSettingsPage() {
  const [site, setSite] = useState<Tenant | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    loadSite();
  }, []);

  async function loadSite() {
    try {
      const res = (await api.creatorGetSite()) as ApiResponse<Tenant>;
      setSite(res.data);
    } catch {
      // silently fail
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

  return (
    <div className="max-w-4xl">
      <h1 className="text-2xl font-bold text-text mb-2">套餐管理</h1>
      <p className="text-sm text-text-muted mb-6">
        当前套餐: <span className="font-medium text-primary">{site?.plan || 'free'}</span>
      </p>

      <div className="grid grid-cols-3 gap-5">
        {PLANS.map((plan) => {
          const isCurrent = site?.plan === plan.key;
          const Icon = plan.icon;
          return (
            <div
              key={plan.key}
              className={`relative rounded-xl border p-6 transition-all ${
                isCurrent
                  ? 'border-primary ring-2 ring-primary/20'
                  : 'border-border hover:border-text-muted'
              }`}
            >
              {plan.popular && (
                <div className="absolute -top-3 left-1/2 -translate-x-1/2 px-3 py-0.5 bg-primary text-white text-xs font-medium rounded-full">
                  推荐
                </div>
              )}

              <div className={`w-10 h-10 rounded-lg ${plan.bg} flex items-center justify-center mb-4`}>
                <Icon className={`w-5 h-5 ${plan.color}`} />
              </div>

              <h3 className="text-lg font-bold text-text">{plan.name}</h3>
              <div className="mt-1 mb-4">
                <span className="text-2xl font-bold text-text">{plan.price}</span>
                <span className="text-sm text-text-muted">{plan.period}</span>
              </div>

              <ul className="space-y-2 mb-6">
                {plan.features.map((feature) => (
                  <li key={feature} className="flex items-start gap-2 text-sm text-text-secondary">
                    <Check className="w-4 h-4 text-green-500 shrink-0 mt-0.5" />
                    <span>{feature}</span>
                  </li>
                ))}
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
                    // TODO: integrate with subscription/payment system
                    alert('支付功能即将上线，敬请期待！');
                  }}
                  className={`w-full py-2 text-sm font-medium rounded-lg transition-colors ${
                    plan.popular
                      ? 'bg-primary text-white hover:bg-primary/90'
                      : 'border border-border text-text hover:bg-bg-secondary'
                  }`}
                >
                  {plan.key === 'free' ? '降级到免费版' : '升级'}
                </button>
              )}
            </div>
          );
        })}
      </div>

      {site?.plan !== 'free' && (
        <div className="mt-6 p-4 bg-bg-secondary rounded-lg text-sm text-text-muted">
          需要管理账单或取消订阅？请联系{' '}
          <a href="mailto:support@example.com" className="text-primary hover:underline">
            support@example.com
          </a>
        </div>
      )}
    </div>
  );
}
