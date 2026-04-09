'use client';

import { useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { Tenant, ApiResponse } from '@/types';
import { Save, Loader2 } from 'lucide-react';

export default function CreatorSettingsPage() {
  const [site, setSite] = useState<Tenant | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState('');

  // Form fields
  const [name, setName] = useState('');
  const [tagline, setTagline] = useState('');
  const [description, setDescription] = useState('');
  const [logoUrl, setLogoUrl] = useState('');
  const [faviconUrl, setFaviconUrl] = useState('');
  const [coverUrl, setCoverUrl] = useState('');
  const [accentColor, setAccentColor] = useState('#15803d');
  const [language, setLanguage] = useState('zh');
  const [timezone, setTimezone] = useState('Asia/Shanghai');
  const [perPage, setPerPage] = useState(10);
  const [platformSubdomain, setPlatformSubdomain] = useState('');

  useEffect(() => {
    loadSite();
  }, []);

  async function loadSite() {
    try {
      const res = (await api.creatorGetSite()) as ApiResponse<Tenant>;
      const s = res.data;
      setSite(s);
      setName(s.name);
      setTagline(s.tagline || '');
      setDescription(s.description || '');
      setLogoUrl(s.logo_url || '');
      setFaviconUrl(s.favicon_url || '');
      setCoverUrl(s.cover_url || '');
      setAccentColor(s.accent_color || '#15803d');
      setLanguage(s.language);
      setTimezone(s.timezone);
      setPerPage(s.per_page);
      setPlatformSubdomain(s.platform_subdomain || s.slug);
    } catch {
      setMessage('加载站点信息失败');
    } finally {
      setLoading(false);
    }
  }

  async function handleSave() {
    setSaving(true);
    setMessage('');
    try {
      const res = (await api.creatorUpdateSite({
        name,
        tagline,
        description,
        logo_url: logoUrl || undefined,
        favicon_url: faviconUrl || undefined,
        cover_url: coverUrl || undefined,
        accent_color: accentColor,
        language,
        timezone,
        per_page: perPage,
        platform_subdomain: platformSubdomain,
      })) as ApiResponse<Tenant>;
      setSite(res.data);
      setPlatformSubdomain(res.data.platform_subdomain || res.data.slug);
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
      <div className="flex items-center justify-between mb-6">
        <h1 className="text-2xl font-bold text-text">基本设置</h1>
        {site && (
          <span className="text-sm text-text-muted">
            /@{site.slug} &middot; {site.plan}
          </span>
        )}
      </div>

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
        {site && (
          <div className="rounded-lg border border-border-light bg-bg-secondary/40 p-4">
            <p className="text-sm font-medium text-text mb-2">站点访问快捷方式</p>
            <div className="space-y-1.5 text-sm">
              <a
                href={site.default_site_url || '#'}
                target="_blank"
                rel="noreferrer"
                className="text-primary hover:underline break-all"
              >
                {site.default_site_url || `${site.platform_subdomain || site.slug}.<platform_domain>`}
              </a>
              <a
                href={site.creator_profile_url || `/u/${site.slug}`}
                target="_blank"
                rel="noreferrer"
                className="text-text-secondary hover:underline break-all"
              >
                {site.creator_profile_url || `/u/${site.slug}`}
              </a>
            </div>
          </div>
        )}

        <div>
          <label className="block text-sm font-medium text-text mb-1">站点名称 *</label>
          <input
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            className="w-full px-3 py-2 border border-border rounded-lg text-sm focus:ring-2 focus:ring-primary/20 focus:border-primary"
            placeholder="我的博客"
          />
        </div>

        <div>
          <label className="block text-sm font-medium text-text mb-1">一句话简介</label>
          <input
            type="text"
            value={tagline}
            onChange={(e) => setTagline(e.target.value)}
            className="w-full px-3 py-2 border border-border rounded-lg text-sm focus:ring-2 focus:ring-primary/20 focus:border-primary"
            placeholder="分享技术与生活"
          />
        </div>

        <div>
          <label className="block text-sm font-medium text-text mb-1">详细介绍</label>
          <textarea
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            rows={4}
            className="w-full px-3 py-2 border border-border rounded-lg text-sm focus:ring-2 focus:ring-primary/20 focus:border-primary resize-none"
            placeholder="支持 Markdown 格式"
          />
        </div>

        <div className="grid grid-cols-2 gap-4">
          <div>
            <label className="block text-sm font-medium text-text mb-1">Logo URL</label>
            <input
              type="url"
              value={logoUrl}
              onChange={(e) => setLogoUrl(e.target.value)}
              className="w-full px-3 py-2 border border-border rounded-lg text-sm focus:ring-2 focus:ring-primary/20 focus:border-primary"
              placeholder="https://..."
            />
          </div>
          <div>
            <label className="block text-sm font-medium text-text mb-1">Favicon URL</label>
            <input
              type="url"
              value={faviconUrl}
              onChange={(e) => setFaviconUrl(e.target.value)}
              className="w-full px-3 py-2 border border-border rounded-lg text-sm focus:ring-2 focus:ring-primary/20 focus:border-primary"
              placeholder="https://..."
            />
          </div>
        </div>

        <div>
          <label className="block text-sm font-medium text-text mb-1">封面图 URL</label>
          <input
            type="url"
            value={coverUrl}
            onChange={(e) => setCoverUrl(e.target.value)}
            className="w-full px-3 py-2 border border-border rounded-lg text-sm focus:ring-2 focus:ring-primary/20 focus:border-primary"
            placeholder="https://..."
          />
        </div>

        <div className="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-4">
          <div>
            <label className="block text-sm font-medium text-text mb-1">平台子域名</label>
            <input
              type="text"
              value={platformSubdomain}
              onChange={(e) => setPlatformSubdomain(e.target.value.toLowerCase())}
              className="w-full px-3 py-2 border border-border rounded-lg text-sm"
              placeholder="my-site"
            />
          </div>
          <div>
            <label className="block text-sm font-medium text-text mb-1">品牌主色</label>
            <div className="flex items-center gap-2">
              <input
                type="color"
                value={accentColor}
                onChange={(e) => setAccentColor(e.target.value)}
                className="w-10 h-10 rounded border border-border cursor-pointer"
              />
              <input
                type="text"
                value={accentColor}
                onChange={(e) => setAccentColor(e.target.value)}
                className="flex-1 px-3 py-2 border border-border rounded-lg text-sm"
              />
            </div>
          </div>
          <div>
            <label className="block text-sm font-medium text-text mb-1">语言</label>
            <select
              value={language}
              onChange={(e) => setLanguage(e.target.value)}
              className="w-full px-3 py-2 border border-border rounded-lg text-sm"
            >
              <option value="zh">中文</option>
              <option value="en">English</option>
              <option value="ja">日本語</option>
              <option value="ko">한국어</option>
            </select>
          </div>
          <div>
            <label className="block text-sm font-medium text-text mb-1">每页条数</label>
            <input
              type="number"
              value={perPage}
              onChange={(e) => setPerPage(Number(e.target.value))}
              min={1}
              max={100}
              className="w-full px-3 py-2 border border-border rounded-lg text-sm"
            />
          </div>
        </div>

        <div className="pt-4 border-t border-border">
          <button
            onClick={handleSave}
            disabled={saving || !name || !platformSubdomain}
            className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white rounded-lg text-sm font-medium hover:bg-primary/90 disabled:opacity-50"
          >
            {saving ? <Loader2 className="w-4 h-4 animate-spin" /> : <Save className="w-4 h-4" />}
            保存设置
          </button>
        </div>
      </div>
    </div>
  );
}
