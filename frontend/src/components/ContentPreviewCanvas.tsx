'use client';

import { useEffect, useRef, useState } from 'react';
import { Image as ImageIcon, List, Lock, DollarSign } from 'lucide-react';
import MarkdownRenderer from '@/components/MarkdownRenderer';
import type { VisitorPlan } from '@/types';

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
  const hasPricing = visibility === 'purchased';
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
    <div className="flex-1 overflow-y-auto bg-white">
      <div className="mx-auto max-w-5xl p-4 md:p-5">
        <div className="overflow-hidden rounded-xl border border-slate-200 bg-white">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 px-4 py-3">
            <div className="text-xs text-slate-500">
              {visibilityCopy.title}
              {showTOC ? ' · TOC 开启' : ' · TOC 关闭'}
              {hasPricing ? ` · ${singlePrice ? `${singlePrice} ${singleCurrency || 'CNY'}` : '未定价'}` : ''}
            </div>
            <div ref={quickPanelRef} className="relative flex flex-wrap items-center gap-1">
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
                className={`inline-flex h-7 w-7 items-center justify-center rounded-md transition ${
                  quickPanel === 'toc'
                    ? 'bg-slate-900 text-white'
                    : 'text-slate-500 hover:bg-slate-100 hover:text-slate-800'
                }`}
              >
                <List size={14} />
              </button>
              <button
                type="button"
                onClick={() => setQuickPanel((current) => (current === (visibility === 'purchased' ? 'pricing' : 'gate') ? null : visibility === 'purchased' ? 'pricing' : 'gate'))}
                title="编辑访问权限"
                aria-label="编辑访问权限"
                className={`inline-flex h-7 w-7 items-center justify-center rounded-md transition ${
                  quickPanel === 'gate' || quickPanel === 'pricing'
                    ? 'bg-slate-900 text-white'
                    : 'text-slate-500 hover:bg-slate-100 hover:text-slate-800'
                }`}
              >
                <Lock size={14} />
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
            <div className="border-b border-slate-200 bg-slate-50">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={coverImageUrl} alt={title || 'cover'} className="h-40 w-full object-cover" />
            </div>
          ) : null}

          <div className="space-y-2 border-b border-slate-200 px-4 py-4">
            <h1 className="text-3xl font-semibold tracking-tight text-slate-900">{title || '未命名内容'}</h1>
            <p className="text-sm leading-6 text-slate-500">{excerpt || visibilityCopy.body}</p>
          </div>

          <div className="border-b border-slate-200 px-4 py-3 text-xs text-slate-500">
            这里是最终预览。正文、表格、会员块和组件统一回左侧编辑器处理。
          </div>

          <button
            type="button"
            onClick={() => onFocusSurface?.('markdown')}
            className="block w-full text-left px-5 py-6 transition hover:bg-slate-50/70"
          >
            <MarkdownRenderer content={markdown || '点击左侧开始写正文。'} />
          </button>
        </div>
      </div>
    </div>
  );
}
