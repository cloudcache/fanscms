'use client';

import { useState, useEffect } from 'react';
import { api } from '@/lib/api';
import type { LingConfig } from '@/types';
import { Settings, Save, Loader2 } from 'lucide-react';

export default function AdminLingConfigPage() {
  const [config, setConfig] = useState<LingConfig | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState('');

  // Form state (string for controlled inputs)
  const [form, setForm] = useState({
    name: '',
    symbol: '',
    exchange_rate: '',
    min_recharge: '',
    max_recharge: '',
    creator_fee_rate: '',
    withdrawal_fee_rate: '',
    min_withdrawal: '',
    withdrawal_require_approval: false,
    withdrawal_auto_threshold: '',
    visitor_pay_with_ling: false,
  });

  useEffect(() => {
    api.adminGetLingConfig().then((res) => {
      if (res.data) {
        const c = res.data;
        setConfig(c);
        setForm({
          name: c.name,
          symbol: c.symbol,
          exchange_rate: String(c.exchange_rate),
          min_recharge: String(c.min_recharge),
          max_recharge: String(c.max_recharge),
          creator_fee_rate: String(c.creator_fee_rate),
          withdrawal_fee_rate: String(c.withdrawal_fee_rate),
          min_withdrawal: String(c.min_withdrawal),
          withdrawal_require_approval: c.withdrawal_require_approval,
          withdrawal_auto_threshold: String(c.withdrawal_auto_threshold),
          visitor_pay_with_ling: c.visitor_pay_with_ling,
        });
      }
    }).finally(() => setLoading(false));
  }, []);

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setMessage('');
    try {
      const updates: Partial<LingConfig> = {};
      if (form.name !== config?.name) updates.name = form.name;
      if (form.symbol !== config?.symbol) updates.symbol = form.symbol;
      const rate = parseFloat(form.exchange_rate);
      if (!isNaN(rate) && rate !== config?.exchange_rate) updates.exchange_rate = rate;
      const minR = parseInt(form.min_recharge, 10);
      if (!isNaN(minR) && minR !== config?.min_recharge) updates.min_recharge = minR;
      const maxR = parseInt(form.max_recharge, 10);
      if (!isNaN(maxR) && maxR !== config?.max_recharge) updates.max_recharge = maxR;
      const cfr = parseFloat(form.creator_fee_rate);
      if (!isNaN(cfr) && cfr !== config?.creator_fee_rate) updates.creator_fee_rate = cfr;
      const wfr = parseFloat(form.withdrawal_fee_rate);
      if (!isNaN(wfr) && wfr !== config?.withdrawal_fee_rate) updates.withdrawal_fee_rate = wfr;
      const minW = parseInt(form.min_withdrawal, 10);
      if (!isNaN(minW) && minW !== config?.min_withdrawal) updates.min_withdrawal = minW;
      if (form.withdrawal_require_approval !== config?.withdrawal_require_approval)
        updates.withdrawal_require_approval = form.withdrawal_require_approval;
      const wat = parseInt(form.withdrawal_auto_threshold, 10);
      if (!isNaN(wat) && wat !== config?.withdrawal_auto_threshold) updates.withdrawal_auto_threshold = wat;
      if (form.visitor_pay_with_ling !== config?.visitor_pay_with_ling)
        updates.visitor_pay_with_ling = form.visitor_pay_with_ling;

      if (Object.keys(updates).length === 0) {
        setMessage('没有变更');
        return;
      }

      const res = await api.adminUpdateLingConfig(updates);
      if (res.data) setConfig(res.data);
      setMessage('✓ 配置已保存');
    } catch (err: unknown) {
      setMessage('保存失败: ' + (err instanceof Error ? err.message : String(err)));
    } finally {
      setSaving(false);
    }
  };

  if (loading) return <div className="text-center py-20 text-gray-400">加载中…</div>;

  return (
    <div className="max-w-2xl mx-auto py-8 px-4">
      <h1 className="text-2xl font-bold mb-6 flex items-center gap-2">
        <Settings className="w-6 h-6 text-indigo-600" /> 灵配置管理
      </h1>

      <form onSubmit={handleSave} className="space-y-5">
        <div className="grid grid-cols-2 gap-4">
          <Field label="货币名称" value={form.name} onChange={(v) => setForm((f) => ({ ...f, name: v }))} />
          <Field label="货币符号" value={form.symbol} onChange={(v) => setForm((f) => ({ ...f, symbol: v }))} />
        </div>

        <Field
          label="汇率（1 CNY = ? 灵）"
          value={form.exchange_rate}
          type="number"
          step="0.0001"
          min="0"
          onChange={(v) => setForm((f) => ({ ...f, exchange_rate: v }))}
          hint="修改汇率不影响已有余额"
        />

        <div className="grid grid-cols-2 gap-4">
          <Field label="最小充值（灵）" value={form.min_recharge} type="number" min="0" onChange={(v) => setForm((f) => ({ ...f, min_recharge: v }))} />
          <Field label="最大充值（灵，0=不限）" value={form.max_recharge} type="number" min="0" onChange={(v) => setForm((f) => ({ ...f, max_recharge: v }))} />
        </div>

        <div className="grid grid-cols-2 gap-4">
          <Field label="创作者收益费率（0~1）" value={form.creator_fee_rate} type="number" step="0.0001" min="0" max="1" onChange={(v) => setForm((f) => ({ ...f, creator_fee_rate: v }))} hint="平台抽成比例" />
          <Field label="提现手续费率（0~1）" value={form.withdrawal_fee_rate} type="number" step="0.0001" min="0" max="1" onChange={(v) => setForm((f) => ({ ...f, withdrawal_fee_rate: v }))} />
        </div>

        <div className="grid grid-cols-2 gap-4">
          <Field label="最小提现（灵）" value={form.min_withdrawal} type="number" min="0" onChange={(v) => setForm((f) => ({ ...f, min_withdrawal: v }))} />
          <Field label="自动批准阈值（灵，0=全手动）" value={form.withdrawal_auto_threshold} type="number" min="0" onChange={(v) => setForm((f) => ({ ...f, withdrawal_auto_threshold: v }))} hint="≤该值时自动批准" />
        </div>

        <div className="flex gap-6">
          <Toggle
            label="提现需人工审核"
            checked={form.withdrawal_require_approval}
            onChange={(v) => setForm((f) => ({ ...f, withdrawal_require_approval: v }))}
          />
          <Toggle
            label="访客可用灵付款"
            checked={form.visitor_pay_with_ling}
            onChange={(v) => setForm((f) => ({ ...f, visitor_pay_with_ling: v }))}
          />
        </div>

        {message && (
          <div className={`rounded-lg px-4 py-3 text-sm ${message.startsWith('✓') ? 'bg-green-50 text-green-700' : 'bg-red-50 text-red-600'}`}>
            {message}
          </div>
        )}

        <button
          type="submit"
          disabled={saving}
          className="flex items-center gap-2 bg-indigo-600 text-white px-5 py-2.5 rounded-lg font-medium hover:bg-indigo-700 disabled:opacity-50 transition"
        >
          {saving ? <Loader2 className="w-4 h-4 animate-spin" /> : <Save className="w-4 h-4" />}
          保存配置
        </button>
      </form>
    </div>
  );
}

function Field({
  label, value, onChange, type = 'text', step, min, max, hint,
}: {
  label: string; value: string; onChange: (v: string) => void;
  type?: string; step?: string; min?: string; max?: string; hint?: string;
}) {
  return (
    <div>
      <label className="block text-sm font-medium text-gray-700 mb-1">{label}</label>
      <input
        type={type}
        step={step}
        min={min}
        max={max}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-400"
      />
      {hint && <p className="text-xs text-gray-400 mt-0.5">{hint}</p>}
    </div>
  );
}

function Toggle({ label, checked, onChange }: { label: string; checked: boolean; onChange: (v: boolean) => void }) {
  return (
    <label className="flex items-center gap-2 cursor-pointer select-none">
      <div
        onClick={() => onChange(!checked)}
        className={`relative w-10 h-6 rounded-full transition ${checked ? 'bg-indigo-600' : 'bg-gray-300'}`}
      >
        <span
          className={`absolute top-0.5 left-0.5 w-5 h-5 bg-white rounded-full shadow transition-transform ${checked ? 'translate-x-4' : ''}`}
        />
      </div>
      <span className="text-sm text-gray-700">{label}</span>
    </label>
  );
}
