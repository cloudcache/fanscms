'use client';

import { useEffect, useState, useCallback } from 'react';
import { api } from '@/lib/api';
import type { CreatorEarnings, EarningRecord, WithdrawalRequest, ApiResponse } from '@/types';
import { TrendingUp, Banknote, Clock, CheckCircle, XCircle } from 'lucide-react';

const STATUS_LABELS: Record<string, string> = {
  pending: '待审核',
  approved: '已批准',
  rejected: '已拒绝',
  processing: '处理中',
  completed: '已完成',
};

const STATUS_STYLES: Record<string, string> = {
  pending: 'bg-yellow-100 text-yellow-700',
  approved: 'bg-blue-100 text-blue-700',
  rejected: 'bg-red-100 text-red-700',
  processing: 'bg-purple-100 text-purple-700',
  completed: 'bg-green-100 text-green-700',
};

function fmt(d: string) {
  return new Date(d).toLocaleDateString('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit' });
}

export default function CreatorEarningsPage() {
  const [earnings, setEarnings] = useState<CreatorEarnings | null>(null);
  const [config, setConfig] = useState<Record<string, number | boolean>>({});
  const [records, setRecords] = useState<EarningRecord[]>([]);
  const [withdrawals, setWithdrawals] = useState<WithdrawalRequest[]>([]);
  const [tab, setTab] = useState<'records' | 'withdrawals'>('records');
  const [loading, setLoading] = useState(true);

  // Withdrawal form
  const [lingAmt, setLingAmt] = useState('');
  const [payChannel, setPayChannel] = useState('');
  const [payAccount, setPayAccount] = useState('');
  const [withdrawing, setWithdrawing] = useState(false);
  const [wError, setWError] = useState('');
  const [wSuccess, setWSuccess] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [earnRes, recRes, wdRes] = await Promise.all([
        api.creatorGetEarnings(),
        api.creatorListEarningRecords({ page: 1, per_page: 50 }),
        api.creatorListWithdrawals({ page: 1, per_page: 50 }),
      ]);
      if (earnRes.data) {
        setEarnings(earnRes.data.earnings);
        setConfig(earnRes.data.config as Record<string, number | boolean>);
      }
      setRecords((recRes as ApiResponse<EarningRecord[]>).data ?? []);
      setWithdrawals((wdRes as ApiResponse<WithdrawalRequest[]>).data ?? []);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { load(); }, [load]);

  const handleWithdraw = async (e: React.FormEvent) => {
    e.preventDefault();
    setWError('');
    setWSuccess('');
    const amount = Number(lingAmt);
    const min = Number(config.min_withdrawal) || 0;
    if (!amount || amount < 1) { setWError('请输入提现数量'); return; }
    if (min > 0 && amount < min) { setWError(`最小提现 ${min} 灵`); return; }

    setWithdrawing(true);
    try {
      await api.creatorCreateWithdrawal({
        ling_amount: amount,
        payment_channel: payChannel || undefined,
        payment_account: payAccount || undefined,
      });
      setWSuccess('提现申请已提交！');
      setLingAmt('');
      setPayChannel('');
      setPayAccount('');
      load();
    } catch (err: unknown) {
      setWError(err instanceof Error ? err.message : '提现失败');
    } finally {
      setWithdrawing(false);
    }
  };

  if (loading) return <div className="text-center py-20 text-gray-400">加载中…</div>;

  const minWithdraw = Number(config.min_withdrawal) || 0;
  const feeRate = Number(config.withdrawal_fee_rate) || 0;
  const rate = Number(config.exchange_rate) || 1;
  const lingAmtNum = Number(lingAmt);
  const fiatGross = lingAmtNum > 0 ? (lingAmtNum / rate).toFixed(2) : null;
  const fiatFee = fiatGross ? (Number(fiatGross) * feeRate).toFixed(2) : null;
  const fiatNet = fiatGross && fiatFee ? (Number(fiatGross) - Number(fiatFee)).toFixed(2) : null;

  return (
    <div className="max-w-3xl mx-auto py-8 px-4">
      <h1 className="text-2xl font-bold mb-6 flex items-center gap-2">
        <TrendingUp className="w-6 h-6 text-emerald-600" /> 收益中心
      </h1>

      {/* Stats */}
      {earnings && (
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 mb-8">
          {[
            { label: '总收益', value: earnings.total_earned_ling, color: 'text-emerald-600' },
            { label: '可提现', value: earnings.available_ling, color: 'text-indigo-600' },
            { label: '冻结中', value: earnings.frozen_ling, color: 'text-yellow-600' },
            { label: '已提现', value: earnings.total_withdrawn_ling, color: 'text-gray-500' },
          ].map((s) => (
            <div key={s.label} className="bg-white border border-gray-200 rounded-xl p-4">
              <p className="text-xs text-gray-500 mb-1">{s.label}</p>
              <p className={`text-xl font-bold ${s.color}`}>{s.value.toLocaleString()}</p>
            </div>
          ))}
        </div>
      )}

      {/* Withdrawal form */}
      <div className="bg-white border border-gray-200 rounded-xl p-5 mb-6">
        <h2 className="font-semibold text-gray-800 mb-4 flex items-center gap-2">
          <Banknote className="w-5 h-5 text-indigo-500" /> 申请提现
        </h2>
        <form onSubmit={handleWithdraw} className="space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label className="block text-sm font-medium text-gray-700 mb-1">
                提现数量（灵）{minWithdraw > 0 && <span className="text-gray-400 font-normal ml-1">最小 {minWithdraw}</span>}
              </label>
              <input
                type="number"
                min={minWithdraw || 1}
                value={lingAmt}
                onChange={(e) => setLingAmt(e.target.value)}
                className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-400"
                placeholder="输入提现灵数量"
              />
              {fiatGross && (
                <p className="text-xs text-gray-400 mt-1">
                  约 ¥{fiatGross} (手续费 {(feeRate * 100).toFixed(1)}% = ¥{fiatFee})，实到 ¥{fiatNet}
                </p>
              )}
            </div>
            <div>
              <label className="block text-sm font-medium text-gray-700 mb-1">收款渠道</label>
              <input
                type="text"
                value={payChannel}
                onChange={(e) => setPayChannel(e.target.value)}
                placeholder="如：alipay / bank"
                className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-400"
              />
            </div>
          </div>
          <div>
            <label className="block text-sm font-medium text-gray-700 mb-1">收款账户</label>
            <input
              type="text"
              value={payAccount}
              onChange={(e) => setPayAccount(e.target.value)}
              placeholder="填写收款账号（支付宝账号、银行卡等）"
              className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-400"
            />
          </div>
          {wError && <p className="text-sm text-red-600">{wError}</p>}
          {wSuccess && <p className="text-sm text-green-600">{wSuccess}</p>}
          <button
            type="submit"
            disabled={withdrawing || !lingAmt}
            className="bg-indigo-600 text-white px-5 py-2 rounded-lg text-sm font-medium hover:bg-indigo-700 disabled:opacity-50 transition"
          >
            {withdrawing ? '提交中…' : '提交提现申请'}
          </button>
        </form>
      </div>

      {/* Tabs */}
      <div className="flex gap-1 mb-4 border-b border-gray-200">
        {(['records', 'withdrawals'] as const).map((t) => (
          <button
            key={t}
            onClick={() => setTab(t)}
            className={`px-4 py-2 text-sm font-medium border-b-2 transition ${
              tab === t ? 'border-indigo-600 text-indigo-700' : 'border-transparent text-gray-500 hover:text-gray-700'
            }`}
          >
            {t === 'records' ? '收益明细' : '提现记录'}
          </button>
        ))}
      </div>

      {tab === 'records' && (
        records.length === 0 ? (
          <div className="text-center text-gray-400 py-12">暂无收益记录</div>
        ) : (
          <ul className="space-y-2">
            {records.map((r) => (
              <li key={r.id} className="bg-white border border-gray-100 rounded-lg px-4 py-3 flex justify-between items-center">
                <div>
                  <p className="text-sm font-medium text-gray-800">{r.remark || r.type}</p>
                  <p className="text-xs text-gray-400">{fmt(r.created_at)}</p>
                </div>
                <div className="text-right">
                  <p className="text-sm font-semibold text-emerald-600">+{r.amount} 灵</p>
                  <p className="text-xs text-gray-400">手续费 {r.platform_fee} 灵</p>
                </div>
              </li>
            ))}
          </ul>
        )
      )}

      {tab === 'withdrawals' && (
        withdrawals.length === 0 ? (
          <div className="text-center text-gray-400 py-12">暂无提现记录</div>
        ) : (
          <ul className="space-y-2">
            {withdrawals.map((w) => (
              <li key={w.id} className="bg-white border border-gray-100 rounded-lg px-4 py-3 flex justify-between items-center">
                <div className="flex items-center gap-3">
                  {w.status === 'completed' ? (
                    <CheckCircle className="w-5 h-5 text-green-500" />
                  ) : w.status === 'rejected' ? (
                    <XCircle className="w-5 h-5 text-red-500" />
                  ) : (
                    <Clock className="w-5 h-5 text-yellow-500" />
                  )}
                  <div>
                    <p className="text-sm font-medium text-gray-800">{w.ling_amount.toLocaleString()} 灵</p>
                    <p className="text-xs text-gray-400">
                      实到 ¥{w.fiat_amount_net.toFixed(2)} · {fmt(w.created_at)}
                    </p>
                    {w.admin_note && <p className="text-xs text-red-500">{w.admin_note}</p>}
                  </div>
                </div>
                <span className={`text-xs px-2 py-0.5 rounded-full font-medium ${STATUS_STYLES[w.status] ?? ''}`}>
                  {STATUS_LABELS[w.status] ?? w.status}
                  {w.auto_approved && ' (自动)'}
                </span>
              </li>
            ))}
          </ul>
        )
      )}
    </div>
  );
}
