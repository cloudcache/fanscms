'use client';

import { Check, Star, Crown, Sparkles } from 'lucide-react';
import { centsToYuan } from '@/lib/money';
import type { SubscriptionProduct } from '@/types';

const TIER_CONFIG: Record<string, { color: string; bg: string; border: string; icon: typeof Star }> = {
  bronze: { color: 'text-amber-700', bg: 'bg-amber-50', border: 'border-amber-200', icon: Star },
  silver: { color: 'text-gray-500', bg: 'bg-gray-50', border: 'border-gray-200', icon: Sparkles },
  gold: { color: 'text-yellow-600', bg: 'bg-yellow-50', border: 'border-yellow-200', icon: Crown },
  platinum: { color: 'text-purple-600', bg: 'bg-purple-50', border: 'border-purple-200', icon: Crown },
};

const TIER_LABELS: Record<string, string> = {
  bronze: '青铜',
  silver: '白银',
  gold: '黄金',
  platinum: '铂金',
};

const DEFAULT_FEATURES: Record<string, string[]> = {
  bronze: ['阅读付费文章', '基础评论功能', '邮件通知'],
  silver: ['阅读所有付费文章', '优先评论展示', '专属标识', '邮件通知'],
  gold: ['阅读所有付费文章', '优先评论展示', '专属金色标识', '优先客服支持', '抢先体验新功能'],
  platinum: ['阅读所有付费文章', '优先评论展示', '专属铂金标识', '1对1专属客服', '抢先体验新功能', '线下活动邀请'],
};

interface PricingCardProps {
  product: SubscriptionProduct;
  isCurrentPlan: boolean;
  isPopular: boolean;
  onSubscribe: () => void;
}

export default function PricingCard({ product, isCurrentPlan, isPopular, onSubscribe }: PricingCardProps) {
  const tier = product.tier?.toLowerCase() || 'bronze';
  const config = TIER_CONFIG[tier] || TIER_CONFIG.bronze;
  const TierIcon = config.icon;
  const features = DEFAULT_FEATURES[tier] || DEFAULT_FEATURES.bronze;

  const priceLabel = product.type === 'recurring'
    ? `${centsToYuan(product.price)}/${product.billing_cycle === 'monthly' ? '月' : product.billing_cycle === 'yearly' ? '年' : product.billing_cycle}`
    : `${centsToYuan(product.price)} 一次性`;

  return (
    <div
      className={`relative flex flex-col rounded-2xl border bg-bg p-6 sm:p-8 transition-all duration-300 hover:-translate-y-1 hover:shadow-lg ${
        isPopular ? 'border-primary shadow-md ring-1 ring-primary/20' : 'border-border'
      } ${isCurrentPlan ? 'ring-2 ring-green-500/30' : ''}`}
    >
      {/* Popular badge */}
      {isPopular && !isCurrentPlan && (
        <div className="absolute -top-3 left-1/2 -translate-x-1/2">
          <span className="inline-flex items-center gap-1 rounded-full bg-primary px-3 py-1 text-xs font-semibold text-white">
            <Sparkles className="w-3 h-3" />
            推荐
          </span>
        </div>
      )}

      {/* Current plan badge */}
      {isCurrentPlan && (
        <div className="absolute -top-3 left-1/2 -translate-x-1/2">
          <span className="inline-flex items-center gap-1 rounded-full bg-green-500 px-3 py-1 text-xs font-semibold text-white">
            <Check className="w-3 h-3" />
            当前方案
          </span>
        </div>
      )}

      {/* Tier badge */}
      <div className="mb-4">
        <span className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-medium ${config.bg} ${config.color} ${config.border} border`}>
          <TierIcon className="w-3.5 h-3.5" />
          {TIER_LABELS[tier] || tier}
        </span>
      </div>

      {/* Product name */}
      <h3 className="text-xl font-bold text-text mb-2">{product.name}</h3>

      {/* Price */}
      <div className="mb-4">
        <span className="text-4xl font-extrabold tracking-tight text-text">
          {product.currency === 'CNY' ? '¥' : product.currency}
          {centsToYuan(product.price)}
        </span>
        <span className="text-text-secondary text-sm ml-1">
          {product.type === 'recurring'
            ? `/${product.billing_cycle === 'monthly' ? '月' : product.billing_cycle === 'yearly' ? '年' : product.billing_cycle}`
            : ' 一次性'}
        </span>
      </div>

      {/* Description */}
      {product.description && (
        <p className="text-text-secondary text-sm mb-4 leading-relaxed">{product.description}</p>
      )}

      {/* Duration */}
      {product.duration_days && (
        <p className="text-xs text-text-muted mb-4">
          有效期 {product.duration_days} 天
        </p>
      )}

      {/* Divider */}
      <div className="border-t border-border my-4" />

      {/* Features */}
      <ul className="space-y-3 mb-8 flex-1">
        {features.map((feature) => (
          <li key={feature} className="flex items-start gap-2.5">
            <Check className={`w-4 h-4 mt-0.5 shrink-0 ${isPopular ? 'text-primary' : 'text-text-muted'}`} />
            <span className="text-sm text-text-secondary">{feature}</span>
          </li>
        ))}
      </ul>

      {/* Subscribe button */}
      <button
        onClick={onSubscribe}
        disabled={isCurrentPlan}
        className={`w-full py-3 px-6 rounded-full text-sm font-semibold transition-all duration-200 cursor-pointer ${
          isCurrentPlan
            ? 'bg-bg-tertiary text-text-muted cursor-not-allowed'
            : isPopular
              ? 'bg-primary text-white hover:bg-primary-hover shadow-sm hover:shadow-md'
              : 'border border-border text-text hover:bg-bg-secondary hover:border-text-muted'
        }`}
      >
        {isCurrentPlan ? '当前方案' : '立即订阅'}
      </button>
    </div>
  );
}
