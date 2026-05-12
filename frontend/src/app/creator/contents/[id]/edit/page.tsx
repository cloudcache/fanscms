'use client';

import { useState, useEffect, useCallback, useRef } from 'react';
import { useParams, useRouter } from 'next/navigation';
import Link from 'next/link';
import { api } from '@/lib/api';
import type { Content, Category, Tag, ContentVersion, VisitorPlan, ApiResponse } from '@/types';
import MarkdownEditor from '@/app/admin/contents/[id]/edit/MarkdownEditor';
import VisualEditorPanel from '@/components/VisualEditorPanel';
import ContentPreviewCanvas from '@/components/ContentPreviewCanvas';
import {
  ArrowLeft,
  Save,
  Eye,
  Pencil,
  PanelLeftClose,
  PanelLeftOpen,
  Clock,
  ChevronDown,
  ChevronUp,
  RotateCcw,
  DollarSign,
} from 'lucide-react';

function parseJSONValue<T>(raw?: string, fallback?: T): T | undefined {
  if (!raw) return fallback;
  try {
    return JSON.parse(raw) as T;
  } catch {
    return fallback;
  }
}

const STATUS_LABELS: Record<string, string> = {
  draft: '草稿',
  review: '审核中',
  published: '已发布',
  hidden: '已隐藏',
};

const STATUS_COLORS: Record<string, string> = {
  draft: 'bg-gray-100 text-gray-600',
  review: 'bg-amber-100 text-amber-700',
  published: 'bg-green-100 text-green-700',
  hidden: 'bg-red-100 text-red-600',
};

const VISIBILITY_LABELS: Record<string, string> = {
  public: '公开',
  login_required: '登录即可',
  subscription_required: '按订阅计划',
  purchased: '单篇付费',
  tier_required: '按会员等级',
  hidden: '隐藏',
};

// Creator status transitions: draft→published (backend auto-redirects to review if moderation required)
const STATUS_TRANSITIONS: Record<string, { status: string; label: string; primary?: boolean }[]> = {
  draft: [{ status: 'published', label: '发布', primary: true }],
  review: [{ status: 'draft', label: '撤回草稿' }],
  published: [{ status: 'hidden', label: '隐藏' }, { status: 'draft', label: '撤回草稿' }],
  hidden: [{ status: 'draft', label: '撤回草稿' }],
};

function CategoryCheckboxTree({
  categories,
  selected,
  onChange,
  depth = 0,
}: {
  categories: Category[];
  selected: number[];
  onChange: (ids: number[]) => void;
  depth?: number;
}) {
  const toggle = (id: number) => {
    if (selected.includes(id)) {
      onChange(selected.filter((s) => s !== id));
    } else {
      onChange([...selected, id]);
    }
  };

  return (
    <div className={depth > 0 ? 'ml-5' : ''}>
      {categories.map((cat) => (
        <div key={cat.id}>
          <label className="flex items-center gap-2 py-1 cursor-pointer text-sm text-text hover:text-primary transition-colors">
            <input
              type="checkbox"
              checked={selected.includes(cat.id)}
              onChange={() => toggle(cat.id)}
              className="rounded border-border text-primary focus:ring-primary"
            />
            {cat.name}
          </label>
          {cat.children && cat.children.length > 0 && (
            <CategoryCheckboxTree
              categories={cat.children}
              selected={selected}
              onChange={onChange}
              depth={depth + 1}
            />
          )}
        </div>
      ))}
    </div>
  );
}

