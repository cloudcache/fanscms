'use client';

import { useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { ApiResponse } from '@/types';
import { ApiError } from '@/lib/api';
import { Loader2, Save, CreditCard, Wallet, AlertCircle, Check, Eye, EyeOff, Lock } from 'lucide-react';

type ProviderKey = 'stripe' | 'paypal' | 'x402';

interface ProviderOption {
  value: ProviderKey;
  label: string;
  icon: typeof CreditCard;
  desc: string;
}

const PROVIDERS: ProviderOption[] = [
  { value: 'stripe', label: 'Stripe', icon: CreditCard, desc: '信用卡/借记卡支付' },
  { value: 'paypal', label: 'PayPal', icon: Wallet, desc: '国际电子钱包' },
  { value: 'x402', label: 'x402 Protocol', icon: Wallet, desc: '区块链即时支付' },
];

const PROVIDER_FIELDS: Record<ProviderKey, { key: string; label: string; secret?: boolean; placeholder?: string }[]> = {
  stripe: [
    { key: 'secret_key', label: 'Secret Key', secret: true, placeholder: 'sk_live_...' },
    { key: 'publishable_key', label: 'Publishable Key', placeholder: 'pk_live_...' },
    { key: 'webhook_secret', label: 'Webhook Secret', secret: true, placeholder: 'whsec_...' },
  ],
  paypal: [
    { key: 'client_id', label: 'Client ID', placeholder: 'AX...' },
    { key: 'client_secret', label: 'Client Secret', secret: true, placeholder: 'EK...' },
  ],
  x402: [
    { key: 'x402_address', label: 'Wallet Address', placeholder: '0x...' },
    { key: 'x402_chain', label: 'Chain', placeholder: 'base / ethereum / base-sepolia' },
    { key: 'x402_facilitator_url', label: 'Facilitator URL (optional)', placeholder: 'https://x402.org/api/v1' },
  ],
};

export default function CreatorPaymentSettingsPage() {
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState('');
  const [configured, setConfigured] = useState(false);
  const [gateLocked, setGateLocked] = useState(false);
  const [gatePlanName, setGatePlanName] = useState('');
  const [showSecrets, setShowSecrets] = useState<Record<string, boolean>>({});

  // Form state
  const [provider, setProvider] = useState<ProviderKey | ''>('');
  const [fields, setFields] = useState<Record<string, string>>({});
  const [sandbox, setSandbox] = useState(false);
  const [tenantId, setTenantId] = useState<number | null>(null);

  useEffect(() => { loadSettings(); }, []);

  async function loadSettings() {
    try {
      const res = (await api.creatorGetPaymentSettings()) as ApiResponse<{
        configured: boolean;
        payment_gateway?: Record<string, unknown>;
        tenant_id?: number;
      }>;

      if (res.data?.tenant_id) setTenantId(res.data.tenant_id);
      if (res.data?.configured && res.data.payment_gateway) {
        const pg = res.data.payment_gateway;
        setConfigured(true);
        setProvider((pg.provider as ProviderKey) || '');
        setSandbox(!!pg.sandbox);
        const f: Record<string, string> = {};
        Object.entries(pg).forEach(([k, v]) => {
          if (k !== 'provider' && k !== 'sandbox' && typeof v === 'string') {
            f[k] = v;
          }
        });
        setFields(f);
      }
    } catch (err: unknown) {
      // Check if it's a gate error (40310 = feature not in plan)
      if (err instanceof ApiError && err.code === 40310) {
        setGateLocked(true);
        const match = err.message.match(/\u300c(.+?)\u300d/);
        if (match) setGatePlanName(match[1]);
      } else {
        setMessage('加载支付设置失败');
      }
    } finally {
      setLoading(false);
    }
  }

  function updateField(key: string, value: string) {
    setFields((prev) => ({ ...prev, [key]: value }));
  }

  async function handleSave() {
    if (!provider) { setMessage('请选择支付网关'); return; }
    setSaving(true);
    setMessage('');
    try {
      const payload: Record<string, unknown> = { provider, ...fields };
      if (provider === 'paypal') {
        payload.sandbox = sandbox;
      }
      await api.creatorUpdatePaymentSettings(payload);
      setConfigured(true);
      setMessage('支付设置已保存');
    } catch (err: unknown) {
      setMessage(err instanceof Error ? err.message : '保存失败');
    } finally {
      setSaving(false);
    }
  }

  if (loading) {
    return (
      <div className="flex items-center justify-center h-64">
        <Loader2 className="w-6 h-6 animate-spin text-text-muted" />
      </div>
    );
  }

  if (gateLocked) {
    return (
      <div className="max-w-2xl">
        <h1 className="text-2xl font-bold text-text mb-6">收款设置</h1>
        <div className="bg-white rounded-xl border border-border p-8 text-center">
          <Lock size={40} className="mx-auto text-text-muted mb-4" />
          <h2 className="text-lg font-semibold text-text mb-2">当前套餐不支持自定义支付</h2>
          <p className="text-sm text-text-muted mb-4">
            {gatePlanName ? `您当前的「${gatePlanName}」计划` : '您当前的计划'}不包含自定义支付功能。
            升级套餐后即可绑定自己的 Stripe/PayPal/x402 收款。
          </p>
          <a
            href="/creator/settings/billing"
            className="inline-flex items-center gap-1 px-4 py-2 bg-primary text-white rounded-lg text-sm font-medium hover:bg-primary/90"
          >
            查看套餐升级
          </a>
        </div>
      </div>
    );
  }

  const activeFields = provider ? PROVIDER_FIELDS[provider] : [];

  return (
    <div className="max-w-2xl">
      <div className="flex items-center justify-between mb-6">
        <div>
          <h1 className="text-2xl font-bold text-text">收款设置</h1>
          <p className="text-sm text-text-muted mt-1">绑定你的支付网关，用于收取访客订阅费</p>
        </div>
        <button
          onClick={handleSave}
          disabled={saving || !provider}
          className="inline-flex items-center gap-1.5 px-4 py-2 text-sm font-medium rounded-lg bg-primary text-white hover:bg-primary/90 disabled:opacity-50 transition-colors"
        >
          {saving ? <Loader2 size={16} className="animate-spin" /> : <Save size={16} />}
          保存
        </button>
      </div>

      {message && (
        <div className={`mb-4 px-4 py-2 rounded-lg text-sm flex items-center gap-2 ${
          message.includes('失败') ? 'bg-red-50 text-red-600' : 'bg-green-50 text-green-600'
        }`}>
          {message.includes('失败') ? <AlertCircle size={14} /> : <Check size={14} />}
          {message}
        </div>
      )}

      {/* Status */}
      {configured && (
        <div className="mb-4 px-4 py-2 rounded-lg bg-green-50 text-green-700 text-sm flex items-center gap-2">
          <Check size={14} />
          已配置 {PROVIDERS.find((p) => p.value === provider)?.label || provider} 支付网关
        </div>
      )}

      {/* Webhook URL — the creator must register THIS exact URL in their own gateway's
          dashboard so callbacks are verified with their key and access is granted. */}
      {configured && tenantId && provider && provider !== 'x402' && (
        <div className="mb-4 px-4 py-3 rounded-lg bg-amber-50 text-amber-800 text-sm">
          <p className="font-medium mb-1">⚠️ 请在你的 {PROVIDERS.find((p) => p.value === provider)?.label || provider} 后台配置 Webhook 回调地址：</p>
          <code className="block break-all bg-white/70 border border-amber-200 rounded px-2 py-1 text-xs text-amber-900">
            {(typeof window !== 'undefined' ? window.location.origin : '')}/api/v1/webhooks/payment/tenant/{tenantId}?provider={provider}
          </code>
          <p className="mt-1 text-xs text-amber-700">未配置此回调，使用你自有网关的订单将无法自动确认。</p>
        </div>
      )}

      {/* Provider selector */}
      <div className="bg-white rounded-xl border border-border p-6 mb-6">
        <h2 className="text-sm font-semibold text-text mb-4">选择支付网关</h2>
        <div className="grid grid-cols-3 gap-3">
          {PROVIDERS.map((p) => {
            const Icon = p.icon;
            const active = provider === p.value;
            return (
              <button
                key={p.value}
                onClick={() => {
                  setProvider(p.value);
                  // Clear fields when switching provider
                  if (p.value !== provider) setFields({});
                }}
                className={`flex flex-col items-center gap-2 p-4 rounded-xl border-2 transition-all ${
                  active
                    ? 'border-primary bg-primary/5'
                    : 'border-border hover:border-text-muted'
                }`}
              >
                <Icon size={24} className={active ? 'text-primary' : 'text-text-muted'} />
                <span className={`text-sm font-medium ${active ? 'text-primary' : 'text-text'}`}>{p.label}</span>
                <span className="text-[10px] text-text-muted text-center">{p.desc}</span>
              </button>
            );
          })}
        </div>
      </div>

      {/* Provider fields */}
      {provider && activeFields.length > 0 && (
        <div className="bg-white rounded-xl border border-border p-6 mb-6">
          <h2 className="text-sm font-semibold text-text mb-4">
            {PROVIDERS.find((p) => p.value === provider)?.label} 配置
          </h2>
          <div className="space-y-4">
            {activeFields.map((field) => (
              <div key={field.key}>
                <label className="block text-xs font-medium text-text-secondary mb-1.5">{field.label}</label>
                <div className="relative">
                  <input
                    type={field.secret && !showSecrets[field.key] ? 'password' : 'text'}
                    value={fields[field.key] || ''}
                    onChange={(e) => updateField(field.key, e.target.value)}
                    placeholder={field.placeholder}
                    className="w-full h-10 px-3 pr-10 rounded-lg border border-border bg-white text-sm text-text placeholder:text-text-muted focus:outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary font-mono"
                  />
                  {field.secret && (
                    <button
                      type="button"
                      onClick={() => setShowSecrets((prev) => ({ ...prev, [field.key]: !prev[field.key] }))}
                      className="absolute right-2 top-1/2 -translate-y-1/2 p-1 text-text-muted hover:text-text"
                    >
                      {showSecrets[field.key] ? <EyeOff size={16} /> : <Eye size={16} />}
                    </button>
                  )}
                </div>
              </div>
            ))}

            {/* PayPal sandbox toggle */}
            {provider === 'paypal' && (
              <label className="flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={sandbox}
                  onChange={(e) => setSandbox(e.target.checked)}
                  className="rounded border-border text-primary focus:ring-primary/30"
                />
                <span className="text-sm text-text">Sandbox 模式（测试环境）</span>
              </label>
            )}
          </div>
        </div>
      )}

      {/* Info */}
      <div className="p-4 bg-blue-50 rounded-lg text-xs text-blue-700 space-y-1">
        <p><strong>说明：</strong>此处绑定的支付网关用于收取你的访客订阅费用，款项直接进入你的账户。</p>
        <p>平台不经手你的订阅收入。平台仅通过创作者计划订阅费（你当前使用的套餐）获取收入。</p>
        {provider === 'x402' && (
          <p><strong>x402 协议：</strong>基于 HTTP 402 的区块链支付协议，支持 Base/Ethereum 网络，无需传统支付网关申请。访客通过 Web3 钱包（MetaMask/Coinbase Wallet 等）直接支付。</p>
        )}
      </div>
    </div>
  );
}
