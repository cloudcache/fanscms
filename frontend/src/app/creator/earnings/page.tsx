'use client';

import { useEffect, useState, useCallback } from 'react';
import { api } from '@/lib/api';
import { centsToYuan } from '@/lib/money';
import type { CreatorEarnings, EarningRecord, WithdrawalRequest, ApiResponse } from '@/types';
import {
  Wallet,
  Banknote,
  Clock,
  CheckCircle,
  XCircle,
  ArrowDownToLine,
  TrendingUp,
  Info,
} from 'lucide-react';

// ── helpers ───────────────────────────────────────────────────────────────────

const WITHDRAWAL_STATUS_LABELS: Record<string, string> = {
  pending: '待审核',
  approved: '已批准',
  rejected: '已拒绝',
  processing: '处理中',
  completed: '已完成',
};

const WITHDRAWAL_STATUS_STYLES: Record<string, string> = {
  pending: 'bg-amber-50 text-amber-700 border-amber-200',
  approved: 'bg-blue-50 text-blue-700 border-blue-200',
  rejected: 'bg-red-50 text-red-600 border-red-200',
  processing: 'bg-purple-50 text-purple-700 border-purple-200',
  completed: 'bg-green-50 text-green-700 border-green-200',
};

const RECORD_TYPE_LABELS: Record<string, string> = {
  subscription: '订阅收入',
  single_purchase: '单篇购买',
  tip: '打赏',
  refund: '退款',
  bonus: '奖励',
  withdrawal: '提现',
};

function fmtDate(d: string) {
  return new Date(d).toLocaleDateString('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit' });
}

