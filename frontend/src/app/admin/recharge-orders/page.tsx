'use client';

import { useState, useEffect, useCallback } from 'react';
import { api } from '@/lib/api';
import { centsToYuan } from '@/lib/money';
import type { RechargeOrder, ApiResponse } from '@/types';
import { Zap } from 'lucide-react';

const STATUS_OPTIONS = [
  { value: '', label: '全部状态' },
  { value: 'pending', label: '待支付' },
  { value: 'paid', label: '已支付' },
  { value: 'failed', label: '失败' },
  { value: 'cancelled', label: '已取消' },
];

const STATUS_STYLES: Record<string, string> = {
  pending: 'bg-yellow-100 text-yellow-700',
  paid: 'bg-green-100 text-green-700',
  failed: 'bg-red-100 text-red-700',
  cancelled: 'bg-gray-100 text-gray-500',
};

function fmt(d?: string) {
  if (!d) return '-';
  return new Date(d).toLocaleString('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' });
}

export default function AdminRechargeOrdersPage() {
  const [rows, setRows] = useState<RechargeOrder[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [status, setStatus] = useState('');
  const [loading, setLoading] = useState(true);
  const perPage = 20;

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = (await api.adminListRechargeOrders({ page, per_page: perPage, status: status || undefined })) as ApiResponse<RechargeOrder[]> & { meta?: { total: number } };
      setRows(res.data ?? []);
      setTotal(res.meta?.total ?? 0);
    } finally {
      setLoading(false);
    }
  }, [page, status]);

  useEffect(() => { load(); }, [load]);

  const totalPages = Math.ceil(total / perPage);

  return (
    <div className="max-w-6xl mx-auto py-8 px-4">
      <h1 className="text-2xl font-bold mb-6 flex items-center gap-2">
        <Zap className="w-6 h-6 text-yellow-500" /> 充值订单管理
      </h1>

      <div className="flex gap-2 mb-4">
        <select
          value={status}
          onChange={(e) => { setStatus(e.target.value); setPage(1); }}
          className="border border-gray-300 rounded-lg px-3 py-2 text-sm"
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
                {['订单号', '用户ID', '灵数量', '法币金额', '支付渠道', '创建时间', '支付时间', '状态'].map((h) => (
                  <th key={h} className="px-3 py-3 text-left font-medium text-gray-500 whitespace-nowrap">{h}</th>
                ))}
              </tr>
            </thead>
            <tbody className="bg-white divide-y divide-gray-100">
              {rows.map((o) => (
                <tr key={o.id} className="hover:bg-gray-50">
                  <td className="px-3 py-3 font-mono text-xs text-gray-600">{o.order_no}</td>
                  <td className="px-3 py-3 text-gray-500">{o.user_id}</td>
                  <td className="px-3 py-3 font-semibold text-indigo-600">{o.ling_amount.toLocaleString()}</td>
                  <td className="px-3 py-3">¥{centsToYuan(o.fiat_amount).toFixed(2)}</td>
                  <td className="px-3 py-3 text-gray-500">{o.payment_channel ?? '-'}</td>
                  <td className="px-3 py-3 text-gray-400 whitespace-nowrap">{fmt(o.created_at)}</td>
                  <td className="px-3 py-3 text-gray-400 whitespace-nowrap">{fmt(o.paid_at)}</td>
                  <td className="px-3 py-3">
                    <span className={`text-xs px-2 py-0.5 rounded-full font-medium ${STATUS_STYLES[o.status] ?? ''}`}>
                      {o.status}
                    </span>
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
    </div>
  );
}
