'use client';

import { useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { Tenant, ThemeInstallation, PlatformTheme, ApiResponse } from '@/types';
import { Loader2, Palette, Check, Trash2, Store, FileCode, Eye } from 'lucide-react';
import Link from 'next/link';

export default function CreatorThemesPage() {
  const [site, setSite] = useState<Tenant | null>(null);
  const [installs, setInstalls] = useState<ThemeInstallation[]>([]);
  const [platformThemes, setPlatformThemes] = useState<PlatformTheme[]>([]);
  const [loading, setLoading] = useState(true);
  const [message, setMessage] = useState('');

  useEffect(() => {
    loadData();
  }, []);

  async function loadData() {
    try {
      const [siteRes, installsRes, platformRes] = await Promise.all([
        api.creatorGetSite() as Promise<ApiResponse<Tenant>>,
        api.creatorGetInstalledThemes() as Promise<ApiResponse<ThemeInstallation[]>>,
        api.creatorGetPlatformThemes() as Promise<ApiResponse<PlatformTheme[]>>,
      ]);
      setSite(siteRes.data);
      setInstalls(installsRes.data || []);
      setPlatformThemes(platformRes.data || []);
    } catch {
      setMessage('加载失败');
    } finally {
      setLoading(false);
    }
  }

  async function handleActivate(themeMode: string, themeName: string, themeId?: number) {
    try {
      const res = (await api.creatorActivateTheme(themeMode, themeName, themeId)) as ApiResponse<Tenant>;
      setSite(res.data);
      setMessage('主题切换成功');
    } catch (err: unknown) {
      setMessage('切换失败: ' + (err instanceof Error ? err.message : '未知错误'));
    }
  }

  async function handleUninstall(themeId: number) {
    if (!confirm('确定要卸载这个主题吗？')) return;
    try {
      await api.creatorUninstallTheme(themeId);
      setInstalls(installs.filter((i) => i.theme_id !== themeId));
      setMessage('主题已卸载');
    } catch {
      setMessage('卸载失败');
    }
  }

  if (loading) {
    return (
      <div className="flex items-center justify-center h-64">
        <Loader2 className="w-6 h-6 animate-spin text-text-muted" />
      </div>
    );
  }

  // Current active platform theme dir_name (or empty string)
  const activeDirName =
    site?.theme_mode === 'platform' ? (site?.theme_name || '') : '';

  return (
    <div className="max-w-4xl">
      <div className="flex items-center justify-between mb-6">
        <h1 className="text-2xl font-bold text-text">主题管理</h1>
        <Link
          href="/creator/themes/marketplace"
          className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white rounded-lg text-sm font-medium hover:bg-primary/90"
        >
          <Store className="w-4 h-4" />
          浏览主题市场
        </Link>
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

      {/* Current theme */}
      <div className="bg-white rounded-xl border border-border p-6 mb-6">
        <h2 className="text-sm font-semibold text-text-muted uppercase tracking-wider mb-3">当前主题</h2>
        <div className="flex items-center gap-4">
          <div className="w-16 h-16 bg-primary/10 rounded-lg flex items-center justify-center">
            <Palette className="w-8 h-8 text-primary" />
          </div>
          <div className="flex-1">
            {/* Show display name if we can resolve it, otherwise show raw theme_name */}
            <div className="font-medium text-text">
              {site?.theme_mode === 'platform'
                ? (platformThemes.find((t) => t.dir_name === site?.theme_name)?.name ?? site?.theme_name ?? 'default')
                : (site?.theme_name || 'default')}
            </div>
            <div className="text-sm text-text-muted">
              模式: {site?.theme_mode || 'platform'} | 路径: {site?.theme_name || 'default'}
            </div>
            <div className="flex items-center gap-3 mt-3">
              <Link
                href="/creator/templates"
                className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-primary bg-primary/5 hover:bg-primary/10 rounded-lg transition-colors"
              >
                <FileCode className="w-3.5 h-3.5" />
                编辑模板文件
              </Link>
              {site?.default_site_url && (
                <a
                  href={site.default_site_url}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-text-secondary hover:text-text bg-bg-secondary rounded-lg transition-colors"
                >
                  <Eye className="w-3.5 h-3.5" />
                  预览站点
                </a>
              )}
            </div>
          </div>
        </div>
      </div>

      {/* Platform themes — fetched dynamically from server */}
      <h2 className="text-sm font-semibold text-text-muted uppercase tracking-wider mb-3">平台内置主题</h2>
      {platformThemes.length === 0 ? (
        <p className="text-sm text-text-muted mb-8">暂无可用的平台主题</p>
      ) : (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4 mb-8">
          {platformThemes.map((theme) => {
            // Active check uses dir_name to compare with stored theme_name
            const isActive = site?.theme_mode === 'platform' && activeDirName === theme.dir_name;
            return (
              <div
                key={theme.dir_name}
                className={`bg-white rounded-xl border p-4 transition-colors ${
                  isActive ? 'border-primary ring-1 ring-primary' : 'border-border hover:border-text-muted'
                }`}
              >
                <div className="w-full h-32 bg-bg-secondary rounded-lg mb-3 flex items-center justify-center">
                  <Palette className="w-10 h-10 text-text-muted" />
                </div>
                <div className="font-medium text-text text-sm">{theme.name}</div>
                {theme.description && (
                  <div className="text-xs text-text-muted mb-1">{theme.description}</div>
                )}
                <div className="text-xs text-text-muted/60 mb-3">
                  {theme.dir_name}{theme.version ? ` · v${theme.version}` : ''}
                </div>
                {isActive ? (
                  <span className="inline-flex items-center gap-1 text-xs text-primary font-medium">
                    <Check className="w-3 h-3" /> 当前使用中
                  </span>
                ) : (
                  <button
                    onClick={() => handleActivate('platform', theme.dir_name)}
                    className="text-xs text-primary hover:text-primary/80 font-medium"
                  >
                    启用此主题
                  </button>
                )}
              </div>
            );
          })}
        </div>
      )}

      {/* Installed marketplace themes */}
      {installs.length > 0 && (
        <>
          <h2 className="text-sm font-semibold text-text-muted uppercase tracking-wider mb-3">已安装的市场主题</h2>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
            {installs.map((install) => {
              const theme = install.theme;
              const isActive = site?.theme_mode === 'marketplace' && site?.theme_id === install.theme_id;
              return (
                <div
                  key={install.id}
                  className={`bg-white rounded-xl border p-4 ${
                    isActive ? 'border-primary ring-1 ring-primary' : 'border-border'
                  }`}
                >
                  <div className="w-full h-32 bg-bg-secondary rounded-lg mb-3 flex items-center justify-center">
                    <Palette className="w-10 h-10 text-text-muted" />
                  </div>
                  <div className="font-medium text-text text-sm">{theme?.name || '未知主题'}</div>
                  <div className="text-xs text-text-muted mb-3">v{install.version}</div>
                  <div className="flex items-center justify-between">
                    {isActive ? (
                      <span className="inline-flex items-center gap-1 text-xs text-primary font-medium">
                        <Check className="w-3 h-3" /> 当前使用中
                      </span>
                    ) : (
                      <button
                        onClick={() => handleActivate('marketplace', theme?.name || '', install.theme_id)}
                        className="text-xs text-primary hover:text-primary/80 font-medium"
                      >
                        启用
                      </button>
                    )}
                    <button
                      onClick={() => handleUninstall(install.theme_id)}
                      className="p-1 text-red-400 hover:text-red-600 rounded"
                    >
                      <Trash2 className="w-3 h-3" />
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        </>
      )}
    </div>
  );
}
