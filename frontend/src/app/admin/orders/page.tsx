'use client';

import { useState, useEffect, useCallback } from 'react';
import { api } from '@/lib/api';
import { centsToYuan } from '@/lib/money';
import type { Order, ApiResponse } from '@/types';
import {
  Search,
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  ChevronUp,
  ShoppingCart,
} from 'lucide-react';

const STATUS_OPTIONS = [
  { value: '', label: '全部状态' },
  { value: 'pending', label: '待支付' },
  { value: 'paid', label: '已支付' },
  { value: 'failed', label: '失败' },
  { value: 'cancelled', label: '已取消' },
  { value: 'refunded', label: '已退款' },
];

const STATUS_STYLES: Record<string, string> = {
  pending: 'bg-yellow-100 text-yellow-700',
  paid: 'bg-green-100 text-green-700',
  failed: 'bg-red-100 text-red-600',
  cancelled: 'bg-gray-100 text-gray-600',
  refunded: 'bg-blue-100 text-blue-700',
};

const STATUS_LABELS: Record<string, string> = {
  pending: '待支付',
  paid: '已支付',
  failed: '失败',
  cancelled: '已取消',
  refunded: '已退款',
};

const CURRENCY_SYMBOLS: Record<string, string> = {
  CNY: '¥',
  USD: '$',
};

