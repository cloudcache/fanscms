'use client';

import { useRef, useCallback, useEffect, useState, useMemo, type ChangeEvent } from 'react';
import {
  Bold,
  Italic,
  Link as LinkIcon,
  Image,
  Code,
  Heading2,
  Heading3,
  Quote,
  Upload,
  Loader2,
  Plus,
  Video,
  MessageSquareWarning,
  MousePointerClick,
  GalleryHorizontalEnd,
  ChevronDown as ChevronDownIcon,
  Minus,
  Lock,
  FileCode2,
  ExternalLink,
  List,
  ListOrdered,
  Strikethrough,
  Sigma,
  X,
} from 'lucide-react';
import { api } from '@/lib/api';
import { filesFromClipboard, filesFromDrop, isImageFile, isVideoFile } from '@/lib/media-input';
import type { Media, VisitorPlan } from '@/types';

// describeUploadError turns a thrown upload error into a user-friendly message.
// The most common opaque failure is an HTTP 413 from a reverse proxy / WAF body
// limit in front of the API, so surface that explicitly instead of the raw HTML.
function describeUploadError(err: unknown): string {
  const code = (err as { code?: number } | null)?.code;
  if (code === 413) return '文件过大，超过服务器上传限制';
  if (err && typeof err === 'object' && 'message' in err) {
    return String((err as { message: unknown }).message) || '上传失败';
  }
  return '上传失败';
}

interface MarkdownEditorProps {
  value: string;
  onChange: (value: string) => void;
  onSave: () => void;
  contentId?: string;
  visitorPlans?: VisitorPlan[];
  locatePattern?: string;
  uploadImage?: (file: File) => Promise<{ url: string }>;
  uploadMedia?: (file: File) => Promise<Media>;
}

interface BlockInsertItem {
  icon: React.ComponentType<{ size?: number; className?: string }>;
  label: string;
  description: string;
  template: string;
  keywords?: string[];
}

type ToolbarMenuKey = 'format' | 'insert' | 'structure';

type MathMode = 'inline' | 'block';

interface MathTemplateItem {
  label: string;
  description: string;
  value: string;
  mode?: MathMode;
}

const MATH_TEMPLATE_ITEMS: MathTemplateItem[] = [
  { label: '分式', description: '最常见的数学分式', value: '\\frac{a}{b}' },
  { label: '平方根', description: '根号与 n 次根', value: '\\sqrt{x}' },
  { label: '上下标', description: '指数和下标', value: 'x_{i}^{2}' },
  { label: '求和', description: '求和符号', value: '\\sum_{i=1}^{n} x_i' },
  { label: '积分', description: '积分表达式', value: '\\int_{a}^{b} f(x)\\,dx' },
  { label: '极限', description: '极限形式', value: '\\lim_{x \\to 0} \\frac{\\sin x}{x}' },
  { label: '矩阵', description: '矩阵模板', value: '\\begin{bmatrix}\na & b \\\\\nc & d\n\\end{bmatrix}', mode: 'block' },
  { label: '分段函数', description: 'cases 模板', value: 'f(x)=\\begin{cases}\nx^2, & x \\ge 0 \\\\\n-x, & x < 0\n\\end{cases}', mode: 'block' },
  { label: '对齐推导', description: '多行推导公式', value: '\\begin{aligned}\na+b &= c \\\\\nd+e &= f\n\\end{aligned}', mode: 'block' },
];

const BLOCK_INSERT_ITEMS: BlockInsertItem[] = [
  {
    icon: Video,
    label: 'YouTube 视频',
    description: '嵌入 YouTube 视频',
    template: '{{< youtube id="VIDEO_ID" >}}\n',
    keywords: ['youtube', '视频', 'yt'],
  },
  {
    icon: Video,
    label: 'Bilibili 视频',
    description: '嵌入 B站视频',
    template: '{{< bilibili id="BV_ID" >}}\n',
    keywords: ['bilibili', 'b站', '视频'],
  },
  {
    icon: Video,
    label: '本地视频',
    description: '嵌入自托管视频文件',
    template: '{{< video src="/uploads/video.mp4" poster="/uploads/thumb.jpg" >}}\n',
    keywords: ['video', 'mp4', '视频'],
  },
  {
    icon: Image,
    label: '图片 (带标题)',
    description: '带标题和说明的图片',
    template: '{{< figure src="/path/to/image.jpg" caption="图片说明" alt="描述" >}}\n',
    keywords: ['image', '图片', 'figure'],
  },
  {
    icon: GalleryHorizontalEnd,
    label: '图集',
    description: '多图展示画廊',
    template: '{{< gallery columns="3" >}}\n![](image1.jpg)\n![](image2.jpg)\n![](image3.jpg)\n{{< /gallery >}}\n',
    keywords: ['gallery', '图集', '画廊'],
  },
  {
    icon: MessageSquareWarning,
    label: '提示框',
    description: '信息/警告/提示框',
    template: '{{< callout type="info" title="提示" >}}\n在这里输入提示内容\n{{< /callout >}}\n',
    keywords: ['callout', '提示', '警告'],
  },
  {
    icon: MousePointerClick,
    label: '按钮',
    description: '带样式的链接按钮',
    template: '{{< button url="/link" text="按钮文字" style="primary" >}}\n',
    keywords: ['button', '按钮', 'cta'],
  },
  {
    icon: ChevronDownIcon,
    label: '折叠面板',
    description: '点击展开的折叠内容',
    template: '{{< details summary="点击展开" >}}\n折叠的内容在这里\n{{< /details >}}\n',
    keywords: ['details', '折叠', '展开'],
  },
  {
    icon: Minus,
    label: '分割线',
    description: '装饰性分割线',
    template: '{{< divider >}}\n',
    keywords: ['divider', '分割线', 'hr'],
  },
  {
    icon: ExternalLink,
    label: '嵌入网页',
    description: '通过 iframe 嵌入外部页面',
    template: '{{< embed url="https://example.com" title="标题" height="400" >}}\n',
    keywords: ['embed', '网页', 'iframe'],
  },
  {
    icon: FileCode2,
    label: '代码块 (带标题)',
    description: '带文件名标题的代码块',
    template: '{{< codeblock lang="go" title="main.go" >}}\npackage main\n\nfunc main() {\n}\n{{< /codeblock >}}\n',
    keywords: ['code', '代码', '代码块'],
  },
  {
    icon: Lock,
    label: '付费内容',
    description: '仅订阅者可见的区域',
    template: '<!-- paid -->\n此处内容仅订阅者可见\n<!-- /paid -->\n',
    keywords: ['paid', '收费', '会员'],
  },
];

const COMMON_BLOCK_INSERT_ITEMS = BLOCK_INSERT_ITEMS.filter((item) =>
  ['图片 (带标题)', '图集', '提示框', '按钮', '折叠面板', '付费内容'].includes(item.label)
);

interface SlashCommandItem {
  icon: React.ComponentType<{ size?: number; className?: string }>;
  label: string;
  description: string;
  template: string;
  keywords: string[];
}

