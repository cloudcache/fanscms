'use client';

import { useState, useEffect, useCallback } from 'react';
import { api } from '@/lib/api';
import { centsToYuan, yuanToCents } from '@/lib/money';
import type { SubscriptionProduct, ApiResponse } from '@/types';
import { Plus, X, Pencil, ToggleLeft, ToggleRight, Package } from 'lucide-react';

const TIER_COLORS: Record<string, string> = {
  bronze: 'bg-orange-100 text-orange-700',
  silver: 'bg-gray-200 text-gray-700',
  gold: 'bg-yellow-100 text-yellow-700',
  platinum: 'bg-purple-100 text-purple-700',
};

const TIER_LABELS: Record<string, string> = {
  bronze: '青铜',
  silver: '白银',
  gold: '黄金',
  platinum: '铂金',
};

const TYPE_LABELS: Record<string, string> = {
  one_time: '一次性',
  recurring: '订阅制',
};

const CYCLE_LABELS: Record<string, string> = {
  monthly: '按月',
  yearly: '按年',
  once: '一次',
};

const CURRENCY_SYMBOLS: Record<string, string> = {
  CNY: '¥',
  USD: '$',
};

interface ProductFormData {
  name: string;
  description: string;
  type: 'one_time' | 'recurring';
  price: number;
  currency: string;
  duration_days: number;
  billing_cycle: string;
  tier: string;
  status: string;
}

const defaultFormData: ProductFormData = {
  name: '',
  description: '',
  type: 'recurring',
  price: 0,
  currency: 'CNY',
  duration_days: 30,
  billing_cycle: 'monthly',
  tier: 'bronze',
  status: 'active',
};

