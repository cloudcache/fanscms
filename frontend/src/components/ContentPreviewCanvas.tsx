'use client';

import ReactMarkdown from 'react-markdown';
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

  return (
    <div className="flex-1 overflow-y-auto bg-white">
      <div className="mx-auto max-w-5xl p-4 md:p-5">
        <div className="overflow-hidden rounded-xl border border-slate-200 bg-white">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 px-4 py-3">
            <div className="flex flex-wrap items-center gap-2 text-[11px] font-medium text-slate-500">
              <span className="rounded-full border border-slate-200 bg-slate-50 px-2.5 py-1">预览</span>
              <span className="rounded-full border border-slate-200 bg-white px-2.5 py-1">{visibilityCopy.title}</span>
              <span className="rounded-full border border-slate-200 bg-white px-2.5 py-1">{showTOC ? 'TOC 开启' : 'TOC 关闭'}</span>
              {hasPricing && (
                <span className="rounded-full border border-slate-200 bg-white px-2.5 py-1">
                  {singlePrice ? `${singlePrice} ${singleCurrency || 'CNY'}` : '未定价'}
                </span>
              )}
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                onClick={() => onFocusSurface?.('hero')}
                className="rounded-full border border-slate-200 bg-white px-3 py-1 text-[11px] font-medium text-slate-700 transition hover:bg-slate-50"
              >
                封面
              </button>
              <button
                type="button"
                onClick={() => onFocusSurface?.('toc')}
                className="rounded-full border border-slate-200 bg-white px-3 py-1 text-[11px] font-medium text-slate-700 transition hover:bg-slate-50"
              >
                TOC
              </button>
              <button
                type="button"
                onClick={() => onFocusSurface?.(visibility === 'purchased' ? 'pricing' : 'gate')}
                className="rounded-full border border-slate-200 bg-white px-3 py-1 text-[11px] font-medium text-slate-700 transition hover:bg-slate-50"
              >
                权限
              </button>
              {hasPricing && (
                <button
                  type="button"
                  onClick={() => onFocusSurface?.('pricing')}
                  className="rounded-full border border-slate-200 bg-white px-3 py-1 text-[11px] font-medium text-slate-700 transition hover:bg-slate-50"
                >
                  定价
                </button>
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

          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 px-4 py-3 text-xs text-slate-500">
            <span>右边只看最终效果。正文、表格、会员块和组件统一回左侧编辑器处理。</span>
            <button
              type="button"
              onClick={() => onFocusSurface?.('markdown')}
              className="rounded-full border border-slate-200 bg-white px-3 py-1 text-[11px] font-medium text-slate-700 transition hover:bg-slate-50"
            >
              编辑正文
            </button>
          </div>

          <button
            type="button"
            onClick={() => onFocusSurface?.('markdown')}
            className="block w-full text-left px-5 py-6 transition hover:bg-slate-50/70"
          >
            <div className="article-content prose prose-slate max-w-none">
              <ReactMarkdown>{markdown || '点击左侧开始写正文。'}</ReactMarkdown>
            </div>
          </button>
        </div>
      </div>
    </div>
  );
}
