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
} from 'lucide-react';
import { api } from '@/lib/api';
import type { VisitorPlan } from '@/types';

interface MarkdownEditorProps {
  value: string;
  onChange: (value: string) => void;
  onSave: () => void;
  contentId?: string;
  visitorPlans?: VisitorPlan[];
  locatePattern?: string;
}

interface ToolbarAction {
  icon: React.ComponentType<{ size?: number }>;
  label: string;
  prefix: string;
  suffix: string;
  block?: boolean;
}

const TOOLBAR_ACTIONS: ToolbarAction[] = [
  { icon: Bold, label: '粗体', prefix: '**', suffix: '**' },
  { icon: Italic, label: '斜体', prefix: '*', suffix: '*' },
  { icon: LinkIcon, label: '链接', prefix: '[', suffix: '](url)' },
  { icon: Image, label: '图片', prefix: '![alt](', suffix: ')' },
  { icon: Code, label: '代码块', prefix: '```\n', suffix: '\n```', block: true },
  { icon: Heading2, label: 'H2', prefix: '## ', suffix: '', block: true },
  { icon: Heading3, label: 'H3', prefix: '### ', suffix: '', block: true },
  { icon: Quote, label: '引用', prefix: '> ', suffix: '', block: true },
];

interface BlockInsertItem {
  icon: React.ComponentType<{ size?: number; className?: string }>;
  label: string;
  description: string;
  template: string;
  keywords?: string[];
}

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
    description: '插入基础 Markdown 表格',
    template: '| 列 1 | 列 2 |\n| --- | --- |\n| 内容 A | 内容 B |\n',
    keywords: ['table', '表格'],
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

