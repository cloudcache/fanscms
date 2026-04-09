'use client';

import { useEffect, useState, useCallback } from 'react';
import { api } from '@/lib/api';
import type { SiteConfig, ApiResponse } from '@/types';
import { Loader2, Save, CreditCard, Wallet, AlertCircle, Check, Eye, EyeOff } from 'lucide-react';

// Payment config keys grouped by provider
const PROVIDER_CONFIGS: Record<string, { key: string; label: string; secret?: boolean; placeholder?: string }[]> = {
  stripe: [
    { key: 'payment.stripe.secret_key', label: 'Secret Key', secret: true, placeholder: 'sk_live_...' },
    { key: 'payment.stripe.publishable_key', label: 'Publishable Key', placeholder: 'pk_live_...' },
    { key: 'payment.stripe.webhook_secret', label: 'Webhook Secret', secret: true, placeholder: 'whsec_...' },
  ],
  paypal: [
    { key: 'payment.paypal.client_id', label: 'Client ID', placeholder: 'AX...' },
    { key: 'payment.paypal.client_secret', label: 'Client Secret', secret: true, placeholder: 'EK...' },
    { key: 'payment.paypal.sandbox', label: 'Sandbox Mode', placeholder: 'true / false' },
  ],
  x402: [
    { key: 'payment.x402.recipient_address', label: 'Recipient Wallet Address', placeholder: '0x...' },
    { key: 'payment.x402.chain', label: 'Chain', placeholder: 'base / ethereum / base-sepolia' },
    { key: 'payment.x402.facilitator_url', label: 'Facilitator URL', placeholder: 'https://x402.org/api/v1' },
  ],
};

const PROVIDERS = [
  { value: 'stripe', label: 'Stripe', icon: CreditCard, desc: '全球信用卡支付' },
  { value: 'paypal', label: 'PayPal', icon: Wallet, desc: '国际电子钱包' },
  { value: 'x402', label: 'x402 Protocol', icon: Wallet, desc: '区块链即时支付 (Base/Ethereum)' },
];

export default function AdminPaymentPage() {
  const [configs, setConfigs] = useState<Record<string, string>>({});
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState('');
  const [showSecrets, setShowSecrets] = useState<Record<string, boolean>>({});
  const [dirty, setDirty] = useState<Set<string>>(new Set());

  const activeProvider = configs['payment.provider'] || '';

  const loadConfigs = useCallback(async () => {
    try {
      const res = (await api.adminGetConfigs()) as ApiResponse<SiteConfig[]>;
      const map: Record<string, string> = {};
      (res.data || []).forEach((c) => {
        if (c.config_key.startsWith('payment.')) {
          map[c.config_key] = c.config_value;
        }
      });
      setConfigs(map);
    } catch {
      setMessage('加载配置失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { loadConfigs(); }, [loadConfigs]);

  function updateField(key: string, value: string) {
    setConfigs((prev) => ({ ...prev, [key]: value }));
    setDirty((prev) => new Set(prev).add(key));
  }

  async function handleSave() {
    if (dirty.size === 0) { setMessage('没有更改'); return; }
    setSaving(true);
    setMessage('');
    try {
      const promises = Array.from(dirty).map((key) =>
        api.adminUpdateConfig(key, configs[key] || '')
      );
      await Promise.all(promises);
      setDirty(new Set());
      setMessage('支付配置已保存');
    } catch {
      setMessage('保存失败');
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

  return (
    <div className="max-w-3xl">
      <div className="flex items-center justify-between mb-6">
        <div>
          <h1 className="text-2xl font-bold text-text">平台支付设置</h1>
          <p className="text-sm text-text-muted mt-1">配置平台收取创作者计划订阅费的支付网关</p>
        </div>
        <button
          onClick={handleSave}
          disabled={saving || dirty.size === 0}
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

      {/* Provider selector */}
      <div className="bg-white rounded-xl border border-border p-6 mb-6">
        <h2 className="text-sm font-semibold text-text mb-4">选择支付网关</h2>
        <div className="grid grid-cols-3 gap-3">
          {PROVIDERS.map((p) => {
            const Icon = p.icon;
            const active = activeProvider === p.value;
            return (
              <button
                key={p.value}
                onClick={() => updateField('payment.provider', p.value)}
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

      {/* Provider-specific config */}
      {activeProvider && PROVIDER_CONFIGS[activeProvider] && (
        <div className="bg-white rounded-xl border border-border p-6 mb-6">
          <h2 className="text-sm font-semibold text-text mb-4">
            {PROVIDERS.find((p) => p.value === activeProvider)?.label} 配置
          </h2>
          <div className="space-y-4">
            {PROVIDER_CONFIGS[activeProvider].map((field) => (
              <div key={field.key}>
                <label className="block text-xs font-medium text-text-secondary mb-1.5">{field.label}</label>
                <div className="relative">
                  <input
                    type={field.secret && !showSecrets[field.key] ? 'password' : 'text'}
                    value={configs[field.key] || ''}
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
          </div>
        </div>
      )}

      {/* Info */}
      <div className="p-4 bg-blue-50 rounded-lg text-xs text-blue-700 space-y-1">
        <p><strong>说明：</strong>此处配置的支付网关用于平台收取创作者计划订阅费。</p>
        <p>创作者收取访客订阅费使用的是各创作者在「创作者中心 &gt; 支付设置」中绑定的自有支付网关。</p>
        <p>x402 协议支持区块链即时支付（Base/Ethereum），无需传统支付网关申请流程。</p>
      </div>
    </div>
  );
}