function ProductModal({
  open,
  product,
  onClose,
  onSave,
}: {
  open: boolean;
  product: SubscriptionProduct | null;
  onClose: () => void;
  onSave: (data: ProductFormData, id?: number) => Promise<void>;
}) {
  const [form, setForm] = useState<ProductFormData>(defaultFormData);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (product) {
      setForm({
        name: product.name,
        description: product.description || '',
        type: product.type,
        price: centsToYuan(product.price),
        currency: product.currency,
        duration_days: product.duration_days || 30,
        billing_cycle: product.billing_cycle || 'monthly',
        tier: product.tier,
        status: product.status,
      });
    } else {
      setForm(defaultFormData);
    }
  }, [product, open]);

  if (!open) return null;

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      await onSave({ ...form, price: yuanToCents(form.price) }, product?.id);
      onClose();
    } catch (err) {
      console.error('Failed to save product:', err);
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="fixed inset-0 bg-black/40 flex items-center justify-center z-50">
      <div className="bg-white rounded-xl shadow-xl w-full max-w-lg mx-4 max-h-[90vh] overflow-y-auto">
        <div className="flex items-center justify-between px-6 py-4 border-b border-border">
          <h2 className="text-lg font-semibold text-text">
            {product ? '编辑产品' : '新建产品'}
          </h2>
          <button onClick={onClose} className="p-1 rounded hover:bg-bg-secondary transition-colors">
            <X size={18} className="text-text-muted" />
          </button>
        </div>
        <form onSubmit={handleSubmit} className="p-6 space-y-4">
          <div>
            <label className="block text-sm font-medium text-text mb-1">产品名称</label>
            <input
              type="text"
              required
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
              className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
            />
          </div>

          <div>
            <label className="block text-sm font-medium text-text mb-1">描述</label>
            <textarea
              value={form.description}
              onChange={(e) => setForm({ ...form, description: e.target.value })}
              rows={3}
              className="w-full px-3 py-2 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary resize-none"
            />
          </div>

          <div className="grid grid-cols-2 gap-4">
            <div>
              <label className="block text-sm font-medium text-text mb-1">类型</label>
              <select
                value={form.type}
                onChange={(e) => setForm({ ...form, type: e.target.value as 'one_time' | 'recurring' })}
                className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
              >
                <option value="recurring">订阅制</option>
                <option value="one_time">一次性</option>
              </select>
            </div>
            <div>
              <label className="block text-sm font-medium text-text mb-1">等级</label>
              <select
                value={form.tier}
                onChange={(e) => setForm({ ...form, tier: e.target.value })}
                className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
              >
                <option value="bronze">青铜</option>
                <option value="silver">白银</option>
                <option value="gold">黄金</option>
                <option value="platinum">铂金</option>
              </select>
            </div>
          </div>

          <div className="grid grid-cols-2 gap-4">
            <div>
              <label className="block text-sm font-medium text-text mb-1">价格</label>
              <input
                type="number"
                required
                min={0}
                step={0.01}
                value={form.price}
                onChange={(e) => setForm({ ...form, price: parseFloat(e.target.value) || 0 })}
                className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
              />
            </div>
            <div>
              <label className="block text-sm font-medium text-text mb-1">货币</label>
              <select
                value={form.currency}
                onChange={(e) => setForm({ ...form, currency: e.target.value })}
                className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
              >
                <option value="CNY">CNY (¥)</option>
                <option value="USD">USD ($)</option>
              </select>
            </div>
          </div>

          <div className="grid grid-cols-2 gap-4">
            <div>
              <label className="block text-sm font-medium text-text mb-1">有效天数</label>
              <input
                type="number"
                min={1}
                value={form.duration_days}
                onChange={(e) => setForm({ ...form, duration_days: parseInt(e.target.value) || 1 })}
                className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
              />
            </div>
            <div>
              <label className="block text-sm font-medium text-text mb-1">计费周期</label>
              <select
                value={form.billing_cycle}
                onChange={(e) => setForm({ ...form, billing_cycle: e.target.value })}
                className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
              >
                <option value="monthly">按月</option>
                <option value="yearly">按年</option>
                <option value="once">一次</option>
              </select>
            </div>
          </div>

          <div className="flex items-center gap-3">
            <label className="text-sm font-medium text-text">状态</label>
            <button
              type="button"
              onClick={() => setForm({ ...form, status: form.status === 'active' ? 'inactive' : 'active' })}
              className="flex items-center gap-2"
            >
              {form.status === 'active' ? (
                <ToggleRight size={28} className="text-primary" />
              ) : (
                <ToggleLeft size={28} className="text-text-muted" />
              )}
              <span className="text-sm text-text-secondary">
                {form.status === 'active' ? '启用' : '停用'}
              </span>
            </button>
          </div>

          <div className="flex justify-end gap-3 pt-2">
            <button
              type="button"
              onClick={onClose}
              className="px-4 py-2 text-sm font-medium text-text-secondary rounded-lg border border-border hover:bg-bg-secondary transition-colors"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={saving}
              className="px-4 py-2 text-sm font-medium text-white bg-primary rounded-lg hover:bg-primary/90 transition-colors disabled:opacity-50"
            >
              {saving ? '保存中...' : '保存'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}

export default function ProductsPage() {
  const [products, setProducts] = useState<SubscriptionProduct[]>([]);
  const [loading, setLoading] = useState(true);
  const [modalOpen, setModalOpen] = useState(false);
  const [editingProduct, setEditingProduct] = useState<SubscriptionProduct | null>(null);

  const fetchProducts = useCallback(async () => {
    setLoading(true);
    try {
      const res = (await api.getProducts()) as ApiResponse<SubscriptionProduct[]>;
      setProducts(res.data || []);
    } catch (err) {
      console.error('Failed to load products:', err);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchProducts();
  }, [fetchProducts]);

  const handleSave = async (data: ProductFormData, id?: number) => {
    const payload = { ...data } as Record<string, unknown>;
    if (id) {
      await api.adminUpdateProduct(id, payload);
    } else {
      await api.adminCreateProduct(payload);
    }
    fetchProducts();
  };

  const handleToggleStatus = async (product: SubscriptionProduct) => {
    const newStatus = product.status === 'active' ? 'inactive' : 'active';
    try {
      await api.adminUpdateProductStatus(product.id, newStatus);
      fetchProducts();
    } catch (err) {
      console.error('Failed to toggle status:', err);
    }
  };

  const openEdit = (product: SubscriptionProduct) => {
    setEditingProduct(product);
    setModalOpen(true);
  };

  const openCreate = () => {
    setEditingProduct(null);
    setModalOpen(true);
  };

  return (
    <div className="max-w-6xl">
      <div className="flex items-center justify-between mb-6">
        <h1 className="text-2xl font-bold text-text">订阅产品</h1>
        <button
          onClick={openCreate}
          className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary/90 transition-colors"
        >
          <Plus size={16} />
          新建产品
        </button>
      </div>

      {loading ? (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          {[...Array(4)].map((_, i) => (
            <div key={i} className="bg-white rounded-xl border border-border p-5 animate-pulse">
              <div className="h-5 w-32 bg-bg-tertiary rounded mb-3" />
              <div className="h-4 w-48 bg-bg-tertiary rounded mb-4" />
              <div className="flex gap-2 mb-3">
                <div className="h-5 w-16 bg-bg-tertiary rounded-full" />
                <div className="h-5 w-16 bg-bg-tertiary rounded-full" />
              </div>
              <div className="h-6 w-24 bg-bg-tertiary rounded" />
            </div>
          ))}
        </div>
      ) : products.length === 0 ? (
        <div className="bg-white rounded-xl border border-border py-16 text-center">
          <Package size={40} className="mx-auto text-text-muted mb-3" />
          <p className="text-text-muted text-sm">暂无订阅产品</p>
        </div>
      ) : (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          {products.map((product) => (
            <div
              key={product.id}
              onClick={() => openEdit(product)}
              className="bg-white rounded-xl border border-border p-5 hover:shadow-sm hover:border-primary/30 transition-all cursor-pointer"
            >
              <div className="flex items-start justify-between mb-2">
                <h3 className="text-base font-semibold text-text">{product.name}</h3>
                <div className="flex items-center gap-2">
                  <button
                    onClick={(e) => {
                      e.stopPropagation();
                      openEdit(product);
                    }}
                    className="p-1 rounded hover:bg-bg-secondary transition-colors text-text-muted"
                  >
                    <Pencil size={14} />
                  </button>
                  <button
                    onClick={(e) => {
                      e.stopPropagation();
                      handleToggleStatus(product);
                    }}
                    className="p-1 rounded hover:bg-bg-secondary transition-colors"
                  >
                    {product.status === 'active' ? (
                      <ToggleRight size={22} className="text-primary" />
                    ) : (
                      <ToggleLeft size={22} className="text-text-muted" />
                    )}
                  </button>
                </div>
              </div>

              {product.description && (
                <p className="text-sm text-text-secondary mb-3 line-clamp-2">{product.description}</p>
              )}

              <div className="flex flex-wrap items-center gap-2 mb-3">
                <span className="inline-block px-2 py-0.5 rounded-full text-xs font-medium bg-blue-100 text-blue-700">
                  {TYPE_LABELS[product.type] || product.type}
                </span>
                <span
                  className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${
                    TIER_COLORS[product.tier] || 'bg-gray-100 text-gray-600'
                  }`}
                >
                  {TIER_LABELS[product.tier] || product.tier}
                </span>
                {product.billing_cycle && (
                  <span className="inline-block px-2 py-0.5 rounded-full text-xs font-medium bg-bg-tertiary text-text-secondary">
                    {CYCLE_LABELS[product.billing_cycle] || product.billing_cycle}
                  </span>
                )}
                {product.duration_days && (
                  <span className="text-xs text-text-muted">{product.duration_days}天</span>
                )}
              </div>

              <div className="flex items-baseline gap-1">
                <span className="text-xl font-bold text-text">
                  {CURRENCY_SYMBOLS[product.currency] || ""}{centsToYuan(product.price)}
                </span>
                <span className="text-xs text-text-muted">{product.currency}</span>
              </div>
            </div>
          ))}
        </div>
      )}

      <ProductModal
        open={modalOpen}
        product={editingProduct}
        onClose={() => {
          setModalOpen(false);
          setEditingProduct(null);
        }}
        onSave={handleSave}
      />
    </div>
  );
}
