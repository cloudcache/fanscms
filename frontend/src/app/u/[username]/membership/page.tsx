'use client';

import { useState, useEffect } from 'react';
import { useParams, useRouter } from 'next/navigation';
import { Crown, Check, Loader2 } from 'lucide-react';
import { api, ApiError } from '@/lib/api';
import { centsToYuan } from '@/lib/money';
import { useAuth } from '@/lib/auth-context';
import type { VisitorPlan, ApiResponse } from '@/types';

const BILLING_CYCLE_LABELS: Record<string, string> = {
  free: '免费',
  monthly: '/ 月',
  quarterly: '/ 季',
  yearly: '/ 年',
  lifetime: '永久',
};

const ACCESS_SCOPE_LABELS: Record<string, string> = {
  all: '全部内容',
  tagged: '部分内容',
};

interface SiteInfo {
  id: number;
  slug: string;
  name: string;
}

export default function MembershipPage() {
  const params = useParams();
  const router = useRouter();
  const username = params.username as string;
  const { isLoggedIn, isLoading: authLoading } = useAuth();

  const [plans, setPlans] = useState<VisitorPlan[]>([]);
  const [siteName, setSiteName] = useState<string>('');
  const [loading, setLoading] = useState(true);
  const [subscribing, setSubscribing] = useState<number | null>(null);
  const [successPlanName, setSuccessPlanName] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  useEffect(() => {
    async function fetchData() {
      try {
        const [plansRes, siteRes] = await Promise.all([
          api.getVisitorPlans(username) as Promise<ApiResponse<VisitorPlan[]>>,
          api.getPublicSite(username).catch(() => null) as Promise<ApiResponse<SiteInfo> | null>,
        ]);

        const activePlans = (plansRes.data || [])
          .filter((p) => p.status === 'active')
          .sort((a, b) => a.sort_order - b.sort_order);
        setPlans(activePlans);

        if (siteRes && 'data' in siteRes && siteRes.data) {
          setSiteName(siteRes.data.name);
        }
      } catch (err) {
        console.error('Failed to load membership plans:', err);
      } finally {
        setLoading(false);
      }
    }
    fetchData();
  }, [username]);

  const handleSubscribe = async (plan: VisitorPlan) => {
    if (!isLoggedIn) {
      router.push(`/login?redirect=${encodeURIComponent(`/u/${username}/membership`)}`);
      return;
    }

    setSubscribing(plan.id);
    setErrorMsg(null);
    setSuccessPlanName(null);

    try {
      await api.visitorSubscribe(username, plan.id);
      setSuccessPlanName(plan.name);
    } catch (err) {
      if (err instanceof ApiError) {
        // Insufficient ling balance → redirect to recharge with return URL (decision #3).
        if (err.code === 40200) {
          const returnUrl = encodeURIComponent(`/u/${username}/membership`);
          router.push(`/wallet/recharge?return=${returnUrl}`);
          return;
        }
        const messages: Record<number, string> = {
          40901: '你已订阅该计划',
          40401: '计划不存在或已下架',
        };
        setErrorMsg(messages[err.code] || err.message || '订阅失败，请稍后重试');
      } else {
        setErrorMsg('订阅失败，请稍后重试');
      }
    } finally {
      setSubscribing(null);
    }
  };

  const gridCols =
    plans.length === 1
      ? 'grid-cols-1 max-w-md mx-auto'
      : plans.length === 2
        ? 'grid-cols-1 md:grid-cols-2 max-w-3xl mx-auto'
        : plans.length === 3
          ? 'grid-cols-1 md:grid-cols-2 lg:grid-cols-3'
          : 'grid-cols-1 md:grid-cols-2 lg:grid-cols-4';

  return (
    <div className="min-h-screen bg-bg pt-14">
      <div className="max-w-7xl mx-auto px-4 py-12">
        {/* Header */}
        <div className="text-center mb-12">
          <div className="inline-flex items-center gap-2 rounded-full bg-primary/10 px-4 py-1.5 text-sm font-medium text-primary mb-4">
            <Crown className="w-4 h-4" />
            会员订阅
          </div>
          <h1 className="text-3xl sm:text-4xl font-extrabold text-text tracking-tight mb-3">
            {siteName ? `加入 ${siteName}` : '加入会员'}
          </h1>
          <p className="text-text-secondary max-w-xl mx-auto leading-relaxed">
            订阅会员计划，解锁专属内容与更好的阅读体验。
          </p>
        </div>

        {/* Success Message */}
        {successPlanName && (
          <div className="max-w-lg mx-auto mb-8 rounded-xl border border-green-200 bg-green-50 p-4 text-center">
            <p className="text-green-800 font-medium">
              订阅成功！你已成功订阅「{successPlanName}」计划。
            </p>
          </div>
        )}

        {/* Error Message */}
        {errorMsg && (
          <div className="max-w-lg mx-auto mb-8 rounded-xl border border-red-200 bg-red-50 p-4 text-center">
            <p className="text-red-700">{errorMsg}</p>
          </div>
        )}

        {/* Plans Grid */}
        {loading ? (
          <div className="grid gap-6 lg:gap-8 grid-cols-1 md:grid-cols-2 lg:grid-cols-3">
            {[1, 2, 3].map((i) => (
              <div key={i} className="rounded-2xl border border-border p-8 animate-pulse">
                <div className="h-7 w-28 bg-bg-tertiary rounded mb-3" />
                <div className="h-10 w-24 bg-bg-tertiary rounded mb-4" />
                <div className="h-4 w-full bg-bg-tertiary rounded mb-2" />
                <div className="h-4 w-2/3 bg-bg-tertiary rounded mb-6" />
                <div className="h-12 w-full bg-bg-tertiary rounded-full" />
              </div>
            ))}
          </div>
        ) : plans.length === 0 ? (
          <div className="text-center py-16">
            <p className="text-text-secondary text-lg">该创作者暂未设置会员计划</p>
          </div>
        ) : (
          <div className={`grid gap-6 lg:gap-8 ${gridCols}`}>
            {plans.map((plan) => {
              const isFree = plan.billing_cycle === 'free' || plan.price === 0;
              const isLoading = subscribing === plan.id;

              return (
                <div
                  key={plan.id}
                  className={`relative rounded-2xl border p-8 flex flex-col transition-shadow ${
                    plan.highlight
                      ? 'border-primary ring-2 ring-primary/20 shadow-lg'
                      : 'border-border hover:shadow-md'
                  }`}
                >
                  {/* Highlight badge */}
                  {plan.highlight && (
                    <span className="absolute -top-3 left-1/2 -translate-x-1/2 inline-flex items-center gap-1 rounded-full bg-primary px-3 py-1 text-xs font-semibold text-white">
                      <Crown className="w-3 h-3" />
                      推荐
                    </span>
                  )}

                  {/* Name */}
                  <h3 className="text-xl font-bold text-text mb-2">{plan.name}</h3>

                  {/* Price */}
                  <div className="mb-4">
                    {isFree ? (
                      <span className="text-3xl font-extrabold text-text">免费</span>
                    ) : (
                      <div className="flex items-baseline gap-1">
                        <span className="text-sm text-text-secondary">
                          {plan.currency === 'CNY' ? '¥' : plan.currency === 'USD' ? '$' : plan.currency}
                        </span>
                        <span className="text-3xl font-extrabold text-text">{centsToYuan(plan.price)}</span>
                        <span className="text-sm text-text-secondary">
                          {BILLING_CYCLE_LABELS[plan.billing_cycle] || plan.billing_cycle}
                        </span>
                      </div>
                    )}
                  </div>

                  {/* Description */}
                  {plan.description && (
                    <p className="text-sm text-text-secondary mb-4 leading-relaxed">{plan.description}</p>
                  )}

                  {/* Details */}
                  <ul className="space-y-2.5 flex-1 mb-8">
                    <li className="flex items-center gap-2 text-sm">
                      <Check className="w-4 h-4 text-green-500 shrink-0" />
                      <span className="text-text">
                        访问范围：{ACCESS_SCOPE_LABELS[plan.access_scope] || plan.access_scope}
                      </span>
                    </li>
                    {plan.trial_days > 0 && (
                      <li className="flex items-center gap-2 text-sm">
                        <Check className="w-4 h-4 text-green-500 shrink-0" />
                        <span className="text-text">{plan.trial_days} 天免费试用</span>
                      </li>
                    )}
                  </ul>

                  {/* Subscribe Button */}
                  <button
                    onClick={() => handleSubscribe(plan)}
                    disabled={isLoading || authLoading}
                    className={`w-full py-3 px-6 rounded-full text-sm font-semibold transition-colors cursor-pointer disabled:opacity-60 disabled:cursor-not-allowed ${
                      plan.highlight
                        ? 'bg-primary text-white hover:bg-primary/90'
                        : 'border border-border text-text hover:bg-bg-secondary'
                    }`}
                  >
                    {isLoading ? (
                      <span className="inline-flex items-center gap-2">
                        <Loader2 className="w-4 h-4 animate-spin" />
                        处理中...
                      </span>
                    ) : (
                      '订阅'
                    )}
                  </button>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
}
