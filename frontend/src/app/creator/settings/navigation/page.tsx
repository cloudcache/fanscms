'use client';

/**
 * Multi-language navigation editor.
 *
 * Backend stores tenants.settings.navigation as
 *   { menuName: { lang: [items] } }
 *
 * Three modes per (menuName, lang):
 *   custom  → array of items (creator-defined)
 *   auto    → key omitted entirely → CMS auto-builds at site build time
 *   empty   → empty array → "creator wants no menu in this lang"
 *
 * UI flow:
 *   - Top: language tabs derived from site localization (PUT /creator/site/localization).
 *   - "Copy from <default>" button to clone items into the active language.
 *   - Per-menu mode radio: 自定义 / 自动 / 不显示.
 *   - Default behaviour for first-time users: main menu in custom mode for each language;
 *     footer menu defaults to auto.
 *
 * See docs/theme-fallback-architecture.md §4.3.
 */

import { useEffect, useMemo, useState } from 'react';
import { api } from '@/lib/api';
import type { Tenant, ApiResponse } from '@/types';
import { Save, Loader2, Plus, Trash2, ArrowUp, ArrowDown, Copy, Globe } from 'lucide-react';

type MenuItem = {
  name: string;
  url: string;
  weight?: number;
  params?: { i18n_key?: string };
};

type MenuMode = 'custom' | 'auto' | 'empty';

type PerLangMenu = {
  mode: MenuMode;
  items: MenuItem[];
};

// menuName → lang → PerLangMenu
type MenusState = Record<string, Record<string, PerLangMenu>>;

const COMMON_I18N_KEYS = ['home', 'posts', 'articles', 'pages', 'categories', 'tags', 'about', 'contact'];

const MENU_DISPLAY_NAMES: Record<string, string> = {
  main: '主菜单',
  footer: '页脚菜单',
};

