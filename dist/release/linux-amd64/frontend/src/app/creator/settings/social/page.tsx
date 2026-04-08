'use client';

import { useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { Tenant, ApiResponse } from '@/types';
import { Save, Loader2, Twitter, Github, Globe } from 'lucide-react';

const SOCIAL_FIELDS = [
  { key: 'twitter', label: 'Twitter / X', icon: Twitter, placeholder: 'https://x.com/username' },
  { key: 'github', label: 'GitHub', icon: Github, placeholder: 'https://github.com/username' },
  { key: 'weibo', label: '微博', icon: Globe, placeholder: 'https://weibo.com/username' },
  { key: 'zhihu', label: '知乎', icon: Globe, placeholder: 'https://zhihu.com/people/username' },
  { key: 'bilibili', label: 'Bilibili', icon: Globe, placeholder: 'https://space.bilibili.com/uid' },
  { key: 'youtube', label: 'YouTube', icon: Globe, placeholder: 'https://youtube.com/@channel' },
  { key: 'website', label: '个人网站', icon: Globe, placeholder: 'https://example.com' },
];

export default function SocialSettingsPage() {
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState('');
  const [social, setSocial] = useState<Record<string, string>>({});

  useEffect(() => {
    loadSite();
  }, []);

  async function loadSite() {
    try {
      const res = (await api.creatorGetSite()) as ApiResponse<Tenant>;
      const settings = res.data.settings ? JSON.parse(res.data.settings) : {};
      setSocial(settings.social || {});
    } catch {
      setMessage('加载失败');
    } finally {
      setLoading(false);
    }
  }

  function updateField(key: string, value: string) {
    setSocial({ ...social, [key]: value });
  }

  async function handleSave() {
    setSaving(true);
    setMessage('');
    try {
      // Read current settings, merge social, and save via site update
      const siteRes = (await api.creatorGetSite()) as ApiResponse<Tenant>;
      const settings = siteRes.data.settings ? JSON.parse(siteRes.data.settings) : {};
      settings.social = social;
      await api.creatorUpdateSite({ settings: JSON.stringify(settings) });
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
      <h1 className="text-2xl font-bold text-text mb-6">社交链接</h1>

      {message && (
        <div
          className={`mb-4 px-4 py-2 rounded-lg text-sm ${
            message.includes('失败') ? 'bg-red-50 text-red-600' : 'bg-green-50 text-green-600'
          }`}
        >
          {message}
        </div>
      )}

      <div className="space-y-4 bg-white rounded-xl border border-border p-6">
        {SOCIAL_FIELDS.map((field) => {
          const Icon = field.icon;
          return (
            <div key={field.key} className="flex items-center gap-3">
              <Icon className="w-5 h-5 text-text-muted shrink-0" />
              <div className="flex-1">
                <label className="block text-sm font-medium text-text mb-1">{field.label}</label>
                <input
                  type="url"
                  value={social[field.key] || ''}
                  onChange={(e) => updateField(field.key, e.target.value)}
                  className="w-full px-3 py-2 border border-border rounded-lg text-sm focus:ring-2 focus:ring-primary/20 focus:border-primary"
                  placeholder={field.placeholder}
                />
              </div>
            </div>
          );
        })}

        <div className="pt-4 border-t border-border">
          <button
            onClick={handleSave}
            disabled={saving}
            className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white rounded-lg text-sm font-medium hover:bg-primary/90 disabled:opacity-50"
          >
            {saving ? <Loader2 className="w-4 h-4 animate-spin" /> : <Save className="w-4 h-4" />}
            保存社交链接
          </button>
        </div>
      </div>
    </div>
  );
}
