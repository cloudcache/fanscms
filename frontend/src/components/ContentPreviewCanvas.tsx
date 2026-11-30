'use client';

import { useEffect, useRef, useState } from 'react';
import { Image as ImageIcon, List, Lock, DollarSign } from 'lucide-react';
import { api } from '@/lib/api';
import type { VisitorPlan, ApiResponse } from '@/types';
import { sanitizeHtmlString } from '@/lib/sanitize';

type FocusSurface = 'hero' | 'toc' | 'gate' | 'pricing' | 'markdown';

type Props = {
  title: string;
  excerpt?: string;
  coverImageUrl?: string;
  visibility: string;
  markdown: string;
  singlePrice?: string;
  singleCurrency?: string;
  showTOC?: boolean;
  visitorPlans?: VisitorPlan[];
  onMarkdownChange?: (value: string) => void;
  onTitleChange?: (value: string) => void;
  onExcerptChange?: (value: string) => void;
  onCoverImageChange?: (value: string) => void;
  onVisibilityChange?: (value: string) => void;
  onSinglePriceChange?: (value: string) => void;
  onSingleCurrencyChange?: (value: string) => void;
  onToggleTOC?: () => void;
  onSaveMeta?: () => void;
  onSavePricing?: () => void;
  onOperateBlock?: (
    blockId: string,
    action: 'move' | 'remove',
    direction?: 'up' | 'down'
  ) => Promise<void> | void;
  onUpdateBlockFields?: (blockId: string, fields: Record<string, unknown>) => Promise<void> | void;
  onUpdateShortcodeBlock?: (blockId: string, fields: Record<string, unknown>) => Promise<void> | void;
  metaSaving?: boolean;
  priceSaving?: boolean;
  priceSaved?: boolean;
  onFocusSurface?: (surface: FocusSurface) => void;
  onLocateMarkdownBlock?: (pattern: string) => void;
};

const VISIBILITY_COPY: Record<string, { title: string; body: string }> = {
  public: { title: '公开内容', body: '所有访问者都可以直接浏览。' },
  login_required: { title: '登录即可', body: '访问者登录后即可继续阅读。' },
  subscription_required: { title: '按订阅计划访问', body: '访问者需要命中内容绑定的创作者订阅计划后才能继续阅读。' },
  tier_required: { title: '会员等级保护', body: '访问者需要满足指定等级后才能继续阅读。' },
  purchased: { title: '单篇购买保护', body: '访问者需要单篇购买后才能继续阅读。' },
  hidden: { title: '隐藏内容', body: '该内容当前不会对外展示。' },
};

const VISIBILITY_STATUS_LABEL: Record<string, string> = {
  public: '所有人可见',
  login_required: '登录后可见',
  subscription_required: '订阅后可见',
  tier_required: '指定等级可见',
  purchased: '购买后可见',
  hidden: '当前隐藏',
};

const TOC_STATUS_LABEL = {
  on: '目录：已开启',
  off: '目录：已关闭',
};

