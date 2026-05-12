'use client';

import { useEffect, useMemo, useRef, useState } from 'react';
import type { KeyboardEvent as ReactKeyboardEvent, ReactNode } from 'react';
import ReactMarkdown from 'react-markdown';
import type { VisitorPlan } from '@/types';

type FocusSurface = 'hero' | 'toc' | 'gate' | 'pricing' | 'markdown';

type PaidBlockSummary = {
  id: string;
  index: number;
  mode: 'paid' | 'paid_once';
  tier?: string;
  marker: string;
  label: string;
  start: number;
};

type HeadingSummary = {
  id: string;
  level: number;
  text: string;
  marker: string;
  start: number;
};

type ShortcodeSummary = {
  id: string;
  kind: string;
  label: string;
  marker: string;
  start: number;
  fields: Record<string, string>;
  inner?: string;
  hasInner?: boolean;
};

type TableSummary = {
  id: string;
  label: string;
  marker: string;
  inner: string;
  start: number;
};

type ParagraphSummary = {
  id: string;
  label: string;
  marker: string;
  inner: string;
  start: number;
};

type FlowContentBlock =
  | { id: string; kind: 'heading'; start: number; heading: HeadingSummary }
  | { id: string; kind: 'paragraph'; start: number; paragraph: ParagraphSummary }
  | { id: string; kind: 'paid_block'; start: number; paidBlock: PaidBlockSummary }
  | { id: string; kind: 'table'; start: number; table: TableSummary }
  | { id: string; kind: 'shortcode'; start: number; shortcode: ShortcodeSummary };

type CanvasDragGroup = 'paid' | 'shortcode' | 'table' | 'paragraph' | 'flow' | '';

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

const VISIBILITY_OPTIONS: Array<{ value: string; label: string }> = [
  { value: 'public', label: '公开' },
  { value: 'login_required', label: '登录即可' },
  { value: 'subscription_required', label: '按订阅计划' },
  { value: 'tier_required', label: '按会员等级' },
  { value: 'purchased', label: '单篇付费' },
  { value: 'hidden', label: '隐藏' },
];

const NEW_PARAGRAPH_SNIPPET = '这里是一段新的正文内容，可以直接在画布和侧栏中继续编辑。';
const CALLOUT_SNIPPET = '{{< callout type="info" title="提示" >}}\n这里是提示内容。\n{{< /callout >}}';
const PAID_SNIPPET = '<!-- paid -->\n会员可见内容\n<!-- /paid -->';
const TABLE_SNIPPET = '| 列 1 | 列 2 |\n| --- | --- |\n| 值 A | 值 B |';
const DETAILS_SNIPPET = '{{< details summary="更多说明" >}}\n这里补充更详细的内容。\n{{< /details >}}';
const BUTTON_SNIPPET = '{{< button text="立即查看" url="/pricing" style="primary" >}}';
const CODEBLOCK_SNIPPET = '{{< codeblock lang="ts" title="示例代码" >}}\nconsole.log("hello visual editor");\n{{< /codeblock >}}';
const DIVIDER_SNIPPET = '{{< divider >}}';

function parsePaidBlockSummaries(markdown: string): PaidBlockSummary[] {
  const summaries: PaidBlockSummary[] = [];
  const markerRE =
    /<!--\s*(paid(?:_once)?)(?:\s+([^>]*?))?\s*-->|<cms-paid-start\b([^>]*)>\s*<\/cms-paid-start>/gi;
  let match: RegExpExecArray | null;
  let index = 0;
  while ((match = markerRE.exec(markdown)) !== null) {
    index += 1;
    const raw = match[0];
    let mode: 'paid' | 'paid_once' = 'paid';
    let attrs = '';
    if (match[1]) {
      mode = match[1] === 'paid_once' ? 'paid_once' : 'paid';
      attrs = match[2] || '';
    } else {
      attrs = match[3] || '';
      if (/type\s*=\s*"paid_once"/i.test(attrs) || /\bpaid_once\b/i.test(attrs)) {
        mode = 'paid_once';
      }
    }
    const tierMatch = attrs.match(/tier\s*=\s*["']?([^\s"'>]+)/i);
    const tier = tierMatch?.[1];
    const label =
      mode === 'paid_once'
        ? `单篇付费区块 ${index}`
        : tier
        ? `${tier} 可见区块 ${index}`
        : `会员区块 ${index}`;
    summaries.push({ id: `paid-block-${index}`, index, mode, tier, marker: raw, label, start: match.index });
  }
  return summaries;
}

function parseHeadingSummaries(markdown: string): HeadingSummary[] {
  const lines = markdown.split('\n');
  const summaries: HeadingSummary[] = [];
  let offset = 0;
  for (let idx = 0; idx < lines.length; idx += 1) {
    const line = lines[idx];
    const match = line.match(/^(#{2,4})\s+(.+)$/);
    if (match) {
      summaries.push({
        id: `heading-${summaries.length + 1}`,
        level: match[1].length,
        text: match[2].trim(),
        marker: `${match[1]} ${match[2].trim()}`,
        start: offset,
      });
    }
    offset += line.length + 1;
  }
  return summaries;
}

function parseShortcodeSummaries(markdown: string): ShortcodeSummary[] {
  const summaries: ShortcodeSummary[] = [];
  const selfRE = /\{\{<\s*(figure|video|youtube|bilibili|button|divider|embed)\b([^}]*)\/?>}}/gi;
  const openRE = /\{\{<\s*(callout|gallery|details|codeblock)\b([^}]*)>}}/gi;
  const argRE = /(\w+)=(?:"([^"]*)"|'([^']*)'|(\S+))/g;
  const parseArgs = (raw: string) => {
    const fields: Record<string, string> = {};
    let match: RegExpExecArray | null;
    while ((match = argRE.exec(raw)) !== null) {
      fields[match[1]] = match[2] || match[3] || match[4] || '';
    }
    argRE.lastIndex = 0;
    return fields;
  };
  const buildLabel = (kind: string, fields: Record<string, string>) => {
    switch (kind) {
      case 'callout':
        return fields.title ? `提示块: ${fields.title}` : '提示块';
      case 'embed':
        return fields.title ? `嵌入块: ${fields.title}` : '嵌入块';
      case 'figure':
        return fields.caption ? `图片块: ${fields.caption}` : '图片块';
      case 'video':
      case 'youtube':
      case 'bilibili':
        return fields.title ? `视频块: ${fields.title}` : '视频块';
      case 'gallery':
        return fields.columns ? `画廊块: ${fields.columns} 列` : '画廊块';
      case 'details':
        return fields.summary ? `折叠块: ${fields.summary}` : '折叠块';
      case 'codeblock':
        return fields.title ? `代码块: ${fields.title}` : '代码块';
      case 'button':
        return fields.text ? `按钮块: ${fields.text}` : '按钮块';
      case 'divider':
        return '分隔块';
      default:
        return `${kind} 块`;
    }
  };
  let m: RegExpExecArray | null;
  let idx = 0;
  while ((m = selfRE.exec(markdown)) !== null) {
    idx += 1;
    const kind = m[1];
    const fields = parseArgs(m[2] || '');
    summaries.push({
      id: `shortcode-${idx}`,
      kind,
      label: buildLabel(kind, fields),
      marker: m[0],
      start: m.index,
      fields,
    });
  }
  while ((m = openRE.exec(markdown)) !== null) {
    idx += 1;
    const kind = m[1];
    const fields = parseArgs(m[2] || '');
    const closeTag = `{{< /${kind} >}}`;
    const innerStart = m.index + m[0].length;
    const closeIdx = markdown.indexOf(closeTag, innerStart);
    summaries.push({
      id: `shortcode-${idx}`,
      kind,
      label: buildLabel(kind, fields),
      marker: m[0],
      start: m.index,
      fields,
      inner: closeIdx >= 0 ? markdown.slice(innerStart, closeIdx) : '',
      hasInner: true,
    });
  }
  return summaries;
}

function isTableContentLine(line: string) {
  const trimmed = line.trim();
  return trimmed !== '' && trimmed.includes('|');
}

function isTableSeparatorLine(line: string) {
  const trimmed = line.trim();
  if (trimmed === '' || !trimmed.includes('|')) return false;
  const cells = trimmed.split('|');
  let valid = 0;
  for (const raw of cells) {
    const cell = raw.trim();
    if (!cell) continue;
    if (cell.replace(/[-:]/g, '') === '' && cell.includes('-')) {
      valid += 1;
      continue;
    }
    return false;
  }
  return valid > 0;
}

function parseTableSummaries(markdown: string): TableSummary[] {
  const lines = markdown.split('\n');
  const tables: TableSummary[] = [];
  for (let i = 0; i < lines.length - 1; i += 1) {
    if (!isTableContentLine(lines[i]) || !isTableSeparatorLine(lines[i + 1])) continue;
    const collected = [lines[i], lines[i + 1]];
    let j = i + 2;
    for (; j < lines.length; j += 1) {
      if (!isTableContentLine(lines[j])) break;
      collected.push(lines[j]);
    }
    tables.push({
      id: `table-${tables.length + 1}`,
      label: `表格块 ${tables.length + 1}`,
      marker: lines[i].trim(),
      inner: collected.join('\n'),
      start: lines.slice(0, i).join('\n').length + (i > 0 ? 1 : 0),
    });
    i = j - 1;
  }
  return tables;
}

function parseParagraphSummaries(markdown: string): ParagraphSummary[] {
  const lines = markdown.split('\n');
  const paragraphs: ParagraphSummary[] = [];
  const headingRE = /^(#{2,4})\s+(.+)$/;
  const paidCommentRE = /^<!--\s*paid(?:_once)?(?:\s+[^>]*)?-->$/i;
  const paidCommentCloseRE = /^<!--\s*\/paid(?:_once)?\s*-->$/i;
  const paidOpenTagRE = /^<cms-paid-start\b/i;
  const paidCloseTagRE = /<cms-paid-end\b/i;
  const openShortcodeRE = /\{\{<\s*(callout|gallery|details|codeblock)\b[^}]*>}}/i;
  const selfShortcodeRE = /\{\{<\s*(figure|video|youtube|bilibili|button|divider|embed)\b[^}]*\/?>}}/i;

  let inPaidBlock = false;
  let inShortcodeKind = '';
  let current: string[] = [];
  let currentStart = 0;

  const flush = () => {
    const inner = current.join('\n').trim();
    if (!inner) {
      current = [];
      currentStart = 0;
      return;
    }
    const marker = current.find((line) => line.trim())?.trim() || '';
    paragraphs.push({
      id: `paragraph-${paragraphs.length + 1}`,
      label: marker ? `正文块: ${marker}` : `正文块 ${paragraphs.length + 1}`,
      marker,
      inner,
      start: currentStart,
    });
    current = [];
    currentStart = 0;
  };

  let offset = 0;
  for (let i = 0; i < lines.length; i += 1) {
    const line = lines[i];
    const trimmed = line.trim();
    const lineStart = offset;
    offset += line.length + 1;

    if (trimmed === '') {
      flush();
      continue;
    }

    if (inPaidBlock) {
      if (paidCommentCloseRE.test(trimmed) || paidCloseTagRE.test(trimmed)) {
        inPaidBlock = false;
      }
      flush();
      continue;
    }

    if (inShortcodeKind) {
      if (trimmed.includes(`{{< /${inShortcodeKind} >}}`)) {
        inShortcodeKind = '';
      }
      flush();
      continue;
    }

    if (headingRE.test(trimmed)) {
      flush();
      continue;
    }

    if (paidCommentRE.test(trimmed) || paidOpenTagRE.test(trimmed)) {
      flush();
      inPaidBlock = true;
      continue;
    }

    const openShortcodeMatch = trimmed.match(openShortcodeRE);
    if (openShortcodeMatch) {
      flush();
      inShortcodeKind = openShortcodeMatch[1];
      continue;
    }

    if (selfShortcodeRE.test(trimmed)) {
      flush();
      continue;
    }

    if (isTableContentLine(line) && i + 1 < lines.length && isTableSeparatorLine(lines[i + 1])) {
      flush();
      i += 1;
      for (; i + 1 < lines.length && isTableContentLine(lines[i + 1]); i += 1) {
        // Skip current table block lines.
      }
      continue;
    }

    if (current.length === 0) {
      currentStart = lineStart;
    }
    current.push(line);
  }

  flush();
  return paragraphs;
}

function editableShortcodeFields(kind: string): Array<{ key: string; label: string; placeholder?: string }> {
  switch (kind) {
    case 'callout':
      return [
        { key: 'title', label: 'title', placeholder: '提示标题' },
        { key: 'type', label: 'type', placeholder: 'info / warning / tip' },
      ];
    case 'embed':
      return [
        { key: 'url', label: 'url', placeholder: 'https://...' },
        { key: 'title', label: 'title', placeholder: '嵌入标题' },
      ];
    case 'figure':
      return [
        { key: 'src', label: 'src', placeholder: '/image.png' },
        { key: 'caption', label: 'caption', placeholder: '图片说明' },
        { key: 'alt', label: 'alt', placeholder: '替代文本' },
      ];
    case 'video':
    case 'youtube':
    case 'bilibili':
      return [
        { key: 'id', label: 'id', placeholder: '视频 ID' },
        { key: 'src', label: 'src', placeholder: '视频地址' },
        { key: 'title', label: 'title', placeholder: '视频标题' },
      ];
    case 'button':
      return [
        { key: 'text', label: 'text', placeholder: '按钮文案' },
        { key: 'url', label: 'url', placeholder: '/pricing' },
        { key: 'style', label: 'style', placeholder: 'primary' },
      ];
    case 'details':
      return [{ key: 'summary', label: 'summary', placeholder: '点击展开' }];
    case 'codeblock':
      return [
        { key: 'title', label: 'title', placeholder: 'main.go' },
        { key: 'lang', label: 'lang', placeholder: 'go' },
      ];
    case 'gallery':
      return [{ key: 'columns', label: 'columns', placeholder: '3' }];
    case 'divider':
      return [{ key: 'style', label: 'style', placeholder: 'dashed' }];
    case 'table':
      return [{ key: 'inner', label: 'inner', placeholder: '| 列 1 | 列 2 |' }];
    default:
      return [];
  }
}

