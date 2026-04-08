'use client';

import { useRef, useCallback, useEffect, useState } from 'react';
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
} from 'lucide-react';
import { api } from '@/lib/api';

interface MarkdownEditorProps {
  value: string;
  onChange: (value: string) => void;
  onSave: () => void;
  contentId?: string;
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

export default function MarkdownEditor({ value, onChange, onSave, contentId }: MarkdownEditorProps) {
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const dragOverRef = useRef(false);
  const [uploading, setUploading] = useState(false);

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
    [value, onChange, onSave, insertSyntax]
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
        <div className="ml-auto flex items-center gap-1 text-xs text-text-muted px-2">
          {uploading ? <Loader2 size={12} className="animate-spin" /> : <Upload size={12} />}
          {uploading ? '上传中...' : '拖放或粘贴图片上传'}
        </div>
      </div>

      {/* Textarea */}
      <textarea
        ref={textareaRef}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={handleKeyDown}
        onPaste={handlePaste}
        onDragOver={handleDragOver}
        onDragLeave={handleDragLeave}
        onDrop={handleDrop}
        placeholder="开始编写 Markdown 内容..."
        spellCheck={false}
        className="flex-1 w-full p-4 font-mono text-sm leading-relaxed text-text placeholder:text-text-muted resize-none focus:outline-none bg-white"
        style={{ tabSize: 2 }}
      />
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