export default function MarkdownEditor({ value, onChange, onSave, contentId, visitorPlans, locatePattern }: MarkdownEditorProps) {
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const dragOverRef = useRef(false);
  const [uploading, setUploading] = useState(false);
  const [blockMenuOpen, setBlockMenuOpen] = useState(false);
  const blockMenuRef = useRef<HTMLDivElement>(null);
  const [slashMenu, setSlashMenu] = useState<{ query: string; start: number; top: number } | null>(null);
  const [slashIndex, setSlashIndex] = useState(0);

  // Build paid menu options from visitor plans
  const paidMenuOptions = useMemo(() => buildPaidMenuOptions(visitorPlans), [visitorPlans]);

  // Right-click context menu state
  const [ctxMenu, setCtxMenu] = useState<{ x: number; y: number; start: number; end: number } | null>(null);
  const ctxMenuRef = useRef<HTMLDivElement>(null);

  const insertBlock = useCallback(
    (template: string) => {
      const textarea = textareaRef.current;
      if (!textarea) return;
      const pos = textarea.selectionStart;
      const before = value.substring(0, pos);
      const after = value.substring(pos);
      const needsNewline = before.length > 0 && before[before.length - 1] !== '\n';
      const prefix = needsNewline ? '\n' : '';
      const newValue = before + prefix + template + after;
      onChange(newValue);
      setBlockMenuOpen(false);
      setSlashMenu(null);
      requestAnimationFrame(() => {
        textarea.focus();
        const newPos = pos + prefix.length + template.length;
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

  // Close block menu on outside click
  useEffect(() => {
    function handleClickOutside(e: MouseEvent) {
      if (blockMenuRef.current && !blockMenuRef.current.contains(e.target as Node)) {
        setBlockMenuOpen(false);
      }
    }
    if (blockMenuOpen) {
      document.addEventListener('mousedown', handleClickOutside);
      return () => document.removeEventListener('mousedown', handleClickOutside);
    }
  }, [blockMenuOpen]);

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

      // Only show our menu if there's a selection or cursor is in a paid block
      if (!hasSelection && !insidePaidBlock) return;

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

  const uploadImage = useCallback(
    async (file: File) => {
      if (!contentId) return;
      setUploading(true);
      try {
        const res = await api.adminUploadMarkdownImage(contentId, file);
        const url = res.data.url;
        const textarea = textareaRef.current;
        const pos = textarea ? textarea.selectionStart : value.length;
        const imageMd = `\n![${file.name}](${url})\n`;
        const newValue = value.substring(0, pos) + imageMd + value.substring(pos);
        onChange(newValue);
      } catch (err) {
        console.error('图片上传失败', err);
      } finally {
        setUploading(false);
      }
    },
    [contentId, value, onChange]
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
        insertion = `${prefix}${selected || '文本'}${suffix}`;
        cursorPos = selected
          ? start + prefix.length + selected.length + suffix.length
          : start + prefix.length;
      }

      const newValue = before + insertion + after;
      onChange(newValue);

      // Restore cursor position after React re-render
      requestAnimationFrame(() => {
        textarea.focus();
        if (selected) {
          textarea.setSelectionRange(
            start + prefix.length,
            start + prefix.length + selected.length
          );
        } else {
          textarea.setSelectionRange(cursorPos, cursorPos + (selected ? 0 : block ? 0 : 2));
        }
      });
    },
    [value, onChange]
  );

  const handleKeyDown = useCallback(
    (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
      const isCtrlOrCmd = e.ctrlKey || e.metaKey;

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

      // Tab inserts 2 spaces
      if (e.key === 'Tab') {
        e.preventDefault();
        const textarea = textareaRef.current;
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
      const items = e.clipboardData?.items;
      if (!items) return;
      for (let i = 0; i < items.length; i++) {
        const item = items[i];
        if (item.type.startsWith('image/')) {
          e.preventDefault();
          const file = item.getAsFile();
          if (file) {
            uploadImage(ensureReadableImageName(file));
          }
          return;
        }
      }
      // If no image found, let the default paste behavior handle text.
    },
    [uploadImage]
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
    const files = e.dataTransfer.files;
    if (files.length > 0) {
      const file = files[0];
      if (file.type.startsWith('image/')) {
        uploadImage(file);
      }
    }
  };

  return (
    <div className="flex flex-col h-full border border-border rounded-lg overflow-hidden bg-white">
      {/* Toolbar */}
      <div className="flex items-center gap-0.5 px-2 py-1.5 border-b border-border bg-bg-secondary">
        {TOOLBAR_ACTIONS.map((action) => {
          const Icon = action.icon;
          return (
            <button
              key={action.label}
              onClick={() => insertSyntax(action.prefix, action.suffix, action.block)}
              title={action.label}
              className="p-1.5 rounded hover:bg-bg-tertiary text-text-secondary hover:text-text transition-colors"
            >
              <Icon size={16} />
            </button>
          );
        })}

        {/* Block insert dropdown */}
        <div className="relative" ref={blockMenuRef}>
          <button
            onClick={() => setBlockMenuOpen(!blockMenuOpen)}
            title="插入内容块"
            className="p-1.5 rounded hover:bg-bg-tertiary text-primary hover:text-primary transition-colors flex items-center gap-0.5 ml-1 border border-border-light"
          >
            <Plus size={14} />
            <span className="text-xs font-medium">内容块</span>
          </button>
          {blockMenuOpen && (
            <div className="absolute top-full left-0 mt-1 w-64 bg-white rounded-lg shadow-xl border border-border py-1 z-50 max-h-80 overflow-y-auto">
              {BLOCK_INSERT_ITEMS.map((item) => {
                const ItemIcon = item.icon;
                return (
                  <button
                    key={item.label}
                    onClick={() => insertBlock(item.template)}
                    className="w-full text-left px-3 py-2 hover:bg-bg-secondary transition-colors flex items-start gap-2.5"
                  >
                    <ItemIcon size={16} className="mt-0.5 text-text-muted shrink-0" />
                    <div className="min-w-0">
                      <div className="text-sm font-medium text-text">{item.label}</div>
                      <div className="text-xs text-text-muted">{item.description}</div>
                    </div>
                  </button>
                );
              })}
            </div>
          )}
        </div>

        <div className="ml-auto flex items-center gap-1 text-xs text-text-muted px-2">
          {uploading ? <Loader2 size={12} className="animate-spin" /> : <Upload size={12} />}
          {uploading ? '上传中...' : '拖放或粘贴图片上传'}
        </div>
      </div>

      {/* Textarea wrapper (for positioning the context menu) */}
      <div className="relative flex-1 flex flex-col">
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

        {/* Right-click context menu for paid blocks */}
        {ctxMenu && (
          <div
            ref={ctxMenuRef}
            className="absolute bg-white rounded-lg shadow-xl border border-border py-1 z-50 w-56"
            style={{ left: ctxMenu.x, top: ctxMenu.y }}
          >
            {ctxMenu.start !== ctxMenu.end && (
              <>
                <div className="px-3 py-1.5 text-xs font-medium text-text-muted border-b border-border">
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
                  {ctxMenu.start !== ctxMenu.end && <div className="border-t border-border my-1" />}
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