export default function CreatorEditContentPage() {
  const params = useParams();
  const router = useRouter();
  const id = params.id as string;

  // Site URL — used by the "访问站点" loop-closing CTA after publish.
  // Resolved once on mount via the tenant info endpoint.
  const [siteURL, setSiteURL] = useState<string>('');

  const [content, setContent] = useState<Content | null>(null);
  const [markdown, setMarkdown] = useState('');
  const [loading, setLoading] = useState(true);
  const [previewMode, setPreviewMode] = useState(false);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [sidebarPreferenceReady, setSidebarPreferenceReady] = useState(false);

  // Metadata form state
  const [title, setTitle] = useState('');
  const [excerpt, setExcerpt] = useState('');
  const [coverImageUrl, setCoverImageUrl] = useState('');
  const [visibility, setVisibility] = useState('public');
  const [language, setLanguage] = useState('zh-CN');
  // Layout — Hugo front matter `layout` slug. Empty string = use Hugo's
  // default lookup chain. Theme-specific layout names (e.g. "landing",
  // "docs", "full-width") are surfaced when the active theme contract
  // lists them; for P0 we ship a small built-in list.
  const [layout, setLayout] = useState<string>('');
  const [themeLayouts, setThemeLayouts] = useState<string[]>([]);
  const [categoryIds, setCategoryIds] = useState<number[]>([]);
  const [tagIds, setTagIds] = useState<number[]>([]);

  // Reference data
  const [categories, setCategories] = useState<Category[]>([]);
  const [tags, setTags] = useState<Tag[]>([]);

  // Versions
  const [versions, setVersions] = useState<ContentVersion[]>([]);
  const [showVersions, setShowVersions] = useState(false);

  // Visitor plans for paid content tags
  const [visitorPlans, setVisitorPlans] = useState<VisitorPlan[]>([]);
  const [showTOCEnabled, setShowTOCEnabled] = useState(false);

  // Single-content pricing state
  const [singlePrice, setSinglePrice] = useState<string>('');
  const [singleCurrency, setSingleCurrency] = useState('CNY');
  const [priceSaving, setPriceSaving] = useState(false);
  const [priceSaved, setPriceSaved] = useState(false);

  // Save status
  const [saveStatus, setSaveStatus] = useState<'saved' | 'unsaved' | 'saving'>('saved');
  const [metaSaving, setMetaSaving] = useState(false);
  const autoSaveTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const lastSavedMarkdown = useRef('');
  const [locatePattern, setLocatePattern] = useState('');
  const heroRef = useRef<HTMLDivElement | null>(null);
  const tocRef = useRef<HTMLDivElement | null>(null);
  const gateRef = useRef<HTMLDivElement | null>(null);
  const pricingRef = useRef<HTMLDivElement | null>(null);
  const markdownRef = useRef<HTMLDivElement | null>(null);
  const [focusedSurface, setFocusedSurface] = useState<string>('');

  useEffect(() => {
    const storageKey = 'creator-content-editor-sidebar-collapsed';
    try {
      const saved = window.localStorage.getItem(storageKey);
      if (saved === '1' || saved === '0') {
        setSidebarCollapsed(saved === '1');
      } else {
        setSidebarCollapsed(window.innerWidth < 1600);
      }
    } catch {
      setSidebarCollapsed(false);
    } finally {
      setSidebarPreferenceReady(true);
    }
  }, []);

  useEffect(() => {
    if (!sidebarPreferenceReady) return;
    try {
      window.localStorage.setItem('creator-content-editor-sidebar-collapsed', sidebarCollapsed ? '1' : '0');
    } catch {}
  }, [sidebarCollapsed, sidebarPreferenceReady]);

  // Load content
  useEffect(() => {
    let cancelled = false;
    async function loadContent() {
      try {
        const [contentRes, markdownRes, catRes, tagRes] = await Promise.all([
          api.creatorGetContent(id) as Promise<ApiResponse<Content>>,
          api.creatorGetMarkdown(id) as Promise<ApiResponse<{ content: string }>>,
          api.getCategories() as Promise<ApiResponse<Category[]>>,
          api.getTags() as Promise<ApiResponse<Tag[]>>,
        ]);

        if (cancelled) return;

        const c = contentRes.data;
        setContent(c);
        setTitle(c.title || '');
        setExcerpt(c.excerpt || '');
        setCoverImageUrl(c.cover_image_url || '');
        setVisibility(c.visibility || 'public');
        setLayout(c.layout || '');
        setLanguage(c.language || 'zh-CN');
        const meta = parseJSONValue<Record<string, unknown>>(c.meta_json, {});
        setShowTOCEnabled(Boolean(meta?.show_toc));
        setCategoryIds(c.categories?.map((cat) => cat.id) || []);
        setTagIds(c.tags?.map((tag) => tag.id) || []);
        if (c.single_price != null) setSinglePrice(String(c.single_price));
        if (c.single_currency) setSingleCurrency(c.single_currency);

        const md = markdownRes.data?.content || '';
        setMarkdown(md);
        lastSavedMarkdown.current = md;

        setCategories(catRes.data || []);
        setTags(tagRes.data || []);

        // Load visitor plans for paid content tags
        api.creatorGetVisitorPlans()
          .then((res) => { if (!cancelled) setVisitorPlans(res.data || []); })
          .catch(() => {});

        // Load available layouts from the active theme
        api.creatorGetThemeLayouts()
          .then((res) => { if (!cancelled) setThemeLayouts((res as ApiResponse<string[]>).data || []); })
          .catch(() => {});

        // Resolve the live site URL so "访问站点" works after publish.
        api.creatorGetSite()
          .then((res) => {
            if (cancelled) return;
            const t = (res as { data: { default_site_url?: string } }).data;
            if (t.default_site_url) setSiteURL(t.default_site_url);
          })
          .catch(() => {});
      } catch (err) {
        console.error('Failed to load content:', err);
      } finally {
        if (!cancelled) setLoading(false);
      }
    }
    loadContent();
    return () => { cancelled = true; };
  }, [id]);

  // Load versions
  const loadVersions = useCallback(async () => {
    try {
      const res = (await api.creatorGetVersions(id)) as ApiResponse<ContentVersion[]>;
      setVersions(res.data || []);
    } catch (err) {
      console.error('Failed to load versions:', err);
    }
  }, [id]);

  useEffect(() => {
    if (showVersions) loadVersions();
  }, [showVersions, loadVersions]);

  // Auto-save markdown every 30 seconds
  useEffect(() => {
    if (markdown !== lastSavedMarkdown.current) {
      setSaveStatus('unsaved');
      if (autoSaveTimer.current) clearTimeout(autoSaveTimer.current);
      autoSaveTimer.current = setTimeout(async () => {
        setSaveStatus('saving');
        try {
          await api.creatorSaveMarkdown(id, markdown, true);
          lastSavedMarkdown.current = markdown;
          setSaveStatus('saved');
        } catch {
          setSaveStatus('unsaved');
        }
      }, 30000);
    }
    return () => {
      if (autoSaveTimer.current) clearTimeout(autoSaveTimer.current);
    };
  }, [markdown, id]);

  // Manual save (creates version)
  const handleManualSave = useCallback(async () => {
    setSaveStatus('saving');
    try {
      await api.creatorSaveMarkdown(id, markdown, false);
      lastSavedMarkdown.current = markdown;
      setSaveStatus('saved');
      if (showVersions) loadVersions();
    } catch {
      setSaveStatus('unsaved');
    }
  }, [id, markdown, showVersions, loadVersions]);

  // Save metadata
  const handleSaveMeta = async () => {
    setMetaSaving(true);
    try {
      await api.creatorUpdateContent(id, {
        title: title.trim(),
        excerpt: excerpt.trim() || undefined,
        cover_image_url: coverImageUrl.trim() || undefined,
        visibility,
        language,
        // Layout — empty string clears it (use Hugo default lookup chain).
        layout: layout,
        category_ids: categoryIds,
        tag_ids: tagIds,
      });
      const res = (await api.creatorGetContent(id)) as ApiResponse<Content>;
      setContent(res.data);
    } catch (err) {
      console.error('Failed to update metadata:', err);
    } finally {
      setMetaSaving(false);
    }
  };

  // Save single pricing
  const handleSavePricing = async () => {
    setPriceSaving(true);
    setPriceSaved(false);
    try {
      const price = singlePrice.trim() === '' ? null : parseFloat(singlePrice);
      await api.creatorUpdateContentPricing(id, price, singleCurrency);
      setPriceSaved(true);
      setTimeout(() => setPriceSaved(false), 2000);
    } catch (err) {
      console.error('Failed to save pricing:', err);
    } finally {
      setPriceSaving(false);
    }
  };

  // Status change
  const handleStatusChange = async (newStatus: string) => {
    try {
      const statusRes = await api.creatorUpdateContentStatus(id, newStatus) as ApiResponse<Content>;
      // Backend may redirect to review and return a moderation message
      if (statusRes.message && statusRes.message !== 'success') {
        alert(statusRes.message);
      }
      const res = (await api.creatorGetContent(id)) as ApiResponse<Content>;
      setContent(res.data);
    } catch (err) {
      console.error('Failed to change status:', err);
    }
  };

  // Rollback
  const handleRollback = async (version: number) => {
    if (!window.confirm(`确定要回滚到版本 ${version} 吗？当前未保存的内容将丢失。`)) return;
    try {
      await api.creatorRollbackVersion(id, version);
      const res = (await api.creatorGetMarkdown(id)) as ApiResponse<{ content: string }>;
      const md = res.data?.content || '';
      setMarkdown(md);
      lastSavedMarkdown.current = md;
      setSaveStatus('saved');
      loadVersions();
    } catch (err) {
      console.error('Failed to rollback:', err);
    }
  };

  const toggleTag = (tagId: number) => {
    setTagIds((prev) =>
      prev.includes(tagId) ? prev.filter((t) => t !== tagId) : [...prev, tagId]
    );
  };

  const refreshContentSnapshot = useCallback(async () => {
    const res = (await api.creatorGetContent(id)) as ApiResponse<Content>;
    const next = res.data;
    setContent(next);
    setVisibility(next.visibility || 'public');
    setCoverImageUrl(next.cover_image_url || '');
    const meta = parseJSONValue<Record<string, unknown>>(next.meta_json, {});
    setShowTOCEnabled(Boolean(meta?.show_toc));
  }, [id]);

  const togglePreviewTOC = useCallback(async () => {
    const res = await api.creatorPatchVisualEditorComponent(id, 'toc', {
      show_toc: !showTOCEnabled,
    }, false) as ApiResponse<unknown>;
    if (res) {
      setShowTOCEnabled((current) => !current);
      await refreshContentSnapshot();
    }
  }, [id, refreshContentSnapshot, showTOCEnabled]);

  const focusSurface = useCallback((surface: 'hero' | 'toc' | 'gate' | 'pricing' | 'markdown') => {
    const map: Record<string, React.RefObject<HTMLDivElement | null>> = {
      hero: heroRef,
      toc: tocRef,
      gate: gateRef,
      pricing: pricingRef,
      markdown: markdownRef,
    };
    setFocusedSurface(surface);
    map[surface]?.current?.scrollIntoView({ behavior: 'smooth', block: 'center' });
    window.setTimeout(() => setFocusedSurface((current) => (current === surface ? '' : current)), 1800);
  }, []);

  const locateMarkdownBlock = useCallback((pattern: string) => {
    setLocatePattern(pattern);
    window.setTimeout(() => setLocatePattern(''), 0);
  }, []);

  const handleUpdateShortcodeBlock = useCallback(async (blockId: string, fields: Record<string, unknown>) => {
    await api.creatorPatchVisualEditorComponent(
      id,
      'article_blocks',
      {
        block_operation: { action: 'update', block_id: blockId, fields },
      },
      false
    );
    const mdRes = (await api.creatorGetMarkdown(id)) as ApiResponse<{ content: string }>;
    const nextMarkdown = mdRes.data?.content || '';
    setMarkdown(nextMarkdown);
    lastSavedMarkdown.current = nextMarkdown;
    setSaveStatus('saved');
    await refreshContentSnapshot();
  }, [id, refreshContentSnapshot]);

  const handleUpdateBlockFields = useCallback(async (blockId: string, fields: Record<string, unknown>) => {
    await api.creatorPatchVisualEditorComponent(
      id,
      'article_blocks',
      {
        block_operation: { action: 'update', block_id: blockId, fields },
      },
      false
    );
    const mdRes = (await api.creatorGetMarkdown(id)) as ApiResponse<{ content: string }>;
    const nextMarkdown = mdRes.data?.content || '';
    setMarkdown(nextMarkdown);
    lastSavedMarkdown.current = nextMarkdown;
    setSaveStatus('saved');
    await refreshContentSnapshot();
  }, [id, refreshContentSnapshot]);

  const handleOperateBlock = useCallback(
    async (blockId: string, action: 'move' | 'remove', direction?: 'up' | 'down') => {
      await api.creatorPatchVisualEditorComponent(
        id,
        'article_blocks',
        {
          block_operation: { action, block_id: blockId, direction },
        },
        false
      );
      const mdRes = (await api.creatorGetMarkdown(id)) as ApiResponse<{ content: string }>;
      const nextMarkdown = mdRes.data?.content || '';
      setMarkdown(nextMarkdown);
      lastSavedMarkdown.current = nextMarkdown;
      setSaveStatus('saved');
      await refreshContentSnapshot();
    },
    [id, refreshContentSnapshot]
  );

  if (loading) {
    return (
      <div className="flex items-center justify-center py-20">
        <div className="w-8 h-8 border-2 border-primary border-t-transparent rounded-full animate-spin" />
      </div>
    );
  }

  if (!content) {
    return (
      <div className="text-center py-20 text-text-muted">
        内容不存在或已被删除
      </div>
    );
  }

  const transitions = STATUS_TRANSITIONS[content.status] || [];

  return (
    <div className="max-w-full">
      {/* Header */}
      <div className="flex items-center justify-between mb-4">
        <div className="flex items-center gap-3">
          <Link
            href="/creator/contents"
            className="inline-flex items-center gap-1 text-sm text-text-secondary hover:text-text transition-colors"
          >
            <ArrowLeft size={16} />
            返回
          </Link>
          <h1 className="text-lg font-bold text-text truncate max-w-md">
            {content.title}
          </h1>
          <span className={`inline-block px-2 py-0.5 rounded-full text-xs font-medium ${STATUS_COLORS[content.status] || 'bg-gray-100 text-gray-600'}`}>
            {STATUS_LABELS[content.status] || content.status}
          </span>
        </div>

        <div className="flex items-center gap-2">
          {/* 发布闭环最后一环：发布完成 → 访问站点。
              published 状态下永远显示访问入口，强化「写完能立刻看到」的反馈。 */}
          {content.status === 'published' && siteURL && (
            <a
              href={`${siteURL.replace(/\/$/, '')}/${content.slug}/`}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-lg border border-primary text-primary hover:bg-primary/5 transition-colors"
              title="在新标签打开公开页面"
            >
              <Eye size={13} />
              访问站点
            </a>
          )}

          {transitions.map((t) => (
            <button
              key={t.status}
              onClick={() => handleStatusChange(t.status)}
              className={`px-3 py-1.5 text-xs font-medium rounded-lg transition-colors ${
                (t as { primary?: boolean }).primary
                  ? 'bg-primary text-white hover:bg-primary/90'
                  : 'border border-border text-text-secondary hover:bg-bg-secondary hover:text-text'
              }`}
            >
              {t.label}
            </button>
          ))}
        </div>
      </div>

      {/* Two-panel layout */}
      <div className="flex gap-4" style={{ height: 'calc(100vh - 180px)' }}>
        {/* Left panel: Metadata */}
        <div
          className={`shrink-0 overflow-y-auto transition-all duration-200 ${
            sidebarCollapsed ? 'w-14' : 'w-80'
          }`}
        >
          <div className="sticky top-0 z-10 mb-3">
            <button
              type="button"
              onClick={() => setSidebarCollapsed((v) => !v)}
              className="flex w-full items-center justify-between rounded-xl border border-border bg-white px-3 py-2 text-xs font-medium text-text-secondary shadow-sm transition-colors hover:bg-bg-secondary hover:text-text"
              title={sidebarCollapsed ? '展开工作区侧栏' : '收起工作区侧栏'}
            >
              {sidebarCollapsed ? (
                <span className="mx-auto inline-flex items-center gap-1">
                  <PanelLeftOpen size={14} />
                </span>
              ) : (
                <>
                  <span className="inline-flex items-center gap-2">
                    <PanelLeftClose size={14} />
                    收起工作区侧栏
                  </span>
                  <span className="text-[11px] text-text-muted">扩大编辑区</span>
                </>
              )}
            </button>
          </div>
          {sidebarCollapsed ? (
            <div className="flex h-[calc(100%-3.25rem)] flex-col items-center gap-3 rounded-xl border border-border bg-white px-2 py-4 text-center">
              <button
                type="button"
                onClick={() => setSidebarCollapsed(false)}
                className="inline-flex h-9 w-9 items-center justify-center rounded-lg border border-border text-text-secondary transition-colors hover:bg-bg-secondary hover:text-text"
                title="展开内容属性与 Workspace"
              >
                <PanelLeftOpen size={16} />
              </button>
              <div className="[writing-mode:vertical-rl] text-[11px] tracking-[0.2em] text-text-muted">
                内容属性 / Workspace
              </div>
            </div>
          ) : (
            <>
          <div
            ref={tocRef}
            className={`bg-white rounded-xl border border-border p-4 space-y-4 ${focusedSurface === 'toc' ? 'ring-2 ring-primary/40' : ''}`}
          >
            <h2 className="text-sm font-semibold text-text">内容属性</h2>

            <div ref={heroRef} className={focusedSurface === 'hero' ? 'rounded-lg ring-2 ring-primary/40 p-2 -m-2' : ''}>
              <label className="block text-xs font-medium text-text-secondary mb-1">标题</label>
              <input
                type="text"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary transition-colors"
              />
            </div>

            <div ref={gateRef} className={`grid grid-cols-2 gap-3 ${focusedSurface === 'gate' ? 'rounded-lg ring-2 ring-primary/40 p-2 -m-2' : ''}`}>
              <div>
                <label className="block text-xs font-medium text-text-secondary mb-1">可见性</label>
                <select
                  value={visibility}
                  onChange={(e) => setVisibility(e.target.value)}
                  className="w-full h-9 px-2 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
                >
                  <option value="public">公开</option>
                  <option value="login_required">登录即可</option>
                  <option value="subscription_required">按订阅计划</option>
                  <option value="purchased">单篇付费</option>
                  <option value="tier_required">按会员等级</option>
                  <option value="hidden">隐藏</option>
                </select>
                <p className="mt-1 text-[11px] text-text-muted">
                  具体绑定哪些创作者订阅计划，请在右侧“结构编辑层”的 Gate 面板里选择。
                </p>
              </div>
              <div>
                <label className="block text-xs font-medium text-text-secondary mb-1">语言</label>
                <select
                  value={language}
                  onChange={(e) => setLanguage(e.target.value)}
                  className="w-full h-9 px-2 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
                >
                  <option value="zh-CN">中文</option>
                  <option value="en">English</option>
                </select>
              </div>
            </div>

            {/* Layout — free input + datalist autocomplete from active theme */}
            <div>
              <label className="block text-xs font-medium text-text-secondary mb-1">
                布局模板
                <span className="ml-1 text-text-muted font-normal">(layout)</span>
              </label>
              <input
                type="text"
                list="theme-layouts"
                value={layout}
                onChange={(e) => setLayout(e.target.value)}
                placeholder="留空使用默认布局"
                className="w-full h-9 px-2 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
              />
              {themeLayouts.length > 0 && (
                <datalist id="theme-layouts">
                  {themeLayouts.map((l) => (
                    <option key={l} value={l} />
                  ))}
                </datalist>
              )}
              {layout && (
                <p className="mt-1 text-xs text-text-muted">
                  对应主题中的 <code className="px-1 py-0.5 rounded bg-bg-secondary">{layout}.html</code>
                </p>
              )}
            </div>

            <div>
              <label className="block text-xs font-medium text-text-secondary mb-1">摘要</label>
              <textarea
                value={excerpt}
                onChange={(e) => setExcerpt(e.target.value)}
                rows={2}
                className="w-full px-3 py-2 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary resize-none transition-colors"
              />
            </div>

            <div>
              <label className="block text-xs font-medium text-text-secondary mb-1">封面图片 URL</label>
              <input
                type="text"
                value={coverImageUrl}
                onChange={(e) => setCoverImageUrl(e.target.value)}
                placeholder="https://..."
                className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text placeholder:text-text-muted focus:outline-none focus:border-primary transition-colors"
              />
            </div>

            {/* Categories */}
            <div>
              <label className="block text-xs font-medium text-text-secondary mb-1">分类</label>
              <div className="border border-border rounded-lg p-2 max-h-32 overflow-y-auto">
                {categories.length === 0 ? (
                  <p className="text-xs text-text-muted">暂无分类</p>
                ) : (
                  <CategoryCheckboxTree
                    categories={categories}
                    selected={categoryIds}
                    onChange={setCategoryIds}
                  />
                )}
              </div>
            </div>

            {/* Tags */}
            <div>
              <label className="block text-xs font-medium text-text-secondary mb-1">标签</label>
              <div className="flex flex-wrap gap-1.5">
                {tags.length === 0 ? (
                  <p className="text-xs text-text-muted">暂无标签</p>
                ) : (
                  tags.map((tag) => (
                    <button
                      key={tag.id}
                      onClick={() => toggleTag(tag.id)}
                      className={`px-2 py-0.5 rounded-full text-xs font-medium border transition-colors ${
                        tagIds.includes(tag.id)
                          ? 'bg-primary text-white border-primary'
                          : 'bg-white text-text-secondary border-border hover:border-primary hover:text-primary'
                      }`}
                    >
                      {tag.name}
                    </button>
                  ))
                )}
              </div>
            </div>

            <button
              onClick={handleSaveMeta}
              disabled={metaSaving}
              className="w-full py-2 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary-hover disabled:opacity-50 transition-colors"
            >
              {metaSaving ? '保存中...' : '保存属性'}
            </button>
          </div>

          <VisualEditorPanel
            mode="creator"
            contentId={id}
            content={content}
            markdown={markdown}
            coverImageUrl={coverImageUrl}
            visibility={visibility}
            onMarkdownChange={setMarkdown}
            onVisibilityChange={setVisibility}
            onCoverImageChange={setCoverImageUrl}
            onContentRefresh={refreshContentSnapshot}
            onFocusSurface={focusSurface}
            onLocateMarkdownBlock={locateMarkdownBlock}
            visitorPlans={visitorPlans}
          />

          {/* Single-content pricing (show when markdown has <!-- paid_once -->) */}
          {markdown.includes('<!-- paid_once -->') && (
            <div
              ref={pricingRef}
              className={`bg-white rounded-xl border border-amber-200 mt-4 p-4 space-y-3 ${focusedSurface === 'pricing' ? 'ring-2 ring-amber-400' : ''}`}
            >
              <div className="flex items-center gap-2">
                <DollarSign size={14} className="text-amber-600" />
                <h2 className="text-sm font-semibold text-text">单篇定价</h2>
              </div>
              <p className="text-xs text-text-muted">
                设置读者一次性解锁本文的价格，不设置则不支持单篇购买。
              </p>
              <div className="grid grid-cols-5 gap-2">
                <div className="col-span-3">
                  <label className="block text-xs font-medium text-text-secondary mb-1">价格</label>
                  <input
                    type="number"
                    min="0"
                    step="0.01"
                    value={singlePrice}
                    onChange={(e) => setSinglePrice(e.target.value)}
                    placeholder="不设置"
                    className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-amber-400 transition-colors"
                  />
                </div>
                <div className="col-span-2">
                  <label className="block text-xs font-medium text-text-secondary mb-1">货币</label>
                  <select
                    value={singleCurrency}
                    onChange={(e) => setSingleCurrency(e.target.value)}
                    className="w-full h-9 px-2 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-amber-400"
                  >
                    <option value="CNY">CNY</option>
                    <option value="USD">USD</option>
                    <option value="HKD">HKD</option>
                  </select>
                </div>
              </div>
              <button
                onClick={handleSavePricing}
                disabled={priceSaving}
                className={`w-full py-2 text-sm font-medium rounded-lg transition-colors ${
                  priceSaved
                    ? 'bg-green-500 text-white'
                    : 'bg-amber-500 text-white hover:bg-amber-600 disabled:opacity-50'
                }`}
              >
                {priceSaving ? '保存中...' : priceSaved ? '已保存 ✓' : '保存定价'}
              </button>
            </div>
          )}

          {/* Version history */}
          <div className="bg-white rounded-xl border border-border mt-4">
            <button
              onClick={() => setShowVersions(!showVersions)}
              className="w-full flex items-center justify-between px-4 py-3 text-sm font-semibold text-text hover:bg-bg-secondary transition-colors rounded-xl"
            >
              <span className="flex items-center gap-2">
                <Clock size={14} />
                版本历史
              </span>
              {showVersions ? <ChevronUp size={14} /> : <ChevronDown size={14} />}
            </button>
            {showVersions && (
              <div className="border-t border-border max-h-64 overflow-y-auto">
                {versions.length === 0 ? (
                  <p className="px-4 py-3 text-xs text-text-muted">暂无版本记录</p>
                ) : (
                  versions.map((v) => (
                    <div
                      key={v.id}
                      className="px-4 py-2.5 border-b border-border-light last:border-0 flex items-center justify-between hover:bg-bg-secondary transition-colors"
                    >
                      <div>
                        <span className="text-xs font-medium text-text">v{v.version}</span>
                        <p className="text-xs text-text-muted">
                          {new Date(v.created_at).toLocaleString('zh-CN')}
                        </p>
                        {v.change_note && (
                          <p className="text-xs text-text-secondary mt-0.5">{v.change_note}</p>
                        )}
                      </div>
                      <button
                        onClick={() => handleRollback(v.version)}
                        title="回滚到此版本"
                        className="p-1 rounded hover:bg-bg-tertiary text-text-muted hover:text-text transition-colors"
                      >
                        <RotateCcw size={13} />
                      </button>
                    </div>
                  ))
                )}
              </div>
            )}
          </div>
            </>
          )}
        </div>

        {/* Right panel: Editor */}
        <div className="flex-1 flex flex-col min-w-0">
          {/* Editor toolbar */}
          <div className="flex items-center justify-between mb-2">
            <div className="flex items-center gap-3">
              {sidebarCollapsed && (
                <button
                  type="button"
                  onClick={() => setSidebarCollapsed(false)}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-lg border border-border text-text-secondary hover:bg-bg-secondary hover:text-text transition-colors"
                  title="展开左侧工作区栏"
                >
                  <PanelLeftOpen size={13} />
                  展开侧栏
                </button>
              )}
              <button
                onClick={() => setPreviewMode(false)}
                className={`inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-lg transition-colors ${
                  !previewMode
                    ? 'bg-primary text-white'
                    : 'text-text-secondary hover:bg-bg-secondary'
                }`}
              >
                <Pencil size={13} />
                Markdown
              </button>
              <button
                onClick={() => setPreviewMode(true)}
                className={`inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium rounded-lg transition-colors ${
                  previewMode
                    ? 'bg-primary text-white'
                    : 'text-text-secondary hover:bg-bg-secondary'
                }`}
              >
                <Eye size={13} />
                结构编辑层
              </button>
              <span className="text-[11px] text-text-muted">
                页面 title 仍由左侧字段维护；正文 heading 的可视化结构编辑范围为 H2~H6。
              </span>
            </div>

            <div className="flex items-center gap-3">
              <span className={`text-xs ${
                saveStatus === 'saved'
                  ? 'text-green-600'
                  : saveStatus === 'saving'
                  ? 'text-amber-600'
                  : 'text-text-muted'
              }`}>
                {saveStatus === 'saved' && '已保存'}
                {saveStatus === 'saving' && '保存中...'}
                {saveStatus === 'unsaved' && '未保存更改'}
              </span>

              <button
                onClick={handleManualSave}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 bg-primary text-white text-xs font-medium rounded-lg hover:bg-primary-hover transition-colors"
              >
                <Save size={13} />
                保存
              </button>
            </div>
          </div>

          {/* Editor / Preview */}
          {previewMode ? (
            <ContentPreviewCanvas
              title={title}
              excerpt={excerpt}
              coverImageUrl={coverImageUrl}
              visibility={visibility}
              markdown={markdown}
              singlePrice={singlePrice}
              singleCurrency={singleCurrency}
              showTOC={showTOCEnabled}
              visitorPlans={visitorPlans}
              onMarkdownChange={setMarkdown}
              onTitleChange={setTitle}
              onExcerptChange={setExcerpt}
              onCoverImageChange={setCoverImageUrl}
              onVisibilityChange={setVisibility}
              onSinglePriceChange={setSinglePrice}
              onSingleCurrencyChange={setSingleCurrency}
              onToggleTOC={togglePreviewTOC}
              onSaveMeta={handleSaveMeta}
              onSavePricing={handleSavePricing}
              metaSaving={metaSaving}
              priceSaving={priceSaving}
              priceSaved={priceSaved}
              onFocusSurface={focusSurface}
              onLocateMarkdownBlock={locateMarkdownBlock}
              onOperateBlock={handleOperateBlock}
              onUpdateBlockFields={handleUpdateBlockFields}
              onUpdateShortcodeBlock={handleUpdateShortcodeBlock}
            />
          ) : (
            <div
              ref={markdownRef}
              className={`flex-1 ${focusedSurface === 'markdown' ? 'rounded-xl ring-2 ring-primary/40' : ''}`}
            >
              <MarkdownEditor
                value={markdown}
                onChange={setMarkdown}
                onSave={handleManualSave}
                contentId={id}
                visitorPlans={visitorPlans}
                locatePattern={locatePattern}
              />
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
