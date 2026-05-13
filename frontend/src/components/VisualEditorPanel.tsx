'use client';

import { useEffect, useMemo, useState } from 'react';
import ReactMarkdown from 'react-markdown';
import { api } from '@/lib/api';
import type {
  ApiResponse,
  Content,
  VisualEditorBlock,
  VisualEditorContentProfile,
  VisitorPlan,
  WorkspaceVisualEditorProfile,
} from '@/types';

type Mode = 'creator' | 'admin';

type Props = {
  mode: Mode;
  contentId: string;
  content: Content | null;
  markdown: string;
  coverImageUrl: string;
  visibility: string;
  onMarkdownChange?: (markdown: string) => void;
  onVisibilityChange?: (visibility: string) => void;
  onCoverImageChange?: (coverImageUrl: string) => void;
  onContentRefresh?: () => Promise<void> | void;
  onFocusSurface?: (surface: 'hero' | 'toc' | 'gate' | 'pricing' | 'markdown') => void;
  onLocateMarkdownBlock?: (pattern: string) => void;
  visitorPlans?: VisitorPlan[];
  compact?: boolean;
  focusMode?: 'hero' | 'toc' | 'gate' | null;
};

type PaidBlockSummary = {
  id: string;
  index: number;
  mode: 'paid' | 'paid_once';
  tier?: string;
  marker: string;
  label: string;
};

function extractPaidBlockInner(source: string, block: PaidBlockSummary) {
  const startIdx = source.indexOf(block.marker);
  if (startIdx < 0) return '';
  const currentClose = block.mode === 'paid_once' ? '<!-- /paid_once -->' : '<!-- /paid -->';
  const innerStart = startIdx + block.marker.length;
  const closeIdx = source.indexOf(currentClose, innerStart);
  if (closeIdx < 0) return '';
  return source.slice(innerStart, closeIdx).replace(/^\n+|\n+$/g, '');
}

function rewritePaidBlockInner(source: string, block: PaidBlockSummary, nextInner: string) {
  const startIdx = source.indexOf(block.marker);
  if (startIdx < 0) return source;
  const currentClose = block.mode === 'paid_once' ? '<!-- /paid_once -->' : '<!-- /paid -->';
  const innerStart = startIdx + block.marker.length;
  const closeIdx = source.indexOf(currentClose, innerStart);
  if (closeIdx < 0) return source;
  const before = source.slice(0, innerStart);
  const after = source.slice(closeIdx);
  return `${before}\n${nextInner.replace(/^\n+|\n+$/g, '')}\n${after}`;
}

const movableVisualBlockKinds = new Set([
  'heading',
  'paragraph',
  'paid_block',
  'callout',
  'gallery',
  'details',
  'codeblock',
  'figure',
  'video',
  'youtube',
  'bilibili',
  'button',
  'divider',
  'embed',
  'table',
]);