// ── page ──────────────────────────────────────────────────────────────────────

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
  const [showWithdrawForm, setShowWithdrawForm] = useState(false);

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
      setShowWithdrawForm(false);
      setTab('withdrawals');
      load();
    } catch (err: unknown) {
      setWError(err instanceof Error ? err.message : '提现失败');
    } finally {
      setWithdrawing(false);
    }
  };

  const minWithdraw = Number(config.min_withdrawal) || 0;
  const feeRate = Number(config.withdrawal_fee_rate) || 0;
  const rate = Number(config.exchange_rate) || 1;
  const lingAmtNum = Number(lingAmt);
  const fiatGross = lingAmtNum > 0 ? (lingAmtNum / rate).toFixed(2) : null;
  const fiatFee = fiatGross ? (Number(fiatGross) * feeRate).toFixed(2) : null;
  const fiatNet = fiatGross && fiatFee ? (Number(fiatGross) - Number(fiatFee)).toFixed(2) : null;

  if (loading) {
    return (
      <div className="max-w-3xl space-y-4">
        {[...Array(4)].map((_, i) => (
          <div key={i} className="bg-white rounded-xl border border-border h-24 animate-pulse" />
        ))}
      </div>
    );
  }

  // 变现闭环上游入口：未配置任何订阅方案 → 余额必为零 → 提示创建订阅。
  // 这一行避免了"看到 0 不知道从哪开始挣"的死胡同。
  const showOnboardingHint =
    earnings && earnings.total_earned_ling === 0 && records.length === 0 && withdrawals.length === 0;

  return (
    <div className="max-w-3xl space-y-6">
      <h1 className="text-2xl font-bold text-text">收益中心</h1>

      {showOnboardingHint && (
        <div className="bg-amber-50 border border-amber-200 rounded-xl p-4 flex items-start gap-3">
          <Info size={18} className="text-amber-600 mt-0.5 shrink-0" />
          <div className="flex-1 text-sm">
            <p className="text-text font-medium mb-1">还没有收益记录</p>
            <p className="text-text-secondary mb-2">
              收益的源头是 <strong>订阅方案</strong> 与 <strong>付费内容</strong>。
              先在订阅方案里设置好读者付费规则，开通后系统会自动结算到你的余额。
            </p>
            <a
              href="/creator/visitor-plans"
              className="inline-flex items-center gap-1 text-sm font-medium text-amber-700 hover:underline"
            >
              前往订阅方案 →
            </a>
          </div>
        </div>
      )}

      {/* ── 余额卡片 ──────────────────────────────────────────────────────── */}
      {earnings && (
        <div className="bg-white rounded-xl border border-border overflow-hidden">
          {/* Primary balance */}
          <div className="px-6 py-5 bg-gradient-to-r from-primary/5 to-transparent border-b border-border">
            <div className="flex items-start justify-between">
              <div>
                <p className="text-sm text-text-muted mb-1 flex items-center gap-1">
                  <Wallet size={14} />
                  可提现余额
                </p>
                <p className="text-4xl font-bold text-primary">{earnings.available_ling.toLocaleString()}</p>
                <p className="text-xs text-text-muted mt-1">灵（平台积分）</p>
              </div>
              <button
                onClick={() => setShowWithdrawForm(!showWithdrawForm)}
                className="flex items-center gap-2 px-4 py-2 bg-primary text-white text-sm font-semibold rounded-lg hover:bg-primary-hover transition-colors"
              >
                <ArrowDownToLine size={15} />
                申请提现
              </button>
            </div>
          </div>

          {/* Secondary stats */}
          <div className="grid grid-cols-3 divide-x divide-border">
            {[
              { label: '总收益', value: earnings.total_earned_ling, icon: TrendingUp, color: 'text-green-600' },
              { label: '冻结中', value: earnings.frozen_ling, icon: Clock, color: 'text-amber-600' },
              { label: '已提现', value: earnings.total_withdrawn_ling, icon: CheckCircle, color: 'text-text-muted' },
            ].map((s) => {
              const Icon = s.icon;
              return (
                <div key={s.label} className="px-5 py-4 text-center">
                  <p className="text-xs text-text-muted mb-1 flex items-center justify-center gap-1">
                    <Icon size={12} />
                    {s.label}
                  </p>
                  <p className={`text-lg font-bold ${s.color}`}>{s.value.toLocaleString()}</p>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {/* ── 提现表单 (collapsible) ────────────────────────────────────────── */}
      {showWithdrawForm && (
        <div className="bg-white rounded-xl border border-border p-6">
          <h2 className="font-semibold text-text mb-4 flex items-center gap-2">
            <Banknote size={18} className="text-primary" />
            申请提现
          </h2>
          <form onSubmit={handleWithdraw} className="space-y-4">
            <div className="grid sm:grid-cols-2 gap-4">
              <div>
                <label className="block text-sm font-medium text-text mb-1.5">
                  提现数量（灵）
                  {minWithdraw > 0 && (
                    <span className="text-text-muted font-normal ml-1 text-xs">最小 {minWithdraw}</span>
                  )}
                </label>
                <input
                  type="number"
                  min={minWithdraw || 1}
                  value={lingAmt}
                  onChange={(e) => setLingAmt(e.target.value)}
                  className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary transition-colors"
                  placeholder="输入提现灵数量"
                />
                {fiatGross && (
                  <p className="text-xs text-text-muted mt-1.5 flex items-center gap-1">
                    <Info size={11} />
                    约 ¥{fiatGross}，手续费 {(feeRate * 100).toFixed(1)}% = ¥{fiatFee}，实到 <strong>¥{fiatNet}</strong>
                  </p>
                )}
              </div>
              <div>
                <label className="block text-sm font-medium text-text mb-1.5">收款渠道</label>
                <input
                  type="text"
                  value={payChannel}
                  onChange={(e) => setPayChannel(e.target.value)}
                  placeholder="如：alipay / bank"
                  className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary transition-colors"
                />
              </div>
            </div>
            <div>
              <label className="block text-sm font-medium text-text mb-1.5">收款账户</label>
              <input
                type="text"
                value={payAccount}
                onChange={(e) => setPayAccount(e.target.value)}
                placeholder="支付宝账号 / 银行卡号"
                className="w-full h-10 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary transition-colors"
              />
            </div>
            {wError && <p className="text-sm text-red-600">{wError}</p>}
            {wSuccess && <p className="text-sm text-green-600">{wSuccess}</p>}
            <div className="flex gap-3 pt-1">
              <button
                type="submit"
                disabled={withdrawing || !lingAmt}
                className="inline-flex items-center gap-2 px-5 py-2.5 bg-primary text-white text-sm font-semibold rounded-lg hover:bg-primary-hover disabled:opacity-50 transition-colors"
              >
                {withdrawing ? (
                  <>
                    <span className="w-4 h-4 border-2 border-white border-t-transparent rounded-full animate-spin" />
                    提交中…
                  </>
                ) : '提交提现申请'}
              </button>
              <button
                type="button"
                onClick={() => setShowWithdrawForm(false)}
                className="px-4 py-2.5 text-sm text-text-secondary border border-border rounded-lg hover:bg-bg-secondary transition-colors"
              >
                取消
              </button>
            </div>
          </form>
        </div>
      )}

      {/* ── 明细 / 提现记录 tab ───────────────────────────────────────────── */}
      <div className="bg-white rounded-xl border border-border overflow-hidden">
        <div className="flex border-b border-border px-1 pt-1">
          {(['records', 'withdrawals'] as const).map((t) => (
            <button
              key={t}
              onClick={() => setTab(t)}
              className={`px-5 py-2.5 text-sm font-medium rounded-t-lg transition-colors ${
                tab === t
                  ? 'text-primary border-b-2 border-primary -mb-px bg-white'
                  : 'text-text-secondary hover:text-text'
              }`}
            >
              {t === 'records' ? '收益明细' : `提现记录${withdrawals.length > 0 ? ` (${withdrawals.length})` : ''}`}
            </button>
          ))}
        </div>

        {/* Records */}
        {tab === 'records' && (
          records.length === 0 ? (
            <div className="py-16 text-center text-text-muted text-sm">暂无收益记录</div>
          ) : (
            <ul className="divide-y divide-border-light">
              {records.map((r) => (
                <li key={r.id} className="px-5 py-3.5 flex items-center justify-between hover:bg-bg-secondary transition-colors">
                  <div>
                    <p className="text-sm font-medium text-text">
                      {RECORD_TYPE_LABELS[r.type] ?? r.type}
                      {r.remark && <span className="text-text-muted font-normal ml-1.5">· {r.remark}</span>}
                    </p>
                    <p className="text-xs text-text-muted mt-0.5">{fmtDate(r.created_at)}</p>
                  </div>
                  <div className="text-right shrink-0 ml-4">
                    <p className="text-sm font-semibold text-green-600">+{r.amount} 灵</p>
                    {r.platform_fee > 0 && (
                      <p className="text-xs text-text-muted">手续费 {r.platform_fee} 灵</p>
                    )}
                  </div>
                </li>
              ))}
            </ul>
          )
        )}

        {/* Withdrawals */}
        {tab === 'withdrawals' && (
          withdrawals.length === 0 ? (
            <div className="py-16 text-center text-text-muted text-sm">暂无提现记录</div>
          ) : (
            <ul className="divide-y divide-border-light">
              {withdrawals.map((w) => (
                <li key={w.id} className="px-5 py-3.5 flex items-center justify-between hover:bg-bg-secondary transition-colors">
                  <div className="flex items-center gap-3">
                    {w.status === 'completed' ? (
                      <CheckCircle size={18} className="text-green-500 shrink-0" />
                    ) : w.status === 'rejected' ? (
                      <XCircle size={18} className="text-red-500 shrink-0" />
                    ) : (
                      <Clock size={18} className="text-amber-500 shrink-0" />
                    )}
                    <div>
                      <p className="text-sm font-medium text-text">{w.ling_amount.toLocaleString()} 灵</p>
                      <p className="text-xs text-text-muted">
                        实到 ¥{centsToYuan(w.fiat_amount_net).toFixed(2)} · {fmtDate(w.created_at)}
                      </p>
                      {w.admin_note && (
                        <p className="text-xs text-red-500 mt-0.5">{w.admin_note}</p>
                      )}
                    </div>
                  </div>
                  <span
                    className={`text-xs px-2 py-0.5 rounded-full font-medium border shrink-0 ${
                      WITHDRAWAL_STATUS_STYLES[w.status] ?? 'bg-bg-secondary text-text-secondary border-border'
                    }`}
                  >
                    {WITHDRAWAL_STATUS_LABELS[w.status] ?? w.status}
                    {w.auto_approved && ' · 自动'}
                  </span>
                </li>
              ))}
            </ul>
          )
        )}
      </div>
    </div>
  );
}