const SLASH_COMMAND_ITEMS: SlashCommandItem[] = [
  ...BLOCK_INSERT_ITEMS.map((item) => ({
    icon: item.icon,
    label: item.label,
    description: item.description,
    template: item.template,
    keywords: item.keywords || [],
  })),
  {
    icon: Heading2,
    label: '二级标题',
    description: '插入新的 H2 标题',
    template: '## 新章节\n',
    keywords: ['h2', '标题', '章节'],
  },
  {
    icon: Heading3,
    label: '三级标题',
    description: '插入新的 H3 标题',
    template: '### 小节标题\n',
    keywords: ['h3', '标题', '小节'],
  },
  {
    icon: Quote,
    label: '引用块',
    description: '插入 Markdown 引用',
    template: '> 这里是一段引用内容\n',
    keywords: ['quote', '引用'],
  },
  {
    icon: FileCode2,
    label: '表格',
    description: '插入一个可继续扩展的 Markdown 表格',
    template: '| 列 1 | 列 2 | 列 3 |\n| --- | --- | --- |\n| 内容 1-1 | 内容 1-2 | 内容 1-3 |\n| 内容 2-1 | 内容 2-2 | 内容 2-3 |\n\n',
    keywords: ['table', '表格'],
  },
  {
    icon: Sigma,
    label: '数学公式',
    description: '插入行内或独立数学公式',
    template: '$$\n\\frac{a}{b}\n$$\n\n',
    keywords: ['math', 'latex', '公式'],
  },
];

// Paid block context menu items
interface PaidMenuOption {
  label: string;
  tag: string;       // opening tag
  closeTag: string;   // closing tag
}

// System-level paid options (always available)
const SYSTEM_PAID_OPTIONS: PaidMenuOption[] = [
  { label: '订阅可见 (通用)', tag: '<!-- paid -->', closeTag: '<!-- /paid -->' },
  { label: '一次性付费可见', tag: '<!-- paid_once -->', closeTag: '<!-- /paid_once -->' },
];

// Build paid menu options from system defaults + creator's visitor plans
function buildPaidMenuOptions(plans?: VisitorPlan[]): PaidMenuOption[] {
  const options = [...SYSTEM_PAID_OPTIONS];
  if (plans && plans.length > 0) {
    const activePlans = plans
      .filter((p) => p.status === 'active')
      .sort((a, b) => (a.tier_level || 0) - (b.tier_level || 0));
    for (const plan of activePlans) {
      options.push({
        label: `${plan.name} 及以上可见`,
        tag: `<!-- paid tier=${plan.slug} -->`,
        closeTag: '<!-- /paid -->',
      });
    }
  }
  return options;
}