function editableFieldsForBlock(block: VisualEditorBlock): Array<{ key: string; label: string; placeholder?: string }> {
  switch (block.kind) {
    case 'heading':
      return [
        { key: 'title', label: 'title', placeholder: '章节标题' },
        { key: 'level', label: 'level', placeholder: '2 / 3 / 4 / 5 / 6' },
      ];
    case 'paragraph':
      return [{ key: 'inner', label: 'inner', placeholder: '正文块内容' }];
    case 'callout':
      return [
        { key: 'title', label: 'title', placeholder: '提示标题' },
        { key: 'type', label: 'type', placeholder: 'info / warning / tip' },
        { key: 'inner', label: 'inner', placeholder: '提示正文' },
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
      return [
        { key: 'summary', label: 'summary', placeholder: '点击展开' },
        { key: 'inner', label: 'inner', placeholder: '折叠正文' },
      ];
    case 'codeblock':
      return [
        { key: 'title', label: 'title', placeholder: 'main.go' },
        { key: 'lang', label: 'lang', placeholder: 'go' },
        { key: 'inner', label: 'inner', placeholder: '代码正文' },
      ];
    case 'gallery':
      return [
        { key: 'columns', label: 'columns', placeholder: '3' },
        { key: 'inner', label: 'inner', placeholder: '画廊正文 Markdown' },
      ];
    case 'divider':
      return [{ key: 'style', label: 'style', placeholder: 'dashed' }];
    case 'table':
      return [{ key: 'inner', label: 'inner', placeholder: '| 列 1 | 列 2 |' }];
    default:
      return [];
  }
}

function parseJSONString<T>(raw?: string, fallback?: T): T | undefined {
  if (!raw) return fallback;
  try {
    return JSON.parse(raw) as T;
  } catch {
    return fallback;
  }
}

const GATE_VISIBILITY_OPTIONS: Array<{ value: string; label: string; description: string }> = [
  { value: 'public', label: '公开', description: '所有访问者都可以直接浏览。' },
  { value: 'login_required', label: '登录即可', description: '访客登录后即可继续阅读。' },
  { value: 'subscription_required', label: '按订阅计划', description: '只允许命中所选创作者订阅计划的访问者阅读。' },
  { value: 'purchased', label: '单篇付费', description: '访客需要单篇购买后才能阅读。' },
  { value: 'tier_required', label: '按会员等级', description: '兼容旧内容：继续按 required_tier 等级放行。' },
  { value: 'hidden', label: '隐藏', description: '该内容当前不会对外展示。' },
];

const BILLING_CYCLE_LABELS: Record<VisitorPlan['billing_cycle'], string> = {
  free: '登录即可',
  monthly: '月费',
  quarterly: '季费',
  yearly: '年费',
  lifetime: '一次性付费',
};

function formatPlanPrice(plan: VisitorPlan) {
  if (plan.billing_cycle === 'free' || Number(plan.price) === 0) {
    return '登录即可';
  }
  return `${plan.currency || 'CNY'} ${plan.price} / ${BILLING_CYCLE_LABELS[plan.billing_cycle] || plan.billing_cycle}`;
}

export default function VisualEditorPanel({
  mode,
  contentId,
  content,
  markdown,
  coverImageUrl,
  visibility,
  onMarkdownChange,
  onVisibilityChange,
  onCoverImageChange,
  onContentRefresh,
  onFocusSurface,
  onLocateMarkdownBlock,
  visitorPlans,
  compact = false,
  focusMode = null,
}: Props) {
  const [workspaceProfile, setWorkspaceProfile] = useState<WorkspaceVisualEditorProfile | null>(null);
  const [contentProfile, setContentProfile] = useState<VisualEditorContentProfile | null>(null);
  const [loading, setLoading] = useState(true);
  const [savingKey, setSavingKey] = useState('');
  const [showTOC, setShowTOC] = useState(false);
  const [heroCoverImage, setHeroCoverImage] = useState('');
  const [heroImage, setHeroImage] = useState('');
  const [heroLayout, setHeroLayout] = useState('');
  const [gateVisibility, setGateVisibility] = useState('public');
  const [requiredTier, setRequiredTier] = useState('');
  const [planIDsText, setPlanIDsText] = useState('');
  const [blockDrafts, setBlockDrafts] = useState<Record<string, Record<string, string>>>({});
  const [editingPaidBlockIndex, setEditingPaidBlockIndex] = useState<number | null>(null);
  const [editingPaidBlockContent, setEditingPaidBlockContent] = useState('');
  const [draggingBlockID, setDraggingBlockID] = useState('');
  const [dropTargetBlockID, setDropTargetBlockID] = useState('');
  const [publishingRevision, setPublishingRevision] = useState(false);
  const [publishFeedback, setPublishFeedback] = useState('');
  const focusedOnly = compact && focusMode !== null;
  const focusedTitle =
    focusMode === 'hero'
      ? '封面与摘要'
      : focusMode === 'toc'
      ? '目录组件'
      : focusMode === 'gate'
      ? '访问权限'
      : '页面菜单';
  const focusedDescription =
    focusMode === 'hero'
      ? '这里只处理封面、摘要和 hero 相关字段。'
      : focusMode === 'toc'
      ? '这里只处理目录组件开关。'
      : focusMode === 'gate'
      ? '这里只处理内容访问权限与订阅计划。'
      : '';

  const metaJSON = useMemo(
    () => parseJSONString<Record<string, unknown>>(content?.meta_json, {}),
    [content?.meta_json]
  );
  const accessPolicy = useMemo(
    () => parseJSONString<Record<string, unknown>>(content?.access_policy, {}),
    [content?.access_policy]
  );
  const pricingRule = useMemo(
    () => parseJSONString<Record<string, unknown>>(content?.pricing_rule, {}),
    [content?.pricing_rule]
  );

  const loadProfiles = async () => {
    setLoading(true);
    try {
      const [workspaceRes, contentRes] = await Promise.all([
        mode === 'creator'
          ? (api.creatorGetWorkspaceVisualEditorProfile() as Promise<ApiResponse<WorkspaceVisualEditorProfile>>)
          : (api.adminGetWorkspaceVisualEditorProfile() as Promise<ApiResponse<WorkspaceVisualEditorProfile>>),
        mode === 'creator'
          ? (api.creatorGetContentVisualEditorProfile(contentId) as Promise<ApiResponse<VisualEditorContentProfile>>)
          : (api.adminGetContentVisualEditorProfile(contentId) as Promise<ApiResponse<VisualEditorContentProfile>>),
      ]);
      setWorkspaceProfile(workspaceRes.data);
      setContentProfile(contentRes.data);
      const tocComponent = contentRes.data.components.find((item) => item.id === 'toc');
      setShowTOC(Boolean(tocComponent?.enabled));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadProfiles().catch(() => setLoading(false));
  }, [contentId, mode]);

  useEffect(() => {
    setHeroCoverImage(coverImageUrl || '');
    setHeroImage(typeof metaJSON?.hero_image === 'string' ? metaJSON.hero_image : '');
    setHeroLayout(typeof metaJSON?.hero_layout === 'string' ? metaJSON.hero_layout : '');
    setGateVisibility(visibility || 'public');
    const tier = typeof accessPolicy?.required_tier === 'string' ? accessPolicy.required_tier : '';
    const planIDs = Array.isArray(pricingRule?.plan_ids)
      ? pricingRule.plan_ids.filter((v): v is string => typeof v === 'string')
      : [];
    setRequiredTier(tier);
    setPlanIDsText(planIDs.join(', '));
  }, [accessPolicy, coverImageUrl, metaJSON, pricingRule, visibility]);

  useEffect(() => {
    const nextDrafts: Record<string, Record<string, string>> = {};
    for (const block of contentProfile?.blocks || []) {
      const fields = editableFieldsForBlock(block);
      if (fields.length === 0) continue;
      const draft: Record<string, string> = {};
      for (const field of fields) {
        const value = block.metadata?.[field.key];
        draft[field.key] = typeof value === 'string' ? value : '';
      }
      nextDrafts[block.id] = draft;
    }
    setBlockDrafts(nextDrafts);
  }, [contentProfile?.blocks]);

  const patchComponent = async (component: string, fields: Record<string, unknown>, autoSave = false) => {
    setSavingKey(component);
    try {
      const res =
        mode === 'creator'
          ? ((await api.creatorPatchVisualEditorComponent(contentId, component, fields, autoSave)) as ApiResponse<VisualEditorContentProfile>)
          : ((await api.adminPatchVisualEditorComponent(contentId, component, fields, autoSave)) as ApiResponse<VisualEditorContentProfile>);
      setContentProfile(res.data);
      const tocComponent = res.data.components.find((item) => item.id === 'toc');
      setShowTOC(Boolean(tocComponent?.enabled));
      await onContentRefresh?.();
    } finally {
      setSavingKey('');
    }
  };

  const handleSaveAccessGate = async () => {
    const planIDs = planIDsText
      .split(',')
      .map((item) => item.trim())
      .filter(Boolean);
    const nextAccessPolicy =
      gateVisibility === 'tier_required' && requiredTier ? { required_tier: requiredTier } : null;
    const nextPricingRule =
      gateVisibility === 'subscription_required'
        ? planIDs.length > 0
          ? { plan_ids: planIDs }
          : null
        : null;
    await patchComponent('access_gate', {
      visibility: gateVisibility,
      access_policy: nextAccessPolicy,
      pricing_rule: nextPricingRule,
    });
    onVisibilityChange?.(gateVisibility);
  };

  const handlePublishWorkspaceRevision = async () => {
    const revisionID = workspaceProfile?.workspace_revision_id;
    if (!revisionID || publishingRevision) return;
    setPublishingRevision(true);
    setPublishFeedback('');
    try {
      const res =
        mode === 'creator'
          ? ((await api.creatorPublishWorkspaceRevision(revisionID)) as ApiResponse<{ workspace_revision_id: number; tenant_id: number; build_job_id?: number }>)
          : ((await api.adminPublishWorkspaceRevision(revisionID)) as ApiResponse<{ workspace_revision_id: number; tenant_id: number; build_job_id?: number }>);
      const buildJobID = res.data?.build_job_id;
      setPublishFeedback(buildJobID ? `已开始发布，构建任务 #${buildJobID} 正在处理。` : '当前工作区版本已发布。');
      await loadProfiles();
      await onContentRefresh?.();
    } catch (err) {
      const message = err instanceof Error ? err.message : '发布失败';
      setPublishFeedback(message || '发布失败');
    } finally {
      setPublishingRevision(false);
    }
  };

  const paidBlocks = useMemo(() => {
    const paidStart = markdown.match(/<!--\s*paid(?:_once)?(?:\s+\w+=\S+)*\s*-->|<cms-paid-start\b[^>]*>\s*<\/cms-paid-start>/gi);
    return paidStart?.length ?? contentProfile?.components.find((item) => item.id === 'article_blocks')?.paid_block_count ?? 0;
  }, [contentProfile?.components, markdown]);

  const paidBlockSummaries = useMemo<PaidBlockSummary[]>(() => {
    const summaries: PaidBlockSummary[] = [];
    const markerRE = /<!--\s*(paid(?:_once)?)(?:\s+([^>]*?))?\s*-->|<cms-paid-start\b([^>]*)>\s*<\/cms-paid-start>/gi;
    let match: RegExpExecArray | null;
    let idx = 0;
    while ((match = markerRE.exec(markdown)) !== null) {
      idx += 1;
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
          ? `区块 ${idx}: 单篇付费`
          : tier
          ? `区块 ${idx}: ${tier} 可见`
          : `区块 ${idx}: 会员可见`;
      summaries.push({ id: `paid-block-${idx}`, index: idx, mode, tier, marker: raw, label });
    }
    return summaries;
  }, [markdown]);

  useEffect(() => {
    if (editingPaidBlockIndex == null) return;
    const block = paidBlockSummaries.find((item) => item.index === editingPaidBlockIndex);
    if (!block) {
      setEditingPaidBlockIndex(null);
      setEditingPaidBlockContent('');
      return;
    }
    setEditingPaidBlockContent(extractPaidBlockInner(markdown, block));
  }, [editingPaidBlockIndex, markdown, paidBlockSummaries]);

  const visualBlocks = useMemo(
    () => [...(contentProfile?.blocks || [])].sort((a, b) => a.order - b.order),
    [contentProfile?.blocks]
  );

  const activeVisitorPlans = useMemo(
    () => (visitorPlans || []).filter((plan) => plan.status === 'active'),
    [visitorPlans]
  );

  const updateBlockDraft = (blockID: string, key: string, value: string) => {
    setBlockDrafts((current) => ({
      ...current,
      [blockID]: {
        ...(current[blockID] || {}),
        [key]: value,
      },
    }));
  };

  const handleSaveBlockFields = async (block: VisualEditorBlock) => {
    const fields = blockDrafts[block.id] || {};
    await patchComponent(
      'article_blocks',
      {
        block_operation: { action: 'update', block_id: block.id, fields },
      },
      false
    );
    onFocusSurface?.('markdown');
    if (block.marker) onLocateMarkdownBlock?.(block.marker);
  };

  const moveBlock = async (blockID: string, direction: 'up' | 'down') => {
    await patchComponent(
      'article_blocks',
      {
        block_operation: { action: 'move', block_id: blockID, direction },
      },
      false
    );
  };

  const moveBlockToTarget = async (sourceBlockID: string, targetBlockID: string) => {
    if (!sourceBlockID || !targetBlockID || sourceBlockID === targetBlockID) return;
    const movableBlocks = visualBlocks.filter((block) => movableVisualBlockKinds.has(block.kind));
    const fromIndex = movableBlocks.findIndex((block) => block.id === sourceBlockID);
    const toIndex = movableBlocks.findIndex((block) => block.id === targetBlockID);
    if (fromIndex < 0 || toIndex < 0 || fromIndex === toIndex) return;
    const direction: 'up' | 'down' = fromIndex < toIndex ? 'down' : 'up';
    const steps = Math.abs(toIndex - fromIndex);
    for (let i = 0; i < steps; i += 1) {
      await moveBlock(sourceBlockID, direction);
    }
  };

  const selectedPlanIDs = useMemo(
    () =>
      planIDsText
        .split(',')
        .map((item) => item.trim())
        .filter(Boolean),
    [planIDsText]
  );

  const selectedVisitorPlans = useMemo(
    () => activeVisitorPlans.filter((plan) => selectedPlanIDs.includes(plan.slug)),
    [activeVisitorPlans, selectedPlanIDs]
  );

  const gateModeCopy = useMemo(
    () => GATE_VISIBILITY_OPTIONS.find((option) => option.value === gateVisibility) || GATE_VISIBILITY_OPTIONS[0],
    [gateVisibility]
  );

  const togglePlanID = (planID: string) => {
    const next = selectedPlanIDs.includes(planID)
      ? selectedPlanIDs.filter((item) => item !== planID)
      : [...selectedPlanIDs, planID];
    setPlanIDsText(next.join(', '));
  };

  const clearGatePlans = () => setPlanIDsText('');

  const insertMarkdownSnippet = (snippet: string) => {
    const normalized = markdown.trimEnd();
    const next = normalized ? `${normalized}\n\n${snippet}\n` : `${snippet}\n`;
    onMarkdownChange?.(next);
  };

  const handleRewritePaidBlock = async (
    block: PaidBlockSummary,
    nextMode: 'paid' | 'paid_once' | 'remove',
    tier?: string
  ) => {
    onFocusSurface?.('markdown');
    if (nextMode === 'remove') {
      await patchComponent(
        'article_blocks',
        { block_operation: { action: 'remove', block_id: block.id } },
        false
      );
      return;
    }
    await patchComponent(
      'article_blocks',
      { block_operation: { action: 'update', block_id: block.id, fields: { mode: nextMode, tier } } },
      false
    );
    onLocateMarkdownBlock?.(block.marker);
  };

  const handleSavePaidBlockInner = async (block: PaidBlockSummary) => {
    onFocusSurface?.('markdown');
    onLocateMarkdownBlock?.(block.marker);
    setEditingPaidBlockIndex(null);
    setEditingPaidBlockContent('');
    await patchComponent(
      'article_blocks',
      { block_operation: { action: 'update', block_id: block.id, fields: { inner: editingPaidBlockContent } } },
      false
    );
  };

  return (
    <div className={`bg-white rounded-xl border border-border ${compact ? 'space-y-2 p-3' : 'mt-4 space-y-4 p-4'}`}>
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="text-sm font-semibold text-text">
            {focusedOnly ? focusedTitle : compact ? '结构与发布' : '结构编辑层'}
          </h2>
          <p className="mt-1 truncate text-xs text-text-muted">
            {focusedOnly ? focusedDescription : compact ? contentProfile?.route_path || '/' : '在当前草稿版本上直接编辑页面结构、组件和访问规则。'}
          </p>
        </div>
        {!focusedOnly && (
        <div className="flex w-full flex-col items-stretch gap-2 sm:w-auto sm:flex-row sm:items-center">
          {workspaceProfile?.workspace_revision_id && (
            <button
              type="button"
              onClick={handlePublishWorkspaceRevision}
              disabled={publishingRevision}
              className="inline-flex justify-center whitespace-nowrap rounded-lg border border-primary/30 bg-primary/5 px-3 py-1.5 text-xs font-medium text-primary transition-colors hover:bg-primary/10 disabled:cursor-not-allowed disabled:opacity-60"
            >
              {publishingRevision ? '发布中...' : compact ? `发布 #${workspaceProfile.workspace_revision_id}` : `发布当前草稿（#${workspaceProfile.workspace_revision_id}）`}
            </button>
          )}
          {workspaceProfile?.preview_url && (
            <a
              href={workspaceProfile.preview_url}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex justify-center whitespace-nowrap rounded-lg border border-border px-3 py-1.5 text-xs font-medium text-text hover:bg-bg-secondary"
            >
              {compact ? '预览' : '预览当前草稿'}
            </a>
          )}
        </div>
        )}
      </div>

      {loading ? (
        <p className="text-xs text-text-muted">加载中...</p>
      ) : (
        <>
          {publishFeedback && (
            <div className="rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-2 text-xs text-emerald-800">
              {publishFeedback}
            </div>
          )}
          {!compact && !focusedOnly && (
            <>
              <div className="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-800">
                这里主要改页面结构和组件。文章标题仍然在上方标题栏里修改；正文里的小标题目前支持
                <code className="rounded bg-white px-1 py-0.5 ml-1">H2~H6</code>
                。更细的排版和特殊语法，继续在 Markdown 里编辑。
              </div>
              <div className="grid grid-cols-2 gap-2 text-xs">
                <div className="rounded-lg bg-bg-secondary px-3 py-2">
                  <div className="text-text-muted">编辑模式</div>
                  <div className="font-medium text-text mt-1">{workspaceProfile?.capability_tier || 'unknown'}</div>
                </div>
                <div className="rounded-lg bg-bg-secondary px-3 py-2">
                  <div className="text-text-muted">内容路径</div>
                  <div className="font-medium text-text mt-1 break-all">{contentProfile?.route_path || '/'}</div>
                </div>
              </div>
            </>
          )}

          {!focusedOnly && visualBlocks.length > 0 && (
            <div className="rounded-lg border border-border p-3 space-y-2">
              <div>
                <div className="text-sm font-medium text-text">{compact ? '页面结构' : '结构导航'}</div>
                {!compact && (
                  <div className="text-xs text-text-muted">
                    基于内容 profile blocks AST 的结构导航，支持拖拽排序与块级字段编辑
                  </div>
                )}
              </div>
              <div className="space-y-1">
                {visualBlocks.map((block) => (
                  <div
                    key={block.id}
                    draggable={movableVisualBlockKinds.has(block.kind)}
                    onDragStart={() => {
                      if (!movableVisualBlockKinds.has(block.kind) || savingKey === 'article_blocks') return;
                      setDraggingBlockID(block.id);
                      setDropTargetBlockID('');
                    }}
                    onDragEnd={() => {
                      setDraggingBlockID('');
                      setDropTargetBlockID('');
                    }}
                    onDragOver={(e) => {
                      if (!draggingBlockID || !movableVisualBlockKinds.has(block.kind)) return;
                      e.preventDefault();
                      if (dropTargetBlockID !== block.id) setDropTargetBlockID(block.id);
                    }}
                    onDragLeave={() => {
                      if (dropTargetBlockID === block.id) setDropTargetBlockID('');
                    }}
                    onDrop={async (e) => {
                      e.preventDefault();
                      const sourceID = draggingBlockID;
                      setDraggingBlockID('');
                      setDropTargetBlockID('');
                      if (!sourceID || sourceID === block.id || savingKey === 'article_blocks') return;
                      await moveBlockToTarget(sourceID, block.id);
                    }}
                    className={`rounded-lg border px-2.5 py-2 text-xs transition ${
                      dropTargetBlockID === block.id
                        ? 'border-primary bg-primary/5 ring-1 ring-primary/20'
                        : draggingBlockID === block.id
                        ? 'border-primary/30 bg-primary/5 opacity-80'
                        : 'border-border-light bg-bg-secondary/60'
                    }`}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <button
                        type="button"
                        onClick={() => {
                          if (block.kind === 'heading' || block.kind === 'paid_block') {
                            onFocusSurface?.('markdown');
                            if (block.marker) onLocateMarkdownBlock?.(block.marker);
                            return;
                          }
                          onFocusSurface?.('markdown');
                        }}
                        className="min-w-0 flex-1 text-left transition hover:text-primary"
                      >
                        <span className="font-medium text-text">{block.label}</span>
                      </button>
                      {!compact && (
                        <div className="flex items-center gap-2">
                          {movableVisualBlockKinds.has(block.kind) && (
                            <span className="cursor-grab select-none text-[11px] text-text-muted" title="拖拽排序">
                              ⋮⋮
                            </span>
                          )}
                          <span className="text-text-muted">{block.kind}</span>
                        </div>
                      )}
                    </div>
                    {!compact && movableVisualBlockKinds.has(block.kind) && (
                      <div className="mt-2 flex flex-wrap gap-1.5">
                        <button
                          type="button"
                          onClick={() => moveBlock(block.id, 'up')}
                          disabled={savingKey === 'article_blocks'}
                          className="rounded-full border border-border bg-white px-2 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary disabled:opacity-50"
                        >
                          上移
                        </button>
                        <button
                          type="button"
                          onClick={() => moveBlock(block.id, 'down')}
                          disabled={savingKey === 'article_blocks'}
                          className="rounded-full border border-border bg-white px-2 py-1 text-[11px] font-medium text-text-secondary transition hover:bg-bg-secondary disabled:opacity-50"
                        >
                          下移
                        </button>
                        <button
                          type="button"
                          onClick={() =>
                            patchComponent('article_blocks', {
                              block_operation: { action: 'remove', block_id: block.id },
                            }, false)
                          }
                          disabled={savingKey === 'article_blocks'}
                          className="rounded-full border border-rose-200 bg-white px-2 py-1 text-[11px] font-medium text-rose-700 transition hover:bg-rose-50 disabled:opacity-50"
                        >
                          删除
                        </button>
                      </div>
                    )}
                    {!compact && editableFieldsForBlock(block).length > 0 && (
                      <div className="mt-3 space-y-2 rounded-lg border border-border-light bg-white/80 p-2">
                        {editableFieldsForBlock(block).map((field) => (
                          <div key={`${block.id}-${field.key}`}>
                            <label className="mb-1 block text-[11px] text-text-muted">{field.label}</label>
                            {field.key === 'inner' ? (
                              <>
                                <textarea
                                  value={blockDrafts[block.id]?.[field.key] || ''}
                                  onChange={(e) => updateBlockDraft(block.id, field.key, e.target.value)}
                                  placeholder={field.placeholder}
                                  rows={4}
                                  className="w-full rounded-lg border border-border bg-white px-2.5 py-2 text-xs text-text focus:border-primary focus:outline-none"
                                />
                                <div className="mt-2 rounded-lg border border-border-light bg-bg-secondary/60 px-2.5 py-2">
                                  <div className="mb-1 text-[11px] text-text-muted">预览</div>
                                  <div className="prose prose-sm max-w-none text-xs">
                                    <ReactMarkdown>{blockDrafts[block.id]?.[field.key] || ''}</ReactMarkdown>
                                  </div>
                                </div>
                              </>
                            ) : field.key === 'level' ? (
                              <select
                                value={blockDrafts[block.id]?.[field.key] || String(block.metadata?.level || 2)}
                                onChange={(e) => updateBlockDraft(block.id, field.key, e.target.value)}
                                className="h-8 w-full rounded-lg border border-border bg-white px-2.5 text-xs text-text focus:border-primary focus:outline-none"
                              >
                                <option value="2">H2</option>
                                <option value="3">H3</option>
                                <option value="4">H4</option>
                                <option value="5">H5</option>
                                <option value="6">H6</option>
                              </select>
                            ) : (
                              <input
                                type="text"
                                value={blockDrafts[block.id]?.[field.key] || ''}
                                onChange={(e) => updateBlockDraft(block.id, field.key, e.target.value)}
                                placeholder={field.placeholder}
                                className="h-8 w-full rounded-lg border border-border bg-white px-2.5 text-xs text-text focus:border-primary focus:outline-none"
                              />
                            )}
                          </div>
                        ))}
                        <button
                          type="button"
                          onClick={() => handleSaveBlockFields(block)}
                          disabled={savingKey === 'article_blocks'}
                          className="rounded-full border border-primary/20 bg-primary px-2.5 py-1 text-[11px] font-medium text-white transition hover:opacity-90 disabled:opacity-50"
                        >
                          保存块字段
                        </button>
                      </div>
                    )}
                  </div>
                ))}
              </div>
            </div>
          )}

          {compact && !focusedOnly ? (
            <div className="rounded-lg border border-border p-3 space-y-2">
              <div className="text-sm font-medium text-text">结构入口</div>
              <div className="grid gap-2">
                <div className="flex items-center justify-between rounded-lg bg-bg-secondary px-3 py-2 text-xs">
                  <span className="text-text">封面与摘要</span>
                  <button
                    type="button"
                    onClick={() => onFocusSurface?.('hero')}
                    className="rounded-full border border-border bg-white px-2.5 py-1 font-medium text-text-secondary transition hover:bg-bg-secondary"
                  >
                    编辑
                  </button>
                </div>
                <div className="flex items-center justify-between rounded-lg bg-bg-secondary px-3 py-2 text-xs">
                  <span className="text-text">访问权限</span>
                  <button
                    type="button"
                    onClick={() => onFocusSurface?.('gate')}
                    className="rounded-full border border-border bg-white px-2.5 py-1 font-medium text-text-secondary transition hover:bg-bg-secondary"
                  >
                    编辑
                  </button>
                </div>
                <div className="flex items-center justify-between rounded-lg bg-bg-secondary px-3 py-2 text-xs">
                  <span className="text-text">目录组件</span>
                  <button
                    type="button"
                    onClick={() => patchComponent('toc', { show_toc: !showTOC })}
                    disabled={savingKey === 'toc'}
                    className="rounded-full border border-border bg-white px-2.5 py-1 font-medium text-text-secondary transition hover:bg-bg-secondary disabled:opacity-50"
                  >
                    {showTOC ? '关闭' : '开启'}
                  </button>
                </div>
                {markdown.includes('<!-- paid_once -->') && (
                  <div className="flex items-center justify-between rounded-lg bg-bg-secondary px-3 py-2 text-xs">
                    <span className="text-text">单篇定价</span>
                    <button
                      type="button"
                      onClick={() => onFocusSurface?.('pricing')}
                      className="rounded-full border border-border bg-white px-2.5 py-1 font-medium text-text-secondary transition hover:bg-bg-secondary"
                    >
                      编辑
                    </button>
                  </div>
                )}
              </div>
              <div className="rounded-lg border border-dashed border-slate-200 bg-slate-50/80 px-3 py-2 text-[11px] text-slate-600">
                常用插入统一走左侧工具栏、右键菜单和 <code className="rounded bg-white px-1 py-0.5">/</code> 命令，这里不再放第二套入口。
              </div>
            </div>
          ) : (
          <div className="space-y-3">
            {(focusMode === null || focusMode === 'toc') && (
            <div className="rounded-lg border border-border p-3 space-y-2">
              <div className="flex items-center justify-between gap-3">
                <div>
                  <div className="text-sm font-medium text-text">目录组件</div>
                  {!compact && <div className="text-xs text-text-muted">切换 show_toc front matter</div>}
                </div>
                <div className="flex items-center gap-2">
                  <button
                    onClick={() => onFocusSurface?.('toc')}
                    className="px-2.5 py-1.5 text-xs rounded-lg border border-border hover:bg-bg-secondary"
                  >
                    定位
                  </button>
                  <button
                    onClick={() => patchComponent('toc', { show_toc: !showTOC })}
                    disabled={savingKey === 'toc'}
                    className="px-2.5 py-1.5 text-xs rounded-lg border border-border hover:bg-bg-secondary disabled:opacity-50"
                  >
                    {savingKey === 'toc' ? '保存中...' : showTOC ? '关闭 TOC' : '开启 TOC'}
                  </button>
                </div>
              </div>
            </div>
            )}

            {(focusMode === null || focusMode === 'hero') && (
            <div className="rounded-lg border border-border p-3 space-y-2">
              <div className="flex items-center justify-between gap-3">
                <div>
                  <div className="text-sm font-medium text-text">Hero 组件</div>
                  {!compact && <div className="text-xs text-text-muted">编辑封面、hero 图与布局 front matter</div>}
                </div>
                <button
                  onClick={() => onFocusSurface?.('hero')}
                  className="px-2.5 py-1.5 text-xs rounded-lg border border-border hover:bg-bg-secondary"
                >
                  定位
                </button>
              </div>
              <div className="grid grid-cols-1 gap-2">
                <div>
                  <label className="block text-xs text-text-muted mb-1">cover_image_url</label>
                  <input
                    type="text"
                    value={heroCoverImage}
                    onChange={(e) => {
                      setHeroCoverImage(e.target.value);
                      onCoverImageChange?.(e.target.value);
                    }}
                    placeholder="https://..."
                    className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
                  />
                </div>
                <div className="grid grid-cols-2 gap-2">
                  <div>
                    <label className="block text-xs text-text-muted mb-1">hero_image</label>
                    <input
                      type="text"
                      value={heroImage}
                      onChange={(e) => setHeroImage(e.target.value)}
                      placeholder="/hero.png"
                      className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
                    />
                  </div>
                  <div>
                    <label className="block text-xs text-text-muted mb-1">hero_layout</label>
                    <input
                      type="text"
                      value={heroLayout}
                      onChange={(e) => setHeroLayout(e.target.value)}
                      placeholder="wide"
                      className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
                    />
                  </div>
                </div>
              </div>
              <button
                onClick={() =>
                  patchComponent('hero', {
                    cover_image_url: heroCoverImage,
                    hero_image: heroImage,
                    hero_layout: heroLayout,
                  })
                }
                disabled={savingKey === 'hero'}
                className="w-full py-2 text-xs font-medium rounded-lg border border-border hover:bg-bg-secondary disabled:opacity-50"
              >
                {savingKey === 'hero' ? '保存中...' : '保存 Hero'}
              </button>
            </div>
            )}

            {(focusMode === null || focusMode === 'gate') && (
              <div className="rounded-lg border border-border p-3 space-y-3">
                <div className="flex items-center justify-between gap-3">
                  <div>
                    <div className="text-sm font-medium text-text">访问权限</div>
                    {!compact && <div className="text-xs text-text-muted">把可见性和创作者订阅计划绑定到同一条访问规则里</div>}
                  </div>
                  <div className="flex items-center gap-2">
                    <button
                      onClick={() => onFocusSurface?.('gate')}
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-border hover:bg-bg-secondary"
                    >
                      定位
                    </button>
                    {gateVisibility === 'purchased' && (
                      <button
                        onClick={() => onFocusSurface?.('pricing')}
                        className="px-2.5 py-1.5 text-xs rounded-lg border border-amber-300 text-amber-700 hover:bg-amber-50"
                      >
                        去定价
                      </button>
                    )}
                  </div>
                </div>
              <div className="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-800">
                <div className="font-medium">{gateModeCopy.label}</div>
                <div className="mt-1">{gateModeCopy.description}</div>
              </div>
              <div className="grid grid-cols-2 gap-2">
                <div className="col-span-2">
                  <label className="block text-xs text-text-muted mb-1">访问模式</label>
                  <select
                    value={gateVisibility}
                    onChange={(e) => {
                      const next = e.target.value;
                      setGateVisibility(next);
                      if (next !== 'tier_required') {
                        setRequiredTier('');
                      }
                      if (next !== 'subscription_required') {
                        clearGatePlans();
                      }
                    }}
                    className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
                  >
                    {GATE_VISIBILITY_OPTIONS.map((option) => (
                      <option key={option.value} value={option.value}>
                        {option.label}
                      </option>
                    ))}
                  </select>
                </div>
                {gateVisibility === 'tier_required' && (
                  <div className="col-span-2">
                    <label className="block text-xs text-text-muted mb-1">会员等级 slug</label>
                    <input
                      type="text"
                      value={requiredTier}
                      onChange={(e) => setRequiredTier(e.target.value)}
                      placeholder="例如 pro"
                      className="w-full h-9 px-3 rounded-lg border border-border bg-white text-sm text-text focus:outline-none focus:border-primary"
                    />
                    <p className="mt-1 text-[11px] text-text-muted">
                      这是兼容旧内容的高级模式。常规订阅保护请直接选择创作者订阅计划。
                    </p>
                  </div>
                )}
              </div>
              {gateVisibility === 'subscription_required' && (
                <div className="space-y-2 rounded-lg border border-emerald-200 bg-emerald-50/60 p-3">
                  <div className="flex items-center justify-between gap-2">
                    <div>
                      <div className="text-sm font-medium text-emerald-900">允许访问的创作者订阅计划</div>
                      <div className="text-xs text-emerald-800/80">
                        支持登录即可、月费、季费、年费和一次性付费计划。
                      </div>
                    </div>
                    {selectedPlanIDs.length > 0 && (
                      <button
                        type="button"
                        onClick={clearGatePlans}
                        className="rounded-full border border-emerald-200 bg-white px-2.5 py-1 text-[11px] font-medium text-emerald-700 transition hover:bg-emerald-50"
                      >
                        清空选择
                      </button>
                    )}
                  </div>
                  {activeVisitorPlans.length === 0 ? (
                    <div className="rounded-lg border border-dashed border-emerald-200 bg-white px-3 py-3 text-xs text-text-muted">
                      还没有可用的创作者订阅计划。先去“订阅方案”里创建登录即可、月费或一次性付费计划，再回到这里绑定。
                    </div>
                  ) : (
                    <div className="grid gap-2">
                      {activeVisitorPlans.map((plan) => {
                        const active = selectedPlanIDs.includes(plan.slug);
                        return (
                          <button
                            key={plan.id}
                            type="button"
                            onClick={() => togglePlanID(plan.slug)}
                            className={`rounded-xl border p-3 text-left transition ${
                              active
                                ? 'border-primary bg-primary/5 ring-2 ring-primary/15'
                                : 'border-border bg-white hover:border-primary/30 hover:bg-bg-secondary/40'
                            }`}
                          >
                            <div className="flex items-start justify-between gap-3">
                              <div>
                                <div className="text-sm font-medium text-text">{plan.name}</div>
                                <div className="mt-1 text-[11px] text-text-muted">
                                  slug: <code className="rounded bg-bg-secondary px-1 py-0.5">{plan.slug}</code>
                                </div>
                              </div>
                              <div className="text-right">
                                <div className="text-xs font-medium text-primary">{formatPlanPrice(plan)}</div>
                                <div className="mt-1 text-[11px] text-text-muted">Tier Lv.{plan.tier_level}</div>
                              </div>
                            </div>
                            {plan.description && (
                              <div className="mt-2 text-xs text-text-secondary">{plan.description}</div>
                            )}
                            <div className="mt-2 flex flex-wrap gap-1.5">
                              <span className="rounded-full bg-bg-secondary px-2 py-0.5 text-[11px] text-text-secondary">
                                {BILLING_CYCLE_LABELS[plan.billing_cycle] || plan.billing_cycle}
                              </span>
                              {plan.highlight && (
                                <span className="rounded-full bg-amber-100 px-2 py-0.5 text-[11px] text-amber-700">
                                  推荐计划
                                </span>
                              )}
                            </div>
                          </button>
                        );
                      })}
                    </div>
                  )}
                  {selectedVisitorPlans.length > 0 && (
                    <div className="rounded-lg border border-border-light bg-white px-3 py-2 text-xs text-text-secondary">
                      已选择 {selectedVisitorPlans.length} 个计划：
                      <span className="ml-1 font-medium text-text">
                        {selectedVisitorPlans.map((plan) => plan.name).join('、')}
                      </span>
                    </div>
                  )}
                </div>
              )}
              {gateVisibility === 'purchased' && (
                <div className="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-800">
                  单篇付费由下方“价格 / 货币”面板控制；这里的访问权限面板只负责把模式切到“单篇购买后可见”。
                </div>
              )}
              {gateVisibility === 'login_required' && (
                <div className="rounded-lg border border-sky-200 bg-sky-50 px-3 py-2 text-xs text-sky-800">
                  这是最轻的保护模式：访客只要登录即可访问，不需要订阅计划，也不需要单篇购买。
                </div>
              )}
              <button
                onClick={handleSaveAccessGate}
                disabled={savingKey === 'access_gate'}
                className="w-full py-2 text-xs font-medium rounded-lg border border-border hover:bg-bg-secondary disabled:opacity-50"
              >
                {savingKey === 'access_gate' ? '保存中...' : '保存访问规则'}
              </button>
              </div>
            )}

            <div className="rounded-lg border border-border p-3 space-y-2">
              <div className="flex items-center justify-between gap-3">
                <div>
                  <div className="text-sm font-medium text-text">正文区块</div>
                  <div className="text-xs text-text-muted">当前识别到 {paidBlocks} 个收费/保护区块</div>
                </div>
                <button
                  onClick={() => onFocusSurface?.('markdown')}
                  className="px-2.5 py-1.5 text-xs rounded-lg border border-border hover:bg-bg-secondary"
                >
                  定位
                </button>
              </div>
              <div className="grid grid-cols-1 gap-2">
                {compact ? (
                  <div className="rounded-lg border border-dashed border-slate-200 bg-slate-50/80 px-3 py-2 text-xs text-slate-600">
                    常用插块已经统一回到编辑器工具条和预览画布中的
                    <span className="mx-1 rounded bg-white px-1.5 py-0.5 font-medium text-slate-800">+</span>
                    按钮。图片支持复制粘贴或拖放后即插入，不再在这里放第二套重复入口。
                  </div>
                ) : (
                  <div className="flex flex-wrap gap-2">
                    <button
                      onClick={() => insertMarkdownSnippet('<!-- paid -->\n会员可见内容\n<!-- /paid -->')}
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-border hover:bg-bg-secondary"
                    >
                      插入会员区块
                    </button>
                    <button
                      onClick={() => insertMarkdownSnippet('<!-- paid tier=pro -->\nPro 可见内容\n<!-- /paid -->')}
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-border hover:bg-bg-secondary"
                    >
                      插入 Tier 区块
                    </button>
                    <button
                      onClick={() => insertMarkdownSnippet('<!-- paid_once -->\n单篇购买后可见内容\n<!-- /paid_once -->')}
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-border hover:bg-bg-secondary"
                    >
                      插入单篇付费区块
                    </button>
                    <button
                      onClick={() => insertMarkdownSnippet('## 新章节\n在这里继续写这一节的内容。')}
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-indigo-200 text-indigo-700 hover:bg-indigo-50"
                    >
                      插入章节标题
                    </button>
                    <button
                      onClick={() => insertMarkdownSnippet('这里是一段新的正文内容，可以直接在结构导航和预览画布中继续编辑。')}
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-slate-200 text-slate-700 hover:bg-slate-50"
                    >
                      插入正文块
                    </button>
                    <button
                      onClick={() => insertMarkdownSnippet('{{< callout type="info" title="提示" >}}\n这里是提示内容。\n{{< /callout >}}')}
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-cyan-200 text-cyan-700 hover:bg-cyan-50"
                    >
                      插入提示块
                    </button>
                    <button
                      onClick={() => insertMarkdownSnippet('{{< embed url="https://example.com" title="嵌入内容" >}}')}
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-cyan-200 text-cyan-700 hover:bg-cyan-50"
                    >
                      插入嵌入块
                    </button>
                    <button
                      onClick={() =>
                        insertMarkdownSnippet(
                          '{{< figure src="/images/example.jpg" caption="图片说明" alt="图片替代文本" >}}'
                        )
                      }
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-cyan-200 text-cyan-700 hover:bg-cyan-50"
                    >
                      插入图片块
                    </button>
                    <button
                      onClick={() =>
                        insertMarkdownSnippet(
                          '{{< gallery columns="3" >}}\n![图 1](/images/gallery-1.jpg)\n![图 2](/images/gallery-2.jpg)\n{{< /gallery >}}'
                        )
                      }
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-cyan-200 text-cyan-700 hover:bg-cyan-50"
                    >
                      插入画廊块
                    </button>
                    <button
                      onClick={() =>
                        insertMarkdownSnippet(
                          '{{< codeblock lang="go" title="main.go" >}}\nfmt.Println("hello world")\n{{< /codeblock >}}'
                        )
                      }
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-cyan-200 text-cyan-700 hover:bg-cyan-50"
                    >
                      插入代码块
                    </button>
                    <button
                      onClick={() =>
                        insertMarkdownSnippet(
                          '{{< video src="https://example.com/video.mp4" title="演示视频" >}}'
                        )
                      }
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-cyan-200 text-cyan-700 hover:bg-cyan-50"
                    >
                      插入视频块
                    </button>
                    <button
                      onClick={() =>
                        insertMarkdownSnippet('{{< youtube id="dQw4w9WgXcQ" title="YouTube 视频" >}}')
                      }
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-cyan-200 text-cyan-700 hover:bg-cyan-50"
                    >
                      插入 YouTube 块
                    </button>
                    <button
                      onClick={() => insertMarkdownSnippet('{{< details summary="点击展开" >}}\n这里是折叠内容。\n{{< /details >}}')}
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-cyan-200 text-cyan-700 hover:bg-cyan-50"
                    >
                      插入折叠块
                    </button>
                    <button
                      onClick={() => insertMarkdownSnippet('{{< button url="/pricing" text="立即查看" style="primary" >}}')}
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-cyan-200 text-cyan-700 hover:bg-cyan-50"
                    >
                      插入按钮块
                    </button>
                    <button
                      onClick={() => insertMarkdownSnippet('{{< divider style="dashed" >}}')}
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-cyan-200 text-cyan-700 hover:bg-cyan-50"
                    >
                      插入分隔块
                    </button>
                    <button
                      onClick={() => insertMarkdownSnippet('| 列 1 | 列 2 |\n| --- | --- |\n| 值 A | 值 B |')}
                      className="px-2.5 py-1.5 text-xs rounded-lg border border-cyan-200 text-cyan-700 hover:bg-cyan-50"
                    >
                      插入表格块
                    </button>
                  </div>
                )}
                {paidBlockSummaries.length > 0 && (
                  <div className="rounded-lg bg-bg-secondary/70 border border-border p-2 space-y-1">
                    <div className="text-xs font-medium text-text">区块导航</div>
                    <div className="space-y-1">
                      {paidBlockSummaries.map((block) => (
                        <div
                          key={`${block.index}-${block.marker}`}
                          className="rounded-md bg-white px-2 py-2 border border-border-light space-y-2"
                        >
                          <div className="flex items-center justify-between gap-3 text-left text-xs">
                            <span className="text-text font-medium">{block.label}</span>
                            <button
                              onClick={() => {
                                onFocusSurface?.('markdown');
                                onLocateMarkdownBlock?.(block.marker);
                              }}
                              className="text-text-muted hover:text-text"
                            >
                              定位
                            </button>
                          </div>
                          <div className="flex flex-wrap gap-1.5">
                            <button
                              onClick={() => handleRewritePaidBlock(block, 'paid')}
                              className="px-2 py-1 text-[11px] rounded border border-border hover:bg-bg-secondary"
                            >
                              切会员
                            </button>
                            <button
                              onClick={() => handleRewritePaidBlock(block, 'paid_once')}
                              className="px-2 py-1 text-[11px] rounded border border-border hover:bg-bg-secondary"
                            >
                              切单篇
                            </button>
                            {activeVisitorPlans.map((plan) => (
                              <button
                                key={plan.id}
                                onClick={() => handleRewritePaidBlock(block, 'paid', plan.slug)}
                                className="px-2 py-1 text-[11px] rounded border border-border hover:bg-bg-secondary"
                              >
                                切 {plan.slug}
                              </button>
                            ))}
                            <button
                              onClick={() => handleRewritePaidBlock(block, 'remove')}
                              className="px-2 py-1 text-[11px] rounded border border-red-200 text-red-600 hover:bg-red-50"
                            >
                              移除保护
                            </button>
                            <button
                              onClick={() =>
                                setEditingPaidBlockIndex((current) => (current === block.index ? null : block.index))
                              }
                              className="px-2 py-1 text-[11px] rounded border border-indigo-200 text-indigo-700 hover:bg-indigo-50"
                            >
                              {editingPaidBlockIndex === block.index ? '收起正文编辑' : '编辑区块正文'}
                            </button>
                          </div>
                          {editingPaidBlockIndex === block.index && (
                            <div className="space-y-2 rounded-md border border-indigo-200 bg-indigo-50/60 p-2">
                              <label className="block text-[11px] text-indigo-800">区块正文</label>
                              <textarea
                                value={editingPaidBlockContent}
                                onChange={(e) => setEditingPaidBlockContent(e.target.value)}
                                rows={5}
                                className="w-full rounded-lg border border-indigo-200 bg-white px-2.5 py-2 text-xs text-text focus:border-indigo-400 focus:outline-none"
                                placeholder="这里输入收费区块正文"
                              />
                              <div className="rounded-lg border border-indigo-100 bg-white px-2.5 py-2">
                                <div className="mb-1 text-[11px] text-indigo-800">实时预览</div>
                                <div className="prose prose-sm max-w-none text-xs">
                                  <ReactMarkdown>{editingPaidBlockContent || '这里会显示收费区块正文预览。'}</ReactMarkdown>
                                </div>
                              </div>
                              <div className="flex items-center justify-end gap-2">
                                <button
                                  onClick={() => {
                                    setEditingPaidBlockIndex(null);
                                    setEditingPaidBlockContent('');
                                  }}
                                  className="px-2 py-1 text-[11px] rounded border border-border hover:bg-bg-secondary"
                                >
                                  取消
                                </button>
                                <button
                                  onClick={() => handleSavePaidBlockInner(block)}
                                  className="px-2 py-1 text-[11px] rounded bg-indigo-600 text-white hover:bg-indigo-700"
                                >
                                  保存正文
                                </button>
                              </div>
                            </div>
                          )}
                        </div>
                      ))}
                    </div>
                  </div>
                )}
                <button
                  onClick={() => patchComponent('article_blocks', { markdown }, false)}
                  disabled={savingKey === 'article_blocks'}
                  className="w-full py-2 text-xs font-medium rounded-lg border border-border hover:bg-bg-secondary disabled:opacity-50"
                >
                  {savingKey === 'article_blocks' ? '保存中...' : '同步正文区块'}
                </button>
              </div>
            </div>
          </div>
          )}
        </>
      )}
    </div>
  );
}
