'use client';

import { useState, useEffect, useCallback } from 'react';
import { api } from '@/lib/api';
import type { WalletInfo, ApiResponse } from '@/types';
import { Wallet, Search } from 'lucide-react';

function fmt(d: string) {
  return new Date(d).toLocaleDateString('zh-CN');
}

export default function AdminWalletsPage() {
  const [rows, setRows] = useState<WalletInfo[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [search, setSearch] = useState('');
  const [loading, setLoading] = useState(true);
  const perPage = 20;

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = (await api.adminListWallets({ page, per_page: perPage, search: search || undefined })) as ApiResponse<WalletInfo[]> & { meta?: { total: number } };
      setRows(res.data ?? []);
      setTotal(res.meta?.total ?? 0);
    } finally {
      setLoading(false);
    }
  }, [page, search]);

  useEffect(() => { load(); }, [load]);

  const totalPages = Math.ceil(total / perPage);

  return (
    <div className="max-w-5xl mx-auto py-8 px-4">
      <h1 className="text-2xl font-bold mb-6 flex items-center gap-2">
        <Wallet className="w-6 h-6 text-indigo-600" /> 用户钱包管理
      </h1>

      {/* Search */}
      <div className="flex gap-2 mb-4">
        <div className="relative flex-1 max-w-xs">
          <Search className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-gray-400" />
          <input
            value={search}
            onChange={(e) => { setSearch(e.target.value); setPage(1); }}
            placeholder="搜索用户名或邮箱"
            className="w-full pl-9 pr-3 py-2 border border-gray-300 rounded-lg text-sm focus:outline-none focus:ring-2 focus:ring-indigo-400"
          />
        </div>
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
                {['ID', '用户名', '邮箱', '余额（灵）', '总充值', '总消费', '更新时间'].map((h) => (
                  <th key={h} className="px-4 py-3 text-left font-medium text-gray-500">{h}</th>
                ))}
              </tr>
            </thead>
            <tbody className="bg-white divide-y divide-gray-100">
              {rows.map((w) => (
                <tr key={w.id} className="hover:bg-gray-50 transition">
                  <td className="px-4 py-3 text-gray-500">{w.user_id}</td>
                  <td className="px-4 py-3 font-medium">{w.username ?? '-'}</td>
                  <td className="px-4 py-3 text-gray-500">{w.email ?? '-'}</td>
                  <td className="px-4 py-3 font-semibold text-indigo-600">{w.balance.toLocaleString()}</td>
                  <td className="px-4 py-3 text-green-600">{w.total_recharged.toLocaleString()}</td>
                  <td className="px-4 py-3 text-red-500">{w.total_spent.toLocaleString()}</td>
                  <td className="px-4 py-3 text-gray-400">{fmt(w.updated_at)}</td>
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
            <span className="px-2">{page} / {totalPages}</span>
            <button onClick={() => setPage((p) => Math.min(totalPages, p + 1))} disabled={page === totalPages} className="px-3 py-1 rounded border disabled:opacity-40">下一页</button>
          </div>
        </div>
      )}
    </div>
  );
}