export default function MarkdownEditor({
  value,
  onChange,
  onSave,
  contentId,
  visitorPlans,
  locatePattern,
  uploadImage: uploadImageProp,
  uploadMedia,
}: MarkdownEditorProps) {
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const videoInputRef = useRef<HTMLInputElement>(null);
  const latestValueRef = useRef(value);
  useEffect(() => {
    latestValueRef.current = value;
  }, [value]);
  const dragOverRef = useRef(false);
  const [uploading, setUploading] = useState(false);
  const [uploadError, setUploadError] = useState<string | null>(null);
  const [toolbarMenu, setToolbarMenu] = useState<ToolbarMenuKey | null>(null);
  const toolbarMenuRef = useRef<HTMLDivElement>(null);
  const [toolbarTableSize, setToolbarTableSize] = useState<{ rows: number; cols: number } | null>(null);
  const [toolbarTableBounds, setToolbarTableBounds] = useState({ rows: 12, cols: 12 });
  const toolbarTableScrollRef = useRef<HTMLDivElement>(null);
  const [insertDetail, setInsertDetail] = useState<'table' | null>(null);
  const [mathEditorOpen, setMathEditorOpen] = useState(false);
  const [mathMode, setMathMode] = useState<MathMode>('block');
  const [mathValue, setMathValue] = useState('\\frac{a}{b}');
  const [mathRange, setMathRange] = useState<{ start: number; end: number } | null>(null);
  const [slashMenu, setSlashMenu] = useState<{ query: string; start: number; top: number } | null>(null);
  const [slashIndex, setSlashIndex] = useState(0);

  // Build paid menu options from visitor plans
  const paidMenuOptions = useMemo(() => buildPaidMenuOptions(visitorPlans), [visitorPlans]);

  // Right-click context menu state
  const [ctxMenu, setCtxMenu] = useState<{ x: number; y: number; start: number; end: number } | null>(null);
  const ctxMenuRef = useRef<HTMLDivElement>(null);
  const [ctxTableSize, setCtxTableSize] = useState<{ rows: number; cols: number } | null>(null);
  const [ctxTableBounds, setCtxTableBounds] = useState({ rows: 10, cols: 10 });

  const buildTableTemplate = useCallback((rows: number, cols: number) => {
    const safeRows = Math.max(1, rows);
    const safeCols = Math.max(1, cols);
    const header = `| ${Array.from({ length: safeCols }, (_, index) => `列 ${index + 1}`).join(' | ')} |`;
    const divider = `| ${Array.from({ length: safeCols }, () => '---').join(' | ')} |`;
    const body = Array.from({ length: safeRows }, (_, rowIndex) =>
      `| ${Array.from({ length: safeCols }, (_, colIndex) => `内容 ${rowIndex + 1}-${colIndex + 1}`).join(' | ')} |`
    );
    return `${header}\n${divider}\n${body.join('\n')}\n\n`;
  }, []);

  const insertBlock = useCallback(
    (template: string, overrideStart?: number, overrideEnd?: number) => {
      const textarea = textareaRef.current;
      if (!textarea) return;
      const start = overrideStart ?? textarea.selectionStart;
      const end = overrideEnd ?? textarea.selectionEnd;
      const before = value.substring(0, start);
      const after = value.substring(end);
      const needsNewline = before.length > 0 && before[before.length - 1] !== '\n';
      const prefix = needsNewline ? '\n' : '';
      const newValue = before + prefix + template + after;
      onChange(newValue);
      setToolbarMenu(null);
      setSlashMenu(null);
      requestAnimationFrame(() => {
        textarea.focus();
        const newPos = start + prefix.length + template.length;
        textarea.setSelectionRange(newPos, newPos);
      });
    },
    [value, onChange]
  );

  const resolveSlashMenuState = useCallback((nextValue: string, cursor: number) => {
    const textarea = textareaRef.current;
    if (!textarea) return null;
    const lineStart = nextValue.lastIndexOf('\n', Math.max(0, cursor - 1)) + 1;
    const linePrefix = nextValue.slice(lineStart, cursor);
    const match = linePrefix.match(/^(\s*)\/([^\s/]*)$/);
    if (!match) return null;
    const before = nextValue.slice(0, lineStart);
    const line = before.split('\n').length - 1;
    const top = Math.max(12, Math.min(textarea.clientHeight - 220, 20 + line * 24 - textarea.scrollTop));
    return {
      query: match[2] || '',
      start: lineStart + match[1].length,
      top,
    };
  }, []);

  const filteredSlashItems = useMemo(() => {
    if (!slashMenu) return [];
    const query = slashMenu.query.trim().toLowerCase();
    if (!query) return SLASH_COMMAND_ITEMS;
    return SLASH_COMMAND_ITEMS.filter((item) => {
      const haystack = [item.label, item.description, ...item.keywords].join(' ').toLowerCase();
      return haystack.includes(query);
    });
  }, [slashMenu]);

  useEffect(() => {
    if (!slashMenu) return;
    setSlashIndex((current) => {
      if (filteredSlashItems.length === 0) return 0;
      return Math.min(current, filteredSlashItems.length - 1);
    });
  }, [filteredSlashItems.length, slashMenu]);

  const applySlashCommand = useCallback((item: SlashCommandItem) => {
    const textarea = textareaRef.current;
    if (!textarea || !slashMenu) return;
    const cursor = textarea.selectionStart;
    const before = value.slice(0, slashMenu.start);
    const after = value.slice(cursor);
    const needsLeadingNL = before.length > 0 && before[before.length - 1] !== '\n';
    const insertion = `${needsLeadingNL ? '\n' : ''}${item.template}`;
    const nextValue = before + insertion + after.replace(/^\s*\n?/, '');
    onChange(nextValue);
    setSlashMenu(null);
    requestAnimationFrame(() => {
      textarea.focus();
      const nextPos = before.length + insertion.length;
      textarea.setSelectionRange(nextPos, nextPos);
    });
  }, [onChange, slashMenu, value]);

  const insertVisualTable = useCallback(
    (rows: number, cols: number, start?: number, end?: number) => {
      insertBlock(buildTableTemplate(rows, cols), start, end);
      setCtxMenu(null);
      setCtxTableSize(null);
      setToolbarTableSize(null);
    },
    [buildTableTemplate, insertBlock]
  );

  const openMathEditor = useCallback(
    (mode: MathMode = 'block', overrideStart?: number, overrideEnd?: number) => {
      const textarea = textareaRef.current;
      const start = overrideStart ?? textarea?.selectionStart ?? value.length;
      const end = overrideEnd ?? textarea?.selectionEnd ?? start;
      const selected = value.slice(start, end).trim();
      setMathMode(mode);
      setMathValue(selected || (mode === 'inline' ? 'E=mc^2' : '\\frac{a}{b}'));
      setMathRange({ start, end });
      setMathEditorOpen(true);
      setToolbarMenu(null);
      setCtxMenu(null);
      setSlashMenu(null);
    },
    [value]
  );

  const insertMathExpression = useCallback(() => {
    const textarea = textareaRef.current;
    if (!textarea || !mathRange) return;

    const start = mathRange.start;
    const end = mathRange.end;
    const before = value.substring(0, start);
    const after = value.substring(end);
    const trimmedValue = mathValue.trim() || '\\frac{a}{b}';

    const template = mathMode === 'inline'
      ? `$${trimmedValue}$`
      : `$$\n${trimmedValue}\n$$\n\n`;

    const needsLeadingNewline =
      mathMode === 'block' &&
      before.length > 0 &&
      before[before.length - 1] !== '\n';

    const nextValue = before + (needsLeadingNewline ? '\n' : '') + template + after;
    onChange(nextValue);
    setMathEditorOpen(false);
    setMathRange(null);

    requestAnimationFrame(() => {
      textarea.focus();
      const cursor = before.length + (needsLeadingNewline ? 1 : 0) + template.length;
      textarea.setSelectionRange(cursor, cursor);
    });
  }, [mathMode, mathRange, mathValue, onChange, value]);

  // Close toolbar menu on outside click
  useEffect(() => {
    function handleClickOutside(e: MouseEvent) {
      if (toolbarMenuRef.current && !toolbarMenuRef.current.contains(e.target as Node)) {
        setToolbarMenu(null);
      }
    }
    if (toolbarMenu) {
      document.addEventListener('mousedown', handleClickOutside);
      return () => document.removeEventListener('mousedown', handleClickOutside);
    }
  }, [toolbarMenu]);

  useEffect(() => {
    if (toolbarMenu !== 'insert') {
      setInsertDetail(null);
      setToolbarTableSize(null);
      setToolbarTableBounds({ rows: 12, cols: 12 });
    }
  }, [toolbarMenu]);

  useEffect(() => {
    if (!ctxMenu) {
      setCtxTableBounds({ rows: 10, cols: 10 });
      setCtxTableSize(null);
    }
  }, [ctxMenu]);

  const growToolbarTableBounds = useCallback((rows: number, cols: number) => {
    setToolbarTableBounds((current) => {
      const nextRows = rows >= current.rows - 1 ? current.rows + 6 : current.rows;
      const nextCols = cols >= current.cols - 1 ? current.cols + 6 : current.cols;
      if (nextRows === current.rows && nextCols === current.cols) return current;
      return { rows: nextRows, cols: nextCols };
    });

    requestAnimationFrame(() => {
      const container = toolbarTableScrollRef.current;
      if (!container) return;
      if (cols >= toolbarTableBounds.cols - 1) {
        container.scrollLeft = container.scrollWidth;
      }
      if (rows >= toolbarTableBounds.rows - 1) {
        container.scrollTop = container.scrollHeight;
      }
    });
  }, [toolbarTableBounds.cols, toolbarTableBounds.rows]);

  const growContextTableBounds = useCallback((rows: number, cols: number) => {
    setCtxTableBounds((current) => {
      const nextRows = rows >= current.rows - 1 ? current.rows + 4 : current.rows;
      const nextCols = cols >= current.cols - 1 ? current.cols + 4 : current.cols;
      if (nextRows === current.rows && nextCols === current.cols) return current;
      return { rows: nextRows, cols: nextCols };
    });
  }, []);

  // Close context menu on outside click / scroll
  useEffect(() => {
    if (!ctxMenu) return;
    function handleDismiss(e: MouseEvent | Event) {
      if (ctxMenuRef.current && !ctxMenuRef.current.contains(e.target as Node)) {
        setCtxMenu(null);
      }
    }
    document.addEventListener('mousedown', handleDismiss);
    document.addEventListener('scroll', handleDismiss, true);
    return () => {
      document.removeEventListener('mousedown', handleDismiss);
      document.removeEventListener('scroll', handleDismiss, true);
    };
  }, [ctxMenu]);

  // Wrap selected text with paid tags
  const wrapWithPaidTag = useCallback(
    (option: PaidMenuOption) => {
      if (!ctxMenu) return;
      const { start, end } = ctxMenu;
      const selected = value.substring(start, end);
      const before = value.substring(0, start);
      const after = value.substring(end);

      // Ensure tags start on their own lines
      const needsLeadingNL = before.length > 0 && before[before.length - 1] !== '\n';
      const needsTrailingNL = after.length > 0 && after[0] !== '\n';

      const wrapped =
        (needsLeadingNL ? '\n' : '') +
        option.tag + '\n' +
        selected + '\n' +
        option.closeTag +
        (needsTrailingNL ? '\n' : '');

      const newValue = before + wrapped + after;
      onChange(newValue);
      setCtxMenu(null);

      requestAnimationFrame(() => {
        const textarea = textareaRef.current;
        if (textarea) {
          textarea.focus();
          // Place cursor right after the closing tag
          const newPos = before.length + wrapped.length;
          textarea.setSelectionRange(newPos, newPos);
        }
      });
    },
    [ctxMenu, value, onChange]
  );

  // Remove paid tags around the current selection / cursor
  const removePaidTag = useCallback(() => {
    if (!ctxMenu) return;
    const { start } = ctxMenu;

    // Find the nearest paid opening tag before the cursor
    const beforeCursor = value.substring(0, start);
    const openRe = /<!-- (paid(?:_once)?(?:\s+\w+=\S+)*) -->/g;
    let lastOpen: { index: number; match: string; tagType: string } | null = null;
    let m;
    while ((m = openRe.exec(beforeCursor)) !== null) {
      const tagType = m[1].startsWith('paid_once') ? 'paid_once' : 'paid';
      lastOpen = { index: m.index, match: m[0], tagType };
    }
    if (!lastOpen) {
      setCtxMenu(null);
      return;
    }

    // Find the matching close tag after the open tag
    const closeRe = new RegExp(`<!-- /${lastOpen.tagType} -->`);
    const afterOpen = value.substring(lastOpen.index + lastOpen.match.length);
    const closeMatch = closeRe.exec(afterOpen);
    if (!closeMatch) {
      setCtxMenu(null);
      return;
    }

    const closeStart = lastOpen.index + lastOpen.match.length + closeMatch.index;
    const closeEnd = closeStart + closeMatch[0].length;

    // Extract the inner content (strip surrounding newlines from tags)
    let innerStart = lastOpen.index + lastOpen.match.length;
    let innerEnd = closeStart;
    if (value[innerStart] === '\n') innerStart++;
    if (value[innerEnd - 1] === '\n') innerEnd--;

    const inner = value.substring(innerStart, innerEnd);

    // Also trim the newline before the open tag and after the close tag
    let removeStart = lastOpen.index;
    let removeEnd = closeEnd;
    if (removeStart > 0 && value[removeStart - 1] === '\n') removeStart--;
    if (removeEnd < value.length && value[removeEnd] === '\n') removeEnd++;

    const newValue = value.substring(0, removeStart) +
      (removeStart > 0 ? '\n' : '') +
      inner +
      (removeEnd < value.length ? '\n' : '') +
      value.substring(removeEnd);

    onChange(newValue);
    setCtxMenu(null);
  }, [ctxMenu, value, onChange]);

  // Handle right-click on textarea
  const handleContextMenu = useCallback(
    (e: React.MouseEvent<HTMLTextAreaElement>) => {
      const textarea = textareaRef.current;
      if (!textarea) return;

      const start = textarea.selectionStart;
      const end = textarea.selectionEnd;
      const hasSelection = start !== end;

      // Check if cursor is inside an existing paid block
      const beforeCursor = value.substring(0, start);
      const openCount = (beforeCursor.match(/<!-- paid(?:_once)?(?:\s+\w+=\S+)* -->/g) || []).length;
      const closeCount = (beforeCursor.match(/<!-- \/paid(?:_once)? -->/g) || []).length;
      const insidePaidBlock = openCount > closeCount;

      e.preventDefault();

      // Calculate position relative to the editor container
      const rect = textarea.getBoundingClientRect();
      setCtxMenu({
        x: e.clientX - rect.left,
        y: e.clientY - rect.top,
        start,
        end,
      });
    },
    [value]
  );

  const insertAtCursor = useCallback(
    (template: string) => {
      const textarea = textareaRef.current;
      // Use the latest buffer, not the value captured when an async upload started;
      // otherwise typing during a slow upload would be overwritten on insert.
      const current = latestValueRef.current;
      const pos = textarea ? textarea.selectionStart : current.length;
      const newValue = current.substring(0, pos) + template + current.substring(pos);
      latestValueRef.current = newValue;
      onChange(newValue);
      requestAnimationFrame(() => {
        textarea?.focus();
        textarea?.setSelectionRange(pos + template.length, pos + template.length);
      });
    },
    [onChange]
  );

  const uploadVideo = useCallback(
    async (file: File) => {
      if (!uploadMedia) return;
      setUploading(true);
      setUploadError(null);
      try {
        const media = await uploadMedia(file);
        const src = media.public_url || `/api/v1/media/${media.id}/file`;
        const title = file.name.replace(/"/g, '\\"');
        insertAtCursor(`\n{{< video src="${src}" title="${title}" >}}\n`);
      } catch (err) {
        setUploadError(describeUploadError(err));
        console.error('视频上传失败', err);
      } finally {
        setUploading(false);
        if (videoInputRef.current) videoInputRef.current.value = '';
      }
    },
    [insertAtCursor, uploadMedia]
  );

  const uploadFilesAsMarkdown = useCallback(
    async (files: File[]) => {
      const mediaFiles = files.filter((file) => isImageFile(file) || isVideoFile(file));
      if (mediaFiles.length === 0) return;
      setUploading(true);
      setUploadError(null);
      try {
        const snippets: string[] = [];
        for (const originalFile of mediaFiles) {
          if (isImageFile(originalFile)) {
            const file = ensureReadableImageName(originalFile);
            const result = uploadImageProp
              ? await uploadImageProp(file)
              : contentId
                ? { url: (await api.adminUploadMarkdownImage(contentId, file)).data.url }
                : null;
            if (result?.url) snippets.push(`![${file.name}](${result.url})`);
            continue;
          }
          if (isVideoFile(originalFile) && uploadMedia) {
            const media = await uploadMedia(originalFile);
            const src = media.public_url || `/api/v1/media/${media.id}/file`;
            const title = originalFile.name.replace(/"/g, '\\"');
            snippets.push(`{{< video src="${src}" title="${title}" >}}`);
          }
        }
        if (snippets.length > 0) {
          insertAtCursor(`\n${snippets.join('\n\n')}\n`);
        }
      } catch (err) {
        setUploadError(describeUploadError(err));
        console.error('媒体上传失败', err);
      } finally {
        setUploading(false);
      }
    },
    [contentId, insertAtCursor, uploadImageProp, uploadMedia]
  );

  const insertSyntax = useCallback(
    (prefix: string, suffix: string, block?: boolean) => {
      const textarea = textareaRef.current;
      if (!textarea) return;

      const start = textarea.selectionStart;
      const end = textarea.selectionEnd;
      const selected = value.substring(start, end);
      const before = value.substring(0, start);
      const after = value.substring(end);

      let insertion: string;
      let cursorPos: number;

      if (block && !selected) {
        // For block elements, ensure we're at the start of a line
        const needsNewline = before.length > 0 && before[before.length - 1] !== '\n';
        const linePrefix = needsNewline ? '\n' : '';
        insertion = `${linePrefix}${prefix}${selected}${suffix}`;
        cursorPos = start + linePrefix.length + prefix.length;
      } else {
        const tableFormatted =
          selected &&
          ['**', '*', '~~'].includes(prefix) &&
          prefix === suffix
            ? formatMarkdownTableSelection(selected, (cell) => `${prefix}${cell}${suffix}`)
            : null;
        insertion = tableFormatted || `${prefix}${selected || '文本'}${suffix}`;
        cursorPos = selected
          ? start + insertion.length
          : start + prefix.length;
      }

      const newValue = before + insertion + after;
      onChange(newValue);

      // Restore cursor position after React re-render
      requestAnimationFrame(() => {
        textarea.focus();
        if (selected) {
          if (insertion.includes('|')) {
            textarea.setSelectionRange(start, start + insertion.length);
          } else {
            textarea.setSelectionRange(
              start + prefix.length,
              start + prefix.length + selected.length
            );
          }
        } else {
          textarea.setSelectionRange(cursorPos, cursorPos + (selected ? 0 : block ? 0 : 2));
        }
      });
    },
    [value, onChange]
  );

  const insertLinePrefix = useCallback(
    (prefix: string) => {
      const textarea = textareaRef.current;
      if (!textarea) return;
      const start = textarea.selectionStart;
      const end = textarea.selectionEnd;
      const lineStart = value.lastIndexOf('\n', Math.max(0, start - 1)) + 1;
      const lineEndCandidate = value.indexOf('\n', end);
      const lineEnd = lineEndCandidate === -1 ? value.length : lineEndCandidate;
      const block = value.slice(lineStart, lineEnd);
      const nextBlock = block
        .split('\n')
        .map((line) => `${prefix}${line}`)
        .join('\n');
      const nextValue = value.slice(0, lineStart) + nextBlock + value.slice(lineEnd);
      onChange(nextValue);
      requestAnimationFrame(() => {
        textarea.focus();
        textarea.setSelectionRange(lineStart, lineStart + nextBlock.length);
      });
    },
    [onChange, value]
  );

  const handleKeyDown = useCallback(
    (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
      const isCtrlOrCmd = e.ctrlKey || e.metaKey;
      const textarea = textareaRef.current;

      if (slashMenu) {
        if (e.key === 'ArrowDown') {
          e.preventDefault();
          setSlashIndex((current) => (filteredSlashItems.length === 0 ? 0 : (current + 1) % filteredSlashItems.length));
          return;
        }
        if (e.key === 'ArrowUp') {
          e.preventDefault();
          setSlashIndex((current) => (filteredSlashItems.length === 0 ? 0 : (current - 1 + filteredSlashItems.length) % filteredSlashItems.length));
          return;
        }
        if (e.key === 'Enter') {
          if (filteredSlashItems[slashIndex]) {
            e.preventDefault();
            applySlashCommand(filteredSlashItems[slashIndex]);
            return;
          }
        }
        if (e.key === 'Escape') {
          e.preventDefault();
          setSlashMenu(null);
          return;
        }
      }

      if (
        e.key === 'Enter' &&
        !e.shiftKey &&
        !e.altKey &&
        !isCtrlOrCmd &&
        textarea &&
        textarea.selectionStart === textarea.selectionEnd
      ) {
        const cursor = textarea.selectionStart;
        const lineStart = value.lastIndexOf('\n', Math.max(0, cursor - 1)) + 1;
        const lineEndCandidate = value.indexOf('\n', cursor);
        const lineEnd = lineEndCandidate === -1 ? value.length : lineEndCandidate;
        const currentLine = value.slice(lineStart, lineEnd);
        const trailing = value.slice(lineEnd);

        if (
          cursor === lineEnd &&
          isMarkdownTableLine(currentLine) &&
          /^\s*$/.test(trailing)
        ) {
          e.preventDefault();
          const nextValue = `${value.slice(0, lineEnd)}\n\n`;
          onChange(nextValue);
          requestAnimationFrame(() => {
            textarea.focus();
            textarea.setSelectionRange(nextValue.length, nextValue.length);
          });
          return;
        }
      }

      // Tab inserts 2 spaces
      if (e.key === 'Tab') {
        e.preventDefault();
        if (!textarea) return;
        const start = textarea.selectionStart;
        const end = textarea.selectionEnd;
        const newValue = value.substring(0, start) + '  ' + value.substring(end);
        onChange(newValue);
        requestAnimationFrame(() => {
          textarea.setSelectionRange(start + 2, start + 2);
        });
        return;
      }

      // Ctrl+B: Bold
      if (isCtrlOrCmd && e.key === 'b') {
        e.preventDefault();
        insertSyntax('**', '**');
        return;
      }

      // Ctrl+I: Italic
      if (isCtrlOrCmd && e.key === 'i') {
        e.preventDefault();
        insertSyntax('*', '*');
        return;
      }

      // Ctrl+S: Save
      if (isCtrlOrCmd && e.key === 's') {
        e.preventDefault();
        onSave();
        return;
      }
    },
    [value, onChange, onSave, insertSyntax, slashMenu, filteredSlashItems, slashIndex, applySlashCommand]
  );

  // Global keyboard shortcut for Ctrl+S
  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key === 's') {
        e.preventDefault();
        onSave();
      }
    };
    window.addEventListener('keydown', handler);
    return () => window.removeEventListener('keydown', handler);
  }, [onSave]);

  useEffect(() => {
    if (!locatePattern) return;
    const textarea = textareaRef.current;
    if (!textarea) return;
    const index = value.indexOf(locatePattern);
    if (index < 0) return;
    requestAnimationFrame(() => {
      textarea.focus();
      textarea.setSelectionRange(index, index + locatePattern.length);
      const before = value.slice(0, index);
      const line = before.split('\n').length;
      const lineHeight = 24;
      textarea.scrollTop = Math.max(0, (line - 3) * lineHeight);
    });
  }, [locatePattern, value]);

  const handlePaste = useCallback(
    (e: React.ClipboardEvent<HTMLTextAreaElement>) => {
      const files = filesFromClipboard(e);
      const mediaFiles = files.filter((file) => isImageFile(file) || isVideoFile(file));
      if (mediaFiles.length === 0) return;
      e.preventDefault();
      void uploadFilesAsMarkdown(mediaFiles);
    },
    [uploadFilesAsMarkdown]
  );

  const handleTextareaChange = useCallback(
    (e: ChangeEvent<HTMLTextAreaElement>) => {
      const nextValue = e.target.value;
      const cursor = e.target.selectionStart ?? nextValue.length;
      onChange(nextValue);
      const nextSlash = resolveSlashMenuState(nextValue, cursor);
      setSlashMenu(nextSlash);
      if (nextSlash) {
        setSlashIndex(0);
      }
    },
    [onChange, resolveSlashMenuState]
  );

  const handleDragOver = (e: React.DragEvent) => {
    e.preventDefault();
    dragOverRef.current = true;
  };

  const handleDragLeave = () => {
    dragOverRef.current = false;
  };

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault();
    dragOverRef.current = false;
    const files = filesFromDrop(e);
    if (files.length > 0) {
      void uploadFilesAsMarkdown(files);
    }
  };

  const handleVideoInputChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (file) uploadVideo(file);
  };

  const formatMenuItems = [
    { label: '粗体', description: '强调选中的文字', onSelect: () => insertSyntax('**', '**') },
    { label: '斜体', description: '轻量强调', onSelect: () => insertSyntax('*', '*') },
    { label: '删除线', description: '标记删除线', onSelect: () => insertSyntax('~~', '~~') },
    { label: '链接', description: '插入链接', onSelect: () => insertSyntax('[', '](url)') },
    { label: '引用', description: '插入引用段落', onSelect: () => insertSyntax('> ', '', true) },
    { label: '代码块', description: '插入 fenced code block', onSelect: () => insertSyntax('```\n', '\n```', true) },
  ];

  const structureMenuItems = [
    { label: '二级标题', description: '插入 H2 标题', onSelect: () => insertBlock('## 新章节\n') },
    { label: '三级标题', description: '插入 H3 标题', onSelect: () => insertBlock('### 小节标题\n') },
    { label: '无序列表', description: '插入项目符号', onSelect: () => insertLinePrefix('- ') },
    { label: '有序列表', description: '插入编号列表', onSelect: () => insertLinePrefix('1. ') },
    { label: '任务列表', description: '插入待办列表', onSelect: () => insertLinePrefix('- [ ] ') },
    { label: '折叠面板', description: '插入 details 块', onSelect: () => insertBlock('{{< details summary="点击展开" >}}\n折叠的内容在这里\n{{< /details >}}\n') },
    { label: '分割线', description: '插入分隔块', onSelect: () => insertBlock('{{< divider >}}\n') },
  ];

  const contextInsertItems = [
    { label: '插入正文', template: '这里是一段新的正文内容。\n' },
    { label: '插入 H2 标题', template: '## 新章节\n' },
    { label: '插入提示块', template: '{{< callout type="info" title="提示" >}}\n这里是提示内容\n{{< /callout >}}\n' },
    { label: '插入付费区块', template: '<!-- paid -->\n此处内容仅订阅者可见\n<!-- /paid -->\n' },
  ];

  const applyMathTemplate = useCallback((item: MathTemplateItem) => {
    setMathMode(item.mode || 'block');
    setMathValue(item.value);
  }, []);

  return (
    <div className="flex h-full min-w-0 flex-col overflow-visible bg-white">
      {/* Toolbar */}
      <div className="relative z-20 flex min-h-[56px] items-center gap-2 border-b border-border bg-white px-3 py-2" ref={toolbarMenuRef}>
        {[
          {
            key: 'format' as const,
            icon: Bold,
            label: '格式',
            items: formatMenuItems,
          },
          {
            key: 'insert' as const,
            icon: Plus,
            label: '插入',
            items: COMMON_BLOCK_INSERT_ITEMS.map((item) => ({
              label: item.label,
              description: item.description,
              onSelect: () => insertBlock(item.template),
            })),
          },
          {
            key: 'structure' as const,
            icon: Heading2,
            label: '结构',
            items: structureMenuItems,
          },
        ].map((group) => {
          const Icon = group.icon;
          const active = toolbarMenu === group.key;
          return (
            <div key={group.key} className="relative">
              <button
                type="button"
                onClick={() => setToolbarMenu((current) => (current === group.key ? null : group.key))}
                className={`inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium transition ${
                  active
                    ? 'border-primary/30 bg-primary/5 text-primary'
                    : 'border-border text-text-secondary hover:bg-bg-secondary'
                }`}
              >
                <Icon size={14} />
                {group.label}
                <ChevronDownIcon size={13} />
              </button>
              {active && (
                <div
                  className={`absolute left-0 top-full z-50 mt-2 overflow-visible rounded-xl border border-border bg-white p-2 shadow-2xl ${
                    group.key === 'insert' ? (insertDetail === 'table' ? 'w-[48rem]' : 'w-80') : 'w-72'
                  }`}
                >
                  {group.key === 'insert' ? (
                    <div className={`grid gap-3 ${insertDetail === 'table' ? 'grid-cols-[minmax(0,1fr)_26rem]' : 'grid-cols-1'}`}>
                      <div className="overflow-hidden rounded-lg border border-slate-200 bg-white">
                        <div className="border-b border-slate-200 px-3 py-2">
                          <div className="text-[11px] font-medium uppercase tracking-[0.14em] text-slate-500">常用区块</div>
                        </div>
                        <div className="space-y-1 p-2">
                          <button
                            type="button"
                            onMouseEnter={() => setInsertDetail('table')}
                            onFocus={() => setInsertDetail('table')}
                            className={`w-full rounded-lg px-3 py-2 text-left transition ${
                              insertDetail === 'table' ? 'bg-primary/5 ring-1 ring-primary/15' : 'hover:bg-bg-secondary'
                            }`}
                          >
                            <div className="text-sm font-medium text-text">表格</div>
                            <div className="text-xs text-text-muted">插入 Markdown 表格</div>
                          </button>
                          <button
                            type="button"
                            onMouseEnter={() => setInsertDetail(null)}
                            onFocus={() => setInsertDetail(null)}
                            onClick={() => openMathEditor('block')}
                            className="w-full rounded-lg px-3 py-2 text-left transition hover:bg-bg-secondary"
                          >
                            <div className="flex items-center gap-2 text-sm font-medium text-text">
                              <Sigma size={15} className="text-text-secondary" />
                              数学公式
                            </div>
                            <div className="text-xs text-text-muted">插入行内或独立公式，并套用常见模板</div>
                          </button>
                          {group.items.map((item) => (
                            <button
                              key={`${group.key}-${item.label}`}
                              type="button"
                              onMouseEnter={() => setInsertDetail(null)}
                              onFocus={() => setInsertDetail(null)}
                              onClick={() => {
                                item.onSelect();
                                setToolbarMenu(null);
                              }}
                              className="w-full rounded-lg px-3 py-2 text-left transition hover:bg-bg-secondary"
                            >
                              <div className="text-sm font-medium text-text">{item.label}</div>
                              <div className="text-xs text-text-muted">{item.description}</div>
                            </button>
                          ))}
                        </div>
                      </div>
                      {insertDetail === 'table' && (
                      <div className="overflow-hidden rounded-lg border border-slate-200 bg-white">
                        <div className="border-b border-slate-200 px-3 py-2">
                          <div className="text-[11px] font-medium uppercase tracking-[0.14em] text-slate-500">表格</div>
                        </div>
                        <div className="border-b border-slate-200 px-3 py-2">
                          <div className="text-lg font-semibold text-slate-900">
                            {toolbarTableSize ? `${toolbarTableSize.rows}×${toolbarTableSize.cols}` : '2×2'} 表格
                          </div>
                        </div>
                        <div className="bg-slate-50 px-3 py-3">
                          <div ref={toolbarTableScrollRef} className="max-h-[24rem] overflow-auto pb-1">
                            <div
                              className="grid w-max gap-1"
                              style={{ gridTemplateColumns: `repeat(${toolbarTableBounds.cols}, 2.25rem)` }}
                              onMouseLeave={() => setToolbarTableSize(null)}
                            >
                              {Array.from({ length: toolbarTableBounds.cols * toolbarTableBounds.rows }).map((_, index) => {
                                const row = Math.floor(index / toolbarTableBounds.cols) + 2;
                                const col = (index % toolbarTableBounds.cols) + 2;
                                const active =
                                  toolbarTableSize != null &&
                                  row <= toolbarTableSize.rows &&
                                  col <= toolbarTableSize.cols;
                                return (
                                  <button
                                  key={`table-pick-${row}-${col}`}
                                  type="button"
                                  onClick={() => insertVisualTable(row, col)}
                                  onMouseEnter={() => {
                                    setToolbarTableSize({ rows: row, cols: col });
                                    growToolbarTableBounds(row, col);
                                  }}
                                  className={`h-7 w-7 rounded-sm border transition ${
                                    active
                                      ? 'border-primary bg-primary/10'
                                        : 'border-slate-300 bg-white hover:border-slate-500 hover:bg-slate-100'
                                    }`}
                                    aria-label={`插入 ${row} 行 ${col} 列表格`}
                                    title={`${row} × ${col}`}
                                  />
                                );
                              })}
                            </div>
                          </div>
                        </div>
                        <div className="border-t border-slate-200 px-3 py-2">
                          <button
                            type="button"
                            onClick={() =>
                              insertVisualTable(
                                toolbarTableSize?.rows || 4,
                                toolbarTableSize?.cols || 4
                              )
                            }
                            className="w-full rounded-lg px-2 py-2 text-left text-sm font-medium text-slate-800 transition hover:bg-slate-50"
                          >
                            插入表格...
                          </button>
                        </div>
                      </div>
                      )}
                    </div>
                  ) : (
                    <div className="space-y-1">
                      {group.items.map((item) => (
                        <button
                          key={`${group.key}-${item.label}`}
                          type="button"
                          onClick={() => {
                            item.onSelect();
                            setToolbarMenu(null);
                          }}
                          className="w-full rounded-lg px-3 py-2 text-left transition hover:bg-bg-secondary"
                        >
                          <div className="text-sm font-medium text-text">{item.label}</div>
                          <div className="text-xs text-text-muted">{item.description}</div>
                        </button>
                      ))}
                    </div>
                  )}
                </div>
              )}
            </div>
          );
        })}

        <div className="ml-auto flex items-center gap-2 px-2 text-xs text-text-muted">
          {uploadMedia && (
            <>
              <input
                ref={videoInputRef}
                type="file"
                accept="video/mp4,video/webm,video/quicktime"
                className="hidden"
                onChange={handleVideoInputChange}
              />
              <button
                type="button"
                onClick={() => videoInputRef.current?.click()}
                disabled={uploading}
                className="inline-flex items-center gap-1 rounded-lg border border-border px-2 py-1 text-xs font-medium text-text-secondary transition hover:bg-bg-secondary disabled:opacity-50"
                title="上传视频"
              >
                <Video size={12} />
                视频
              </button>
            </>
          )}
          {uploading ? <Loader2 size={12} className="animate-spin" /> : <Upload size={12} />}
          {uploading ? '上传中...' : uploadError ? (
            <span className="max-w-[260px] truncate text-red-500" title={uploadError}>上传失败：{uploadError}</span>
          ) : uploadMedia ? '拖放/粘贴图片，或拖放视频上传' : '拖放或粘贴图片上传'}
        </div>
      </div>

      {/* Textarea wrapper (for positioning the context menu) */}
      <div className="relative flex flex-1 flex-col overflow-hidden">
        <textarea
          ref={textareaRef}
          value={value}
          onChange={handleTextareaChange}
          onKeyDown={handleKeyDown}
          onPaste={handlePaste}
          onDragOver={handleDragOver}
          onDragLeave={handleDragLeave}
          onDrop={handleDrop}
          onContextMenu={handleContextMenu}
          placeholder="开始编写 Markdown 内容..."
          spellCheck={false}
          className="flex-1 w-full p-4 font-mono text-sm leading-relaxed text-text placeholder:text-text-muted resize-none focus:outline-none bg-white"
          style={{ tabSize: 2 }}
        />

        {mathEditorOpen && (
          <>
            <button
              type="button"
              aria-label="关闭公式编辑器"
              onClick={() => {
                setMathEditorOpen(false);
                setMathRange(null);
              }}
              className="absolute inset-0 z-30 bg-slate-950/10"
            />
            <div className="absolute left-1/2 top-6 z-40 w-[min(92vw,36rem)] -translate-x-1/2 overflow-hidden rounded-2xl border border-border bg-white shadow-2xl">
              <div className="flex items-center justify-between border-b border-border px-4 py-3">
                <div>
                  <div className="text-sm font-semibold text-text">插入数学公式</div>
                  <div className="text-xs text-text-muted">支持行内公式和独立公式，默认输出标准 Markdown 数学语法。</div>
                </div>
                <button
                  type="button"
                  onClick={() => {
                    setMathEditorOpen(false);
                    setMathRange(null);
                  }}
                  className="rounded-lg p-1 text-text-secondary transition hover:bg-bg-secondary hover:text-text"
                >
                  <X size={16} />
                </button>
              </div>

              <div className="space-y-4 p-4">
                <div className="flex flex-wrap gap-2">
                  <button
                    type="button"
                    onClick={() => setMathMode('inline')}
                    className={`rounded-full border px-3 py-1.5 text-xs font-medium transition ${
                      mathMode === 'inline'
                        ? 'border-primary bg-primary text-white'
                        : 'border-border text-text-secondary hover:bg-bg-secondary'
                    }`}
                  >
                    行内公式
                  </button>
                  <button
                    type="button"
                    onClick={() => setMathMode('block')}
                    className={`rounded-full border px-3 py-1.5 text-xs font-medium transition ${
                      mathMode === 'block'
                        ? 'border-primary bg-primary text-white'
                        : 'border-border text-text-secondary hover:bg-bg-secondary'
                    }`}
                  >
                    独立公式
                  </button>
                </div>

                <div>
                  <div className="mb-2 text-xs font-medium text-text-secondary">常用模板</div>
                  <div className="grid gap-2 sm:grid-cols-2">
                    {MATH_TEMPLATE_ITEMS.map((item) => (
                      <button
                        key={item.label}
                        type="button"
                        onClick={() => applyMathTemplate(item)}
                        className="rounded-xl border border-border px-3 py-2 text-left transition hover:bg-bg-secondary"
                      >
                        <div className="text-sm font-medium text-text">{item.label}</div>
                        <div className="text-xs text-text-muted">{item.description}</div>
                      </button>
                    ))}
                  </div>
                </div>

                <div>
                  <label className="mb-2 block text-xs font-medium text-text-secondary">
                    公式内容
                  </label>
                  <textarea
                    value={mathValue}
                    onChange={(e) => setMathValue(e.target.value)}
                    rows={mathMode === 'block' ? 6 : 3}
                    spellCheck={false}
                    className="w-full rounded-xl border border-border bg-white px-3 py-2 font-mono text-sm text-text focus:border-primary focus:outline-none"
                    placeholder={mathMode === 'inline' ? '例如：E=mc^2' : '例如：\\frac{a}{b}'}
                  />
                </div>

                <div className="rounded-xl border border-dashed border-border bg-bg-secondary px-3 py-3">
                  <div className="mb-1 text-xs font-medium text-text-secondary">插入结果</div>
                  <pre className="overflow-x-auto whitespace-pre-wrap font-mono text-xs text-text">{mathMode === 'inline' ? `$${mathValue || 'E=mc^2'}$` : `$$\n${mathValue || '\\frac{a}{b}'}\n$$`}</pre>
                </div>
              </div>

              <div className="flex items-center justify-end gap-2 border-t border-border px-4 py-3">
                <button
                  type="button"
                  onClick={() => {
                    setMathEditorOpen(false);
                    setMathRange(null);
                  }}
                  className="rounded-lg border border-border px-3 py-2 text-sm font-medium text-text-secondary transition hover:bg-bg-secondary"
                >
                  取消
                </button>
                <button
                  type="button"
                  onClick={insertMathExpression}
                  className="rounded-lg bg-primary px-3 py-2 text-sm font-medium text-white transition hover:bg-primary-hover"
                >
                  插入公式
                </button>
              </div>
            </div>
          </>
        )}

        {slashMenu && filteredSlashItems.length > 0 && (
          <div
            className="absolute left-4 z-40 w-80 rounded-xl border border-border bg-white/95 p-2 shadow-2xl backdrop-blur"
            style={{ top: `${slashMenu.top}px` }}
          >
            <div className="mb-2 px-2 text-[11px] font-medium uppercase tracking-[0.18em] text-text-muted">
              / 命令
            </div>
            <div className="max-h-72 space-y-1 overflow-y-auto">
              {filteredSlashItems.map((item, index) => {
                const ItemIcon = item.icon;
                return (
                  <button
                    key={`${item.label}-${item.template}`}
                    type="button"
                    onMouseDown={(event) => event.preventDefault()}
                    onClick={() => applySlashCommand(item)}
                    className={`flex w-full items-start gap-2.5 rounded-lg px-2.5 py-2 text-left transition ${
                      slashIndex === index ? 'bg-primary/8 text-text ring-1 ring-primary/20' : 'hover:bg-bg-secondary'
                    }`}
                  >
                    <ItemIcon size={16} className="mt-0.5 shrink-0 text-text-muted" />
                    <div className="min-w-0">
                      <div className="text-sm font-medium text-text">{item.label}</div>
                      <div className="text-xs text-text-muted">{item.description}</div>
                    </div>
                  </button>
                );
              })}
            </div>
          </div>
        )}

        {/* Right-click context menu */}
        {ctxMenu && (
          <div
            ref={ctxMenuRef}
            className="absolute z-50 w-72 overflow-hidden rounded-xl border border-border bg-white py-1 shadow-2xl"
            style={{ left: ctxMenu.x, top: ctxMenu.y }}
          >
            <div className="border-b border-border px-3 py-2">
              <div className="text-[11px] font-medium uppercase tracking-[0.14em] text-text-muted">常用插入</div>
            </div>
            <div className="grid gap-1 px-2 py-2">
              <button
                type="button"
                onClick={() => openMathEditor('block', ctxMenu.start, ctxMenu.end)}
                className="rounded-lg px-3 py-2 text-left text-sm text-text transition hover:bg-bg-secondary"
              >
                插入公式
              </button>
              {contextInsertItems.map((item) => (
                <button
                  key={`ctx-${item.label}`}
                  type="button"
                  onClick={() => {
                    insertBlock(item.template, ctxMenu.start, ctxMenu.end);
                    setCtxMenu(null);
                  }}
                  className="rounded-lg px-3 py-2 text-left text-sm text-text transition hover:bg-bg-secondary"
                >
                  {item.label}
                </button>
              ))}
            </div>
            <div className="border-t border-border px-3 py-2">
              <div className="mb-2 text-base font-semibold text-text">
                {ctxTableSize ? `${ctxTableSize.rows}×${ctxTableSize.cols}` : '2×2'} 表格
              </div>
              <div className="max-h-72 overflow-auto pb-1">
                <div
                  className="grid w-max gap-1"
                  style={{ gridTemplateColumns: `repeat(${ctxTableBounds.cols}, 2rem)` }}
                  onMouseLeave={() => setCtxTableSize(null)}
                >
                  {Array.from({ length: ctxTableBounds.cols * ctxTableBounds.rows }).map((_, index) => {
                    const row = Math.floor(index / ctxTableBounds.cols) + 2;
                    const col = (index % ctxTableBounds.cols) + 2;
                    const active =
                      ctxTableSize != null &&
                      row <= ctxTableSize.rows &&
                      col <= ctxTableSize.cols;
                    return (
                      <button
                      key={`ctx-table-${row}-${col}`}
                      type="button"
                      onClick={() => insertVisualTable(row, col, ctxMenu.start, ctxMenu.end)}
                      onMouseEnter={() => {
                        setCtxTableSize({ rows: row, cols: col });
                        growContextTableBounds(row, col);
                      }}
                      className={`h-6 w-6 rounded-sm border transition ${
                        active
                          ? 'border-primary bg-primary/10'
                            : 'border-slate-300 bg-white hover:border-slate-500 hover:bg-slate-100'
                        }`}
                        aria-label={`插入 ${row} 行 ${col} 列表格`}
                        title={`${row} × ${col}`}
                      />
                    );
                  })}
                </div>
              </div>
              <button
                type="button"
                onClick={() =>
                  insertVisualTable(
                    ctxTableSize?.rows || 4,
                    ctxTableSize?.cols || 4,
                    ctxMenu.start,
                    ctxMenu.end
                  )
                }
                className="mt-2 w-full rounded-lg px-2 py-2 text-left text-sm font-medium text-text transition hover:bg-bg-secondary"
              >
                插入表格...
              </button>
            </div>
            {ctxMenu.start !== ctxMenu.end && (
              <>
                <div className="border-t border-border px-3 py-2 text-[11px] font-medium uppercase tracking-[0.14em] text-text-muted">
                  <Lock size={12} className="inline mr-1.5 -mt-0.5" />
                  设为付费内容
                </div>
                {paidMenuOptions.map((option) => (
                  <button
                    key={option.tag}
                    onClick={() => wrapWithPaidTag(option)}
                    className="w-full text-left px-3 py-1.5 text-sm text-text hover:bg-bg-secondary transition-colors"
                  >
                    {option.label}
                  </button>
                ))}
              </>
            )}
            {/* Show remove option when cursor is inside a paid block */}
            {(() => {
              const beforeCursor = value.substring(0, ctxMenu.start);
              const openCount = (beforeCursor.match(/<!-- paid(?:_once)?(?:\s+\w+=\S+)* -->/g) || []).length;
              const closeCount = (beforeCursor.match(/<!-- \/paid(?:_once)? -->/g) || []).length;
              const insidePaid = openCount > closeCount;
              if (!insidePaid) return null;
              return (
                <>
                  {ctxMenu.start !== ctxMenu.end && <div className="my-1 border-t border-border" />}
                  <button
                    onClick={removePaidTag}
                    className="w-full text-left px-3 py-1.5 text-sm text-red-600 hover:bg-red-50 transition-colors"
                  >
                    移除付费标记
                  </button>
                </>
              );
            })()}
          </div>
        )}
      </div>
    </div>
  );
}