function formatDate(dateStr?: string) {
  if (!dateStr) return '-';
  const d = new Date(dateStr);
  return d.toLocaleDateString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function OrderStatusBadge({ status }: { status: string }) {
  return (
    <span
      className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${
        STATUS_STYLES[status] || 'bg-gray-100 text-gray-600'
      }`}
    >
      {STATUS_LABELS[status] || status}
    </span>
  );
}

function OrderDetail({ order }: { order: Order }) {
  const [refunding, setRefunding] = useState(false);
  const [refundError, setRefundError] = useState('');

  const handleRefund = async () => {
    if (!window.confirm(`确定要退款订单 ${order.order_no} 吗？将调用原始支付网关并回收权益。`)) return;
    setRefundError('');
    setRefunding(true);
    try {
      await api.adminRefundOrder(order.order_no);
      window.location.reload();
    } catch (err: any) {
      setRefundError(err?.message || '退款失败');
    } finally {
      setRefunding(false);
    }
  };

  return (
    <div className="px-5 py-4 bg-bg-secondary border-t border-border-light">
      <div className="grid grid-cols-2 md:grid-cols-3 gap-4 text-sm">
        <div>
          <span className="text-text-muted">订单号</span>
          <p className="text-text font-mono mt-0.5">{order.order_no}</p>
        </div>
        <div>
          <span className="text-text-muted">用户ID</span>
          <p className="text-text mt-0.5">{order.user_id}</p>
        </div>
        <div>
          <span className="text-text-muted">产品ID</span>
          <p className="text-text mt-0.5">{order.product_id}</p>
        </div>
        {order.product && (
          <div>
            <span className="text-text-muted">产品名称</span>
            <p className="text-text mt-0.5">{order.product.name}</p>
          </div>
        )}
        <div>
          <span className="text-text-muted">金额</span>
          <p className="text-text font-medium mt-0.5">
            {CURRENCY_SYMBOLS[order.currency] || ""}{centsToYuan(order.amount)} {order.currency}
          </p>
        </div>
        <div>
          <span className="text-text-muted">状态</span>
          <div className="mt-0.5">
            <OrderStatusBadge status={order.status} />
          </div>
        </div>
        <div>
          <span className="text-text-muted">支付渠道</span>
          <p className="text-text mt-0.5">{order.payment_channel || '-'}</p>
        </div>
        <div>
          <span className="text-text-muted">支付时间</span>
          <p className="text-text mt-0.5">{formatDate(order.paid_at)}</p>
        </div>
        <div>
          <span className="text-text-muted">创建时间</span>
          <p className="text-text mt-0.5">{formatDate(order.created_at)}</p>
        </div>
      </div>
      {order.status === 'paid' && (
        <div className="mt-4 flex items-center gap-3">
          {refundError && <span className="text-sm text-red-600">{refundError}</span>}
          <button
            onClick={handleRefund}
            disabled={refunding}
            className="px-4 py-1.5 text-sm rounded-full bg-red-600 text-white hover:bg-red-700 transition-colors disabled:opacity-60"
          >
            {refunding ? '退款中...' : '退款'}
          </button>
        </div>
      )}
    </div>
  );
}

export default function OrdersPage() {
  const [orders, setOrders] = useState<Order[]>([]);
  const [loading, setLoading] = useState(true);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [perPage] = useState(20);
  const [statusFilter, setStatusFilter] = useState('');
  const [keyword, setKeyword] = useState('');
  const [searchInput, setSearchInput] = useState('');
  const [dateFrom, setDateFrom] = useState('');
  const [dateTo, setDateTo] = useState('');
  const [expandedId, setExpandedId] = useState<number | null>(null);

  const fetchOrders = useCallback(async () => {
    setLoading(true);
    try {
      const params: Record<string, string> = {
        page: String(page),
        per_page: String(perPage),
      };
      if (statusFilter) params.status = statusFilter;
      if (keyword) params.keyword = keyword;
      if (dateFrom) params.date_from = dateFrom;
      if (dateTo) params.date_to = dateTo;

      const res = (await api.adminGetOrders(params)) as ApiResponse<Order[]>;
      setOrders(res.data || []);
      setTotal(res.meta?.total || 0);
    } catch (err) {
      console.error('Failed to load orders:', err);
    } finally {
      setLoading(false);
    }
  }, [page, perPage, statusFilter, keyword, dateFrom, dateTo]);

  useEffect(() => {
    fetchOrders();
  }, [fetchOrders]);

  const totalPages = Math.ceil(total / perPage);

  const handleSearch = () => {
    setPage(1);
    setKeyword(searchInput);
  };

  return (
    <div className="max-w-6xl">
      <div className="flex items-center justify-between mb-6">
        <h1 className="text-2xl font-bold text-text">订单管理</h1>
      </div>

      {/* Filter bar */}
      <div className="bg-white rounded-xl border border-border p-4 mb-4 flex flex-wrap items-center gap-3">
        <select
          value={statusFilter}
          onChange={(e) => { setStatusFilter(e.target.value); setPage(1); }}
          className="h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
        >
          {STATUS_OPTIONS.map((opt) => (
            <option key={opt.value} value={opt.value}>{opt.label}</option>
          ))}
        </select>

        <input
          type="date"
          value={dateFrom}
          onChange={(e) => { setDateFrom(e.target.value); setPage(1); }}
          className="h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
          placeholder="开始日期"
        />
        <span className="text-text-muted text-sm">至</span>
        <input
          type="date"
          value={dateTo}
          onChange={(e) => { setDateTo(e.target.value); setPage(1); }}
          className="h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
          placeholder="结束日期"
        />

        <div className="relative flex-1 min-w-[180px]">
          <Search size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-text-muted" />
          <input
            type="text"
            placeholder="搜索订单号..."
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && handleSearch()}
            className="w-full h-9 pl-9 pr-4 rounded-lg border border-border bg-white text-sm text-text placeholder:text-text-muted focus:outline-none focus:border-primary"
          />
        </div>

        <button
          onClick={handleSearch}
          className="h-9 px-4 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary/90 transition-colors"
        >
          搜索
        </button>
      </div>

      {/* Table */}
      <div className="bg-white rounded-xl border border-border overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border bg-bg-secondary">
                <th className="text-left px-5 py-3 font-medium text-text-secondary">订单号</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-20">用户</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary">产品</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-24">金额</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-20">状态</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-24">支付渠道</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-36">支付时间</th>
                <th className="text-left px-3 py-3 font-medium text-text-secondary w-36">创建时间</th>
                <th className="w-10" />
              </tr>
            </thead>
            <tbody>
              {loading ? (
                [...Array(5)].map((_, i) => (
                  <tr key={i} className="border-b border-border-light animate-pulse">
                    <td className="px-5 py-4"><div className="h-4 w-32 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-12 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-20 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-16 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-14 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-16 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-28 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4"><div className="h-4 w-28 bg-bg-tertiary rounded" /></td>
                    <td className="px-3 py-4" />
                  </tr>
                ))
              ) : orders.length === 0 ? (
                <tr>
                  <td colSpan={9} className="px-5 py-12 text-center">
                    <ShoppingCart size={36} className="mx-auto text-text-muted mb-2" />
                    <p className="text-text-muted text-sm">暂无订单</p>
                  </td>
                </tr>
              ) : (
                orders.map((order) => (
                  <tr key={order.id} className="group">
                    <td colSpan={9} className="p-0">
                      <div
                        onClick={() => setExpandedId(expandedId === order.id ? null : order.id)}
                        className="flex items-center cursor-pointer border-b border-border-light hover:bg-bg-secondary transition-colors"
                      >
                        <td className="px-5 py-3 font-mono text-xs text-text">{order.order_no}</td>
                        <td className="px-3 py-3 text-text-secondary w-20">{order.user_id}</td>
                        <td className="px-3 py-3 text-text">{order.product?.name || `#${order.product_id}`}</td>
                        <td className="px-3 py-3 text-text font-medium w-24">
                          {CURRENCY_SYMBOLS[order.currency] || ""}{centsToYuan(order.amount)}
                        </td>
                        <td className="px-3 py-3 w-20">
                          <OrderStatusBadge status={order.status} />
                        </td>
                        <td className="px-3 py-3 text-text-secondary text-xs w-24">
                          {order.payment_channel || '-'}
                        </td>
                        <td className="px-3 py-3 text-text-muted text-xs w-36">{formatDate(order.paid_at)}</td>
                        <td className="px-3 py-3 text-text-muted text-xs w-36">{formatDate(order.created_at)}</td>
                        <td className="px-3 py-3 w-10">
                          {expandedId === order.id ? (
                            <ChevronUp size={16} className="text-text-muted" />
                          ) : (
                            <ChevronDown size={16} className="text-text-muted" />
                          )}
                        </td>
                      </div>
                      {expandedId === order.id && <OrderDetail order={order} />}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>

        {/* Pagination */}
        {totalPages > 1 && (
          <div className="flex items-center justify-between px-5 py-3 border-t border-border">
            <span className="text-xs text-text-muted">
              共 {total} 条，第 {page}/{totalPages} 页
            </span>
            <div className="flex items-center gap-1">
              <button
                onClick={() => setPage((p) => Math.max(1, p - 1))}
                disabled={page === 1}
                className="p-1.5 rounded hover:bg-bg-secondary disabled:opacity-30 disabled:cursor-not-allowed transition-colors"
              >
                <ChevronLeft size={16} className="text-text-secondary" />
              </button>
              {Array.from({ length: Math.min(totalPages, 7) }, (_, i) => {
                let pageNum: number;
                if (totalPages <= 7) {
                  pageNum = i + 1;
                } else if (page <= 4) {
                  pageNum = i + 1;
                } else if (page >= totalPages - 3) {
                  pageNum = totalPages - 6 + i;
                } else {
                  pageNum = page - 3 + i;
                }
                return (
                  <button
                    key={pageNum}
                    onClick={() => setPage(pageNum)}
                    className={`w-8 h-8 rounded text-xs font-medium transition-colors ${
                      page === pageNum
                        ? 'bg-primary text-white'
                        : 'text-text-secondary hover:bg-bg-secondary'
                    }`}
                  >
                    {pageNum}
                  </button>
                );
              })}
              <button
                onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                disabled={page === totalPages}
                className="p-1.5 rounded hover:bg-bg-secondary disabled:opacity-30 disabled:cursor-not-allowed transition-colors"
              >
                <ChevronRight size={16} className="text-text-secondary" />
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
