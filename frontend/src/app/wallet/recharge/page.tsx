'use client';

import { useState, useEffect, Suspense } from 'react';
import { useRouter, useSearchParams } from 'next/navigation';
import { api } from '@/lib/api';
import type { LingConfig } from '@/types';
import { Zap, ArrowLeft, ExternalLink } from 'lucide-react';

const CHANNELS = [
  { value: 'stripe', label: 'Stripe (信用卡/借记卡)' },
  { value: 'paypal', label: 'PayPal' },
  { value: 'alipay', label: '支付宝' },
  { value: 'wechatpay', label: '微信支付' },
];

function RechargePageContent() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const returnPath = searchParams.get('return') || '/wallet';
  const [config, setConfig] = useState<LingConfig | null>(null);
  const [lingAmount, setLingAmount] = useState('');
  const [channel, setChannel] = useState('stripe');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [checkoutUrl, setCheckoutUrl] = useState('');

  useEffect(() => {
    api.getWalletConfig().then((res) => {
      if (res.data) setConfig(res.data);
    });
  }, []);

  const fiatEstimate = config && Number(lingAmount) > 0
    ? (Number(lingAmount) / config.exchange_rate).toFixed(2)
    : null;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    const amount = Number(lingAmount);
    if (!amount || amount < 1) {
      setError('请输入有效的充值数量');
      return;
    }
    if (config?.min_recharge && amount < config.min_recharge) {
      setError(`最小充值 ${config.min_recharge} 灵`);
      return;
    }
    if (config?.max_recharge && config.max_recharge > 0 && amount > config.max_recharge) {
      setError(`最大充值 ${config.max_recharge} 灵`);
      return;
    }

    setLoading(true);
    try {
      const successReturnUrl = `${window.location.origin}${returnPath}`;
      const res = await api.createRecharge({
        ling_amount: amount,
        payment_channel: channel,
        return_url: successReturnUrl,
      });
      const url = (res.data as { checkout_url?: string })?.checkout_url;
      if (url) {
        setCheckoutUrl(url);
        window.location.href = url;
      } else {
        router.push(returnPath);
      }
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : '充值请求失败，请重试');
    } finally {
      setLoading(false);
    }
  };

  const symbol = config?.symbol || '灵';
  const presets = config
    ? [config.min_recharge || 100, 500, 1000, 5000].filter((v) => v > 0)
    : [100, 500, 1000, 5000];

  return (
    <div className="max-w-md mx-auto py-8 px-4">
      <button
        onClick={() => router.back()}
        className="flex items-center gap-1 text-gray-500 hover:text-gray-700 mb-6 text-sm"
      >
        <ArrowLeft className="w-4 h-4" /> 返回钱包
      </button>

      <h1 className="text-2xl font-bold mb-6 flex items-center gap-2">
        <Zap className="w-6 h-6 text-yellow-500" /> 灵充值
      </h1>

      {config && (
        <div className="bg-indigo-50 rounded-lg p-3 mb-6 text-sm text-indigo-700">
          汇率：1 CNY = {config.exchange_rate} {symbol}
          {config.min_recharge ? `  · 最小 ${config.min_recharge} 灵` : ''}
          {config.max_recharge ? `  · 最大 ${config.max_recharge} 灵` : ''}
        </div>
      )}

      <form onSubmit={handleSubmit} className="space-y-5">
        {/* Quick presets */}
        <div>
          <label className="block text-sm font-medium text-gray-700 mb-2">快捷选择</label>
          <div className="grid grid-cols-4 gap-2">
            {presets.map((v) => (
              <button
                key={v}
                type="button"
                onClick={() => setLingAmount(String(v))}
                className={`py-2 rounded-lg text-sm border transition ${
                  lingAmount === String(v)
                    ? 'bg-indigo-600 text-white border-indigo-600'
                    : 'border-gray-200 text-gray-700 hover:border-indigo-400'
                }`}
              >
                {v}
              </button>
            ))}
          </div>
        </div>

        {/* Custom amount */}
        <div>
          <label htmlFor="amount" className="block text-sm font-medium text-gray-700 mb-1">
            充值数量（{symbol}）
          </label>
          <input
            id="amount"
            type="number"
            min={config?.min_recharge || 1}
            max={config?.max_recharge || undefined}
            value={lingAmount}
            onChange={(e) => setLingAmount(e.target.value)}
            placeholder={`至少 ${config?.min_recharge || 1} 灵`}
            className="w-full border border-gray-300 rounded-lg px-3 py-2 focus:outline-none focus:ring-2 focus:ring-indigo-400"
            required
          />
          {fiatEstimate && (
            <p className="mt-1 text-xs text-gray-500">预计支付约 ¥{fiatEstimate}</p>
          )}
        </div>

        {/* Payment channel */}
        <div>
          <label className="block text-sm font-medium text-gray-700 mb-1">支付方式</label>
          <select
            value={channel}
            onChange={(e) => setChannel(e.target.value)}
            className="w-full border border-gray-300 rounded-lg px-3 py-2 focus:outline-none focus:ring-2 focus:ring-indigo-400"
          >
            {CHANNELS.map((ch) => (
              <option key={ch.value} value={ch.value}>{ch.label}</option>
            ))}
          </select>
        </div>

        {error && (
          <div className="bg-red-50 border border-red-200 text-red-600 rounded-lg px-4 py-3 text-sm">
            {error}
          </div>
        )}

        {checkoutUrl && (
          <a
            href={checkoutUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="flex items-center gap-2 text-indigo-600 underline text-sm"
          >
            <ExternalLink className="w-4 h-4" /> 点击跳转支付页面
          </a>
        )}

        <button
          type="submit"
          disabled={loading}
          className="w-full bg-indigo-600 text-white py-3 rounded-lg font-medium hover:bg-indigo-700 disabled:opacity-50 transition"
        >
          {loading ? '处理中…' : '确认充值'}
        </button>
      </form>
    </div>
  );
}

export default function RechargePage() {
  return (
    <Suspense fallback={<div className="text-center py-20 text-gray-400">加载中…</div>}>
      <RechargePageContent />
    </Suspense>
  );
}
