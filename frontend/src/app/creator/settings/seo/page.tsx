'use client';

import { useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { Tenant, ApiResponse } from '@/types';
import { Save, Loader2 } from 'lucide-react';

export default function SEOSettingsPage() {
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState('');

  const [metaTitle, setMetaTitle] = useState('');
  const [metaDescription, setMetaDescription] = useState('');
  const [ogImage, setOgImage] = useState('');

  useEffect(() => {
    loadSite();
  }, []);

  async function loadSite() {
    try {
      const res = (await api.creatorGetSite()) as ApiResponse<Tenant>;
      const settings = res.data.settings ? JSON.parse(res.data.settings) : {};
      const seo = settings.seo || {};
      setMetaTitle(seo.meta_title || '');
      setMetaDescription(seo.meta_description || '');
      setOgImage(seo.og_image || '');
    } catch {
      setMessage('加载失败');
    } finally {
      setLoading(false);
    }
  }

  async function handleSave() {
    setSaving(true);
    setMessage('');
    try {
      await api.creatorUpdateSEO({
        meta_title: metaTitle || undefined,
        meta_description: metaDescription || undefined,
        og_image: ogImage || undefined,
      });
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
      <h1 className="text-2xl font-bold text-text mb-6">基础 GEO/SEO 设置</h1>

      {message && (
        <div
          className={`mb-4 px-4 py-2 rounded-lg text-sm ${
            message.includes('失败') ? 'bg-red-50 text-red-600' : 'bg-green-50 text-green-600'
          }`}
        >
          {message}
        </div>
      )}

      <div className="space-y-6 bg-white rounded-xl border border-border p-6">
        <div>
          <label className="block text-sm font-medium text-text mb-1">Meta Title</label>
          <input
            type="text"
            value={metaTitle}
            onChange={(e) => setMetaTitle(e.target.value)}
            className="w-full px-3 py-2 border border-border rounded-lg text-sm focus:ring-2 focus:ring-primary/20 focus:border-primary"
            placeholder="站点标题 - 品牌关键词"
            maxLength={128}
          />
          <span className="text-xs text-text-muted">{metaTitle.length}/128</span>
        </div>

        <div>
          <label className="block text-sm font-medium text-text mb-1">Meta Description</label>
          <textarea
            value={metaDescription}
            onChange={(e) => setMetaDescription(e.target.value)}
            rows={3}
            className="w-full px-3 py-2 border border-border rounded-lg text-sm focus:ring-2 focus:ring-primary/20 focus:border-primary resize-none"
            placeholder="面向搜索引擎与生成式 AI 摘要的站点描述"
            maxLength={320}
          />
          <span className="text-xs text-text-muted">{metaDescription.length}/320</span>
        </div>

        <div>
          <label className="block text-sm font-medium text-text mb-1">OG Image URL</label>
          <input
            type="url"
            value={ogImage}
            onChange={(e) => setOgImage(e.target.value)}
            className="w-full px-3 py-2 border border-border rounded-lg text-sm focus:ring-2 focus:ring-primary/20 focus:border-primary"
            placeholder="https://... (推荐 1200x630)"
          />
          {ogImage && (
            <div className="mt-2 rounded-lg overflow-hidden border border-border">
              <img src={ogImage} alt="OG Preview" className="w-full h-auto max-h-48 object-cover" />
            </div>
          )}
        </div>

        {/* Preview */}
        <div>
          <label className="block text-sm font-medium text-text mb-2">搜索与 AI 摘要预览</label>
          <div className="p-4 bg-bg-secondary rounded-lg">
            <div className="text-blue-700 text-base font-medium truncate">
              {metaTitle || '站点标题'}
            </div>
            <div className="text-green-700 text-sm mt-0.5">yourdomain.com</div>
            <div className="text-text-muted text-sm mt-1 line-clamp-2">
              {metaDescription || '这里显示站点的描述信息...'}
            </div>
          </div>
        </div>

        <div className="pt-4 border-t border-border">
          <button
            onClick={handleSave}
            disabled={saving}
            className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white rounded-lg text-sm font-medium hover:bg-primary/90 disabled:opacity-50"
          >
            {saving ? <Loader2 className="w-4 h-4 animate-spin" /> : <Save className="w-4 h-4" />}
            保存基础 GEO/SEO 设置
          </button>
        </div>
      </div>
    </div>
  );
}
