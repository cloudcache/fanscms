'use client';

import { useState, useEffect, useCallback } from 'react';
import { api } from '@/lib/api';
import { centsToYuan } from '@/lib/money';
import type { WithdrawalRequest, ApiResponse } from '@/types';
import { CheckCircle, XCircle, Clock, AlertCircle } from 'lucide-react';

const STATUS_OPTIONS = [
  { value: '', label: '全部状态' },
  { value: 'pending', label: '待审核' },
  { value: 'processing', label: '待打款' },
  { value: 'completed', label: '已完成' },
  { value: 'rejected', label: '已拒绝' },
];

const STATUS_STYLES: Record<string, string> = {
  pending: 'bg-yellow-100 text-yellow-700',
  approved: 'bg-blue-100 text-blue-700',
  rejected: 'bg-red-100 text-red-700',
  processing: 'bg-purple-100 text-purple-700',
  completed: 'bg-green-100 text-green-700',
};

function fmt(d?: string) {
  if (!d) return '-';
  return new Date(d).toLocaleString('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' });
}

export default function AdminWithdrawalsPage() {
  const [rows, setRows] = useState<WithdrawalRequest[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [status, setStatus] = useState('');
  const [loading, setLoading] = useState(true);
  const [actionId, setActionId] = useState<number | null>(null);
  const [rejectNote, setRejectNote] = useState('');
  const [rejectTarget, setRejectTarget] = useState<number | null>(null);
  const [payTarget, setPayTarget] = useState<number | null>(null);
  const [payoutRef, setPayoutRef] = useState('');
  const [payoutProof, setPayoutProof] = useState('');
  const perPage = 20;

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = (await api.adminListWithdrawals({ page, per_page: perPage, status: status || undefined })) as ApiResponse<WithdrawalRequest[]> & { meta?: { total: number } };
      setRows(res.data ?? []);
      setTotal(res.meta?.total ?? 0);
    } finally {
      setLoading(false);
    }
  }, [page, status]);

  useEffect(() => { load(); }, [load]);

  const approve = async (id: number) => {
    if (!confirm('确认批准该提现申请？')) return;
    setActionId(id);
    try {
      await api.adminApproveWithdrawal(id);
      load();
    } catch (err: unknown) {
      alert(err instanceof Error ? err.message : '操作失败');
    } finally {
      setActionId(null);
    }
  };

  const reject = async () => {
    if (rejectTarget === null) return;
    setActionId(rejectTarget);
    try {
      await api.adminRejectWithdrawal(rejectTarget, rejectNote);
      setRejectTarget(null);
      setRejectNote('');
      load();
    } catch (err: unknown) {
      alert(err instanceof Error ? err.message : '操作失败');
    } finally {
      setActionId(null);
    }
  };

  const markPaid = async () => {
    if (payTarget === null) return;
    if (!payoutRef.trim()) { alert('请填写打款凭证号'); return; }
    setActionId(payTarget);
    try {
      await api.adminMarkWithdrawalPaid(payTarget, payoutRef.trim(), payoutProof.trim());
      setPayTarget(null);
      setPayoutRef('');
      setPayoutProof('');
      load();
    } catch (err: unknown) {
      alert(err instanceof Error ? err.message : '操作失败');
    } finally {
      setActionId(null);
    }
  };

  const totalPages = Math.ceil(total / perPage);

  return (
    <div className="max-w-6xl mx-auto py-8 px-4">
      <h1 className="text-2xl font-bold mb-6 flex items-center gap-2">
        <AlertCircle className="w-6 h-6 text-orange-500" /> 提现审核管理
      </h1>

      {/* Filters */}
      <div className="flex gap-2 mb-4">
        <select
          value={status}
          onChange={(e) => { setStatus(e.target.value); setPage(1); }}
          className="border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-indigo-400"
        >
          {STATUS_OPTIONS.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}
        </select>
      </div>

      {loading ? (
        <div className="text-center py-16 text-gray-400">加载中…</div>
      ) : rows.length === 0 ? (
        <div className="text-center py-16 text-gray-400">暂无数据</div>
      ) : (
        <div className="overflow-x-auto rounded-xl border border-gray-200">
          <table className="min-w-full divide-y divide-gray-200 text-sm">
            <thead className="bg-gray-50">
              <tr>
                {['创作者', '站点', '提现灵数', '实到金额', '收款信息', '申请时间', '状态', '操作'].map((h) => (
                  <th key={h} className="px-3 py-3 text-left font-medium text-gray-500 whitespace-nowrap">{h}</th>
                ))}
              </tr>
            </thead>
            <tbody className="bg-white divide-y divide-gray-100">
              {rows.map((w) => (
                <tr key={w.id} className="hover:bg-gray-50">
                  <td className="px-3 py-3">{w.creator_username ?? w.creator_id}</td>
                  <td className="px-3 py-3 text-gray-500">{w.tenant_slug ?? '-'}</td>
                  <td className="px-3 py-3 font-semibold">{w.ling_amount.toLocaleString()} 灵</td>
                  <td className="px-3 py-3">¥{centsToYuan(w.fiat_amount_net).toFixed(2)}</td>
                  <td className="px-3 py-3 text-xs text-gray-500 max-w-[120px] truncate">
                    {w.payment_channel && <span className="mr-1 font-medium">{w.payment_channel}</span>}
                    {w.payment_account}
                  </td>
                  <td className="px-3 py-3 text-gray-400 whitespace-nowrap">{fmt(w.created_at)}</td>
                  <td className="px-3 py-3">
                    <span className={`text-xs px-2 py-0.5 rounded-full font-medium ${STATUS_STYLES[w.status] ?? ''}`}>
                      {w.status}
                      {w.auto_approved && ' ✓自动'}
                    </span>
                  </td>
                  <td className="px-3 py-3">
                    {w.status === 'pending' && (
                      <div className="flex gap-1">
                        <button
                          onClick={() => approve(w.id)}
                          disabled={actionId === w.id}
                          className="flex items-center gap-1 text-xs text-green-600 hover:text-green-800 disabled:opacity-50"
                        >
                          <CheckCircle className="w-4 h-4" /> 批准
                        </button>
                        <button
                          onClick={() => setRejectTarget(w.id)}
                          disabled={actionId === w.id}
                          className="flex items-center gap-1 text-xs text-red-600 hover:text-red-800 disabled:opacity-50 ml-2"
                        >
                          <XCircle className="w-4 h-4" /> 拒绝
                        </button>
                      </div>
                    )}
                    {w.status === 'processing' && (
                      <div className="flex gap-1">
                        <button
                          onClick={() => setPayTarget(w.id)}
                          disabled={actionId === w.id}
                          className="flex items-center gap-1 text-xs text-indigo-600 hover:text-indigo-800 disabled:opacity-50"
                        >
                          <CheckCircle className="w-4 h-4" /> 确认打款
                        </button>
                        <button
                          onClick={() => setRejectTarget(w.id)}
                          disabled={actionId === w.id}
                          className="flex items-center gap-1 text-xs text-red-600 hover:text-red-800 disabled:opacity-50 ml-2"
                        >
                          <XCircle className="w-4 h-4" /> 拒绝
                        </button>
                      </div>
                    )}
                    {w.status !== 'pending' && w.status !== 'processing' && (
                      <span className="text-gray-300 text-xs flex items-center gap-1">
                        <Clock className="w-3 h-3" /> {fmt(w.processed_at)}
                      </span>
                    )}
                    {w.status === 'completed' && w.payout_reference && (
                      <span className="block text-xs text-gray-400 mt-1">凭证 {w.payout_reference}</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {totalPages > 1 && (
        <div className="flex items-center justify-between mt-4 text-sm text-gray-500">
          <span>共 {total} 条</span>
          <div className="flex gap-2">
            <button onClick={() => setPage((p) => Math.max(1, p - 1))} disabled={page === 1} className="px-3 py-1 rounded border disabled:opacity-40">上一页</button>
            <span>{page} / {totalPages}</span>
            <button onClick={() => setPage((p) => Math.min(totalPages, p + 1))} disabled={page === totalPages} className="px-3 py-1 rounded border disabled:opacity-40">下一页</button>
          </div>
        </div>
      )}

      {/* Mark-paid modal */}
      {payTarget !== null && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50">
          <div className="bg-white rounded-xl shadow-xl p-6 w-full max-w-md">
            <h3 className="font-semibold text-lg mb-3">确认已打款</h3>
            <input
              value={payoutRef}
              onChange={(e) => setPayoutRef(e.target.value)}
              placeholder="打款凭证号（银行流水 / Stripe transfer id，必填）"
              className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm mb-3 focus:outline-none focus:ring-2 focus:ring-indigo-400"
            />
            <textarea
              value={payoutProof}
              onChange={(e) => setPayoutProof(e.target.value)}
              placeholder="打款凭证链接或备注（可选）"
              className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm h-20 resize-none focus:outline-none focus:ring-2 focus:ring-indigo-400"
            />
            <p className="text-xs text-gray-400 mt-2">确认后将结算冻结的灵并标记为已完成，请确保款项已真实打出。</p>
            <div className="flex gap-3 mt-4 justify-end">
              <button
                onClick={() => { setPayTarget(null); setPayoutRef(''); setPayoutProof(''); }}
                className="px-4 py-2 text-sm text-gray-600 hover:bg-gray-100 rounded-lg"
              >
                取消
              </button>
              <button
                onClick={markPaid}
                disabled={actionId !== null || !payoutRef.trim()}
                className="px-4 py-2 text-sm bg-indigo-600 text-white rounded-lg hover:bg-indigo-700 disabled:opacity-50"
              >
                确认打款
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Reject modal */}
      {rejectTarget !== null && (
        <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50">
          <div className="bg-white rounded-xl shadow-xl p-6 w-full max-w-md">
            <h3 className="font-semibold text-lg mb-3">拒绝提现申请</h3>
            <textarea
              value={rejectNote}
              onChange={(e) => setRejectNote(e.target.value)}
              placeholder="拒绝理由（可选）"
              className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm h-24 resize-none focus:outline-none focus:ring-2 focus:ring-indigo-400"
            />
            <div className="flex gap-3 mt-4 justify-end">
              <button
                onClick={() => { setRejectTarget(null); setRejectNote(''); }}
                className="px-4 py-2 text-sm text-gray-600 hover:bg-gray-100 rounded-lg"
              >
                取消
              </button>
              <button
                onClick={reject}
                disabled={actionId !== null}
                className="px-4 py-2 text-sm bg-red-600 text-white rounded-lg hover:bg-red-700 disabled:opacity-50"
              >
                确认拒绝
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
