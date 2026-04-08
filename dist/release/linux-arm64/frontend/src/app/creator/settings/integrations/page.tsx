'use client';

import { useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { Tenant, ApiResponse } from '@/types';
import { Save, Loader2, BarChart3, Mail } from 'lucide-react';

export default function IntegrationsSettingsPage() {
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState('');
  const [gaId, setGaId] = useState('');
  const [umamiUrl, setUmamiUrl] = useState('');
  const [newsletterEnabled, setNewsletterEnabled] = useState(false);
  const [newsletterProvider, setNewsletterProvider] = useState('');

  useEffect(() => {
    loadSite();
  }, []);

  async function loadSite() {
    try {
      const res = (await api.creatorGetSite()) as ApiResponse<Tenant>;
      const settings = res.data.settings ? JSON.parse(res.data.settings) : {};
      const analytics = settings.analytics || {};
      const newsletter = settings.newsletter || {};
      setGaId(analytics.ga_id || '');
      setUmamiUrl(analytics.umami_url || '');
      setNewsletterEnabled(newsletter.enabled || false);
      setNewsletterProvider(newsletter.provider || '');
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
      const siteRes = (await api.creatorGetSite()) as ApiResponse<Tenant>;
      const settings = siteRes.data.settings ? JSON.parse(siteRes.data.settings) : {};
      settings.analytics = { ga_id: gaId, umami_url: umamiUrl };
      settings.newsletter = { enabled: newsletterEnabled, provider: newsletterProvider };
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
      <h1 className="text-2xl font-bold text-text mb-6">集成与分析</h1>

      {message && (
        <div
          className={`mb-4 px-4 py-2 rounded-lg text-sm ${
            message.includes('失败') ? 'bg-red-50 text-red-600' : 'bg-green-50 text-green-600'
          }`}
        >
          {message}
        </div>
      )}

      {/* Analytics */}
      <div className="bg-white rounded-xl border border-border p-6 mb-4">
        <div className="flex items-center gap-2 mb-4">
          <BarChart3 className="w-5 h-5 text-primary" />
          <h2 className="text-base font-semibold text-text">网站分析</h2>
        </div>

        <div className="space-y-4">
          <div>
            <label className="block text-sm font-medium text-text mb-1">Google Analytics ID</label>
            <input
              type="text"
              value={gaId}
              onChange={(e) => setGaId(e.target.value)}
              className="w-full px-3 py-2 border border-border rounded-lg text-sm focus:ring-2 focus:ring-primary/20 focus:border-primary"
              placeholder="G-XXXXXXXXXX"
            />
          </div>
          <div>
            <label className="block text-sm font-medium text-text mb-1">Umami 分析 URL</label>
            <input
              type="url"
              value={umamiUrl}
              onChange={(e) => setUmamiUrl(e.target.value)}
              className="w-full px-3 py-2 border border-border rounded-lg text-sm focus:ring-2 focus:ring-primary/20 focus:border-primary"
              placeholder="https://analytics.example.com/script.js"
            />
          </div>
        </div>
      </div>

      {/* Newsletter */}
      <div className="bg-white rounded-xl border border-border p-6 mb-6">
        <div className="flex items-center gap-2 mb-4">
          <Mail className="w-5 h-5 text-primary" />
          <h2 className="text-base font-semibold text-text">Newsletter</h2>
          <span className="text-xs text-amber-600 bg-amber-50 px-2 py-0.5 rounded ml-2">即将推出</span>
        </div>

        <div className="space-y-4">
          <div className="flex items-center gap-3">
            <label className="relative inline-flex items-center cursor-pointer">
              <input
                type="checkbox"
                checked={newsletterEnabled}
                onChange={(e) => setNewsletterEnabled(e.target.checked)}
                className="sr-only peer"
                disabled
              />
              <div className="w-9 h-5 bg-gray-200 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full rtl:peer-checked:after:-translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-[2px] after:start-[2px] after:bg-white after:border-gray-300 after:border after:rounded-full after:h-4 after:w-4 after:transition-all peer-checked:bg-primary opacity-50" />
            </label>
            <span className="text-sm text-text-muted">启用 Newsletter 订阅</span>
          </div>
          <div>
            <label className="block text-sm font-medium text-text mb-1">邮件服务商</label>
            <select
              value={newsletterProvider}
              onChange={(e) => setNewsletterProvider(e.target.value)}
              disabled
              className="w-full px-3 py-2 border border-border rounded-lg text-sm opacity-50"
            >
              <option value="">选择服务商...</option>
              <option value="mailchimp">Mailchimp</option>
              <option value="buttondown">Buttondown</option>
              <option value="convertkit">ConvertKit</option>
            </select>
          </div>
        </div>
      </div>

      <button
        onClick={handleSave}
        disabled={saving}
        className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white rounded-lg text-sm font-medium hover:bg-primary/90 disabled:opacity-50"
      >
        {saving ? <Loader2 className="w-4 h-4 animate-spin" /> : <Save className="w-4 h-4" />}
        保存集成设置
      </button>
    </div>
  );
}
