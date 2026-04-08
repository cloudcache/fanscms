'use client';

import { useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { Tenant, ApiResponse } from '@/types';
import { Save, Loader2, Palette } from 'lucide-react';

export default function DesignSettingsPage() {
  const [site, setSite] = useState<Tenant | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState('');

  const [themeMode, setThemeMode] = useState('platform');
  const [themeEngine, setThemeEngine] = useState('go');
  const [themeName, setThemeName] = useState('default');
  const [customCSS, setCustomCSS] = useState('');

  useEffect(() => {
    loadSite();
  }, []);

  async function loadSite() {
    try {
      const res = (await api.creatorGetSite()) as ApiResponse<Tenant>;
      const s = res.data;
      setSite(s);
      setThemeMode(s.theme_mode);
      setThemeEngine(s.theme_engine);
      setThemeName(s.theme_name);
      setCustomCSS(s.custom_css || '');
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
      const res = (await api.creatorUpdateDesign({
        theme_mode: themeMode,
        theme_engine: themeEngine,
        theme_name: themeName,
        custom_css: customCSS || undefined,
      })) as ApiResponse<Tenant>;
      setSite(res.data);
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
      <h1 className="text-2xl font-bold text-text mb-6">外观设计</h1>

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
          <label className="block text-sm font-medium text-text mb-1">主题模式</label>
          <div className="grid grid-cols-3 gap-3">
            {[
              { value: 'platform', label: '平台内置', desc: '使用平台提供的主题' },
              { value: 'marketplace', label: '市场主题', desc: '从主题市场安装' },
              { value: 'custom', label: '自定义', desc: '上传自定义主题' },
            ].map((opt) => (
              <button
                key={opt.value}
                onClick={() => setThemeMode(opt.value)}
                className={`p-4 rounded-lg border text-left transition-colors ${
                  themeMode === opt.value
                    ? 'border-primary bg-primary/5'
                    : 'border-border hover:border-text-muted'
                }`}
              >
                <Palette className={`w-5 h-5 mb-2 ${themeMode === opt.value ? 'text-primary' : 'text-text-muted'}`} />
                <div className="text-sm font-medium text-text">{opt.label}</div>
                <div className="text-xs text-text-muted mt-0.5">{opt.desc}</div>
              </button>
            ))}
          </div>
        </div>

        <div className="grid grid-cols-2 gap-4">
          <div>
            <label className="block text-sm font-medium text-text mb-1">模板引擎</label>
            <select
              value={themeEngine}
              onChange={(e) => setThemeEngine(e.target.value)}
              className="w-full px-3 py-2 border border-border rounded-lg text-sm"
            >
              <option value="go">Go Template (Hugo 兼容)</option>
              <option value="handlebars">Handlebars (Ghost 兼容)</option>
            </select>
          </div>
          <div>
            <label className="block text-sm font-medium text-text mb-1">
              {themeMode === 'platform' ? '内置主题' : '主题名称'}
            </label>
            <input
              type="text"
              value={themeName}
              onChange={(e) => setThemeName(e.target.value)}
              className="w-full px-3 py-2 border border-border rounded-lg text-sm"
              placeholder="default"
            />
          </div>
        </div>

        <div>
          <label className="block text-sm font-medium text-text mb-1">
            自定义 CSS
            {site?.plan === 'free' && (
              <span className="ml-2 text-xs text-amber-600 bg-amber-50 px-2 py-0.5 rounded">Pro 功能</span>
            )}
          </label>
          <textarea
            value={customCSS}
            onChange={(e) => setCustomCSS(e.target.value)}
            rows={10}
            disabled={site?.plan === 'free'}
            className="w-full px-3 py-2 border border-border rounded-lg text-sm font-mono focus:ring-2 focus:ring-primary/20 focus:border-primary resize-none disabled:opacity-50 disabled:bg-bg-secondary"
            placeholder="/* 在此输入自定义 CSS */"
          />
        </div>

        <div className="pt-4 border-t border-border">
          <button
            onClick={handleSave}
            disabled={saving}
            className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white rounded-lg text-sm font-medium hover:bg-primary/90 disabled:opacity-50"
          >
            {saving ? <Loader2 className="w-4 h-4 animate-spin" /> : <Save className="w-4 h-4" />}
            保存设计
          </button>
        </div>
      </div>
    </div>
  );
}