export default function NavigationSettingsPage() {
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState('');
  const [errorFlag, setErrorFlag] = useState(false);

  // Site languages — comes from localization settings; fall back to ['zh'].
  const [siteLangs, setSiteLangs] = useState<string[]>(['zh']);
  const [defaultLang, setDefaultLang] = useState<string>('zh');
  const [activeLang, setActiveLang] = useState<string>('zh');

  // The full menus structure.
  const [menus, setMenus] = useState<MenusState>({});

  useEffect(() => {
    loadAll();
  }, []);

  async function loadAll() {
    try {
      const [siteRes, locRes] = await Promise.all([
        api.creatorGetSite() as Promise<ApiResponse<Tenant>>,
        api.creatorGetLocalization().catch(() => null),
      ]);

      // Resolve languages
      let langs: string[] = ['zh'];
      let def = 'zh';
      const loc = (locRes as { data?: { enabled?: boolean; supported_languages?: string[]; default_language?: string } } | null)?.data;
      if (loc?.enabled && Array.isArray(loc.supported_languages) && loc.supported_languages.length > 0) {
        langs = loc.supported_languages.map((l) => l.toLowerCase().split('-')[0]);
        def = (loc.default_language || langs[0]).toLowerCase().split('-')[0];
      } else {
        const tenantLang = (siteRes.data.language || 'zh').toLowerCase().split('-')[0];
        langs = [tenantLang];
        def = tenantLang;
      }
      setSiteLangs(langs);
      setDefaultLang(def);
      setActiveLang(def);

      // Parse current navigation. Tolerates legacy [items] form.
      const settings = siteRes.data.settings ? JSON.parse(siteRes.data.settings) : {};
      const nav = settings.navigation;
      const initial: MenusState = {};

      const ensureMenu = (name: string) => {
        if (!initial[name]) initial[name] = {};
      };
      const ensureLang = (name: string, lang: string) => {
        ensureMenu(name);
        if (!initial[name][lang]) initial[name][lang] = { mode: 'auto', items: [] };
      };

      if (Array.isArray(nav)) {
        // Legacy single-array → upgrade to {main: {<def>: items}}.
        ensureLang('main', def);
        initial.main[def] = {
          mode: 'custom',
          items: nav.map((it: { label?: string; name?: string; url: string }) => ({
            name: it.label || it.name || '',
            url: it.url || '',
          })),
        };
      } else if (nav && typeof nav === 'object') {
        for (const [menuName, perLang] of Object.entries<Record<string, MenuItem[] | null>>(nav)) {
          for (const [lang, items] of Object.entries(perLang || {})) {
            ensureLang(menuName, lang);
            if (items === null) {
              initial[menuName][lang] = { mode: 'auto', items: [] };
            } else if (Array.isArray(items) && items.length === 0) {
              initial[menuName][lang] = { mode: 'empty', items: [] };
            } else if (Array.isArray(items)) {
              initial[menuName][lang] = { mode: 'custom', items: items.map(normalizeItem) };
            }
          }
        }
      }

      // Ensure every site lang has main + footer placeholders so the UI is stable.
      for (const lang of langs) {
        ensureLang('main', lang);
        ensureLang('footer', lang);
      }

      setMenus(initial);
    } catch (err: unknown) {
      console.error(err);
      setErrorFlag(true);
      setMessage('加载失败：' + (err instanceof Error ? err.message : '未知错误'));
    } finally {
      setLoading(false);
    }
  }

  function normalizeItem(raw: { name?: string; label?: string; url?: string; weight?: number; params?: { i18n_key?: string } }): MenuItem {
    return {
      name: raw.name || raw.label || '',
      url: raw.url || '',
      weight: raw.weight,
      params: raw.params?.i18n_key ? { i18n_key: raw.params.i18n_key } : undefined,
    };
  }

  function setMenu(menuName: string, lang: string, next: PerLangMenu) {
    setMenus((prev) => ({
      ...prev,
      [menuName]: { ...(prev[menuName] || {}), [lang]: next },
    }));
  }

  function addItem(menuName: string, lang: string) {
    const cur = menus[menuName]?.[lang] || { mode: 'auto', items: [] };
    const items = [...cur.items, { name: '', url: '', weight: (cur.items.length + 1) * 10 }];
    setMenu(menuName, lang, { mode: 'custom', items });
  }

  function removeItem(menuName: string, lang: string, idx: number) {
    const cur = menus[menuName]?.[lang];
    if (!cur) return;
    const items = cur.items.filter((_, i) => i !== idx);
    setMenu(menuName, lang, { ...cur, items });
  }

  function updateItem(menuName: string, lang: string, idx: number, patch: Partial<MenuItem>) {
    const cur = menus[menuName]?.[lang];
    if (!cur) return;
    const items = cur.items.map((it, i) => (i === idx ? { ...it, ...patch } : it));
    setMenu(menuName, lang, { ...cur, items });
  }

  function moveItem(menuName: string, lang: string, idx: number, dir: -1 | 1) {
    const cur = menus[menuName]?.[lang];
    if (!cur) return;
    const target = idx + dir;
    if (target < 0 || target >= cur.items.length) return;
    const items = [...cur.items];
    [items[idx], items[target]] = [items[target], items[idx]];
    setMenu(menuName, lang, { ...cur, items });
  }

  function setMode(menuName: string, lang: string, mode: MenuMode) {
    const cur = menus[menuName]?.[lang] || { mode: 'auto', items: [] };
    setMenu(menuName, lang, { mode, items: cur.items });
  }

  function copyFromDefault(menuName: string, targetLang: string) {
    if (targetLang === defaultLang) return;
    const src = menus[menuName]?.[defaultLang];
    if (!src) return;
    // Shallow copy items; URLs may need manual adjustment per language but
    // we leave them as-is (creator can re-prefix /en/ etc. afterwards).
    const items = src.items.map((it) => ({ ...it }));
    setMenu(menuName, targetLang, { mode: 'custom', items });
  }

  async function handleSave() {
    setSaving(true);
    setMessage('');
    setErrorFlag(false);

    // Build payload: omit auto-mode entries, keep empty arrays for empty mode.
    const payload: Record<string, Record<string, MenuItem[]>> = {};
    for (const [menuName, perLang] of Object.entries(menus)) {
      for (const [lang, m] of Object.entries(perLang)) {
        if (m.mode === 'auto') continue; // omit → triggers auto-build
        if (!payload[menuName]) payload[menuName] = {};
        if (m.mode === 'empty') {
          payload[menuName][lang] = [];
          continue;
        }
        // custom: validate
        const valid = m.items.filter((it) => it.name.trim() && it.url.trim());
        const dangerous = valid.find((it) => {
          const u = it.url.toLowerCase().trim();
          return u.startsWith('javascript:') || u.startsWith('data:') || u.startsWith('vbscript:');
        });
        if (dangerous) {
          setSaving(false);
          setErrorFlag(true);
          setMessage(`[${menuName}/${lang}] URL 不允许使用 javascript:/data:/vbscript: 协议`);
          return;
        }
        if (valid.length === 0) {
          // Allow empty custom list — treat as "explicit empty".
          payload[menuName][lang] = [];
          continue;
        }
        payload[menuName][lang] = valid.map((it, idx) => ({
          name: it.name.trim(),
          url: it.url.trim(),
          weight: it.weight ?? (idx + 1) * 10,
          ...(it.params?.i18n_key ? { params: { i18n_key: it.params.i18n_key } } : {}),
        }));
      }
    }

    try {
      const res = await fetch('/api/creator/site/menus', {
        method: 'PUT',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ menus: payload }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.message || res.statusText);
      }
      setMessage('保存成功');
    } catch (err: unknown) {
      setErrorFlag(true);
      setMessage('保存失败：' + (err instanceof Error ? err.message : '未知错误'));
    } finally {
      setSaving(false);
    }
  }

  const isMultiLang = siteLangs.length > 1;
  const menuNames = useMemo(() => {
    const names = new Set(Object.keys(menus));
    names.add('main');
    names.add('footer');
    return Array.from(names);
  }, [menus]);

  if (loading) {
    return (
      <div className="flex items-center justify-center h-64">
        <Loader2 className="w-6 h-6 animate-spin text-text-muted" />
      </div>
    );
  }

  return (
    <div className="max-w-3xl">
      <div className="flex items-center justify-between mb-6">
        <h1 className="text-2xl font-bold text-text">导航菜单</h1>
        {isMultiLang && (
          <div className="text-xs text-text-muted flex items-center gap-1">
            <Globe size={12} />
            站点语言: {siteLangs.join(' / ')}
          </div>
        )}
      </div>

      {message && (
        <div
          className={`mb-4 px-4 py-2 rounded-lg text-sm border ${
            errorFlag ? 'bg-red-50 text-red-600 border-red-200' : 'bg-green-50 text-green-600 border-green-200'
          }`}
        >
          {message}
        </div>
      )}

      {/* Language tabs */}
      {isMultiLang && (
        <div className="flex items-center gap-1 mb-4 border-b border-border">
          {siteLangs.map((lang) => (
            <button
              key={lang}
              onClick={() => setActiveLang(lang)}
              className={`px-3 py-2 text-sm font-medium border-b-2 transition-colors -mb-px ${
                activeLang === lang
                  ? 'text-primary border-primary'
                  : 'text-text-muted border-transparent hover:text-text'
              }`}
            >
              {lang.toUpperCase()}
              {lang === defaultLang && (
                <span className="ml-1 text-xs text-text-muted">(默认)</span>
              )}
            </button>
          ))}
        </div>
      )}

      {/* Menus */}
      <div className="space-y-6">
        {menuNames.map((menuName) => {
          const perLang = menus[menuName] || {};
          const m = perLang[activeLang] || { mode: 'auto', items: [] };

          return (
            <section key={menuName} className="bg-white rounded-xl border border-border p-5">
              <div className="flex items-center justify-between mb-4">
                <h2 className="text-base font-semibold text-text">
                  {MENU_DISPLAY_NAMES[menuName] || menuName}
                  <span className="ml-2 text-xs text-text-muted font-normal">
                    .Site.Menus.{menuName}
                  </span>
                </h2>
                {isMultiLang && activeLang !== defaultLang && perLang[defaultLang]?.items.length ? (
                  <button
                    onClick={() => copyFromDefault(menuName, activeLang)}
                    className="text-xs text-primary hover:underline inline-flex items-center gap-1"
                  >
                    <Copy size={12} />
                    从 {defaultLang.toUpperCase()} 复制
                  </button>
                ) : null}
              </div>

              {/* Mode */}
              <div className="flex items-center gap-4 text-sm mb-4">
                <label className="text-text-muted">模式:</label>
                {(['custom', 'auto', 'empty'] as MenuMode[]).map((mode) => (
                  <label key={mode} className="inline-flex items-center gap-1.5 cursor-pointer">
                    <input
                      type="radio"
                      name={`mode-${menuName}-${activeLang}`}
                      checked={m.mode === mode}
                      onChange={() => setMode(menuName, activeLang, mode)}
                      className="text-primary focus:ring-primary"
                    />
                    {mode === 'custom' && '自定义'}
                    {mode === 'auto' && '自动'}
                    {mode === 'empty' && '不显示'}
                  </label>
                ))}
              </div>

              {/* Mode hint */}
              {m.mode === 'auto' && (
                <p className="text-xs text-text-muted bg-bg-secondary rounded-lg p-3">
                  CMS 在构建时自动生成（首页 / 文章 / 分类 入口）
                </p>
              )}
              {m.mode === 'empty' && (
                <p className="text-xs text-text-muted bg-bg-secondary rounded-lg p-3">
                  此语言下不渲染该菜单
                </p>
              )}

              {/* Items editor */}
              {m.mode === 'custom' && (
                <>
                  <div className="space-y-2 mb-3">
                    {m.items.length === 0 && (
                      <p className="text-xs text-text-muted py-2">尚无菜单项</p>
                    )}
                    {m.items.map((item, idx) => (
                      <div key={idx} className="grid grid-cols-12 gap-2 items-start">
                        <div className="col-span-3">
                          <input
                            type="text"
                            value={item.name}
                            onChange={(e) => updateItem(menuName, activeLang, idx, { name: e.target.value })}
                            placeholder="名称"
                            className="w-full h-9 px-2 rounded-lg border border-border text-sm focus:outline-none focus:border-primary"
                          />
                        </div>
                        <div className="col-span-5">
                          <input
                            type="text"
                            value={item.url}
                            onChange={(e) => updateItem(menuName, activeLang, idx, { url: e.target.value })}
                            placeholder="/path 或 https://..."
                            className="w-full h-9 px-2 rounded-lg border border-border text-sm focus:outline-none focus:border-primary"
                          />
                        </div>
                        <div className="col-span-3">
                          <select
                            value={item.params?.i18n_key || ''}
                            onChange={(e) =>
                              updateItem(menuName, activeLang, idx, {
                                params: e.target.value ? { i18n_key: e.target.value } : undefined,
                              })
                            }
                            className="w-full h-9 px-2 rounded-lg border border-border text-sm focus:outline-none focus:border-primary bg-white"
                            title="可选：用于跨语言自动翻译菜单标签"
                          >
                            <option value="">i18n_key (可选)</option>
                            {COMMON_I18N_KEYS.map((k) => (
                              <option key={k} value={k}>{k}</option>
                            ))}
                          </select>
                        </div>
                        <div className="col-span-1 flex justify-end items-center gap-0.5">
                          <button
                            onClick={() => moveItem(menuName, activeLang, idx, -1)}
                            disabled={idx === 0}
                            className="p-1 text-text-muted hover:text-text disabled:opacity-30"
                            title="上移"
                          >
                            <ArrowUp size={14} />
                          </button>
                          <button
                            onClick={() => moveItem(menuName, activeLang, idx, 1)}
                            disabled={idx === m.items.length - 1}
                            className="p-1 text-text-muted hover:text-text disabled:opacity-30"
                            title="下移"
                          >
                            <ArrowDown size={14} />
                          </button>
                          <button
                            onClick={() => removeItem(menuName, activeLang, idx)}
                            className="p-1 text-red-400 hover:text-red-600 hover:bg-red-50 rounded transition-colors"
                            title="删除"
                          >
                            <Trash2 size={14} />
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                  <button
                    onClick={() => addItem(menuName, activeLang)}
                    className="inline-flex items-center gap-1 text-sm text-primary hover:text-primary/80"
                  >
                    <Plus size={14} />
                    添加菜单项
                  </button>
                </>
              )}
            </section>
          );
        })}
      </div>

      <div className="mt-6 flex items-center gap-3">
        <button
          onClick={handleSave}
          disabled={saving}
          className="inline-flex items-center gap-2 px-4 py-2 bg-primary text-white rounded-lg text-sm font-medium hover:bg-primary/90 disabled:opacity-50 transition-colors"
        >
          {saving ? <Loader2 className="w-4 h-4 animate-spin" /> : <Save className="w-4 h-4" />}
          保存
        </button>
        <p className="text-xs text-text-muted">
          保存后会触发全站重建以刷新所有页面的菜单。
        </p>
      </div>
    </div>
  );
}