function editableCanvasFields(kind: string): Array<{ key: string; label: string; placeholder?: string }> {
  if (kind === 'heading') {
    return [{ key: 'title', label: 'title', placeholder: '章节标题' }];
  }
  if (kind === 'paragraph') {
    return [{ key: 'inner', label: 'inner', placeholder: '正文块内容' }];
  }
  return editableShortcodeFields(kind);
}

function extractPaidBlockInner(source: string, block: PaidBlockSummary) {
  const startIdx = source.indexOf(block.marker);
  if (startIdx < 0) return '';
  const currentClose = block.mode === 'paid_once' ? '<!-- /paid_once -->' : '<!-- /paid -->';
  const innerStart = startIdx + block.marker.length;
  const closeIdx = source.indexOf(currentClose, innerStart);
  if (closeIdx < 0) return '';
  return source.slice(innerStart, closeIdx).replace(/^\n+|\n+$/g, '');
}

export default function ContentPreviewCanvas({
  title,
  excerpt,
  coverImageUrl,
  visibility,
  markdown,
  singlePrice,
  singleCurrency,
  showTOC,
  visitorPlans,
  onMarkdownChange,
  onTitleChange,
  onExcerptChange,
  onCoverImageChange,
  onVisibilityChange,
  onSinglePriceChange,
  onSingleCurrencyChange,
  onToggleTOC,
  onSaveMeta,
  onSavePricing,
  onOperateBlock,
  onUpdateBlockFields,
  onUpdateShortcodeBlock,
  metaSaving,
  priceSaving,
  priceSaved,
  onFocusSurface,
  onLocateMarkdownBlock,
}: Props) {
  const paidBlocks = useMemo(() => parsePaidBlockSummaries(markdown), [markdown]);
  const headings = useMemo(() => parseHeadingSummaries(markdown), [markdown]);
  const shortcodes = useMemo(() => parseShortcodeSummaries(markdown), [markdown]);
  const tables = useMemo(() => parseTableSummaries(markdown), [markdown]);
  const paragraphs = useMemo(() => parseParagraphSummaries(markdown), [markdown]);
  const visibilityCopy = VISIBILITY_COPY[visibility] || VISIBILITY_COPY.public;
  const hasPricing = markdown.includes('<!-- paid_once -->');
  const activeVisitorPlans = useMemo(
    () => (visitorPlans || []).filter((plan) => plan.status === 'active'),
    [visitorPlans]
  );
  const [editingBlockIndex, setEditingBlockIndex] = useState<number | null>(null);
  const [editingBlockContent, setEditingBlockContent] = useState('');
  const [editingShortcodeID, setEditingShortcodeID] = useState<string>('');
  const [editingShortcodeFields, setEditingShortcodeFields] = useState<Record<string, string>>({});
  const [editingShortcodeInner, setEditingShortcodeInner] = useState('');
  const [draggingCanvasBlockID, setDraggingCanvasBlockID] = useState('');
  const [draggingCanvasGroup, setDraggingCanvasGroup] = useState<CanvasDragGroup>('');
  const [dropCanvasBlockID, setDropCanvasBlockID] = useState('');
  const [expandedInsertionRailKey, setExpandedInsertionRailKey] = useState('');
  const [expandedFlowActionKey, setExpandedFlowActionKey] = useState('');
  const activeEditorRef = useRef<HTMLTextAreaElement | null>(null);
  const orderedFlowBlocks = useMemo<FlowContentBlock[]>(
    () =>
      [
        ...headings.map((heading) => ({ id: heading.id, kind: 'heading' as const, start: heading.start, heading })),
        ...paragraphs.map((paragraph) => ({
          id: paragraph.id,
          kind: 'paragraph' as const,
          start: paragraph.start,
          paragraph,
        })),
        ...paidBlocks.map((paidBlock) => ({
          id: paidBlock.id,
          kind: 'paid_block' as const,
          start: paidBlock.start,
          paidBlock,
        })),
        ...tables.map((table) => ({
          id: table.id,
          kind: 'table' as const,
          start: table.start,
          table,
        })),
        ...shortcodes.map((shortcode) => ({
          id: shortcode.id,
          kind: 'shortcode' as const,
          start: shortcode.start,
          shortcode,
        })),
      ].sort((a, b) => a.start - b.start),
    [headings, paragraphs, paidBlocks, shortcodes, tables]
  );

  useEffect(() => {
    if (editingBlockIndex == null) return;
    const block = paidBlocks.find((item) => item.index === editingBlockIndex);
    if (!block) {
      setEditingBlockIndex(null);
      setEditingBlockContent('');
      return;
    }
    setEditingBlockContent(extractPaidBlockInner(markdown, block));
  }, [editingBlockIndex, markdown, paidBlocks]);

  useEffect(() => {
    if (!editingShortcodeID) return;
    const target = shortcodes.find((item) => item.id === editingShortcodeID);
    if (!target) {
      setEditingShortcodeID('');
      setEditingShortcodeFields({});
      setEditingShortcodeInner('');
      return;
    }
    setEditingShortcodeFields(target.fields);
    setEditingShortcodeInner((target.inner || '').replace(/^\n+|\n+$/g, ''));
  }, [editingShortcodeID, shortcodes]);

  const insertMarkdownSnippet = (snippet: string) => {
    const normalized = markdown.trimEnd();
    const next = normalized ? `${normalized}\n\n${snippet}\n` : `${snippet}\n`;
    onMarkdownChange?.(next);
    onFocusSurface?.('markdown');
    onLocateMarkdownBlock?.(snippet.split('\n')[0]);
  };

  const insertMarkdownSnippetAfterFlowBlock = (blockIndex: number, snippet: string) => {
    const current = orderedFlowBlocks[blockIndex];
    if (!current) {
      insertMarkdownSnippet(snippet);
      return;
    }
    const nextBlock = orderedFlowBlocks[blockIndex + 1];
    const insertAt = nextBlock ? nextBlock.start : markdown.length;
    const before = markdown.slice(0, insertAt).replace(/\s*$/, '');
    const after = markdown.slice(insertAt).replace(/^\s*/, '');
    const next = `${before}\n\n${snippet}\n\n${after}`.replace(/\n{3,}/g, '\n\n');
    onMarkdownChange?.(next);
    onFocusSurface?.('markdown');
    onLocateMarkdownBlock?.(snippet.split('\n')[0]);
  };

  const insertMarkdownSnippetBeforeFlowBlock = (blockIndex: number, snippet: string) => {
    const current = orderedFlowBlocks[blockIndex];
    if (!current) {
      insertMarkdownSnippet(snippet);
      return;
    }
    const insertAt = current.start;
    const before = markdown.slice(0, insertAt).replace(/\s*$/, '');
    const after = markdown.slice(insertAt).replace(/^\s*/, '');
    const next = `${before}\n\n${snippet}\n\n${after}`.replace(/\n{3,}/g, '\n\n');
    onMarkdownChange?.(next);
    onFocusSurface?.('markdown');
    onLocateMarkdownBlock?.(snippet.split('\n')[0]);
  };

  const performFlowInsertion = (blockIndex: number, position: 'before' | 'after', snippet: string) => {
    if (position === 'before') {
      insertMarkdownSnippetBeforeFlowBlock(blockIndex, snippet);
    } else {
      insertMarkdownSnippetAfterFlowBlock(blockIndex, snippet);
    }
    setExpandedInsertionRailKey('');
  };

  const renderFlowInsertButtons = (
    blockKey: string,
    blockIndex: number,
    toneClassName: string,
    options: Array<{
      position: 'before' | 'after';
      label: string;
      snippet: string;
    }>
  ) => {
    if (expandedFlowActionKey !== blockKey) {
      return (
        <div className="mt-3 flex">
          <button
            type="button"
            onClick={() => setExpandedFlowActionKey(blockKey)}
            className={`rounded-full border bg-white px-3 py-1 text-[11px] font-medium transition hover:bg-white/80 ${toneClassName}`}
          >
            当前块附近插入
          </button>
        </div>
      );
    }
    return (
      <div className="mt-3 rounded-xl border border-dashed border-slate-200 bg-white/80 px-3 py-3">
        <div className="mb-2 flex items-center justify-between gap-3">
          <div className="text-[11px] font-medium text-slate-500">围绕当前块插入内容</div>
          <button
            type="button"
            onClick={() => setExpandedFlowActionKey('')}
            className="rounded-full border border-slate-200 bg-white px-2 py-1 text-[10px] font-medium text-slate-500 transition hover:bg-slate-100 hover:text-slate-700"
          >
            收起
          </button>
        </div>
        <div className="flex flex-wrap gap-2">
          {options.map((option) => (
            <button
              key={`${option.position}-${option.label}`}
              type="button"
              onClick={() => {
                performFlowInsertion(blockIndex, option.position, option.snippet);
                setExpandedFlowActionKey('');
              }}
              className={`rounded-full border bg-white px-2.5 py-1 text-[11px] font-medium transition hover:bg-white/80 ${toneClassName}`}
            >
              {option.position === 'before' ? '在前面' : '在后面'}
              {option.label}
            </button>
          ))}
        </div>
      </div>
    );
  };

  const renderFlowInsertionRail = (blockIndex: number, position: 'before' | 'after') => {
    const options = commonFlowInsertOptions.filter((option) => option.position === position);
    const railKey = `${position}-${blockIndex}`;
    if (expandedInsertionRailKey !== railKey) {
      return (
        <div className="flex justify-center">
          <button
            type="button"
            onClick={() => setExpandedInsertionRailKey(railKey)}
            className="group inline-flex items-center gap-2 rounded-full border border-dashed border-slate-300 bg-white/90 px-3 py-1.5 text-[11px] font-medium text-slate-500 transition hover:border-slate-400 hover:bg-slate-50 hover:text-slate-700"
          >
            <span className="inline-flex h-5 w-5 items-center justify-center rounded-full border border-slate-300 text-xs transition group-hover:border-slate-400">
              +
            </span>
            {position === 'before' ? '在这里插入内容' : '继续在这里追加内容'}
          </button>
        </div>
      );
    }
    return (
      <div className="rounded-xl border border-dashed border-slate-200 bg-slate-50/70 px-3 py-2">
        <div className="mb-2 flex items-center justify-between gap-3">
          <div className="text-[11px] font-medium text-slate-500">
            {position === 'before' ? '在这里插入内容' : '继续在这里追加内容'}
          </div>
          <button
            type="button"
            onClick={() => setExpandedInsertionRailKey('')}
            className="rounded-full border border-slate-200 bg-white px-2 py-1 text-[10px] font-medium text-slate-500 transition hover:bg-slate-100 hover:text-slate-700"
          >
            收起
          </button>
        </div>
        <div className="flex flex-wrap gap-2">
          {options.map((option) => (
            <button
              key={`rail-${position}-${option.label}`}
              type="button"
              onClick={() => performFlowInsertion(blockIndex, position, option.snippet)}
              className="rounded-full border border-slate-200 bg-white px-2.5 py-1 text-[11px] font-medium text-slate-700 transition hover:bg-slate-100"
            >
              {option.label}
            </button>
          ))}
        </div>
      </div>
    );
  };

  const renderFlowWorkspaceBlock = (blockId: string, blockIndex: number, content: ReactNode) => (
    <div key={blockId} className="space-y-3">
      {blockIndex === 0 && renderFlowInsertionRail(blockIndex, 'before')}
      {content}
      {renderFlowInsertionRail(blockIndex, 'after')}
    </div>
  );

  const commonFlowInsertOptions = [
    { position: 'before' as const, label: '插入正文', snippet: NEW_PARAGRAPH_SNIPPET },
    { position: 'before' as const, label: '插入提示块', snippet: CALLOUT_SNIPPET },
    { position: 'before' as const, label: '插入会员区块', snippet: PAID_SNIPPET },
    { position: 'before' as const, label: '插入表格', snippet: TABLE_SNIPPET },
    { position: 'before' as const, label: '插入折叠块', snippet: DETAILS_SNIPPET },
    { position: 'before' as const, label: '插入按钮块', snippet: BUTTON_SNIPPET },
    { position: 'before' as const, label: '插入代码块', snippet: CODEBLOCK_SNIPPET },
    { position: 'before' as const, label: '插入分隔块', snippet: DIVIDER_SNIPPET },
    { position: 'after' as const, label: '插入正文', snippet: NEW_PARAGRAPH_SNIPPET },
    { position: 'after' as const, label: '插入提示块', snippet: CALLOUT_SNIPPET },
    { position: 'after' as const, label: '插入会员区块', snippet: PAID_SNIPPET },
    { position: 'after' as const, label: '插入表格', snippet: TABLE_SNIPPET },
    { position: 'after' as const, label: '插入折叠块', snippet: DETAILS_SNIPPET },
    { position: 'after' as const, label: '插入按钮块', snippet: BUTTON_SNIPPET },
    { position: 'after' as const, label: '插入代码块', snippet: CODEBLOCK_SNIPPET },
    { position: 'after' as const, label: '插入分隔块', snippet: DIVIDER_SNIPPET },
  ];

  const handleRewritePaidBlock = (
    block: PaidBlockSummary,
    nextMode: 'paid' | 'paid_once' | 'remove',
    tier?: string
  ) => {
    if (!onUpdateBlockFields || nextMode === 'remove') {
      if (nextMode === 'remove') {
        void handleOperateBlock(block.id, 'remove', undefined, block.marker);
      }
      return;
    }
    void onUpdateBlockFields(block.id, { mode: nextMode, tier });
    onFocusSurface?.('markdown');
    onLocateMarkdownBlock?.(block.marker);
  };

  const handleSavePaidBlockContent = async (block: PaidBlockSummary) => {
    if (!onUpdateBlockFields) return;
    await onUpdateBlockFields(block.id, { inner: editingBlockContent });
    onFocusSurface?.('markdown');
    onLocateMarkdownBlock?.(block.marker);
    setEditingBlockIndex(null);
    setEditingBlockContent('');
  };

  const handleOperateBlock = async (
    blockId: string,
    action: 'move' | 'remove',
    direction?: 'up' | 'down',
    marker?: string
  ) => {
    if (!onOperateBlock) return;
    await onOperateBlock(blockId, action, direction);
    onFocusSurface?.('markdown');
    if (marker) onLocateMarkdownBlock?.(marker);
  };

  const handleSaveShortcodeBlock = async (block: ShortcodeSummary) => {
    if (!onUpdateShortcodeBlock) return;
    const payload: Record<string, unknown> = { ...editingShortcodeFields };
    if (block.hasInner) {
      payload.inner = editingShortcodeInner;
    }
    await onUpdateShortcodeBlock(block.id, payload);
    onFocusSurface?.('markdown');
    onLocateMarkdownBlock?.(block.marker);
    setEditingShortcodeID('');
    setEditingShortcodeFields({});
    setEditingShortcodeInner('');
  };

  const handleSaveHeadingBlock = async (heading: HeadingSummary) => {
    if (!onUpdateBlockFields) return;
    await onUpdateBlockFields(heading.id, editingShortcodeFields);
    onFocusSurface?.('markdown');
    onLocateMarkdownBlock?.(heading.marker);
    setEditingShortcodeID('');
    setEditingShortcodeFields({});
  };

  const moveBlockToTarget = async (sourceBlockID: string, targetBlockID: string, orderedBlockIDs: string[]) => {
    if (!sourceBlockID || !targetBlockID || sourceBlockID === targetBlockID) return;
    const fromIndex = orderedBlockIDs.findIndex((id) => id === sourceBlockID);
    const toIndex = orderedBlockIDs.findIndex((id) => id === targetBlockID);
    if (fromIndex < 0 || toIndex < 0 || fromIndex === toIndex || !onOperateBlock) return;
    const direction: 'up' | 'down' = fromIndex < toIndex ? 'down' : 'up';
    const steps = Math.abs(toIndex - fromIndex);
    for (let i = 0; i < steps; i += 1) {
      await onOperateBlock(sourceBlockID, 'move', direction);
    }
  };

  const startCanvasDrag = (group: CanvasDragGroup, blockId: string) => {
    setDraggingCanvasGroup(group);
    setDraggingCanvasBlockID(blockId);
    setDropCanvasBlockID('');
  };

  const resetCanvasDrag = () => {
    setDraggingCanvasGroup('');
    setDraggingCanvasBlockID('');
    setDropCanvasBlockID('');
  };

  const applyMarkdownEdit = (
    currentValue: string,
    onChange: (next: string) => void,
    before: string,
    after = '',
    placeholder = '内容'
  ) => {
    const textarea = activeEditorRef.current;
    const value = currentValue || '';
    if (!textarea) {
      onChange(`${value}${value ? '\n' : ''}${before}${placeholder}${after}`);
      return;
    }
    const start = textarea.selectionStart ?? value.length;
    const end = textarea.selectionEnd ?? value.length;
    const selected = value.slice(start, end);
    const insert = `${before}${selected || placeholder}${after}`;
    const next = `${value.slice(0, start)}${insert}${value.slice(end)}`;
    onChange(next);
    requestAnimationFrame(() => {
      textarea.focus();
      const cursor = start + insert.length;
      textarea.setSelectionRange(cursor, cursor);
    });
  };

  const renderMarkdownToolbar = (value: string, onChange: (next: string) => void) => (
    <div className="mb-2 flex flex-wrap gap-2">
      <button
        type="button"
        onClick={() => applyMarkdownEdit(value, onChange, '**', '**', '粗体')}
        className="rounded-full border border-border bg-white px-2.5 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary"
      >
        粗体
      </button>
      <button
        type="button"
        onClick={() => applyMarkdownEdit(value, onChange, '*', '*', '斜体')}
        className="rounded-full border border-border bg-white px-2.5 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary"
      >
        斜体
      </button>
      <button
        type="button"
        onClick={() => applyMarkdownEdit(value, onChange, '[', '](https://example.com)', '链接文字')}
        className="rounded-full border border-border bg-white px-2.5 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary"
      >
        链接
      </button>
      <button
        type="button"
        onClick={() => applyMarkdownEdit(value, onChange, '\n## ', '', '新章节')}
        className="rounded-full border border-border bg-white px-2.5 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary"
      >
        H2~H6
      </button>
      <button
        type="button"
        onClick={() => applyMarkdownEdit(value, onChange, '\n> ', '', '引用')}
        className="rounded-full border border-border bg-white px-2.5 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary"
      >
        引用
      </button>
      <button
        type="button"
        onClick={() => applyMarkdownEdit(value, onChange, '\n- ', '', '列表项')}
        className="rounded-full border border-border bg-white px-2.5 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary"
      >
        列表
      </button>
      <button
        type="button"
        onClick={() => applyMarkdownEdit(value, onChange, '\n```text\n', '\n```', '代码内容')}
        className="rounded-full border border-border bg-white px-2.5 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary"
      >
        代码
      </button>
    </div>
  );

  const handleInlineEditorKeyDown = async (
    event: ReactKeyboardEvent<HTMLInputElement | HTMLTextAreaElement>,
    onSave: () => Promise<void> | void,
    onCancel: () => void
  ) => {
    if (event.key === 'Escape') {
      event.preventDefault();
      onCancel();
      return;
    }
    if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
      event.preventDefault();
      await onSave();
    }
  };

  return (
    <div className="flex-1 bg-white rounded-xl border border-border overflow-y-auto">
      <div className="max-w-4xl mx-auto p-6 md:p-8 space-y-5">
        <div className="rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-xs text-amber-800">
          这是基于 Markdown/Hugo 文件树的可视化结构编辑层，不是独立内容源。页面
          <code className="mx-1 rounded bg-white px-1 py-0.5">title</code>
          仍由页面字段维护；正文 heading 只做
          <code className="mx-1 rounded bg-white px-1 py-0.5">H2~H6</code>
          结构编辑；更细节的排版继续回退到 Markdown。
        </div>
        <div className="rounded-2xl border border-sky-200 bg-gradient-to-br from-sky-50 via-white to-cyan-50 p-5 shadow-sm">
          <div className="mb-3 flex items-center justify-between gap-3">
            <span className="inline-flex rounded-full bg-sky-100 px-2.5 py-1 text-[11px] font-medium text-sky-700">
              Hero
            </span>
            <button
              type="button"
              onClick={() => onFocusSurface?.('hero')}
              className="rounded-full border border-sky-200 bg-white px-3 py-1 text-xs font-medium text-sky-700 transition hover:border-sky-300 hover:bg-sky-50"
            >
              聚焦左侧编辑
            </button>
          </div>
          {coverImageUrl ? (
            <div className="mb-4 overflow-hidden rounded-xl border border-sky-100 bg-sky-100/40">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={coverImageUrl} alt={title || 'cover'} className="h-56 w-full object-cover" />
            </div>
          ) : (
            <div className="mb-4 flex h-40 items-center justify-center rounded-xl border border-dashed border-sky-200 bg-white/70 text-sm text-text-muted">
              点击这里去补封面图
            </div>
          )}
          <div className="grid gap-3 md:grid-cols-2">
            <div className="md:col-span-2">
              <label className="mb-1 block text-xs font-medium text-sky-800">标题</label>
              <input
                type="text"
                value={title}
                onChange={(e) => onTitleChange?.(e.target.value)}
                className="h-11 w-full rounded-xl border border-sky-200 bg-white px-3 text-base font-semibold text-text focus:border-sky-400 focus:outline-none"
                placeholder="未命名内容"
              />
            </div>
            <div className="md:col-span-2">
              <label className="mb-1 block text-xs font-medium text-sky-800">摘要</label>
              <textarea
                value={excerpt || ''}
                onChange={(e) => onExcerptChange?.(e.target.value)}
                rows={3}
                className="w-full rounded-xl border border-sky-200 bg-white px-3 py-2 text-sm text-text focus:border-sky-400 focus:outline-none"
                placeholder="点击这里补充摘要描述。"
              />
            </div>
            <div className="md:col-span-2">
              <label className="mb-1 block text-xs font-medium text-sky-800">封面图片 URL</label>
              <input
                type="text"
                value={coverImageUrl || ''}
                onChange={(e) => onCoverImageChange?.(e.target.value)}
                className="h-10 w-full rounded-xl border border-sky-200 bg-white px-3 text-sm text-text focus:border-sky-400 focus:outline-none"
                placeholder="https://..."
              />
            </div>
          </div>
          <div className="mt-4 flex items-center justify-end gap-2">
            <button
              type="button"
              onClick={onSaveMeta}
              disabled={metaSaving}
              className="rounded-xl bg-sky-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-sky-700 disabled:opacity-50"
            >
              {metaSaving ? '保存中...' : '保存 Hero'}
            </button>
          </div>
        </div>

        <div className="rounded-2xl border border-amber-200 bg-amber-50/70 p-4 shadow-sm">
          <div className="flex items-center justify-between gap-3">
            <div>
              <div className="text-sm font-semibold text-amber-800">{visibilityCopy.title}</div>
              <div className="mt-1 text-sm text-amber-700/90">{visibilityCopy.body}</div>
            </div>
            <button
              type="button"
              onClick={() => onFocusSurface?.('gate')}
              className="inline-flex rounded-full border border-amber-200 bg-white px-3 py-1 text-[11px] font-medium text-amber-700 ring-1 ring-amber-200 transition hover:border-amber-300 hover:bg-amber-50"
            >
              访问权限
            </button>
          </div>
          <div className="mt-3">
            <label className="mb-1 block text-xs font-medium text-amber-800">访问权限</label>
            <select
              value={visibility}
              onChange={(e) => onVisibilityChange?.(e.target.value)}
              className="h-10 w-full rounded-xl border border-amber-200 bg-white px-3 text-sm text-text focus:border-amber-400 focus:outline-none"
            >
              {VISIBILITY_OPTIONS.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          </div>
          <div className="mt-4 flex items-center justify-end gap-2">
            <button
              type="button"
              onClick={onSaveMeta}
              disabled={metaSaving}
              className="rounded-xl bg-amber-500 px-4 py-2 text-sm font-medium text-white transition hover:bg-amber-600 disabled:opacity-50"
            >
              {metaSaving ? '保存中...' : '保存访问权限'}
            </button>
          </div>
        </div>

        <div className="rounded-2xl border border-violet-200 bg-violet-50/70 p-4 shadow-sm">
          <div className="flex items-center justify-between gap-3">
            <div>
              <div className="text-sm font-semibold text-violet-800">目录组件</div>
              <div className="mt-1 text-sm text-violet-700/90">
                {showTOC ? '当前正文会显示目录导航。' : '当前正文未显示目录导航。'}
              </div>
            </div>
            <button
              type="button"
              onClick={() => onFocusSurface?.('toc')}
              className="inline-flex rounded-full border border-violet-200 bg-white px-3 py-1 text-[11px] font-medium text-violet-700 ring-1 ring-violet-200 transition hover:border-violet-300 hover:bg-violet-50"
            >
              TOC
            </button>
          </div>
          <div className="mt-4 flex items-center justify-end gap-2">
            <button
              type="button"
              onClick={onToggleTOC}
              className="rounded-xl bg-violet-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-violet-700"
            >
              {showTOC ? '关闭 TOC' : '开启 TOC'}
            </button>
          </div>
        </div>

        {hasPricing && (
          <div className="rounded-2xl border border-emerald-200 bg-emerald-50/70 p-4 shadow-sm">
            <div className="flex items-center justify-between gap-3">
              <div>
                <div className="text-sm font-semibold text-emerald-800">单篇定价</div>
                <div className="mt-1 text-sm text-emerald-700/90">
                  {singlePrice
                    ? `当前价格 ${singlePrice} ${singleCurrency || 'CNY'}`
                    : '当前还没有设置单篇购买价格，点击这里去配置。'}
                </div>
              </div>
              <button
                type="button"
                onClick={() => onFocusSurface?.('pricing')}
                className="inline-flex rounded-full border border-emerald-200 bg-white px-3 py-1 text-[11px] font-medium text-emerald-700 ring-1 ring-emerald-200 transition hover:border-emerald-300 hover:bg-emerald-50"
              >
                Pricing
              </button>
            </div>
            <div className="mt-3 grid gap-3 md:grid-cols-5">
              <div className="md:col-span-3">
                <label className="mb-1 block text-xs font-medium text-emerald-800">价格</label>
                <input
                  type="number"
                  min="0"
                  step="0.01"
                  value={singlePrice || ''}
                  onChange={(e) => onSinglePriceChange?.(e.target.value)}
                  className="h-10 w-full rounded-xl border border-emerald-200 bg-white px-3 text-sm text-text focus:border-emerald-400 focus:outline-none"
                  placeholder="不设置"
                />
              </div>
              <div className="md:col-span-2">
                <label className="mb-1 block text-xs font-medium text-emerald-800">货币</label>
                <select
                  value={singleCurrency || 'CNY'}
                  onChange={(e) => onSingleCurrencyChange?.(e.target.value)}
                  className="h-10 w-full rounded-xl border border-emerald-200 bg-white px-3 text-sm text-text focus:border-emerald-400 focus:outline-none"
                >
                  <option value="CNY">CNY</option>
                  <option value="USD">USD</option>
                  <option value="HKD">HKD</option>
                </select>
              </div>
            </div>
            <div className="mt-4 flex items-center justify-end gap-2">
              <button
                type="button"
                onClick={onSavePricing}
                disabled={priceSaving}
                className={`rounded-xl px-4 py-2 text-sm font-medium text-white transition ${
                  priceSaved ? 'bg-green-500' : 'bg-emerald-600 hover:bg-emerald-700'
                } disabled:opacity-50`}
              >
                {priceSaving ? '保存中...' : priceSaved ? '已保存 ✓' : '保存 Pricing'}
              </button>
            </div>
          </div>
        )}

        <div className="rounded-2xl border border-border bg-white shadow-sm">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-5 py-3">
            <div>
              <div className="text-sm font-semibold text-text">正文预览</div>
              <div className="mt-1 text-xs text-text-muted">点击下方正文或右侧区块，直接回到对应编辑位置。</div>
            </div>
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                onClick={() => onFocusSurface?.('markdown')}
                className="rounded-full border border-border px-3 py-1 text-xs font-medium text-text-secondary transition hover:bg-bg-secondary"
              >
                编辑正文
              </button>
              {paidBlocks.map((block) => (
                <button
                  key={`${block.index}-${block.marker}`}
                  type="button"
                  onClick={() => {
                    onFocusSurface?.('markdown');
                    onLocateMarkdownBlock?.(block.marker);
                  }}
                  className="rounded-full border border-rose-200 bg-rose-50 px-3 py-1 text-xs font-medium text-rose-700 transition hover:border-rose-300 hover:bg-rose-100"
                >
                  {block.label}
                </button>
              ))}
            </div>
          </div>
          {headings.length > 0 && (
            <div className="border-b border-border px-5 py-3 bg-indigo-50/40">
              <div className="mb-2 text-xs font-medium text-indigo-800">标题导航</div>
              <div className="flex flex-wrap gap-2">
                {headings.map((heading) => (
                  <div key={heading.id} className="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      onClick={() => {
                        onFocusSurface?.('markdown');
                        onLocateMarkdownBlock?.(heading.marker);
                      }}
                      className="rounded-full border border-indigo-200 bg-white px-3 py-1 text-xs font-medium text-indigo-700 transition hover:bg-indigo-50"
                    >
                      {`${'H'.repeat(Math.max(0, heading.level - 1))} ${heading.text}`.trim()}
                    </button>
                    <button
                      type="button"
                      onClick={() => handleOperateBlock(heading.id, 'move', 'up', heading.marker)}
                      className="rounded-full border border-indigo-200 bg-white px-2.5 py-1 text-[11px] font-medium text-indigo-700 transition hover:bg-indigo-50"
                    >
                      上移
                    </button>
                    <button
                      type="button"
                      onClick={() => handleOperateBlock(heading.id, 'move', 'down', heading.marker)}
                      className="rounded-full border border-indigo-200 bg-white px-2.5 py-1 text-[11px] font-medium text-indigo-700 transition hover:bg-indigo-50"
                    >
                      下移
                    </button>
                    <button
                      type="button"
                      onClick={() => handleOperateBlock(heading.id, 'remove', undefined, heading.marker)}
                      className="rounded-full border border-rose-200 bg-rose-50 px-2.5 py-1 text-[11px] font-medium text-rose-700 transition hover:bg-rose-100"
                    >
                      删除
                    </button>
                    <button
                      type="button"
                      onClick={() => setEditingShortcodeID((current) => (current === heading.id ? '' : heading.id))}
                      className="rounded-full border border-indigo-200 bg-indigo-50 px-2.5 py-1 text-[11px] font-medium text-indigo-700 transition hover:bg-indigo-100"
                    >
                      {editingShortcodeID === heading.id ? '收起标题编辑' : '编辑标题'}
                    </button>
                    {editingShortcodeID === heading.id && (
                      <div className="mt-2 w-full rounded-xl border border-indigo-200 bg-indigo-50/60 p-3">
                        <label className="mb-1 block text-xs font-medium text-indigo-800">title</label>
                        <input
                          type="text"
                          value={editingShortcodeFields.title || heading.text}
                          onChange={(e) =>
                            setEditingShortcodeFields((current) => ({ ...current, title: e.target.value }))
                          }
                          className="h-9 w-full rounded-xl border border-indigo-200 bg-white px-3 text-sm text-text focus:border-indigo-400 focus:outline-none"
                          placeholder="章节标题"
                        />
                        <div className="mt-3 flex items-center justify-end gap-2">
                          <button
                            type="button"
                            onClick={() => {
                              setEditingShortcodeID('');
                              setEditingShortcodeFields({});
                              setEditingShortcodeInner('');
                            }}
                            className="rounded-xl border border-border bg-white px-3 py-2 text-xs font-medium text-text-secondary transition hover:bg-bg-secondary"
                          >
                            取消
                          </button>
                          <button
                            type="button"
                            onClick={() => handleSaveHeadingBlock(heading)}
                            className="rounded-xl bg-indigo-600 px-3 py-2 text-xs font-medium text-white transition hover:bg-indigo-700"
                          >
                            保存标题
                          </button>
                        </div>
                      </div>
                    )}
                  </div>
                ))}
              </div>
            </div>
          )}
          {shortcodes.length > 0 && (
            <div className="border-b border-border px-5 py-4 space-y-2 bg-cyan-50/40">
              <div className="mb-1 text-xs font-medium text-cyan-800">结构块导航（支持拖拽排序）</div>
              <div className="space-y-2">
                {shortcodes.map((block) => (
                  <div
                    key={block.id}
                    draggable
                    onDragStart={() => startCanvasDrag('shortcode', block.id)}
                    onDragEnd={resetCanvasDrag}
                    onDragOver={(e) => {
                      if (draggingCanvasGroup !== 'shortcode') return;
                      e.preventDefault();
                      if (dropCanvasBlockID !== block.id) setDropCanvasBlockID(block.id);
                    }}
                    onDragLeave={() => {
                      if (dropCanvasBlockID === block.id) setDropCanvasBlockID('');
                    }}
                    onDrop={async (e) => {
                      e.preventDefault();
                      if (draggingCanvasGroup !== 'shortcode') return;
                      const orderedIDs = shortcodes.map((item) => item.id);
                      const sourceID = draggingCanvasBlockID;
                      resetCanvasDrag();
                      await moveBlockToTarget(sourceID, block.id, orderedIDs);
                    }}
                    className={`rounded-xl border px-3 py-3 transition ${
                      dropCanvasBlockID === block.id && draggingCanvasGroup === 'shortcode'
                        ? 'border-cyan-400 bg-cyan-100/50 ring-1 ring-cyan-300'
                        : draggingCanvasBlockID === block.id
                        ? 'border-cyan-300 bg-cyan-50/70 opacity-80'
                        : 'border-cyan-200 bg-white'
                    }`}
                  >
                    <div className="flex items-center justify-between gap-3">
                      <div>
                        <div className="text-sm font-medium text-cyan-800">{block.label}</div>
                        <div className="mt-1 text-[11px] text-cyan-700/80">{block.kind}</div>
                      </div>
                      <div className="flex flex-wrap gap-2">
                        <span className="cursor-grab select-none rounded-full border border-cyan-200 bg-white px-2 py-1 text-[11px] font-medium text-cyan-700">
                          ⋮⋮
                        </span>
                        <button
                          type="button"
                          onClick={() => {
                            onFocusSurface?.('markdown');
                            onLocateMarkdownBlock?.(block.marker);
                          }}
                          className="rounded-full border border-cyan-200 bg-white px-3 py-1 text-[11px] font-medium text-cyan-700 transition hover:bg-cyan-50"
                        >
                          定位正文
                        </button>
                        {editableShortcodeFields(block.kind).length > 0 && (
                          <button
                            type="button"
                            onClick={() => setEditingShortcodeID((current) => (current === block.id ? '' : block.id))}
                            className="rounded-full border border-cyan-200 bg-cyan-50 px-3 py-1 text-[11px] font-medium text-cyan-700 transition hover:bg-cyan-100"
                          >
                            {editingShortcodeID === block.id ? '收起字段编辑' : '编辑块字段'}
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() => handleOperateBlock(block.id, 'move', 'up', block.marker)}
                          className="rounded-full border border-cyan-200 bg-white px-3 py-1 text-[11px] font-medium text-cyan-700 transition hover:bg-cyan-50"
                        >
                          上移
                        </button>
                        <button
                          type="button"
                          onClick={() => handleOperateBlock(block.id, 'move', 'down', block.marker)}
                          className="rounded-full border border-cyan-200 bg-white px-3 py-1 text-[11px] font-medium text-cyan-700 transition hover:bg-cyan-50"
                        >
                          下移
                        </button>
                        <button
                          type="button"
                          onClick={() => handleOperateBlock(block.id, 'remove', undefined, block.marker)}
                          className="rounded-full border border-rose-200 bg-rose-50 px-3 py-1 text-[11px] font-medium text-rose-700 transition hover:bg-rose-100"
                        >
                          删除
                        </button>
                      </div>
                    </div>
                    {editingShortcodeID === block.id && editableShortcodeFields(block.kind).length > 0 && (
                      <div className="mt-3 rounded-xl border border-cyan-200 bg-cyan-50/60 p-3">
                        <div className="grid gap-2 md:grid-cols-2">
                          {editableShortcodeFields(block.kind).map((field) => (
                            <div key={`${block.id}-${field.key}`}>
                              <label className="mb-1 block text-xs font-medium text-cyan-800">{field.label}</label>
                              <input
                                type="text"
                                value={editingShortcodeFields[field.key] || ''}
                                onChange={(e) =>
                                  setEditingShortcodeFields((current) => ({ ...current, [field.key]: e.target.value }))
                                }
                                placeholder={field.placeholder}
                                className="h-9 w-full rounded-xl border border-cyan-200 bg-white px-3 text-sm text-text focus:border-cyan-400 focus:outline-none"
                              />
                            </div>
                          ))}
                        </div>
                        {block.hasInner && (
                          <div className="mt-3">
                            <label className="mb-1 block text-xs font-medium text-cyan-800">inner</label>
                            <textarea
                              value={editingShortcodeInner}
                              onChange={(e) => setEditingShortcodeInner(e.target.value)}
                              rows={5}
                              className="w-full rounded-xl border border-cyan-200 bg-white px-3 py-2 text-sm text-text focus:border-cyan-400 focus:outline-none"
                              placeholder="块正文内容"
                            />
                            <div className="mt-3 rounded-xl border border-cyan-100 bg-white px-3 py-3">
                              <div className="mb-2 text-xs font-medium text-cyan-800">实时预览</div>
                              <div className="article-content prose prose-slate max-w-none">
                                <ReactMarkdown>{editingShortcodeInner || '这里会显示当前结构块正文的预览。'}</ReactMarkdown>
                              </div>
                            </div>
                          </div>
                        )}
                        <div className="mt-3 flex items-center justify-end gap-2">
                          <button
                            type="button"
                            onClick={() => {
                              setEditingShortcodeID('');
                              setEditingShortcodeFields({});
                            }}
                            className="rounded-xl border border-border bg-white px-3 py-2 text-xs font-medium text-text-secondary transition hover:bg-bg-secondary"
                          >
                            取消
                          </button>
                          <button
                            type="button"
                            onClick={() => handleSaveShortcodeBlock(block)}
                            className="rounded-xl bg-cyan-600 px-3 py-2 text-xs font-medium text-white transition hover:bg-cyan-700"
                          >
                            保存块字段
                          </button>
                        </div>
                      </div>
                    )}
                  </div>
                ))}
              </div>
            </div>
          )}
          <div className="border-b border-border px-5 py-4 space-y-3 bg-slate-50/50">
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                onClick={() => insertMarkdownSnippet('<!-- paid -->\n会员可见内容\n<!-- /paid -->')}
                className="rounded-full border border-border bg-white px-3 py-1 text-xs font-medium text-text-secondary transition hover:bg-bg-secondary"
              >
                插入会员区块
              </button>
              <button
                type="button"
                onClick={() => insertMarkdownSnippet('<!-- paid tier=pro -->\nPro 可见内容\n<!-- /paid -->')}
                className="rounded-full border border-border bg-white px-3 py-1 text-xs font-medium text-text-secondary transition hover:bg-bg-secondary"
              >
                插入 Tier 区块
              </button>
              <button
                type="button"
                onClick={() => insertMarkdownSnippet('<!-- paid_once -->\n单篇购买后可见内容\n<!-- /paid_once -->')}
                className="rounded-full border border-border bg-white px-3 py-1 text-xs font-medium text-text-secondary transition hover:bg-bg-secondary"
              >
                插入单篇付费区块
              </button>
              <button
                type="button"
                onClick={() => insertMarkdownSnippet('## 新章节\n在这里继续写这一节的内容。')}
                className="rounded-full border border-indigo-200 bg-white px-3 py-1 text-xs font-medium text-indigo-700 transition hover:bg-indigo-50"
              >
                插入章节标题
              </button>
              <button
                type="button"
                onClick={() => insertMarkdownSnippet('这里是一段新的正文内容，可以直接在画布和侧栏中继续编辑。')}
                className="rounded-full border border-slate-200 bg-white px-3 py-1 text-xs font-medium text-slate-700 transition hover:bg-slate-50"
              >
                插入正文块
              </button>
              <button
                type="button"
                onClick={() => insertMarkdownSnippet('{{< callout type="info" title="提示" >}}\n这里是提示内容。\n{{< /callout >}}')}
                className="rounded-full border border-cyan-200 bg-white px-3 py-1 text-xs font-medium text-cyan-700 transition hover:bg-cyan-50"
              >
                插入提示块
              </button>
              <button
                type="button"
                onClick={() => insertMarkdownSnippet('{{< embed url="https://example.com" title="嵌入内容" >}}')}
                className="rounded-full border border-cyan-200 bg-white px-3 py-1 text-xs font-medium text-cyan-700 transition hover:bg-cyan-50"
              >
                插入嵌入块
              </button>
              <button
                type="button"
                onClick={() =>
                  insertMarkdownSnippet(
                    '{{< figure src="/images/example.jpg" caption="图片说明" alt="图片替代文本" >}}'
                  )
                }
                className="rounded-full border border-cyan-200 bg-white px-3 py-1 text-xs font-medium text-cyan-700 transition hover:bg-cyan-50"
              >
                插入图片块
              </button>
              <button
                type="button"
                onClick={() =>
                  insertMarkdownSnippet(
                    '{{< gallery columns="3" >}}\n![图 1](/images/gallery-1.jpg)\n![图 2](/images/gallery-2.jpg)\n{{< /gallery >}}'
                  )
                }
                className="rounded-full border border-cyan-200 bg-white px-3 py-1 text-xs font-medium text-cyan-700 transition hover:bg-cyan-50"
              >
                插入画廊块
              </button>
              <button
                type="button"
                onClick={() =>
                  insertMarkdownSnippet(
                    '{{< codeblock lang="go" title="main.go" >}}\nfmt.Println("hello world")\n{{< /codeblock >}}'
                  )
                }
                className="rounded-full border border-cyan-200 bg-white px-3 py-1 text-xs font-medium text-cyan-700 transition hover:bg-cyan-50"
              >
                插入代码块
              </button>
              <button
                type="button"
                onClick={() =>
                  insertMarkdownSnippet('{{< video src="https://example.com/video.mp4" title="演示视频" >}}')
                }
                className="rounded-full border border-cyan-200 bg-white px-3 py-1 text-xs font-medium text-cyan-700 transition hover:bg-cyan-50"
              >
                插入视频块
              </button>
              <button
                type="button"
                onClick={() =>
                  insertMarkdownSnippet('{{< youtube id="dQw4w9WgXcQ" title="YouTube 视频" >}}')
                }
                className="rounded-full border border-cyan-200 bg-white px-3 py-1 text-xs font-medium text-cyan-700 transition hover:bg-cyan-50"
              >
                插入 YouTube 块
              </button>
              <button
                type="button"
                onClick={() => insertMarkdownSnippet('{{< details summary="点击展开" >}}\n这里是折叠内容。\n{{< /details >}}')}
                className="rounded-full border border-cyan-200 bg-white px-3 py-1 text-xs font-medium text-cyan-700 transition hover:bg-cyan-50"
              >
                插入折叠块
              </button>
              <button
                type="button"
                onClick={() => insertMarkdownSnippet('{{< button url="/pricing" text="立即查看" style="primary" >}}')}
                className="rounded-full border border-cyan-200 bg-white px-3 py-1 text-xs font-medium text-cyan-700 transition hover:bg-cyan-50"
              >
                插入按钮块
              </button>
              <button
                type="button"
                onClick={() => insertMarkdownSnippet('{{< divider style="dashed" >}}')}
                className="rounded-full border border-cyan-200 bg-white px-3 py-1 text-xs font-medium text-cyan-700 transition hover:bg-cyan-50"
              >
                插入分隔块
              </button>
              <button
                type="button"
                onClick={() => insertMarkdownSnippet('| 列 1 | 列 2 |\n| --- | --- |\n| 值 A | 值 B |')}
                className="rounded-full border border-cyan-200 bg-white px-3 py-1 text-xs font-medium text-cyan-700 transition hover:bg-cyan-50"
              >
                插入表格块
              </button>
            </div>
            {paidBlocks.length > 0 && (
              <div className="space-y-2">
                {paidBlocks.map((block) => (
                  <div
                    key={`${block.index}-${block.marker}`}
                    draggable
                    onDragStart={() => startCanvasDrag('paid', block.id)}
                    onDragEnd={resetCanvasDrag}
                    onDragOver={(e) => {
                      if (draggingCanvasGroup !== 'paid') return;
                      e.preventDefault();
                      if (dropCanvasBlockID !== block.id) setDropCanvasBlockID(block.id);
                    }}
                    onDragLeave={() => {
                      if (dropCanvasBlockID === block.id) setDropCanvasBlockID('');
                    }}
                    onDrop={async (e) => {
                      e.preventDefault();
                      if (draggingCanvasGroup !== 'paid') return;
                      const orderedIDs = paidBlocks.map((item) => item.id);
                      const sourceID = draggingCanvasBlockID;
                      resetCanvasDrag();
                      await moveBlockToTarget(sourceID, block.id, orderedIDs);
                    }}
                    className={`rounded-xl border px-3 py-3 transition ${
                      dropCanvasBlockID === block.id && draggingCanvasGroup === 'paid'
                        ? 'border-rose-400 bg-rose-100/60 ring-1 ring-rose-300'
                        : draggingCanvasBlockID === block.id
                        ? 'border-rose-300 bg-rose-50/70 opacity-80'
                        : 'border-rose-200 bg-white'
                    }`}
                  >
                    <div className="flex items-center justify-between gap-3">
                      <div className="flex items-center gap-2">
                        <span className="cursor-grab select-none rounded-full border border-rose-200 bg-white px-2 py-1 text-[11px] font-medium text-rose-700">
                          ⋮⋮
                        </span>
                        <div className="text-sm font-medium text-rose-700">{block.label}</div>
                      </div>
                      <button
                        type="button"
                        onClick={() => {
                          onFocusSurface?.('markdown');
                          onLocateMarkdownBlock?.(block.marker);
                        }}
                        className="text-xs font-medium text-text-muted transition hover:text-text"
                      >
                        定位正文
                      </button>
                    </div>
                    <div className="mt-3 flex flex-wrap gap-1.5">
                      <button
                        type="button"
                        onClick={() => handleRewritePaidBlock(block, 'paid')}
                        className="rounded-full border border-border px-2.5 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary"
                      >
                        切会员
                      </button>
                      <button
                        type="button"
                        onClick={() => handleRewritePaidBlock(block, 'paid_once')}
                        className="rounded-full border border-border px-2.5 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary"
                      >
                        切单篇
                      </button>
                      {activeVisitorPlans.map((plan) => (
                        <button
                          key={plan.id}
                          type="button"
                          onClick={() => handleRewritePaidBlock(block, 'paid', plan.slug)}
                          className="rounded-full border border-border px-2.5 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary"
                        >
                          切 {plan.slug}
                        </button>
                      ))}
                      <button
                        type="button"
                        onClick={() => handleRewritePaidBlock(block, 'remove')}
                        className="rounded-full border border-rose-200 bg-rose-50 px-2.5 py-1 text-[11px] font-medium text-rose-700 transition hover:bg-rose-100"
                      >
                        移除保护
                      </button>
                      <button
                        type="button"
                        onClick={() => handleOperateBlock(block.id, 'move', 'up', block.marker)}
                        className="rounded-full border border-rose-200 bg-white px-2.5 py-1 text-[11px] font-medium text-rose-700 transition hover:bg-rose-50"
                      >
                        上移
                      </button>
                      <button
                        type="button"
                        onClick={() => handleOperateBlock(block.id, 'move', 'down', block.marker)}
                        className="rounded-full border border-rose-200 bg-white px-2.5 py-1 text-[11px] font-medium text-rose-700 transition hover:bg-rose-50"
                      >
                        下移
                      </button>
                      <button
                        type="button"
                        onClick={() => handleOperateBlock(block.id, 'remove', undefined, block.marker)}
                        className="rounded-full border border-rose-200 bg-rose-50 px-2.5 py-1 text-[11px] font-medium text-rose-700 transition hover:bg-rose-100"
                      >
                        删除区块
                      </button>
                      <button
                        type="button"
                        onClick={() => setEditingBlockIndex((current) => (current === block.index ? null : block.index))}
                        className="rounded-full border border-sky-200 bg-sky-50 px-2.5 py-1 text-[11px] font-medium text-sky-700 transition hover:bg-sky-100"
                      >
                        {editingBlockIndex === block.index ? '收起正文编辑' : '编辑区块正文'}
                      </button>
                    </div>
                    {editingBlockIndex === block.index && (
                      <div className="mt-3 rounded-xl border border-sky-200 bg-sky-50/60 p-3">
                        <div className="mb-2 text-xs font-medium text-sky-800">区块正文</div>
                        <textarea
                          value={editingBlockContent}
                          onChange={(e) => setEditingBlockContent(e.target.value)}
                          rows={6}
                          className="w-full rounded-xl border border-sky-200 bg-white px-3 py-2 text-sm text-text focus:border-sky-400 focus:outline-none"
                          placeholder="直接修改这个收费区块内部的正文内容"
                        />
                        <div className="mt-3 rounded-xl border border-sky-100 bg-white px-3 py-3">
                          <div className="mb-2 text-xs font-medium text-sky-800">实时预览</div>
                          <div className="article-content prose prose-slate max-w-none">
                            <ReactMarkdown>{editingBlockContent || '这里会显示当前区块正文的预览。'}</ReactMarkdown>
                          </div>
                        </div>
                        <div className="mt-3 flex items-center justify-end gap-2">
                          <button
                            type="button"
                            onClick={() => {
                              setEditingBlockIndex(null);
                              setEditingBlockContent('');
                            }}
                            className="rounded-xl border border-border bg-white px-3 py-2 text-xs font-medium text-text-secondary transition hover:bg-bg-secondary"
                          >
                            取消
                          </button>
                          <button
                            type="button"
                            onClick={() => handleSavePaidBlockContent(block)}
                            className="rounded-xl bg-sky-600 px-3 py-2 text-xs font-medium text-white transition hover:bg-sky-700"
                          >
                            保存区块正文
                          </button>
                        </div>
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>
          {tables.length > 0 && (
            <div className="border-b border-border px-5 py-4 space-y-2 bg-slate-50/40">
              <div className="mb-1 text-xs font-medium text-slate-800">表格块导航（支持拖拽排序）</div>
              <div className="space-y-2">
                {tables.map((block) => (
                  <div
                    key={block.id}
                    draggable
                    onDragStart={() => startCanvasDrag('table', block.id)}
                    onDragEnd={resetCanvasDrag}
                    onDragOver={(e) => {
                      if (draggingCanvasGroup !== 'table') return;
                      e.preventDefault();
                      if (dropCanvasBlockID !== block.id) setDropCanvasBlockID(block.id);
                    }}
                    onDragLeave={() => {
                      if (dropCanvasBlockID === block.id) setDropCanvasBlockID('');
                    }}
                    onDrop={async (e) => {
                      e.preventDefault();
                      if (draggingCanvasGroup !== 'table') return;
                      const orderedIDs = tables.map((item) => item.id);
                      const sourceID = draggingCanvasBlockID;
                      resetCanvasDrag();
                      await moveBlockToTarget(sourceID, block.id, orderedIDs);
                    }}
                    className={`rounded-xl border px-3 py-3 transition ${
                      dropCanvasBlockID === block.id && draggingCanvasGroup === 'table'
                        ? 'border-slate-400 bg-slate-100/70 ring-1 ring-slate-300'
                        : draggingCanvasBlockID === block.id
                        ? 'border-slate-300 bg-slate-50/70 opacity-80'
                        : 'border-slate-200 bg-white'
                    }`}
                  >
                    <div className="flex items-center justify-between gap-3">
                      <div>
                        <div className="flex items-center gap-2">
                          <span className="cursor-grab select-none rounded-full border border-slate-200 bg-white px-2 py-1 text-[11px] font-medium text-slate-700">
                            ⋮⋮
                          </span>
                          <div className="text-sm font-medium text-slate-800">{block.label}</div>
                        </div>
                        <div className="mt-1 text-[11px] text-slate-700/80">table</div>
                      </div>
                      <div className="flex flex-wrap gap-2">
                        <button
                          type="button"
                          onClick={() => {
                            onFocusSurface?.('markdown');
                            onLocateMarkdownBlock?.(block.marker);
                          }}
                          className="rounded-full border border-slate-200 bg-white px-3 py-1 text-[11px] font-medium text-slate-700 transition hover:bg-slate-50"
                        >
                          定位正文
                        </button>
                        <button
                          type="button"
                          onClick={() => setEditingShortcodeID((current) => (current === block.id ? '' : block.id))}
                          className="rounded-full border border-slate-200 bg-slate-50 px-3 py-1 text-[11px] font-medium text-slate-700 transition hover:bg-slate-100"
                        >
                          {editingShortcodeID === block.id ? '收起表格编辑' : '编辑表格'}
                        </button>
                        <button
                          type="button"
                          onClick={() => handleOperateBlock(block.id, 'move', 'up', block.marker)}
                          className="rounded-full border border-slate-200 bg-white px-3 py-1 text-[11px] font-medium text-slate-700 transition hover:bg-slate-50"
                        >
                          上移
                        </button>
                        <button
                          type="button"
                          onClick={() => handleOperateBlock(block.id, 'move', 'down', block.marker)}
                          className="rounded-full border border-slate-200 bg-white px-3 py-1 text-[11px] font-medium text-slate-700 transition hover:bg-slate-50"
                        >
                          下移
                        </button>
                        <button
                          type="button"
                          onClick={() => handleOperateBlock(block.id, 'remove', undefined, block.marker)}
                          className="rounded-full border border-rose-200 bg-rose-50 px-3 py-1 text-[11px] font-medium text-rose-700 transition hover:bg-rose-100"
                        >
                          删除
                        </button>
                      </div>
                    </div>
                    {editingShortcodeID === block.id && (
                      <div className="mt-3 rounded-xl border border-slate-200 bg-slate-50/60 p-3">
                        <label className="mb-1 block text-xs font-medium text-slate-800">inner</label>
                        <textarea
                          value={editingShortcodeInner || block.inner}
                          onChange={(e) => setEditingShortcodeInner(e.target.value)}
                          rows={6}
                          className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm text-text focus:border-slate-400 focus:outline-none"
                          placeholder="Markdown 表格正文"
                        />
                        <div className="mt-3 rounded-xl border border-slate-100 bg-white px-3 py-3">
                          <div className="mb-2 text-xs font-medium text-slate-800">实时预览</div>
                          <div className="article-content prose prose-slate max-w-none">
                            <ReactMarkdown>{editingShortcodeInner || block.inner}</ReactMarkdown>
                          </div>
                        </div>
                        <div className="mt-3 flex items-center justify-end gap-2">
                          <button
                            type="button"
                            onClick={() => {
                              setEditingShortcodeID('');
                              setEditingShortcodeInner('');
                            }}
                            className="rounded-xl border border-border bg-white px-3 py-2 text-xs font-medium text-text-secondary transition hover:bg-bg-secondary"
                          >
                            取消
                          </button>
                          <button
                            type="button"
                            onClick={async () => {
                              if (!onUpdateBlockFields) return;
                              await onUpdateBlockFields(block.id, { inner: editingShortcodeInner || block.inner });
                              onFocusSurface?.('markdown');
                              onLocateMarkdownBlock?.(block.marker);
                              setEditingShortcodeID('');
                              setEditingShortcodeInner('');
                            }}
                            className="rounded-xl bg-slate-700 px-3 py-2 text-xs font-medium text-white transition hover:bg-slate-800"
                          >
                            保存表格
                          </button>
                        </div>
                      </div>
                    )}
                  </div>
                ))}
              </div>
            </div>
          )}
          {paragraphs.length > 0 && (
            <div className="border-b border-border px-5 py-4 space-y-2 bg-zinc-50/50">
              <div className="mb-1 text-xs font-medium text-zinc-800">正文块导航（支持拖拽排序）</div>
              <div className="space-y-2">
                {paragraphs.map((block) => (
                  <div
                    key={block.id}
                    draggable
                    onDragStart={() => startCanvasDrag('paragraph', block.id)}
                    onDragEnd={resetCanvasDrag}
                    onDragOver={(e) => {
                      if (draggingCanvasGroup !== 'paragraph') return;
                      e.preventDefault();
                      if (dropCanvasBlockID !== block.id) setDropCanvasBlockID(block.id);
                    }}
                    onDragLeave={() => {
                      if (dropCanvasBlockID === block.id) setDropCanvasBlockID('');
                    }}
                    onDrop={async (e) => {
                      e.preventDefault();
                      if (draggingCanvasGroup !== 'paragraph') return;
                      const orderedIDs = paragraphs.map((item) => item.id);
                      const sourceID = draggingCanvasBlockID;
                      resetCanvasDrag();
                      await moveBlockToTarget(sourceID, block.id, orderedIDs);
                    }}
                    className={`rounded-xl border px-3 py-3 transition ${
                      dropCanvasBlockID === block.id && draggingCanvasGroup === 'paragraph'
                        ? 'border-zinc-400 bg-zinc-100/70 ring-1 ring-zinc-300'
                        : draggingCanvasBlockID === block.id
                        ? 'border-zinc-300 bg-zinc-50/70 opacity-80'
                        : 'border-zinc-200 bg-white'
                    }`}
                  >
                    <div className="flex items-center justify-between gap-3">
                      <div>
                        <div className="flex items-center gap-2">
                          <span className="cursor-grab select-none rounded-full border border-zinc-200 bg-white px-2 py-1 text-[11px] font-medium text-zinc-700">
                            ⋮⋮
                          </span>
                          <div className="text-sm font-medium text-zinc-800">{block.label}</div>
                        </div>
                        <div className="mt-1 text-[11px] text-zinc-700/80">paragraph</div>
                      </div>
                      <div className="flex flex-wrap gap-2">
                        <button
                          type="button"
                          onClick={() => {
                            onFocusSurface?.('markdown');
                            onLocateMarkdownBlock?.(block.marker);
                          }}
                          className="rounded-full border border-zinc-200 bg-white px-3 py-1 text-[11px] font-medium text-zinc-700 transition hover:bg-zinc-50"
                        >
                          定位正文
                        </button>
                        <button
                          type="button"
                          onClick={() => setEditingShortcodeID((current) => (current === block.id ? '' : block.id))}
                          className="rounded-full border border-zinc-200 bg-zinc-50 px-3 py-1 text-[11px] font-medium text-zinc-700 transition hover:bg-zinc-100"
                        >
                          {editingShortcodeID === block.id ? '收起正文编辑' : '编辑正文块'}
                        </button>
                        <button
                          type="button"
                          onClick={() => handleOperateBlock(block.id, 'move', 'up', block.marker)}
                          className="rounded-full border border-zinc-200 bg-white px-3 py-1 text-[11px] font-medium text-zinc-700 transition hover:bg-zinc-50"
                        >
                          上移
                        </button>
                        <button
                          type="button"
                          onClick={() => handleOperateBlock(block.id, 'move', 'down', block.marker)}
                          className="rounded-full border border-zinc-200 bg-white px-3 py-1 text-[11px] font-medium text-zinc-700 transition hover:bg-zinc-50"
                        >
                          下移
                        </button>
                        <button
                          type="button"
                          onClick={() => handleOperateBlock(block.id, 'remove', undefined, block.marker)}
                          className="rounded-full border border-rose-200 bg-rose-50 px-3 py-1 text-[11px] font-medium text-rose-700 transition hover:bg-rose-100"
                        >
                          删除
                        </button>
                      </div>
                    </div>
                    {editingShortcodeID === block.id && (
                      <div className="mt-3 rounded-xl border border-zinc-200 bg-zinc-50/60 p-3">
                        <label className="mb-1 block text-xs font-medium text-zinc-800">inner</label>
                        <textarea
                          value={editingShortcodeInner || block.inner}
                          onChange={(e) => setEditingShortcodeInner(e.target.value)}
                          rows={6}
                          className="w-full rounded-xl border border-zinc-200 bg-white px-3 py-2 text-sm text-text focus:border-zinc-400 focus:outline-none"
                          placeholder="正文块内容"
                        />
                        <div className="mt-3 rounded-xl border border-zinc-100 bg-white px-3 py-3">
                          <div className="mb-2 text-xs font-medium text-zinc-800">实时预览</div>
                          <div className="article-content prose prose-slate max-w-none">
                            <ReactMarkdown>{editingShortcodeInner || block.inner}</ReactMarkdown>
                          </div>
                        </div>
                        <div className="mt-3 flex items-center justify-end gap-2">
                          <button
                            type="button"
                            onClick={() => {
                              setEditingShortcodeID('');
                              setEditingShortcodeInner('');
                            }}
                            className="rounded-xl border border-border bg-white px-3 py-2 text-xs font-medium text-text-secondary transition hover:bg-bg-secondary"
                          >
                            取消
                          </button>
                          <button
                            type="button"
                            onClick={async () => {
                              if (!onUpdateBlockFields) return;
                              await onUpdateBlockFields(block.id, { inner: editingShortcodeInner || block.inner });
                              onFocusSurface?.('markdown');
                              onLocateMarkdownBlock?.(block.marker);
                              setEditingShortcodeID('');
                              setEditingShortcodeInner('');
                            }}
                            className="rounded-xl bg-zinc-700 px-3 py-2 text-xs font-medium text-white transition hover:bg-zinc-800"
                          >
                            保存正文块
                          </button>
                        </div>
                      </div>
                    )}
                  </div>
                ))}
              </div>
            </div>
          )}
          {orderedFlowBlocks.length > 0 && (
            <div className="border-b border-border px-5 py-4 space-y-3 bg-white">
              <div>
                <div className="text-sm font-medium text-text">正文工作区</div>
                <div className="text-xs text-text-muted">这是基于 Markdown/Hugo 文件树的结构编辑层。页面标题仍由 title 字段维护，正文 heading 支持 H2~H6，不支持的细节继续回退到 Markdown。</div>
              </div>
              <div className="space-y-3">
                {orderedFlowBlocks.map((block, blockIndex) => {
                  if (block.kind === 'heading') {
                    const heading = block.heading;
                    return renderFlowWorkspaceBlock(
                      block.id,
                      blockIndex,
                      <div
                        draggable
                        onDragStart={() => startCanvasDrag('flow', block.id)}
                        onDragEnd={resetCanvasDrag}
                        onDragOver={(e) => {
                          if (draggingCanvasGroup !== 'flow') return;
                          e.preventDefault();
                          if (dropCanvasBlockID !== block.id) setDropCanvasBlockID(block.id);
                        }}
                        onDragLeave={() => {
                          if (dropCanvasBlockID === block.id) setDropCanvasBlockID('');
                        }}
                        onDrop={async (e) => {
                          e.preventDefault();
                          if (draggingCanvasGroup !== 'flow') return;
                          const orderedIDs = orderedFlowBlocks.map((item) => item.id);
                          const sourceID = draggingCanvasBlockID;
                          resetCanvasDrag();
                          await moveBlockToTarget(sourceID, block.id, orderedIDs);
                        }}
                        className={`rounded-xl border p-3 transition ${
                          dropCanvasBlockID === block.id && draggingCanvasGroup === 'flow'
                            ? 'border-indigo-400 bg-indigo-100/70 ring-1 ring-indigo-300'
                            : draggingCanvasBlockID === block.id
                            ? 'border-indigo-300 bg-indigo-50/70 opacity-80'
                            : 'border-indigo-200 bg-indigo-50/40'
                        }`}
                      >
                        <div className="flex items-center justify-between gap-3">
                          <div className="flex items-center gap-2">
                            <span className="cursor-grab select-none rounded-full border border-indigo-200 bg-white px-2 py-1 text-[11px] font-medium text-indigo-700">
                              ⋮⋮
                            </span>
                            <div>
                              <div className="text-sm font-medium text-indigo-800">
                                {`${'H'.repeat(Math.max(0, heading.level - 1))} ${heading.text}`.trim()}
                              </div>
                              <div className="mt-1 text-[11px] text-indigo-700/80">heading</div>
                            </div>
                          </div>
                          <button
                            type="button"
                            onClick={() => setEditingShortcodeID((current) => (current === heading.id ? '' : heading.id))}
                            className="rounded-full border border-indigo-200 bg-white px-3 py-1 text-[11px] font-medium text-indigo-700 transition hover:bg-indigo-50"
                          >
                            {editingShortcodeID === heading.id ? '收起' : '直接编辑'}
                          </button>
                        </div>
                        {editingShortcodeID === heading.id ? (
                          <div className="mt-3 rounded-xl border border-indigo-200 bg-white p-3">
                            <label className="mb-1 block text-xs font-medium text-indigo-800">title</label>
                            <input
                              autoFocus
                              type="text"
                              value={editingShortcodeFields.title || heading.text}
                              onChange={(e) =>
                                setEditingShortcodeFields((current) => ({ ...current, title: e.target.value }))
                              }
                              onKeyDown={(e) =>
                                void handleInlineEditorKeyDown(
                                  e,
                                  () => handleSaveHeadingBlock(heading),
                                  () => {
                                    setEditingShortcodeID('');
                                    setEditingShortcodeFields({});
                                  }
                                )
                              }
                              className="h-9 w-full rounded-xl border border-indigo-200 bg-white px-3 text-sm text-text focus:border-indigo-400 focus:outline-none"
                              placeholder="章节标题"
                            />
                            <div className="mt-3">
                              <label className="mb-1 block text-xs font-medium text-indigo-800">level</label>
                              <div className="flex flex-wrap gap-2">
                                {[2, 3, 4, 5, 6].map((level) => {
                                  const currentLevel = Number(editingShortcodeFields.level || heading.level);
                                  const active = currentLevel === level;
                                  return (
                                    <button
                                      key={`${heading.id}-h${level}`}
                                      type="button"
                                      onClick={() =>
                                        setEditingShortcodeFields((current) => ({
                                          ...current,
                                          level: String(level),
                                        }))
                                      }
                                      className={`rounded-full border px-3 py-1 text-[11px] font-medium transition ${
                                        active
                                          ? 'border-indigo-500 bg-indigo-600 text-white'
                                          : 'border-indigo-200 bg-white text-indigo-700 hover:bg-indigo-50'
                                      }`}
                                    >
                                      H{level}
                                    </button>
                                  );
                                })}
                              </div>
                            </div>
                            <div className="mt-3 flex items-center justify-end gap-2">
                              <button
                                type="button"
                                onClick={() => {
                                  setEditingShortcodeID('');
                                  setEditingShortcodeFields({});
                                }}
                                className="rounded-xl border border-border bg-white px-3 py-2 text-xs font-medium text-text-secondary transition hover:bg-bg-secondary"
                              >
                                取消
                              </button>
                              <button
                                type="button"
                                onClick={() => handleSaveHeadingBlock(heading)}
                                className="rounded-xl bg-indigo-600 px-3 py-2 text-xs font-medium text-white transition hover:bg-indigo-700"
                              >
                                保存标题
                              </button>
                            </div>
                          </div>
                        ) : (
                          <div
                            className="mt-3 rounded-xl border border-indigo-100 bg-white px-3 py-3 cursor-text transition hover:border-indigo-200 hover:bg-indigo-50/40"
                            onClick={() => {
                              setEditingShortcodeID(heading.id);
                              setEditingShortcodeFields({ title: heading.text });
                            }}
                          >
                            <div className="text-sm font-medium text-indigo-800">{heading.text}</div>
                            <div className="mt-2 text-[11px] text-indigo-700/70">点击标题直接编辑，`Ctrl/Cmd + Enter` 保存，`Esc` 取消</div>
                          </div>
                        )}
                        {renderFlowInsertButtons(
                          `heading-${heading.id}`,
                          blockIndex,
                          'border-indigo-200 text-indigo-700',
                          commonFlowInsertOptions
                        )}
                      </div>
                    );
                  }

                  if (block.kind === 'paid_block') {
                    const paid = block.paidBlock;
                    return renderFlowWorkspaceBlock(
                      block.id,
                      blockIndex,
                      <div
                        draggable
                        onDragStart={() => startCanvasDrag('flow', block.id)}
                        onDragEnd={resetCanvasDrag}
                        onDragOver={(e) => {
                          if (draggingCanvasGroup !== 'flow') return;
                          e.preventDefault();
                          if (dropCanvasBlockID !== block.id) setDropCanvasBlockID(block.id);
                        }}
                        onDragLeave={() => {
                          if (dropCanvasBlockID === block.id) setDropCanvasBlockID('');
                        }}
                        onDrop={async (e) => {
                          e.preventDefault();
                          if (draggingCanvasGroup !== 'flow') return;
                          const orderedIDs = orderedFlowBlocks.map((item) => item.id);
                          const sourceID = draggingCanvasBlockID;
                          resetCanvasDrag();
                          await moveBlockToTarget(sourceID, block.id, orderedIDs);
                        }}
                        className={`rounded-xl border p-3 transition ${
                          dropCanvasBlockID === block.id && draggingCanvasGroup === 'flow'
                            ? 'border-rose-400 bg-rose-100/70 ring-1 ring-rose-300'
                            : draggingCanvasBlockID === block.id
                            ? 'border-rose-300 bg-rose-50/70 opacity-80'
                            : 'border-rose-200 bg-rose-50/40'
                        }`}
                      >
                        <div className="flex items-center justify-between gap-3">
                          <div className="flex items-center gap-2">
                            <span className="cursor-grab select-none rounded-full border border-rose-200 bg-white px-2 py-1 text-[11px] font-medium text-rose-700">
                              ⋮⋮
                            </span>
                            <div>
                              <div className="text-sm font-medium text-rose-800">{paid.label}</div>
                              <div className="mt-1 text-[11px] text-rose-700/80">paid_block</div>
                            </div>
                          </div>
                          <button
                            type="button"
                            onClick={() => setEditingBlockIndex((current) => (current === paid.index ? null : paid.index))}
                            className="rounded-full border border-rose-200 bg-white px-3 py-1 text-[11px] font-medium text-rose-700 transition hover:bg-rose-50"
                          >
                            {editingBlockIndex === paid.index ? '收起' : '直接编辑'}
                          </button>
                        </div>
                        {editingBlockIndex === paid.index ? (
                          <div className="mt-3 rounded-xl border border-rose-200 bg-white p-3">
                            <div className="mb-2 flex flex-wrap gap-2">
                              <button
                                type="button"
                                onClick={() => handleRewritePaidBlock(paid, 'paid')}
                                className="rounded-full border border-border px-2.5 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary"
                              >
                                切会员
                              </button>
                              <button
                                type="button"
                                onClick={() => handleRewritePaidBlock(paid, 'paid_once')}
                                className="rounded-full border border-border px-2.5 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary"
                              >
                                切单篇
                              </button>
                              {activeVisitorPlans.map((plan) => (
                                <button
                                  key={`${paid.id}-${plan.id}`}
                                  type="button"
                                  onClick={() => handleRewritePaidBlock(paid, 'paid', plan.slug)}
                                  className="rounded-full border border-border px-2.5 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary"
                                >
                                  切 {plan.slug}
                                </button>
                              ))}
                            </div>
                            <label className="mb-1 block text-xs font-medium text-rose-800">inner</label>
                            {renderMarkdownToolbar(editingBlockContent, setEditingBlockContent)}
                            <textarea
                              autoFocus
                              ref={activeEditorRef}
                              value={editingBlockContent}
                              onChange={(e) => setEditingBlockContent(e.target.value)}
                              onKeyDown={(e) =>
                                void handleInlineEditorKeyDown(
                                  e,
                                  () => handleSavePaidBlockContent(paid),
                                  () => {
                                    setEditingBlockIndex(null);
                                    setEditingBlockContent('');
                                  }
                                )
                              }
                              rows={6}
                              className="w-full rounded-xl border border-rose-200 bg-white px-3 py-2 text-sm text-text focus:border-rose-400 focus:outline-none"
                              placeholder="收费区块正文"
                            />
                            <div className="mt-3 rounded-xl border border-rose-100 bg-rose-50/50 px-3 py-3">
                              <div className="mb-2 text-xs font-medium text-rose-800">实时预览</div>
                              <div className="article-content prose prose-slate max-w-none">
                                <ReactMarkdown>{editingBlockContent || '这里会显示收费区块正文预览。'}</ReactMarkdown>
                              </div>
                            </div>
                            <div className="mt-3 flex items-center justify-end gap-2">
                              <button
                                type="button"
                                onClick={() => {
                                  setEditingBlockIndex(null);
                                  setEditingBlockContent('');
                                }}
                                className="rounded-xl border border-border bg-white px-3 py-2 text-xs font-medium text-text-secondary transition hover:bg-bg-secondary"
                              >
                                取消
                              </button>
                              <button
                                type="button"
                                onClick={() => handleSavePaidBlockContent(paid)}
                                className="rounded-xl bg-rose-600 px-3 py-2 text-xs font-medium text-white transition hover:bg-rose-700"
                              >
                                保存收费区块
                              </button>
                            </div>
                          </div>
                        ) : (
                          <div
                            className="mt-3 rounded-xl border border-rose-100 bg-white px-3 py-3 cursor-text transition hover:border-rose-200 hover:bg-rose-50/40"
                            onClick={() => setEditingBlockIndex(paid.index)}
                          >
                            <div className="article-content prose prose-slate max-w-none">
                              <ReactMarkdown>{extractPaidBlockInner(markdown, paid) || '点击直接编辑收费区块正文。'}</ReactMarkdown>
                            </div>
                            <div className="mt-2 text-[11px] text-rose-700/70">点击区块内容直接编辑，`Ctrl/Cmd + Enter` 保存，`Esc` 取消</div>
                          </div>
                        )}
                        {renderFlowInsertButtons(
                          `paid-${paid.id}`,
                          blockIndex,
                          'border-rose-200 text-rose-700',
                          commonFlowInsertOptions
                        )}
                      </div>
                    );
                  }

                  if (block.kind === 'table') {
                    const table = block.table;
                    return renderFlowWorkspaceBlock(
                      block.id,
                      blockIndex,
                      <div
                        draggable
                        onDragStart={() => startCanvasDrag('flow', block.id)}
                        onDragEnd={resetCanvasDrag}
                        onDragOver={(e) => {
                          if (draggingCanvasGroup !== 'flow') return;
                          e.preventDefault();
                          if (dropCanvasBlockID !== block.id) setDropCanvasBlockID(block.id);
                        }}
                        onDragLeave={() => {
                          if (dropCanvasBlockID === block.id) setDropCanvasBlockID('');
                        }}
                        onDrop={async (e) => {
                          e.preventDefault();
                          if (draggingCanvasGroup !== 'flow') return;
                          const orderedIDs = orderedFlowBlocks.map((item) => item.id);
                          const sourceID = draggingCanvasBlockID;
                          resetCanvasDrag();
                          await moveBlockToTarget(sourceID, block.id, orderedIDs);
                        }}
                        className={`rounded-xl border p-3 transition ${
                          dropCanvasBlockID === block.id && draggingCanvasGroup === 'flow'
                            ? 'border-slate-400 bg-slate-100/70 ring-1 ring-slate-300'
                            : draggingCanvasBlockID === block.id
                            ? 'border-slate-300 bg-slate-50/70 opacity-80'
                            : 'border-slate-200 bg-slate-50/40'
                        }`}
                      >
                        <div className="flex items-center justify-between gap-3">
                          <div className="flex items-center gap-2">
                            <span className="cursor-grab select-none rounded-full border border-slate-200 bg-white px-2 py-1 text-[11px] font-medium text-slate-700">
                              ⋮⋮
                            </span>
                            <div>
                              <div className="text-sm font-medium text-slate-800">{table.label}</div>
                              <div className="mt-1 text-[11px] text-slate-700/80">table</div>
                            </div>
                          </div>
                          <button
                            type="button"
                            onClick={() => setEditingShortcodeID((current) => (current === table.id ? '' : table.id))}
                            className="rounded-full border border-slate-200 bg-white px-3 py-1 text-[11px] font-medium text-slate-700 transition hover:bg-slate-50"
                          >
                            {editingShortcodeID === table.id ? '收起' : '直接编辑'}
                          </button>
                        </div>
                        {editingShortcodeID === table.id ? (
                          <div className="mt-3 rounded-xl border border-slate-200 bg-white p-3">
                            <label className="mb-1 block text-xs font-medium text-slate-800">inner</label>
                            {renderMarkdownToolbar(editingShortcodeInner || table.inner, setEditingShortcodeInner)}
                            <textarea
                              autoFocus
                              ref={activeEditorRef}
                              value={editingShortcodeInner || table.inner}
                              onChange={(e) => setEditingShortcodeInner(e.target.value)}
                              onKeyDown={(e) =>
                                void handleInlineEditorKeyDown(
                                  e,
                                  async () => {
                                    if (!onUpdateBlockFields) return;
                                    await onUpdateBlockFields(table.id, { inner: editingShortcodeInner || table.inner });
                                    onFocusSurface?.('markdown');
                                    onLocateMarkdownBlock?.(table.marker);
                                    setEditingShortcodeID('');
                                    setEditingShortcodeInner('');
                                  },
                                  () => {
                                    setEditingShortcodeID('');
                                    setEditingShortcodeInner('');
                                  }
                                )
                              }
                              rows={6}
                              className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm text-text focus:border-slate-400 focus:outline-none"
                              placeholder="Markdown 表格正文"
                            />
                            <div className="mt-3 rounded-xl border border-slate-100 bg-slate-50/50 px-3 py-3">
                              <div className="mb-2 text-xs font-medium text-slate-800">实时预览</div>
                              <div className="article-content prose prose-slate max-w-none">
                                <ReactMarkdown>{editingShortcodeInner || table.inner}</ReactMarkdown>
                              </div>
                            </div>
                            <div className="mt-3 flex items-center justify-end gap-2">
                              <button
                                type="button"
                                onClick={() => {
                                  setEditingShortcodeID('');
                                  setEditingShortcodeInner('');
                                }}
                                className="rounded-xl border border-border bg-white px-3 py-2 text-xs font-medium text-text-secondary transition hover:bg-bg-secondary"
                              >
                                取消
                              </button>
                              <button
                                type="button"
                                onClick={async () => {
                                  if (!onUpdateBlockFields) return;
                                  await onUpdateBlockFields(table.id, { inner: editingShortcodeInner || table.inner });
                                  onFocusSurface?.('markdown');
                                  onLocateMarkdownBlock?.(table.marker);
                                  setEditingShortcodeID('');
                                  setEditingShortcodeInner('');
                                }}
                                className="rounded-xl bg-slate-700 px-3 py-2 text-xs font-medium text-white transition hover:bg-slate-800"
                              >
                                保存表格
                              </button>
                            </div>
                          </div>
                        ) : (
                          <div
                            className="mt-3 rounded-xl border border-slate-100 bg-white px-3 py-3 cursor-text transition hover:border-slate-200 hover:bg-slate-50/40"
                            onClick={() => setEditingShortcodeID(table.id)}
                          >
                            <div className="article-content prose prose-slate max-w-none">
                              <ReactMarkdown>{table.inner}</ReactMarkdown>
                            </div>
                            <div className="mt-2 text-[11px] text-slate-600">点击表格内容直接编辑，`Ctrl/Cmd + Enter` 保存，`Esc` 取消</div>
                          </div>
                        )}
                        {renderFlowInsertButtons(
                          `table-${table.id}`,
                          blockIndex,
                          'border-slate-200 text-slate-700',
                          commonFlowInsertOptions
                        )}
                      </div>
                    );
                  }

                  if (block.kind === 'shortcode') {
                    const shortcode = block.shortcode;
                    const editableFields = editableShortcodeFields(shortcode.kind);
                    return renderFlowWorkspaceBlock(
                      block.id,
                      blockIndex,
                      <div
                        draggable
                        onDragStart={() => startCanvasDrag('flow', block.id)}
                        onDragEnd={resetCanvasDrag}
                        onDragOver={(e) => {
                          if (draggingCanvasGroup !== 'flow') return;
                          e.preventDefault();
                          if (dropCanvasBlockID !== block.id) setDropCanvasBlockID(block.id);
                        }}
                        onDragLeave={() => {
                          if (dropCanvasBlockID === block.id) setDropCanvasBlockID('');
                        }}
                        onDrop={async (e) => {
                          e.preventDefault();
                          if (draggingCanvasGroup !== 'flow') return;
                          const orderedIDs = orderedFlowBlocks.map((item) => item.id);
                          const sourceID = draggingCanvasBlockID;
                          resetCanvasDrag();
                          await moveBlockToTarget(sourceID, block.id, orderedIDs);
                        }}
                        className={`rounded-xl border p-3 transition ${
                          dropCanvasBlockID === block.id && draggingCanvasGroup === 'flow'
                            ? 'border-cyan-400 bg-cyan-100/70 ring-1 ring-cyan-300'
                            : draggingCanvasBlockID === block.id
                            ? 'border-cyan-300 bg-cyan-50/70 opacity-80'
                            : 'border-cyan-200 bg-cyan-50/40'
                        }`}
                      >
                        <div className="flex items-center justify-between gap-3">
                          <div className="flex items-center gap-2">
                            <span className="cursor-grab select-none rounded-full border border-cyan-200 bg-white px-2 py-1 text-[11px] font-medium text-cyan-700">
                              ⋮⋮
                            </span>
                            <div>
                              <div className="text-sm font-medium text-cyan-800">{shortcode.label}</div>
                              <div className="mt-1 text-[11px] text-cyan-700/80">{shortcode.kind}</div>
                            </div>
                          </div>
                          <button
                            type="button"
                            onClick={() =>
                              setEditingShortcodeID((current) => (current === shortcode.id ? '' : shortcode.id))
                            }
                            className="rounded-full border border-cyan-200 bg-white px-3 py-1 text-[11px] font-medium text-cyan-700 transition hover:bg-cyan-50"
                          >
                            {editingShortcodeID === shortcode.id ? '收起' : '直接编辑'}
                          </button>
                        </div>
                        {editingShortcodeID === shortcode.id ? (
                          <div className="mt-3 rounded-xl border border-cyan-200 bg-white p-3">
                            {editableFields.length > 0 && (
                              <div className="grid gap-2 md:grid-cols-2">
                                {editableFields.map((field) => (
                                  <div key={`${shortcode.id}-${field.key}`}>
                                    <label className="mb-1 block text-xs font-medium text-cyan-800">{field.label}</label>
                                    <input
                                      autoFocus={field.key === editableFields[0]?.key && !shortcode.hasInner}
                                      type="text"
                                      value={editingShortcodeFields[field.key] || shortcode.fields[field.key] || ''}
                                      onChange={(e) =>
                                        setEditingShortcodeFields((current) => ({
                                          ...current,
                                          [field.key]: e.target.value,
                                        }))
                                      }
                                      placeholder={field.placeholder}
                                      className="h-9 w-full rounded-xl border border-cyan-200 bg-white px-3 text-sm text-text focus:border-cyan-400 focus:outline-none"
                                    />
                                  </div>
                                ))}
                              </div>
                            )}
                            {shortcode.hasInner && (
                              <div className="mt-3">
                                <label className="mb-1 block text-xs font-medium text-cyan-800">inner</label>
                                {renderMarkdownToolbar(
                                  editingShortcodeInner || shortcode.inner || '',
                                  setEditingShortcodeInner
                                )}
                                <textarea
                                  autoFocus
                                  ref={activeEditorRef}
                                  value={editingShortcodeInner || shortcode.inner || ''}
                                  onChange={(e) => setEditingShortcodeInner(e.target.value)}
                                  onKeyDown={(e) =>
                                    void handleInlineEditorKeyDown(
                                      e,
                                      () => handleSaveShortcodeBlock(shortcode),
                                      () => {
                                        setEditingShortcodeID('');
                                        setEditingShortcodeFields({});
                                        setEditingShortcodeInner('');
                                      }
                                    )
                                  }
                                  rows={6}
                                  className="w-full rounded-xl border border-cyan-200 bg-white px-3 py-2 text-sm text-text focus:border-cyan-400 focus:outline-none"
                                  placeholder="块正文内容"
                                />
                                <div className="mt-3 rounded-xl border border-cyan-100 bg-cyan-50/50 px-3 py-3">
                                  <div className="mb-2 text-xs font-medium text-cyan-800">实时预览</div>
                                  <div className="article-content prose prose-slate max-w-none">
                                    <ReactMarkdown>
                                      {editingShortcodeInner || shortcode.inner || '这里会显示当前结构块正文的预览。'}
                                    </ReactMarkdown>
                                  </div>
                                </div>
                              </div>
                            )}
                            <div className="mt-3 flex items-center justify-end gap-2">
                              <button
                                type="button"
                                onClick={() => {
                                  setEditingShortcodeID('');
                                  setEditingShortcodeFields({});
                                  setEditingShortcodeInner('');
                                }}
                                className="rounded-xl border border-border bg-white px-3 py-2 text-xs font-medium text-text-secondary transition hover:bg-bg-secondary"
                              >
                                取消
                              </button>
                              <button
                                type="button"
                                onClick={() => handleSaveShortcodeBlock(shortcode)}
                                className="rounded-xl bg-cyan-600 px-3 py-2 text-xs font-medium text-white transition hover:bg-cyan-700"
                              >
                                保存结构块
                              </button>
                            </div>
                          </div>
                        ) : (
                          <div
                            className="mt-3 rounded-xl border border-cyan-100 bg-white px-3 py-3 cursor-text transition hover:border-cyan-200 hover:bg-cyan-50/40"
                            onClick={() => {
                              setEditingShortcodeID(shortcode.id);
                              setEditingShortcodeFields(shortcode.fields);
                              setEditingShortcodeInner((shortcode.inner || '').replace(/^\n+|\n+$/g, ''));
                            }}
                          >
                            <div className="article-content prose prose-slate max-w-none">
                              <ReactMarkdown>
                                {shortcode.hasInner
                                  ? shortcode.inner || '点击直接编辑该结构块正文。'
                                  : `已配置 ${shortcode.kind} 结构块，可直接展开修改字段。`}
                              </ReactMarkdown>
                            </div>
                            <div className="mt-2 text-[11px] text-cyan-700/70">点击结构块直接编辑，`Ctrl/Cmd + Enter` 保存，`Esc` 取消</div>
                          </div>
                        )}
                        {renderFlowInsertButtons(
                          `shortcode-${shortcode.id}`,
                          blockIndex,
                          'border-cyan-200 text-cyan-700',
                          commonFlowInsertOptions
                        )}
                      </div>
                    );
                  }

                  const paragraph = block.paragraph;
                  return renderFlowWorkspaceBlock(
                    block.id,
                    blockIndex,
                    <div
                      draggable
                      onDragStart={() => startCanvasDrag('flow', block.id)}
                      onDragEnd={resetCanvasDrag}
                      onDragOver={(e) => {
                        if (draggingCanvasGroup !== 'flow') return;
                        e.preventDefault();
                        if (dropCanvasBlockID !== block.id) setDropCanvasBlockID(block.id);
                      }}
                      onDragLeave={() => {
                        if (dropCanvasBlockID === block.id) setDropCanvasBlockID('');
                      }}
                      onDrop={async (e) => {
                        e.preventDefault();
                        if (draggingCanvasGroup !== 'flow') return;
                        const orderedIDs = orderedFlowBlocks.map((item) => item.id);
                        const sourceID = draggingCanvasBlockID;
                        resetCanvasDrag();
                        await moveBlockToTarget(sourceID, block.id, orderedIDs);
                      }}
                      className={`rounded-xl border p-3 transition ${
                        dropCanvasBlockID === block.id && draggingCanvasGroup === 'flow'
                          ? 'border-zinc-400 bg-zinc-100/70 ring-1 ring-zinc-300'
                          : draggingCanvasBlockID === block.id
                          ? 'border-zinc-300 bg-zinc-50/70 opacity-80'
                          : 'border-zinc-200 bg-zinc-50/40'
                      }`}
                    >
                      <div className="flex items-center justify-between gap-3">
                        <div className="flex items-center gap-2">
                          <span className="cursor-grab select-none rounded-full border border-zinc-200 bg-white px-2 py-1 text-[11px] font-medium text-zinc-700">
                            ⋮⋮
                          </span>
                          <div>
                            <div className="text-sm font-medium text-zinc-800">{paragraph.label}</div>
                            <div className="mt-1 text-[11px] text-zinc-700/80">paragraph</div>
                          </div>
                        </div>
                        <button
                          type="button"
                          onClick={() => setEditingShortcodeID((current) => (current === paragraph.id ? '' : paragraph.id))}
                          className="rounded-full border border-zinc-200 bg-white px-3 py-1 text-[11px] font-medium text-zinc-700 transition hover:bg-zinc-50"
                        >
                          {editingShortcodeID === paragraph.id ? '收起' : '直接编辑'}
                        </button>
                      </div>
                      {editingShortcodeID === paragraph.id ? (
                        <div className="mt-3 rounded-xl border border-zinc-200 bg-white p-3">
                          <label className="mb-1 block text-xs font-medium text-zinc-800">inner</label>
                          {renderMarkdownToolbar(editingShortcodeInner || paragraph.inner, setEditingShortcodeInner)}
                          <textarea
                            autoFocus
                            ref={activeEditorRef}
                            value={editingShortcodeInner || paragraph.inner}
                            onChange={(e) => setEditingShortcodeInner(e.target.value)}
                            onKeyDown={(e) =>
                              void handleInlineEditorKeyDown(
                                e,
                                async () => {
                                  if (!onUpdateBlockFields) return;
                                  await onUpdateBlockFields(paragraph.id, { inner: editingShortcodeInner || paragraph.inner });
                                  onFocusSurface?.('markdown');
                                  onLocateMarkdownBlock?.(paragraph.marker);
                                  setEditingShortcodeID('');
                                  setEditingShortcodeInner('');
                                },
                                () => {
                                  setEditingShortcodeID('');
                                  setEditingShortcodeInner('');
                                }
                              )
                            }
                            rows={6}
                            className="w-full rounded-xl border border-zinc-200 bg-white px-3 py-2 text-sm text-text focus:border-zinc-400 focus:outline-none"
                            placeholder="正文块内容"
                          />
                          <div className="mt-3 rounded-xl border border-zinc-100 bg-zinc-50/50 px-3 py-3">
                            <div className="mb-2 text-xs font-medium text-zinc-800">实时预览</div>
                            <div className="article-content prose prose-slate max-w-none">
                              <ReactMarkdown>{editingShortcodeInner || paragraph.inner}</ReactMarkdown>
                            </div>
                          </div>
                          <div className="mt-3 flex items-center justify-end gap-2">
                            <button
                              type="button"
                              onClick={() => {
                                setEditingShortcodeID('');
                                setEditingShortcodeInner('');
                              }}
                              className="rounded-xl border border-border bg-white px-3 py-2 text-xs font-medium text-text-secondary transition hover:bg-bg-secondary"
                            >
                              取消
                            </button>
                            <button
                              type="button"
                              onClick={async () => {
                                if (!onUpdateBlockFields) return;
                                await onUpdateBlockFields(paragraph.id, { inner: editingShortcodeInner || paragraph.inner });
                                onFocusSurface?.('markdown');
                                onLocateMarkdownBlock?.(paragraph.marker);
                                setEditingShortcodeID('');
                                setEditingShortcodeInner('');
                              }}
                              className="rounded-xl bg-zinc-700 px-3 py-2 text-xs font-medium text-white transition hover:bg-zinc-800"
                            >
                              保存正文块
                            </button>
                          </div>
                        </div>
                      ) : (
                        <div
                          className="mt-3 rounded-xl border border-zinc-100 bg-white px-3 py-3 cursor-text transition hover:border-zinc-200 hover:bg-zinc-50/40"
                          onClick={() => setEditingShortcodeID(paragraph.id)}
                        >
                          <div className="article-content prose prose-slate max-w-none">
                            <ReactMarkdown>{paragraph.inner}</ReactMarkdown>
                          </div>
                          <div className="mt-2 text-[11px] text-zinc-600">点击正文内容直接编辑，`Ctrl/Cmd + Enter` 保存，`Esc` 取消</div>
                        </div>
                      )}
                      {renderFlowInsertButtons(
                        `paragraph-${paragraph.id}`,
                        blockIndex,
                        'border-zinc-200 text-zinc-700',
                        commonFlowInsertOptions
                      )}
                    </div>
                  );
                })}
              </div>
            </div>
          )}
          <button
            type="button"
            onClick={() => onFocusSurface?.('markdown')}
            className="block w-full text-left px-5 py-6 transition hover:bg-slate-50/70"
          >
            <div className="article-content prose prose-slate max-w-none">
              <ReactMarkdown>{markdown || '点击切回编辑模式开始写正文。'}</ReactMarkdown>
            </div>
          </button>
        </div>
      </div>
    </div>
  );
}