function ensureReadableImageName(file: File): File {
  const lower = file.name.toLowerCase();
  if (lower !== 'image.png' && lower !== 'image.jpg' && lower !== 'image.jpeg' && lower !== 'image.gif' && lower !== 'image.webp' && lower !== 'blob') {
    return file;
  }

  const ext = mimeToExt(file.type) || (lower.includes('.') ? `.${lower.split('.').pop()}` : '.png');
  const name = `image-${new Date().toISOString().replace(/[:.]/g, '-')}${ext}`;
  return new File([file], name, { type: file.type, lastModified: file.lastModified });
}

function mimeToExt(mime: string): string {
  switch (mime) {
    case 'image/jpeg':
      return '.jpg';
    case 'image/png':
      return '.png';
    case 'image/gif':
      return '.gif';
    case 'image/webp':
      return '.webp';
    case 'image/svg+xml':
      return '.svg';
    default:
      return '';
  }
}

function isMarkdownTableLine(line: string): boolean {
  const trimmed = line.trim();
  return trimmed.startsWith('|') && trimmed.endsWith('|') && trimmed.split('|').length >= 3;
}

function isMarkdownTableDividerCell(cell: string): boolean {
  return /^:?-{3,}:?$/.test(cell.trim());
}

function formatMarkdownTableSelection(
  selection: string,
  formatter: (cell: string) => string
): string | null {
  const lines = selection.split('\n');
  if (!lines.some((line) => line.includes('|'))) return null;

  const nextLines = lines.map((line) => {
    if (!line.includes('|')) return line;
    const trimmed = line.trim();
    if (!trimmed.startsWith('|')) return line;

    const leadingPipe = trimmed.startsWith('|');
    const trailingPipe = trimmed.endsWith('|');
    const rawCells = trimmed.split('|');
    const cells = rawCells.slice(leadingPipe ? 1 : 0, trailingPipe ? -1 : undefined);

    if (cells.length === 0) return line;

    const nextCells = cells.map((cell) => {
      const inner = cell.trim();
      if (!inner || isMarkdownTableDividerCell(inner)) {
        return ` ${inner} `;
      }
      return ` ${formatter(inner)} `;
    });

    return `${leadingPipe ? '|' : ''}${nextCells.join('|')}${trailingPipe ? '|' : ''}`;
  });

  return nextLines.join('\n');
}
