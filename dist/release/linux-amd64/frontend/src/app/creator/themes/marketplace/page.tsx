'use client';

import { useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { MarketplaceTheme, ThemeInstallation, ApiResponse } from '@/types';
import { Loader2, Download, Star, Search, Filter, Check } from 'lucide-react';

export default function ThemeMarketplacePage() {
  const [themes, setThemes] = useState<MarketplaceTheme[]>([]);
  const [installedIds, setInstalledIds] = useState<Set<number>>(new Set());
  const [loading, setLoading] = useState(true);
  const [installing, setInstalling] = useState<number | null>(null);
  const [message, setMessage] = useState('');
  const [search, setSearch] = useState('');
  const [category, setCategory] = useState('');
  const [engine, setEngine] = useState('');
  const [pricing, setPricing] = useState('');
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);

  useEffect(() => {
    loadThemes();
  }, [page, category, engine, pricing]);

  async function loadThemes() {
    setLoading(true);
    try {
      const params: Record<string, string> = { page: String(page), per_page: '12' };
      if (search) params.search = search;
      if (category) params.category = category;
      if (engine) params.engine = engine;
      if (pricing) params.pricing = pricing;

      const [res, installedRes] = await Promise.all([
        api.getMarketplaceThemes(params) as Promise<ApiResponse<MarketplaceTheme[]>>,
        api.creatorGetInstalledThemes().catch(() => ({ data: [] })) as Promise<ApiResponse<ThemeInstallation[]>>,
      ]);
      setThemes(res.data || []);
      setTotal(res.meta?.total || 0);

      const ids = new Set<number>();
      (installedRes.data || []).forEach((inst) => ids.add(inst.theme_id));
      setInstalledIds(ids);
    } catch {
      setMessage('加载失败');
    } finally {
      setLoading(false);
    }
  }

  async function handleInstall(themeId: number) {
    setInstalling(themeId);
    try {
      await api.creatorInstallTheme(themeId);
      setInstalledIds((prev) => new Set(prev).add(themeId));
      setMessage('主题安装成功！前往「主题管理」页面启用。');
    } catch (err: unknown) {
      setMessage('安装失败: ' + (err instanceof Error ? err.message : '未知错误'));
    } finally {
      setInstalling(null);
    }
  }

  function handleSearch() {
    setPage(1);
    loadThemes();
  }

  const categories = [
    { value: '', label: '全部' },
    { value: 'blog', label: '博客' },
    { value: 'portfolio', label: '作品集' },
    { value: 'newsletter', label: 'Newsletter' },
    { value: 'magazine', label: '杂志' },
    { value: 'docs', label: '文档' },
    { value: 'landing', label: '落地页' },
  ];

  return (
    <div>
      <h1 className="text-2xl font-bold text-text mb-6">主题市场</h1>

      {message && (
        <div
          className={`mb-4 px-4 py-2 rounded-lg text-sm ${
            message.includes('失败') ? 'bg-red-50 text-red-600' : 'bg-green-50 text-green-600'
          }`}
        >
          {message}
        </div>
      )}

      {/* Filters */}
      <div className="flex flex-wrap items-center gap-3 mb-6">
        <div className="flex-1 min-w-[200px] max-w-md relative">
          <Search className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-text-muted" />
          <input
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && handleSearch()}
            placeholder="搜索主题..."
            className="w-full pl-9 pr-3 py-2 border border-border rounded-lg text-sm"
          />
        </div>

        <div className="flex items-center gap-1">
          <Filter className="w-4 h-4 text-text-muted" />
          {categories.map((cat) => (
            <button
              key={cat.value}
              onClick={() => { setCategory(cat.value); setPage(1); }}
              className={`px-3 py-1.5 text-xs rounded-full transition-colors ${
                category === cat.value
                  ? 'bg-primary text-white'
                  : 'bg-bg-secondary text-text-secondary hover:bg-border'
              }`}
            >
              {cat.label}
            </button>
          ))}
        </div>

        <select
          value={engine}
          onChange={(e) => { setEngine(e.target.value); setPage(1); }}
          className="px-3 py-2 border border-border rounded-lg text-xs"
        >
          <option value="">所有引擎</option>
          <option value="go">Hugo/Go</option>
          <option value="handlebars">Ghost/Handlebars</option>
          <option value="dual">双引擎</option>
        </select>

        <select
          value={pricing}
          onChange={(e) => { setPricing(e.target.value); setPage(1); }}
          className="px-3 py-2 border border-border rounded-lg text-xs"
        >
          <option value="">全部价格</option>
          <option value="free">免费</option>
          <option value="paid">付费</option>
          <option value="freemium">免费增值</option>
        </select>
      </div>

      {loading ? (
        <div className="flex items-center justify-center h-64">
          <Loader2 className="w-6 h-6 animate-spin text-text-muted" />
        </div>
      ) : themes.length === 0 ? (
        <div className="text-center py-16 text-text-muted">暂无主题</div>
      ) : (
        <>
          <div className="grid grid-cols-3 gap-5">
            {themes.map((theme) => (
              <div key={theme.id} className="bg-white rounded-xl border border-border overflow-hidden hover:shadow-md transition-shadow">
                <div className="w-full h-40 bg-bg-secondary flex items-center justify-center">
                  {theme.screenshots ? (
                    <img
                      src={JSON.parse(theme.screenshots)[0]}
                      alt={theme.name}
                      className="w-full h-full object-cover"
                    />
                  ) : (
                    <span className="text-text-muted text-sm">预览图</span>
                  )}
                </div>
                <div className="p-4">
                  <div className="flex items-start justify-between mb-1">
                    <h3 className="font-medium text-text text-sm">{theme.name}</h3>
                    {theme.pricing === 'free' ? (
                      <span className="text-xs text-green-600 bg-green-50 px-2 py-0.5 rounded">免费</span>
                    ) : (
                      <span className="text-xs text-amber-600 bg-amber-50 px-2 py-0.5 rounded">
                        {theme.currency === 'CNY' ? '¥' : '$'}{theme.price}
                      </span>
                    )}
                  </div>
                  <p className="text-xs text-text-muted mb-3 line-clamp-2">{theme.description}</p>
                  <div className="flex items-center justify-between text-xs text-text-muted">
                    <div className="flex items-center gap-3">
                      <span className="flex items-center gap-0.5">
                        <Star className="w-3 h-3 text-amber-400 fill-amber-400" />
                        {theme.rating_avg.toFixed(1)}
                      </span>
                      <span className="flex items-center gap-0.5">
                        <Download className="w-3 h-3" />
                        {theme.install_count}
                      </span>
                    </div>
                    <span className="uppercase">{theme.engine_type}</span>
                  </div>
                  <div className="mt-3 pt-3 border-t border-border flex items-center justify-between">
                    <span className="text-xs text-text-muted">{theme.author_name}</span>
                    {installedIds.has(theme.id) ? (
                      <span className="inline-flex items-center gap-1 px-3 py-1.5 bg-green-50 text-green-600 rounded-lg text-xs font-medium">
                        <Check className="w-3 h-3" />
                        已安装
                      </span>
                    ) : (
                      <button
                        onClick={() => handleInstall(theme.id)}
                        disabled={installing === theme.id}
                        className="inline-flex items-center gap-1 px-3 py-1.5 bg-primary text-white rounded-lg text-xs font-medium hover:bg-primary/90 disabled:opacity-50"
                      >
                        {installing === theme.id ? (
                          <Loader2 className="w-3 h-3 animate-spin" />
                        ) : (
                          <Download className="w-3 h-3" />
                        )}
                        安装
                      </button>
                    )}
                  </div>
                </div>
              </div>
            ))}
          </div>

          {/* Pagination */}
          {total > 12 && (
            <div className="flex items-center justify-center gap-2 mt-6">
              <button
                onClick={() => setPage(Math.max(1, page - 1))}
                disabled={page <= 1}
                className="px-3 py-1.5 text-sm border border-border rounded-lg disabled:opacity-50"
              >
                上一页
              </button>
              <span className="text-sm text-text-muted">
                第 {page} 页 / 共 {Math.ceil(total / 12)} 页
              </span>
              <button
                onClick={() => setPage(page + 1)}
                disabled={page >= Math.ceil(total / 12)}
                className="px-3 py-1.5 text-sm border border-border rounded-lg disabled:opacity-50"
              >
                下一页
              </button>
            </div>
          )}
        </>
      )}
    </div>
  );
}
