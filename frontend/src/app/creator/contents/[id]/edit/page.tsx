'use client';

import { useState, useEffect, useCallback, useRef } from 'react';
import { useParams, useRouter } from 'next/navigation';
import Link from 'next/link';
import { api } from '@/lib/api';
import { centsToYuan, yuanToCents } from '@/lib/money';
import type { Content, Category, Tag, ContentVersion, VisitorPlan, ApiResponse, VisualEditorContentProfile } from '@/types';
import MarkdownEditor from '@/app/admin/contents/[id]/edit/MarkdownEditor';
import VisualEditorPanel from '@/components/VisualEditorPanel';
import ContentPreviewCanvas from '@/components/ContentPreviewCanvas';
import {
  ArrowLeft,
  Save,
  Eye,
  Pencil,
  Clock,
  RotateCcw,
  DollarSign,
  PanelRight,
  X,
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
  const [publicRoutePath, setPublicRoutePath] = useState<string>('');

  const [content, setContent] = useState<Content | null>(null);
  const [markdown, setMarkdown] = useState('');
  const [loading, setLoading] = useState(true);
  const [previewMode, setPreviewMode] = useState(false);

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
  const [inspectorTab, setInspectorTab] = useState<'workspace' | 'page' | 'history'>('workspace');
  const [inspectorOpen, setInspectorOpen] = useState(false);
  const [inspectorFocus, setInspectorFocus] = useState<'hero' | 'toc' | 'gate' | 'pricing' | null>(null);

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
  const [saveError, setSaveError] = useState<string | null>(null);
  const [metaSaving, setMetaSaving] = useState(false);
  const autoSaveTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const lastSavedMarkdown = useRef('');
  const latestMarkdown = useRef('');
  const [locatePattern, setLocatePattern] = useState('');
  const heroRef = useRef<HTMLDivElement | null>(null);
  const tocRef = useRef<HTMLDivElement | null>(null);
  const gateRef = useRef<HTMLDivElement | null>(null);
  const pricingRef = useRef<HTMLDivElement | null>(null);
  const markdownRef = useRef<HTMLDivElement | null>(null);
  const [focusedSurface, setFocusedSurface] = useState<string>('');

  const resolvePublicContentURL = useCallback(() => {
    if (!siteURL) return '';
    const fallbackPath = content?.slug ? `/${content.slug}/` : '/';
    const routePath = (publicRoutePath || fallbackPath).startsWith('/')
      ? (publicRoutePath || fallbackPath)
      : `/${publicRoutePath || fallbackPath}`;
    try {
      return new URL(routePath, siteURL.replace(/\/?$/, '/')).toString();
    } catch {
      return `${siteURL.replace(/\/$/, '')}${routePath}`;
    }
  }, [content?.slug, publicRoutePath, siteURL]);

  // Load content
  useEffect(() => {
    let cancelled = false;
    async function loadContent() {
      try {
        const [contentRes, markdownRes, catRes, tagRes, profileRes] = await Promise.all([
          api.creatorGetContent(id) as Promise<ApiResponse<Content>>,
          api.creatorGetMarkdown(id) as Promise<ApiResponse<{ content: string }>>,
          api.creatorGetCategories() as Promise<ApiResponse<Category[]>>,
          api.creatorGetTags() as Promise<ApiResponse<Tag[]>>,
          api.creatorGetContentVisualEditorProfile(id) as Promise<ApiResponse<VisualEditorContentProfile>>,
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
        setCategoryIds(c.category_ids || []);
        setTagIds(c.tag_ids || []);
        if (c.single_price != null) setSinglePrice(String(centsToYuan(c.single_price)));
        if (c.single_currency) setSingleCurrency(c.single_currency);

        const md = markdownRes.data?.content || '';
        setMarkdown(md);
        lastSavedMarkdown.current = md;
        setPublicRoutePath(profileRes.data?.route_path || '');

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
    if (showVersions || inspectorTab === 'history') loadVersions();
  }, [showVersions, inspectorTab, loadVersions]);

  // Auto-save markdown every 30 seconds
  useEffect(() => {
    if (markdown !== lastSavedMarkdown.current) {
      setSaveStatus('unsaved');
      if (autoSaveTimer.current) clearTimeout(autoSaveTimer.current);
      autoSaveTimer.current = setTimeout(async () => {
        const snapshot = latestMarkdown.current;
        setSaveStatus('saving');
        try {
          await api.creatorSaveMarkdown(id, snapshot, true);
          // Only mark saved if the buffer hasn't changed during the request.
          if (latestMarkdown.current === snapshot) {
            lastSavedMarkdown.current = snapshot;
            setSaveStatus('saved');
          }
        } catch {
          setSaveStatus('unsaved');
        }
      }, 30000);
    }
    return () => {
      if (autoSaveTimer.current) clearTimeout(autoSaveTimer.current);
    };
  }, [markdown, id]);

  // Track the newest buffer for async callbacks, and warn on unsaved navigation.
  useEffect(() => {
    latestMarkdown.current = markdown;
  }, [markdown]);
  useEffect(() => {
    const handler = (e: BeforeUnloadEvent) => {
      if (markdown !== lastSavedMarkdown.current) {
        e.preventDefault();
        e.returnValue = '';
      }
    };
    window.addEventListener('beforeunload', handler);
    return () => window.removeEventListener('beforeunload', handler);
  }, [markdown]);

  // Manual save (creates version)
  const handleManualSave = useCallback(async () => {
    if (autoSaveTimer.current) clearTimeout(autoSaveTimer.current);
    const snapshot = latestMarkdown.current;
    setSaveStatus('saving');
    try {
      await api.creatorSaveMarkdown(id, snapshot, false);
      lastSavedMarkdown.current = snapshot;
      setSaveStatus('saved');
      setSaveError(null);
      if (showVersions || inspectorTab === 'history') loadVersions();
    } catch (err) {
      setSaveStatus('unsaved');
      const e = err as { code?: number; message?: string };
      setSaveError(
        e?.code === 413
          ? '内容过长，超过服务器请求体限制（413），请缩减或联系管理员'
          : e?.message || '保存失败，请重试'
      );
    }
  }, [id, markdown, showVersions, inspectorTab, loadVersions]);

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
      const profileRes = (await api.creatorGetContentVisualEditorProfile(id)) as ApiResponse<VisualEditorContentProfile>;
      setPublicRoutePath(profileRes.data?.route_path || '');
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
      const price = singlePrice.trim() === '' ? null : yuanToCents(singlePrice);
      await api.creatorUpdateContentPricing(id, price, singleCurrency);
      // Pricing may flip visibility to/from "purchased" server-side; resync.
      const res = (await api.creatorGetContent(id)) as ApiResponse<Content>;
      setContent(res.data);
      setVisibility(res.data.visibility || 'public');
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
      // Persist the current buffer before changing status, otherwise the publish
      // reflects an older saved version than what the editor shows.
      if (latestMarkdown.current !== lastSavedMarkdown.current) {
        await api.creatorSaveMarkdown(id, latestMarkdown.current, false);
        lastSavedMarkdown.current = latestMarkdown.current;
      }
      const statusRes = await api.creatorUpdateContentStatus(id, newStatus) as ApiResponse<{ content: Content; build_queued?: boolean }>;
      // Backend may redirect to review and return a moderation message
      if (statusRes.data?.build_queued === false) {
        alert('内容状态已更新，但站点重建入队失败，线上可能仍是旧内容。');
      } else if (statusRes.message && statusRes.message !== 'success') {
        alert(statusRes.message);
      }
      const res = (await api.creatorGetContent(id)) as ApiResponse<Content>;
      setContent(res.data);
      const profileRes = (await api.creatorGetContentVisualEditorProfile(id)) as ApiResponse<VisualEditorContentProfile>;
      setPublicRoutePath(profileRes.data?.route_path || '');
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
    const [res, profileRes] = await Promise.all([
      api.creatorGetContent(id) as Promise<ApiResponse<Content>>,
      api.creatorGetContentVisualEditorProfile(id) as Promise<ApiResponse<VisualEditorContentProfile>>,
    ]);
    const next = res.data;
    setContent(next);
    setVisibility(next.visibility || 'public');
    setCoverImageUrl(next.cover_image_url || '');
    setPublicRoutePath(profileRes.data?.route_path || '');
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
    if (surface === 'markdown') {
      setInspectorFocus(null);
      setInspectorOpen(false);
      setFocusedSurface('markdown');
      map.markdown.current?.scrollIntoView({ behavior: 'smooth', block: 'center' });
      window.setTimeout(() => setFocusedSurface((current) => (current === 'markdown' ? '' : current)), 1800);
      return;
    }

    setInspectorFocus(surface);
    if (surface === 'hero' || surface === 'pricing') {
      setInspectorTab('page');
    }
    if (surface === 'toc' || surface === 'gate') {
      setInspectorTab('workspace');
    }
    setInspectorOpen(true);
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
    <div className="max-w-full space-y-1.5">
      <div className="overflow-hidden rounded-xl border border-border bg-white">
        <div className="flex flex-col gap-1 px-2.5 py-1.5 xl:flex-row xl:items-center xl:justify-between">
          <div className="flex items-center gap-2">
            <Link
              href="/creator/contents"
              className="inline-flex items-center gap-1 text-xs text-text-secondary hover:text-text transition-colors"
            >
              <ArrowLeft size={14} />
              返回
            </Link>
            <span className={`inline-block rounded-full px-2 py-0.5 text-[11px] font-medium ${STATUS_COLORS[content.status] || 'bg-gray-100 text-gray-600'}`}>
              {STATUS_LABELS[content.status] || content.status}
            </span>
          </div>

          <div ref={heroRef} className={`flex-1 ${focusedSurface === 'hero' ? 'rounded-lg ring-2 ring-primary/30 px-1.5 py-0.5 -mx-1.5 -my-0.5' : ''}`}>
            <input
              type="text"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              className="h-7 w-full rounded-lg border-0 bg-transparent px-0 text-base font-semibold tracking-tight text-text focus:outline-none"
              placeholder="给这篇内容起个清楚的名字"
            />
          </div>

          <div className="flex flex-wrap items-center justify-end gap-1.5">
            <button
              type="button"
              onClick={() => {
                setInspectorFocus(null);
                setInspectorOpen(true);
              }}
              className="inline-flex items-center gap-1.5 rounded-lg border border-border px-2 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary"
            >
              <PanelRight size={13} />
              菜单
            </button>
            {content.status === 'published' && siteURL && (
              <a
                href={resolvePublicContentURL()}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1.5 px-2.5 py-1 text-xs font-medium rounded-lg border border-primary text-primary hover:bg-primary/5 transition-colors"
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
                className={`rounded-lg px-2 py-1 text-[11px] font-medium transition-colors ${
                  (t as { primary?: boolean }).primary
                    ? 'bg-primary text-white hover:bg-primary/90'
                    : 'border border-border text-text-secondary hover:bg-bg-secondary hover:text-text'
                }`}
              >
                {t.label}
              </button>
            ))}

            <button
              onClick={handleManualSave}
              className="inline-flex items-center gap-1.5 rounded-lg bg-primary px-2 py-1 text-[11px] font-medium text-white transition-colors hover:bg-primary-hover"
            >
              <Save size={13} />
              保存
            </button>
            <span className={`text-[11px] ${
              saveStatus === 'saved'
                ? 'text-green-600'
                : saveStatus === 'saving'
                ? 'text-amber-600'
                : 'text-text-muted'
            }`}>
              {saveStatus === 'saved' && '已保存'}
              {saveStatus === 'saving' && '保存中...'}
              {saveStatus === 'unsaved' && '未保存更改'}
              {saveError && saveStatus === 'unsaved' && (
                <span className="ml-1 max-w-[220px] truncate text-red-500" title={saveError}>· {saveError}</span>
              )}
            </span>
          </div>
        </div>
      </div>

      {inspectorOpen && (
        <button
          type="button"
          aria-label="关闭页面设置"
          onClick={() => {
            setInspectorOpen(false);
            setInspectorFocus(null);
          }}
          className="fixed inset-0 z-30 bg-slate-950/20 backdrop-blur-[1px]"
        />
      )}

      <div
        className="overflow-visible rounded-2xl border border-border bg-white"
        style={{ minHeight: 'calc(100vh - 220px)' }}
      >
        <div className="relative grid gap-0 xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)] xl:divide-x xl:divide-border">
        <div
          ref={markdownRef}
          className={`${previewMode ? 'hidden xl:flex' : 'flex'} relative z-20 min-h-[68vh] flex-col overflow-visible ${focusedSurface === 'markdown' ? 'ring-2 ring-inset ring-primary/25' : ''}`}
        >
          <MarkdownEditor
            value={markdown}
            onChange={setMarkdown}
            onSave={handleManualSave}
            contentId={id}
            visitorPlans={visitorPlans}
            locatePattern={locatePattern}
            uploadImage={async (file) => {
              const res = await api.creatorUploadImage(id, file);
              return { url: res.data.url };
            }}
            uploadMedia={async (file) => {
              const res = await api.creatorUploadMedia(file);
              return res.data;
            }}
          />
        </div>

        <div className={`${previewMode ? 'block' : 'hidden xl:block'} relative z-0 min-h-[68vh] overflow-hidden`}>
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
        </div>
        </div>

        <div
          className={`${inspectorOpen ? 'fixed right-4 top-[84px] z-40 max-h-[calc(100vh-104px)] w-[min(92vw,360px)] overflow-y-auto rounded-2xl border border-border bg-bg-primary p-2.5 shadow-2xl' : 'hidden'} min-w-0 space-y-2.5`}
        >
          <div className="sticky top-0 z-10 flex items-center justify-between rounded-xl border border-border bg-white px-3 py-2">
            <div className="text-sm font-semibold text-text">
              {inspectorFocus === 'hero'
                ? '封面与摘要'
                : inspectorFocus === 'toc'
                ? '目录组件'
                : inspectorFocus === 'gate'
                ? '访问权限'
                : inspectorFocus === 'pricing'
                ? '单篇定价'
                : '页面设置'}
            </div>
            <button
              type="button"
              onClick={() => {
                setInspectorOpen(false);
                setInspectorFocus(null);
              }}
              className="rounded-lg p-1 text-text-secondary transition hover:bg-bg-secondary hover:text-text"
            >
              <X size={16} />
            </button>
          </div>

          {!inspectorFocus && <div className="rounded-xl border border-border bg-white p-2">
            <div className="grid grid-cols-3 gap-2">
              <button
                type="button"
                onClick={() => setInspectorTab('workspace')}
                className={`rounded-lg px-3 py-2 text-xs font-medium transition ${inspectorTab === 'workspace' ? 'bg-primary text-white' : 'text-text-secondary hover:bg-bg-secondary'}`}
              >
                常用
              </button>
              <button
                type="button"
                onClick={() => setInspectorTab('page')}
                className={`rounded-lg px-3 py-2 text-xs font-medium transition ${inspectorTab === 'page' ? 'bg-primary text-white' : 'text-text-secondary hover:bg-bg-secondary'}`}
              >
                属性
              </button>
              <button
                type="button"
                onClick={() => {
                  setInspectorTab('history');
                  setShowVersions(true);
                }}
                className={`rounded-lg px-3 py-2 text-xs font-medium transition ${inspectorTab === 'history' ? 'bg-primary text-white' : 'text-text-secondary hover:bg-bg-secondary'}`}
              >
                历史
              </button>
            </div>
          </div>}

          {(inspectorFocus === 'hero' || inspectorFocus === 'toc' || inspectorFocus === 'gate') && (
            <div ref={inspectorFocus === 'toc' ? tocRef : undefined} className={focusedSurface === 'toc' ? 'rounded-xl ring-2 ring-primary/40' : ''}>
              <div ref={inspectorFocus === 'gate' ? gateRef : undefined}>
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
                  compact
                  focusMode={inspectorFocus}
                />
              </div>
            </div>
          )}

          {!inspectorFocus && inspectorTab === 'workspace' && (
            <div ref={tocRef} className={focusedSurface === 'toc' ? 'rounded-xl ring-2 ring-primary/40' : ''}>
              <div ref={gateRef}>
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
                  compact
                  focusMode={null}
                />
              </div>
            </div>
          )}

          {inspectorFocus === 'pricing' && (
            <div
              ref={pricingRef}
              className={`bg-white rounded-xl border border-amber-200 p-4 space-y-3 ${focusedSurface === 'pricing' ? 'ring-2 ring-amber-400' : ''}`}
            >
              <div className="flex items-center gap-2">
                <DollarSign size={14} className="text-amber-600" />
                <h2 className="text-sm font-semibold text-text">单篇定价</h2>
              </div>
              <p className="text-xs text-text-muted">设置读者一次性解锁本文的价格，不设置则不支持单篇购买。</p>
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
                  priceSaved ? 'bg-green-500 text-white' : 'bg-amber-500 text-white hover:bg-amber-600 disabled:opacity-50'
                }`}
              >
                {priceSaving ? '保存中...' : priceSaved ? '已保存 ✓' : '保存定价'}
              </button>
            </div>
          )}

          {!inspectorFocus && inspectorTab === 'page' && (
            <div className="space-y-3">
              <div className="rounded-xl border border-border bg-white p-4 space-y-4">
                <div className="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2">
                  <div className="text-xs font-medium text-amber-900">访问权限</div>
                  <div className="mt-1 text-sm text-amber-800">{VISIBILITY_LABELS[visibility] || '公开'}</div>
                  <p className="mt-1 text-[11px] text-amber-800/80">
                    访问权限统一在“结构”菜单里的 Gate 面板设置，这里只保留页面基础属性。
                  </p>
                </div>

                <div className="grid grid-cols-2 gap-3">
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
                  </div>
                </div>

                <div>
                  <label className="block text-xs font-medium text-text-secondary mb-1">摘要</label>
                  <textarea
                    value={excerpt}
                    onChange={(e) => setExcerpt(e.target.value)}
                    rows={3}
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

                <div>
                  <label className="block text-xs font-medium text-text-secondary mb-1">分类</label>
                  <div className="border border-border rounded-lg p-2 max-h-32 overflow-y-auto">
                    {categories.length === 0 ? (
                      <p className="text-xs text-text-muted">暂无分类</p>
                    ) : (
                      <CategoryCheckboxTree categories={categories} selected={categoryIds} onChange={setCategoryIds} />
                    )}
                  </div>
                </div>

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
                  {metaSaving ? '保存中...' : '保存页面属性'}
                </button>
              </div>

              {markdown.includes('<!-- paid_once -->') && (
                <div
                  ref={pricingRef}
                  className={`bg-white rounded-xl border border-amber-200 p-4 space-y-3 ${focusedSurface === 'pricing' ? 'ring-2 ring-amber-400' : ''}`}
                >
                  <div className="flex items-center gap-2">
                    <DollarSign size={14} className="text-amber-600" />
                    <h2 className="text-sm font-semibold text-text">单篇定价</h2>
                  </div>
                  <p className="text-xs text-text-muted">设置读者一次性解锁本文的价格，不设置则不支持单篇购买。</p>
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
                      priceSaved ? 'bg-green-500 text-white' : 'bg-amber-500 text-white hover:bg-amber-600 disabled:opacity-50'
                    }`}
                  >
                    {priceSaving ? '保存中...' : priceSaved ? '已保存 ✓' : '保存定价'}
                  </button>
                </div>
              )}
            </div>
          )}

          {!inspectorFocus && inspectorTab === 'history' && (
            <div className="bg-white rounded-xl border border-border overflow-hidden">
              <div className="flex items-center justify-between px-4 py-3 border-b border-border">
                <span className="flex items-center gap-2 text-sm font-semibold text-text">
                  <Clock size={14} />
                  版本历史
                </span>
                <button
                  type="button"
                  onClick={() => setInspectorTab('workspace')}
                  className="text-xs text-text-muted hover:text-text"
                >
                  返回结构
                </button>
              </div>
              <div className="max-h-[70vh] overflow-y-auto">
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
                        <p className="text-xs text-text-muted">{new Date(v.created_at).toLocaleString('zh-CN')}</p>
                        {v.change_note && <p className="text-xs text-text-secondary mt-0.5">{v.change_note}</p>}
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
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
