'use client';

import { useEffect, useState, useCallback } from 'react';
import { useRouter } from 'next/navigation';
import { api } from '@/lib/api';
import type { WalletInfo, LingConfig, WalletTransaction, ApiResponse } from '@/types';
import { Wallet, ArrowUpCircle, ArrowDownCircle, RefreshCw, Plus } from 'lucide-react';

const TX_TYPE_LABELS: Record<string, string> = {
  recharge: '充值',
  spend: '消费',
  refund: '退款',
  reward: '奖励',
  freeze: '冻结',
  unfreeze: '解冻',
  withdraw: '提现',
};

const TX_TYPE_STYLES: Record<string, string> = {
  recharge: 'text-green-600',
  spend: 'text-red-600',
  refund: 'text-blue-600',
  reward: 'text-purple-600',
  freeze: 'text-yellow-600',
  unfreeze: 'text-yellow-600',
  withdraw: 'text-orange-600',
};

function formatDate(d: string) {
  return new Date(d).toLocaleString('zh-CN', {
    year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit',
  });
}

export default function WalletPage() {
  const router = useRouter();
  const [wallet, setWallet] = useState<WalletInfo | null>(null);
  const [config, setConfig] = useState<LingConfig | null>(null);
  const [transactions, setTransactions] = useState<WalletTransaction[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const perPage = 20;

  const loadWallet = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.getMyWallet();
      if (res.data) {
        setWallet(res.data.wallet);
        setConfig(res.data.config);
      }
    } catch {
      // handled below
    } finally {
      setLoading(false);
    }
  }, []);

  const loadTxs = useCallback(async (p: number) => {
    try {
      const res = (await api.listMyWalletTransactions({ page: p, per_page: perPage })) as ApiResponse<WalletTransaction[]> & { meta?: { total: number } };
      setTransactions(res.data ?? []);
      setTotal(res.meta?.total ?? 0);
    } catch {
      // ignore
    }
  }, []);

  useEffect(() => {
    loadWallet();
  }, [loadWallet]);

  useEffect(() => {
    loadTxs(page);
  }, [page, loadTxs]);

  const symbol = config?.symbol || '灵';
  const totalPages = Math.ceil(total / perPage);

  return (
    <div className="max-w-3xl mx-auto py-8 px-4">
      <h1 className="text-2xl font-bold mb-6 flex items-center gap-2">
        <Wallet className="w-6 h-6 text-indigo-600" /> 我的钱包
      </h1>

      {/* Balance card */}
      {loading ? (
        <div className="animate-pulse bg-gray-100 rounded-2xl h-36 mb-6" />
      ) : wallet ? (
        <div className="bg-gradient-to-r from-indigo-600 to-purple-600 rounded-2xl p-6 text-white mb-6 shadow-lg">
          <p className="text-sm opacity-75 mb-1">当前余额</p>
          <p className="text-4xl font-bold mb-4">{wallet.balance.toLocaleString()} {symbol}</p>
          <div className="flex gap-6 text-sm opacity-80">
            <span>累计充值: {wallet.total_recharged.toLocaleString()}</span>
            <span>累计消费: {wallet.total_spent.toLocaleString()}</span>
          </div>
          <div className="mt-4 flex gap-3">
            <button
              onClick={() => router.push('/wallet/recharge')}
              className="bg-white text-indigo-600 px-4 py-2 rounded-lg text-sm font-medium flex items-center gap-1 hover:bg-indigo-50 transition"
            >
              <Plus className="w-4 h-4" /> 充值
            </button>
            <button
              onClick={loadWallet}
              className="bg-white/20 text-white px-4 py-2 rounded-lg text-sm font-medium flex items-center gap-1 hover:bg-white/30 transition"
            >
              <RefreshCw className="w-4 h-4" /> 刷新
            </button>
          </div>
        </div>
      ) : (
        <div className="text-center text-gray-500 py-12">无法加载钱包信息</div>
      )}

      {/* Transaction list */}
      <div className="bg-white rounded-xl border border-gray-200 overflow-hidden">
        <div className="px-4 py-3 border-b border-gray-100 font-medium text-gray-700">
          交易记录
        </div>
        {transactions.length === 0 ? (
          <div className="text-center text-gray-400 py-12">暂无交易记录</div>
        ) : (
          <ul className="divide-y divide-gray-100">
            {transactions.map((tx) => (
              <li key={tx.id} className="px-4 py-3 flex items-center justify-between">
                <div className="flex items-center gap-3">
                  {tx.amount > 0 ? (
                    <ArrowUpCircle className="w-5 h-5 text-green-500" />
                  ) : (
                    <ArrowDownCircle className="w-5 h-5 text-red-500" />
                  )}
                  <div>
                    <p className="text-sm font-medium text-gray-800">
                      {TX_TYPE_LABELS[tx.type] ?? tx.type}
                    </p>
                    <p className="text-xs text-gray-400">{tx.remark || '-'}</p>
                  </div>
                </div>
                <div className="text-right">
                  <p className={`text-sm font-semibold ${TX_TYPE_STYLES[tx.type] ?? 'text-gray-700'}`}>
                    {tx.amount > 0 ? '+' : ''}{tx.amount} {symbol}
                  </p>
                  <p className="text-xs text-gray-400">余额 {tx.balance_after}</p>
                  <p className="text-xs text-gray-300">{formatDate(tx.created_at)}</p>
                </div>
              </li>
            ))}
          </ul>
        )}
        {totalPages > 1 && (
          <div className="px-4 py-3 border-t flex items-center justify-between text-sm text-gray-500">
            <span>共 {total} 条</span>
            <div className="flex gap-2">
              <button
                onClick={() => setPage((p) => Math.max(1, p - 1))}
                disabled={page === 1}
                className="px-3 py-1 rounded border disabled:opacity-40"
              >
                上一页
              </button>
              <span className="px-2">{page} / {totalPages}</span>
              <button
                onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                disabled={page === totalPages}
                className="px-3 py-1 rounded border disabled:opacity-40"
              >
                下一页
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
