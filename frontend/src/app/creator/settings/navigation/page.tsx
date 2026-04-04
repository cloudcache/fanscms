'use client';

import { useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { Tenant, NavigationItem, ApiResponse } from '@/types';
import { Save, Loader2, Plus, Trash2, GripVertical } from 'lucide-react';

export default function NavigationSettingsPage() {
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState('');
  const [items, setItems] = useState<NavigationItem[]>([]);

  useEffect(() => {
    loadSite();
  }, []);

  async function loadSite() {
    try {
      const res = (await api.creatorGetSite()) as ApiResponse<Tenant>;
      const settings = res.data.settings ? JSON.parse(res.data.settings) : {};
      setItems(settings.navigation || [{ label: '首页', url: '/' }]);
    } catch {
      setMessage('加载失败');
    } finally {
      setLoading(false);
    }
  }

  function addItem() {
    setItems([...items, { label: '', url: '' }]);
  }

  function removeItem(index: number) {
    setItems(items.filter((_, i) => i !== index));
  }

  function updateItem(index: number, field: keyof NavigationItem, value: string) {
    const updated = [...items];
    updated[index] = { ...updated[index], [field]: value };
    setItems(updated);
  }

  function moveItem(from: number, to: number) {
    if (to < 0 || to >= items.length) return;
    const updated = [...items];
    const [item] = updated.splice(from, 1);
    updated.splice(to, 0, item);
    setItems(updated);
  }

  async function handleSave() {
    const valid = items.filter((item) => item.label && item.url);
    if (valid.length === 0) {
      setMessage('至少需要一个导航项');
      return;
    }
    // Block dangerous URL schemes
    const dangerous = valid.find((item) => {
      const url = item.url.toLowerCase().trim();
      return url.startsWith('javascript:') || url.startsWith('data:') || url.startsWith('vbscript:');
    });
    if (dangerous) {
      setMessage('URL 不允许使用 javascript:、data: 或 vbscript: 协议');
      return;
    }
    setSaving(true);
    setMessage('');
    try {
      await api.creatorUpdateNavigation(valid);
      setMessage('保存成功');
    } catch (err: unknown) {
      setMessage('保存失败: ' + (err instanceof Error ? err.message : '未知错误'));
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
    <div className="max-w-2xl">
      <h1 className="text-2xl font-bold text-text mb-6">导航菜单</h1>

      {message && (
        <div
          className={`mb-4 px-4 py-2 rounded-lg text-sm ${
            message.includes('失败') || message.includes('至少') ? 'bg-red-50 text-red-600' : 'bg-green-50 text-green-600'
          }`}
        >
          {message}
        </div>
      )}

      <div className="bg-white rounded-xl border border-border p-6">
        <div className="space-y-3 mb-4">
          {items.map((item, index) => (
            <div key={index} className="flex items-center gap-2">
              <div className="flex flex-col gap-0.5">
                <button
                  onClick={() => moveItem(index, index - 1)}
                  disabled={index === 0}
                  className="text-text-muted hover:text-text disabled:opacity-30 p-0.5"
                  title="上移"
                >
                  <GripVertical className="w-4 h-4" />
                </button>
              </div>
              <input
                type="text"
                value={item.label}
                onChange={(e) => updateItem(index, 'label', e.target.value)}
                placeholder="标签名称"
                className="flex-1 px-3 py-2 border border-border rounded-lg text-sm"
              />
              <input
                type="text"
                value={item.url}
                onChange={(e) => updateItem(index, 'url', e.target.value)}
                placeholder="/path 或 https://..."
                className="flex-1 px-3 py-2 border border-border rounded-lg text-sm"
              />
              <button
                onClick={() => removeItem(index)}
                className="p-2 text-red-400 hover:text-red-600 hover:bg-red-50 rounded-lg transition-colors"
              >
                <Trash2 className="w-4 h-4" />
              </button>
            </div>
          ))}
        </div>

        <button
          onClick={addItem}
          className="inline-flex items-center gap-1 text-sm text-primary hover:text-primary/80 mb-6"
        >
          <Plus className="w-4 h-4" />
          添加导航项
        </button>

        <div className="pt-4 border-t border-border">
          <button
            onClick={handleSave}
            disabled={saving}
            className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white rounded-lg text-sm font-medium hover:bg-primary/90 disabled:opacity-50"
          >
            {saving ? <Loader2 className="w-4 h-4 animate-spin" /> : <Save className="w-4 h-4" />}
            保存导航
          </button>
        </div>
      </div>
    </div>
  );
}