export default function ContentPreviewCanvas({
  title,
  excerpt,
  coverImageUrl,
  visibility,
  markdown,
  singlePrice,
  singleCurrency,
  showTOC,
  onFocusSurface,
}: Props) {
  const visibilityCopy = VISIBILITY_COPY[visibility] || VISIBILITY_COPY.public;
  const visibilityStatusLabel = VISIBILITY_STATUS_LABEL[visibility] || VISIBILITY_STATUS_LABEL.public;
  const hasPricing = visibility === 'purchased';
  const tocStatusLabel = showTOC ? TOC_STATUS_LABEL.on : TOC_STATUS_LABEL.off;
  const [quickPanel, setQuickPanel] = useState<'hero' | 'toc' | 'gate' | 'pricing' | null>(null);
  const quickPanelRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!quickPanel) return;
    const handlePointerDown = (event: MouseEvent) => {
      if (quickPanelRef.current && !quickPanelRef.current.contains(event.target as Node)) {
        setQuickPanel(null);
      }
    };
    document.addEventListener('mousedown', handlePointerDown);
    return () => document.removeEventListener('mousedown', handlePointerDown);
  }, [quickPanel]);

  // Instant draft preview rendered by the SAME goldmark engine as the published Go SSG
  // (debounced server call). Shortcodes / render hooks / theme templates+CSS are NOT
  // executed — they appear as source, by design. Keeps preview == published body.
  const [bodyHtml, setBodyHtml] = useState('');
  useEffect(() => {
    const text = markdown || '';
    if (!text.trim()) {
      setBodyHtml('');
      return;
    }
    const timer = setTimeout(() => {
      api
        .creatorPreviewMarkdown(text)
        .then((res: ApiResponse<{ html: string }>) => setBodyHtml(res.data?.html || ''))
        .catch(() => {/* keep last rendered html on transient error */});
    }, 300);
    return () => clearTimeout(timer);
  }, [markdown]);

  const openFocusedSurface = (surface: FocusSurface) => {
    setQuickPanel(null);
    onFocusSurface?.(surface);
  };

  const quickPanelCopy = quickPanel === 'hero'
    ? {
        title: '封面与摘要',
        body: coverImageUrl ? '当前页面已经设置封面，点一下继续调整封面和摘要。' : '还没有封面图，点一下去补封面与摘要。',
        action: '打开封面设置',
        surface: 'hero' as FocusSurface,
      }
    : quickPanel === 'toc'
      ? {
          title: '目录组件',
          body: showTOC ? '当前已开启目录组件。' : '当前未展示目录组件。',
          action: showTOC ? '调整 TOC' : '开启 TOC',
          surface: 'toc' as FocusSurface,
        }
      : quickPanel === 'pricing'
        ? {
            title: '单篇定价',
            body: singlePrice ? `当前价格 ${singlePrice} ${singleCurrency || 'CNY'}。` : '还没有设置单篇价格。',
            action: '打开定价设置',
            surface: 'pricing' as FocusSurface,
          }
        : quickPanel === 'gate'
          ? {
              title: visibilityCopy.title,
              body: visibilityCopy.body,
              action: '打开访问权限',
              surface: 'gate' as FocusSurface,
            }
          : null;

  return (
    <div className="flex h-full min-w-0 flex-col overflow-y-auto bg-white">
      <div className="flex min-h-[56px] flex-wrap items-center justify-between gap-2 border-b border-border bg-white px-3 py-2">
        <div className="text-xs leading-5 text-slate-500">预览</div>
        <div ref={quickPanelRef} className="relative flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => setQuickPanel((current) => (current === (visibility === 'purchased' ? 'pricing' : 'gate') ? null : visibility === 'purchased' ? 'pricing' : 'gate'))}
            title="编辑访问权限"
            aria-label="编辑访问权限"
            className={`inline-flex h-8 items-center gap-2 rounded-full border px-3 text-xs font-medium transition ${
              quickPanel === 'gate' || quickPanel === 'pricing'
                ? 'border-slate-900 bg-slate-900 text-white'
                : 'border-slate-200 text-slate-600 hover:bg-slate-100 hover:text-slate-900'
            }`}
          >
            <Lock size={13} />
            <span>访问权限：{visibilityStatusLabel}</span>
          </button>
          <button
            type="button"
            onClick={() => setQuickPanel((current) => (current === 'hero' ? null : 'hero'))}
            title="编辑封面"
            aria-label="编辑封面"
            className={`inline-flex h-7 w-7 items-center justify-center rounded-md transition ${
              quickPanel === 'hero'
                ? 'bg-slate-900 text-white'
                : 'text-slate-500 hover:bg-slate-100 hover:text-slate-800'
            }`}
          >
            <ImageIcon size={14} />
          </button>
          <button
            type="button"
            onClick={() => setQuickPanel((current) => (current === 'toc' ? null : 'toc'))}
            title="编辑 TOC"
            aria-label="编辑 TOC"
            className={`inline-flex h-8 items-center gap-2 rounded-full border px-3 text-xs font-medium transition ${
              quickPanel === 'toc'
                ? 'border-slate-900 bg-slate-900 text-white'
                : 'border-slate-200 text-slate-600 hover:bg-slate-100 hover:text-slate-900'
            }`}
          >
            <List size={13} />
            <span>{tocStatusLabel}</span>
          </button>
          {hasPricing && (
            <button
              type="button"
              onClick={() => setQuickPanel((current) => (current === 'pricing' ? null : 'pricing'))}
              title="编辑定价"
              aria-label="编辑定价"
              className={`inline-flex h-7 w-7 items-center justify-center rounded-md transition ${
                quickPanel === 'pricing'
                  ? 'bg-slate-900 text-white'
                  : 'text-slate-500 hover:bg-slate-100 hover:text-slate-800'
              }`}
            >
              <DollarSign size={14} />
            </button>
          )}
          {quickPanelCopy && (
            <div className="absolute right-0 top-full z-20 mt-2 w-64 rounded-xl border border-slate-200 bg-white p-3 shadow-xl">
              <div className="text-sm font-medium text-slate-900">{quickPanelCopy.title}</div>
              <div className="mt-1 text-xs leading-5 text-slate-500">{quickPanelCopy.body}</div>
              <button
                type="button"
                onClick={() => openFocusedSurface(quickPanelCopy.surface)}
                className="mt-3 inline-flex rounded-lg border border-slate-200 px-2.5 py-1.5 text-xs font-medium text-slate-700 transition hover:bg-slate-50"
              >
                {quickPanelCopy.action}
              </button>
            </div>
          )}
        </div>
      </div>

      {coverImageUrl ? (
        <div className="border-b border-border bg-slate-50">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={coverImageUrl} alt={title || 'cover'} className="h-40 w-full object-cover" />
        </div>
      ) : null}

      <div className="space-y-2 px-5 py-5">
        <h1 className="text-3xl font-semibold tracking-tight text-slate-900">{title || '未命名内容'}</h1>
        {excerpt ? <p className="text-sm leading-6 text-slate-500">{excerpt}</p> : null}
      </div>

      <button
        type="button"
        onClick={() => onFocusSurface?.('markdown')}
        className="block w-full flex-1 border-t border-border px-5 py-6 text-left transition hover:bg-slate-50/50"
      >
        {bodyHtml ? (
          // Rendered by goldmark (server) — same engine as published Go SSG output.
          <div className="prose prose-slate max-w-none" dangerouslySetInnerHTML={{ __html: sanitizeHtmlString(bodyHtml) }} />
        ) : (
          <p className="text-slate-400">点击左侧开始写正文。</p>
        )}
      </button>
    </div>
  );
}
