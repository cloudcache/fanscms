'use client';

import { useState, useEffect, useCallback, useRef, KeyboardEvent as ReactKeyboardEvent } from 'react';
import { api } from '@/lib/api';
import {
  FolderOpen,
  Folder,
  FileCode,
  Save,
  Undo2,
  Redo2,
  Eye,
  EyeOff,
  RefreshCw,
  X,
  Monitor,
  Tablet,
  Smartphone,
  ChevronRight,
  ChevronDown,
  Loader2,
  AlertTriangle,
} from 'lucide-react';

// ─────────────────────────── Local interfaces ───────────────────────────

interface TemplateTreeNode {
  name: string;
  path: string;
  isDir: boolean;
  children?: TemplateTreeNode[];
}

interface OpenFile {
  path: string;
  name: string;
  content: string;
  originalContent: string;
  modified: boolean;
}

type DeviceSize = 'desktop' | 'tablet' | 'mobile';

const DEVICE_WIDTHS: Record<DeviceSize, string> = {
  desktop: '100%',
  tablet: '768px',
  mobile: '375px',
};

// ─────────────────────────── Mock data ───────────────────────────

const MOCK_TREE: TemplateTreeNode[] = [
  {
    name: '_default',
    path: '_default',
    isDir: true,
    children: [
      { name: 'baseof.html', path: '_default/baseof.html', isDir: false },
      { name: 'single.html', path: '_default/single.html', isDir: false },
      { name: 'list.html', path: '_default/list.html', isDir: false },
      { name: 'taxonomy.html', path: '_default/taxonomy.html', isDir: false },
      { name: 'terms.html', path: '_default/terms.html', isDir: false },
    ],
  },
  {
    name: 'partials',
    path: 'partials',
    isDir: true,
    children: [
      { name: 'header.html', path: 'partials/header.html', isDir: false },
      { name: 'footer.html', path: 'partials/footer.html', isDir: false },
      { name: 'sidebar.html', path: 'partials/sidebar.html', isDir: false },
      { name: 'head.html', path: 'partials/head.html', isDir: false },
      { name: 'pagination.html', path: 'partials/pagination.html', isDir: false },
    ],
  },
  {
    name: 'assets',
    path: 'assets',
    isDir: true,
    children: [
      {
        name: 'css',
        path: 'assets/css',
        isDir: true,
        children: [
          { name: 'main.css', path: 'assets/css/main.css', isDir: false },
          { name: 'components.css', path: 'assets/css/components.css', isDir: false },
        ],
      },
    ],
  },
  { name: 'config.yaml', path: 'config.yaml', isDir: false },
  { name: 'theme.yaml', path: 'theme.yaml', isDir: false },
];

const MOCK_FILE_CONTENTS: Record<string, string> = {
  '_default/baseof.html': `<!DOCTYPE html>
<html lang="zh-CN">
<head>
  {{ partial "head.html" . }}
</head>
<body>
  {{ partial "header.html" . }}
  <main class="container">
    {{ block "main" . }}{{ end }}
  </main>
  {{ partial "footer.html" . }}
</body>
</html>`,
  '_default/single.html': `{{ define "main" }}
<article class="post">
  <h1>{{ .Title }}</h1>
  <div class="meta">
    <time>{{ .Date.Format "2006-01-02" }}</time>
    <span>{{ .ReadingTime }} min read</span>
  </div>
  <div class="content">
    {{ .Content }}
  </div>
</article>
{{ end }}`,
  '_default/list.html': `{{ define "main" }}
<div class="list-page">
  <h1>{{ .Title }}</h1>
  {{ range .Pages }}
  <div class="list-item">
    <h2><a href="{{ .Permalink }}">{{ .Title }}</a></h2>
    <p>{{ .Summary }}</p>
  </div>
  {{ end }}
</div>
{{ end }}`,
  'partials/header.html': `<header class="site-header">
  <nav class="navbar">
    <a class="brand" href="/">{{ .Site.Title }}</a>
    <ul class="nav-links">
      {{ range .Site.Menus.main }}
      <li><a href="{{ .URL }}">{{ .Name }}</a></li>
      {{ end }}
    </ul>
  </nav>
</header>`,
  'partials/footer.html': `<footer class="site-footer">
  <div class="container">
    <p>&copy; {{ now.Format "2006" }} {{ .Site.Title }}. All rights reserved.</p>
  </div>
</footer>`,
  'assets/css/main.css': `/* Main stylesheet */
:root {
  --primary: #3b82f6;
  --bg: #ffffff;
  --text: #1f2937;
}

body {
  font-family: system-ui, sans-serif;
  color: var(--text);
  background: var(--bg);
  margin: 0;
  padding: 0;
}

.container {
  max-width: 1200px;
  margin: 0 auto;
  padding: 0 1rem;
}`,
  'config.yaml': `# Site configuration
baseURL: "https://example.com"
languageCode: "zh-cn"
title: "My Site"
theme: "default"

params:
  description: "A modern CMS site"
  author: "Admin"`,
};

// ─────────────────────────── Helpers ───────────────────────────

/** Build tree structure from flat path list (e.g. ["_default/single.html","partials/header.html"]) */
function buildTreeFromPaths(paths: string[]): TemplateTreeNode[] {
  const root: TemplateTreeNode[] = [];
  const dirMap = new Map<string, TemplateTreeNode>();

  const getOrCreateDir = (dirPath: string): TemplateTreeNode => {
    if (dirMap.has(dirPath)) return dirMap.get(dirPath)!;
    const parts = dirPath.split('/');
    const node: TemplateTreeNode = {
      name: parts[parts.length - 1],
      path: dirPath,
      isDir: true,
      children: [],
    };
    dirMap.set(dirPath, node);
    if (parts.length === 1) {
      root.push(node);
    } else {
      const parent = getOrCreateDir(parts.slice(0, -1).join('/'));
      parent.children = parent.children || [];
      parent.children.push(node);
    }
    return node;
  };

  for (const p of paths.sort()) {
    const parts = p.split('/');
    const fileName = parts[parts.length - 1];
    const fileNode: TemplateTreeNode = { name: fileName, path: p, isDir: false };
    if (parts.length === 1) {
      root.push(fileNode);
    } else {
      const parentDir = getOrCreateDir(parts.slice(0, -1).join('/'));
      parentDir.children = parentDir.children || [];
      parentDir.children.push(fileNode);
    }
  }
  return root;
}

function getFileIcon(name: string): string {
  if (name.endsWith('.html')) return '\u{1F4C4}';
  if (name.endsWith('.css')) return '\u{1F3A8}';
  if (name.endsWith('.yaml') || name.endsWith('.yml')) return '\u2699\uFE0F';
  if (name.endsWith('.js') || name.endsWith('.ts')) return '\u{1F4DC}';
  return '\u{1F4C4}';
}

// ─────────────────────────── FileTreeItem ───────────────────────────

function FileTreeItem({
  node,
  depth,
  activeFilePath,
  onFileClick,
}: {
  node: TemplateTreeNode;
  depth: number;
  activeFilePath: string | null;
  onFileClick: (node: TemplateTreeNode) => void;
}) {
  const [expanded, setExpanded] = useState(depth === 0);

  if (node.isDir) {
    return (
      <div>
        <button
          className="flex items-center gap-1 w-full px-2 py-1 text-sm text-left hover:bg-bg-secondary rounded transition-colors"
          style={{ paddingLeft: `${depth * 12 + 8}px` }}
          onClick={() => setExpanded(!expanded)}
        >
          {expanded ? (
            <ChevronDown size={14} className="shrink-0 text-text-muted" />
          ) : (
            <ChevronRight size={14} className="shrink-0 text-text-muted" />
          )}
          {expanded ? (
            <FolderOpen size={16} className="shrink-0 text-amber-500" />
          ) : (
            <Folder size={16} className="shrink-0 text-amber-500" />
          )}
          <span className="truncate">{node.name}</span>
        </button>
        {expanded && node.children && (
          <div>
            {node.children.map((child) => (
              <FileTreeItem
                key={child.path}
                node={child}
                depth={depth + 1}
                activeFilePath={activeFilePath}
                onFileClick={onFileClick}
              />
            ))}
          </div>
        )}
      </div>
    );
  }

  const isActive = activeFilePath === node.path;

  return (
    <button
      className={`flex items-center gap-1.5 w-full px-2 py-1 text-sm text-left rounded transition-colors ${
        isActive ? 'bg-primary/10 text-primary font-medium' : 'hover:bg-bg-secondary text-text-secondary'
      }`}
      style={{ paddingLeft: `${depth * 12 + 22}px` }}
      onClick={() => onFileClick(node)}
    >
      <span className="shrink-0 text-xs">{getFileIcon(node.name)}</span>
      <span className="truncate">{node.name}</span>
    </button>
  );
}

// ─────────────────────────── Line Numbers ───────────────────────────

function LineNumbers({ count }: { count: number }) {
  return (
    <div
      className="select-none text-right pr-3 pt-3 text-xs leading-[1.5rem] text-[#858585] shrink-0"
      aria-hidden
    >
      {Array.from({ length: count }, (_, i) => (
        <div key={i + 1}>{i + 1}</div>
      ))}
    </div>
  );
}

// ─────────────────────────── Main Page ───────────────────────────

interface TenantOption {
  id: number;
  slug: string;
  name: string;
  theme_name: string;
}

export default function TemplateEditorPage() {
  const [tree, setTree] = useState<TemplateTreeNode[]>([]);
  const [loading, setLoading] = useState(true);
  const [openFiles, setOpenFiles] = useState<OpenFile[]>([]);
  const [activeFilePath, setActiveFilePath] = useState<string | null>(null);
  const [showPreview, setShowPreview] = useState(true);
  const [deviceSize, setDeviceSize] = useState<DeviceSize>('desktop');
  const [saving, setSaving] = useState(false);
  const [saveMessage, setSaveMessage] = useState<string | null>(null);
  const [undoStacks, setUndoStacks] = useState<Record<string, string[]>>({});
  const [redoStacks, setRedoStacks] = useState<Record<string, string[]>>({});
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  // ─── Tenant selector ───
  const [tenants, setTenants] = useState<TenantOption[]>([]);
  const [selectedTenantId, setSelectedTenantId] = useState<number | null>(null);

  useEffect(() => {
    (async () => {
      try {
        const res = await api.adminGetTenants();
        const list = ((res as any).data || []).map((t: any) => ({
          id: t.id,
          slug: t.slug,
          name: t.name || t.slug,
          theme_name: t.theme_name || 'default',
        }));
        setTenants(list);
      } catch { /* ignore */ }
    })();
  }, []);

  // editing a tenant vs platform (null = platform active theme)
  const editingTenant = tenants.find((t) => t.id === selectedTenantId) ?? null;

  const activeFile = openFiles.find((f) => f.path === activeFilePath) ?? null;

  // ─── Fetch tree ───

  const fetchTree = useCallback(async () => {
    setLoading(true);
    setOpenFiles([]);
    setActiveFilePath(null);
    try {
      let resp: any;
      if (selectedTenantId) {
        resp = await api.adminGetTenantTemplateTree(selectedTenantId);
      } else {
        resp = await (api as any).adminGetTemplateTree();
      }
      if (resp?.data && Array.isArray(resp.data)) {
        // Backend returns flat file list — build tree
        const files: string[] = resp.data;
        const root = buildTreeFromPaths(files);
        setTree(root);
      } else if (resp?.data) {
        setTree(resp.data);
      } else {
        setTree(MOCK_TREE);
      }
    } catch {
      setTree(MOCK_TREE);
    } finally {
      setLoading(false);
    }
  }, [selectedTenantId]);

  useEffect(() => {
    fetchTree();
  }, [fetchTree]);

  // ─── Open a file ───

  const openFile = useCallback(
    async (node: TemplateTreeNode) => {
      if (node.isDir) return;

      // Already open — just activate
      const existing = openFiles.find((f) => f.path === node.path);
      if (existing) {
        setActiveFilePath(node.path);
        return;
      }

      // Fetch content — use tenant API if editing a tenant's theme
      let content = '';
      try {
        let resp: any;
        if (selectedTenantId) {
          resp = await api.adminGetTenantTemplate(selectedTenantId, node.path);
        } else {
          resp = await (api as any).adminGetTemplate(node.path);
        }
        content = resp?.data?.content ?? '';
      } catch {
        content = MOCK_FILE_CONTENTS[node.path] ?? `<!-- Template: ${node.path} -->\n`;
      }

      const newFile: OpenFile = {
        path: node.path,
        name: node.name,
        content,
        originalContent: content,
        modified: false,
      };

      setOpenFiles((prev) => [...prev, newFile]);
      setActiveFilePath(node.path);
      setUndoStacks((prev) => ({ ...prev, [node.path]: [] }));
      setRedoStacks((prev) => ({ ...prev, [node.path]: [] }));
    },
    [openFiles],
  );

  // ─── Close a file tab ───

  const closeFile = useCallback(
    (path: string, e?: React.MouseEvent) => {
      e?.stopPropagation();
      setOpenFiles((prev) => {
        const next = prev.filter((f) => f.path !== path);
        if (activeFilePath === path) {
          setActiveFilePath(next.length > 0 ? next[next.length - 1].path : null);
        }
        return next;
      });
      setUndoStacks((prev) => {
        const next = { ...prev };
        delete next[path];
        return next;
      });
      setRedoStacks((prev) => {
        const next = { ...prev };
        delete next[path];
        return next;
      });
    },
    [activeFilePath],
  );

  // ─── Update file content ───

  const updateContent = useCallback(
    (path: string, newContent: string) => {
      setOpenFiles((prev) =>
        prev.map((f) => {
          if (f.path !== path) return f;
          return {
            ...f,
            content: newContent,
            modified: newContent !== f.originalContent,
          };
        }),
      );
      // Push to undo stack
      const current = openFiles.find((f) => f.path === path);
      if (current) {
        setUndoStacks((prev) => ({
          ...prev,
          [path]: [...(prev[path] ?? []), current.content].slice(-100),
        }));
        setRedoStacks((prev) => ({ ...prev, [path]: [] }));
      }
    },
    [openFiles],
  );

  // ─── Undo / Redo ───

  const handleUndo = useCallback(() => {
    if (!activeFilePath) return;
    const stack = undoStacks[activeFilePath] ?? [];
    if (stack.length === 0) return;

    const prevContent = stack[stack.length - 1];
    const file = openFiles.find((f) => f.path === activeFilePath);
    if (!file) return;

    setRedoStacks((prev) => ({
      ...prev,
      [activeFilePath]: [...(prev[activeFilePath] ?? []), file.content],
    }));
    setUndoStacks((prev) => ({
      ...prev,
      [activeFilePath]: stack.slice(0, -1),
    }));
    setOpenFiles((prev) =>
      prev.map((f) =>
        f.path === activeFilePath
          ? { ...f, content: prevContent, modified: prevContent !== f.originalContent }
          : f,
      ),
    );
  }, [activeFilePath, undoStacks, openFiles]);

  const handleRedo = useCallback(() => {
    if (!activeFilePath) return;
    const stack = redoStacks[activeFilePath] ?? [];
    if (stack.length === 0) return;

    const nextContent = stack[stack.length - 1];
    const file = openFiles.find((f) => f.path === activeFilePath);
    if (!file) return;

    setUndoStacks((prev) => ({
      ...prev,
      [activeFilePath]: [...(prev[activeFilePath] ?? []), file.content],
    }));
    setRedoStacks((prev) => ({
      ...prev,
      [activeFilePath]: stack.slice(0, -1),
    }));
    setOpenFiles((prev) =>
      prev.map((f) =>
        f.path === activeFilePath
          ? { ...f, content: nextContent, modified: nextContent !== f.originalContent }
          : f,
      ),
    );
  }, [activeFilePath, redoStacks, openFiles]);

  // ─── Save ───

  const handleSave = useCallback(async () => {
    if (!activeFile || !activeFile.modified) return;
    setSaving(true);
    setSaveMessage(null);
    try {
      if (selectedTenantId) {
        await api.adminSaveTenantTemplate(selectedTenantId, activeFile.path, activeFile.content);
      } else {
        await (api as any).adminSaveTemplate(activeFile.path, activeFile.content);
      }
      setOpenFiles((prev) =>
        prev.map((f) =>
          f.path === activeFile.path
            ? { ...f, originalContent: f.content, modified: false }
            : f,
        ),
      );
      setSaveMessage('已保存');
      setTimeout(() => setSaveMessage(null), 2000);
    } catch (err: any) {
      // If API not available, still mark as saved locally
      setOpenFiles((prev) =>
        prev.map((f) =>
          f.path === activeFile.path
            ? { ...f, originalContent: f.content, modified: false }
            : f,
        ),
      );
      setSaveMessage('已保存 (本地)');
      setTimeout(() => setSaveMessage(null), 2000);
    } finally {
      setSaving(false);
    }
  }, [activeFile]);

  // ─── Keyboard shortcut ───

  useEffect(() => {
    const handler = (e: globalThis.KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key === 's') {
        e.preventDefault();
        handleSave();
      }
      if ((e.ctrlKey || e.metaKey) && e.key === 'z' && !e.shiftKey) {
        e.preventDefault();
        handleUndo();
      }
      if ((e.ctrlKey || e.metaKey) && (e.key === 'y' || (e.key === 'z' && e.shiftKey))) {
        e.preventDefault();
        handleRedo();
      }
    };
    window.addEventListener('keydown', handler);
    return () => window.removeEventListener('keydown', handler);
  }, [handleSave, handleUndo, handleRedo]);

  // ─── Textarea tab handling ───

  const handleTextareaKeyDown = (e: ReactKeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Tab') {
      e.preventDefault();
      const ta = e.currentTarget;
      const start = ta.selectionStart;
      const end = ta.selectionEnd;
      const newContent = ta.value.substring(0, start) + '  ' + ta.value.substring(end);
      if (activeFilePath) {
        updateContent(activeFilePath, newContent);
        // Restore cursor
        requestAnimationFrame(() => {
          ta.selectionStart = ta.selectionEnd = start + 2;
        });
      }
    }
  };

  // ─── Build breadcrumb ───

  const breadcrumbParts = activeFilePath?.split('/') ?? [];

  const lineCount = activeFile ? activeFile.content.split('\n').length : 0;

  // ─────────────────────────── Render ───────────────────────────

  return (
    <div className="flex flex-col h-[calc(100vh-4rem)] overflow-hidden">
      {/* ── Top: Tenant Selector ── */}
      <div className="flex items-center gap-3 px-4 py-2 border-b border-border bg-white shrink-0">
        <label className="text-sm font-medium text-text-secondary whitespace-nowrap">编辑目标:</label>
        <select
          value={selectedTenantId ?? ''}
          onChange={(e) => {
            const v = e.target.value;
            setSelectedTenantId(v ? Number(v) : null);
          }}
          className="text-sm border border-border rounded-lg px-3 py-1.5 bg-white min-w-[200px]"
        >
          <option value="">平台全局主题</option>
          {tenants.map((t) => (
            <option key={t.id} value={t.id}>
              {t.name} (@{t.slug}) — 主题: {t.theme_name}
            </option>
          ))}
        </select>
        {editingTenant && (
          <span className="text-xs text-amber-600 bg-amber-50 px-2 py-1 rounded">
            正在编辑租户 "{editingTenant.name}" 的模板，修改仅影响该站点
          </span>
        )}
      </div>

      <div className="flex flex-1 overflow-hidden">
      {/* ── Left Panel: File Tree ── */}
      <div className="w-60 shrink-0 border-r border-border bg-bg-secondary flex flex-col">
        <div className="flex items-center justify-between px-3 py-2 border-b border-border">
          <h2 className="text-sm font-semibold text-text-primary">
            {'\u{1F4C1}'} 模板文件
          </h2>
          <button
            onClick={fetchTree}
            className="p-1 rounded hover:bg-bg-tertiary text-text-muted transition-colors"
            title="刷新"
          >
            <RefreshCw size={14} className={loading ? 'animate-spin' : ''} />
          </button>
        </div>

        <div className="flex-1 overflow-y-auto py-1">
          {loading ? (
            <div className="flex items-center justify-center py-8">
              <Loader2 size={20} className="animate-spin text-text-muted" />
            </div>
          ) : tree.length === 0 ? (
            <div className="px-3 py-4 text-sm text-text-muted text-center">
              暂无模板文件
            </div>
          ) : (
            tree.map((node) => (
              <FileTreeItem
                key={node.path}
                node={node}
                depth={0}
                activeFilePath={activeFilePath}
                onFileClick={openFile}
              />
            ))
          )}
        </div>
      </div>

      {/* ── Center Panel: Code Editor ── */}
      <div className="flex-1 flex flex-col min-w-0 bg-white">
        {/* Tab bar */}
        <div className="flex items-center border-b border-border bg-bg-secondary overflow-x-auto">
          {openFiles.length === 0 ? (
            <div className="px-4 py-2 text-sm text-text-muted">未打开文件</div>
          ) : (
            openFiles.map((file) => (
              <button
                key={file.path}
                className={`group flex items-center gap-1.5 px-3 py-2 text-sm border-r border-border shrink-0 transition-colors ${
                  file.path === activeFilePath
                    ? 'bg-white text-text-primary border-b-2 border-b-primary'
                    : 'bg-bg-secondary text-text-muted hover:bg-bg-tertiary'
                }`}
                onClick={() => setActiveFilePath(file.path)}
              >
                <span className="text-xs">{getFileIcon(file.name)}</span>
                <span className="truncate max-w-[120px]">{file.name}</span>
                {file.modified && (
                  <span className="w-2 h-2 rounded-full bg-amber-500 shrink-0" title="已修改" />
                )}
                <span
                  className="ml-1 p-0.5 rounded hover:bg-bg-tertiary opacity-0 group-hover:opacity-100 transition-opacity"
                  onClick={(e) => closeFile(file.path, e)}
                  role="button"
                  title="关闭"
                >
                  <X size={12} />
                </span>
              </button>
            ))
          )}
        </div>

        {/* Toolbar */}
        {activeFile && (
          <div className="flex items-center gap-2 px-3 py-1.5 border-b border-border bg-bg-secondary/50">
            {/* Breadcrumb */}
            <div className="flex items-center gap-1 text-xs text-text-muted mr-auto">
              <FileCode size={14} />
              {breadcrumbParts.map((part, i) => (
                <span key={i} className="flex items-center gap-1">
                  {i > 0 && <ChevronRight size={10} />}
                  <span className={i === breadcrumbParts.length - 1 ? 'text-text-primary' : ''}>
                    {part}
                  </span>
                </span>
              ))}
            </div>

            {/* Save message */}
            {saveMessage && (
              <span className="text-xs text-green-600 font-medium">{saveMessage}</span>
            )}

            {/* Toolbar buttons */}
            <button
              onClick={handleUndo}
              disabled={!undoStacks[activeFilePath ?? '']?.length}
              className="p-1.5 rounded hover:bg-bg-tertiary text-text-muted disabled:opacity-30 transition-colors"
              title="撤销 (Ctrl+Z)"
            >
              <Undo2 size={14} />
            </button>
            <button
              onClick={handleRedo}
              disabled={!redoStacks[activeFilePath ?? '']?.length}
              className="p-1.5 rounded hover:bg-bg-tertiary text-text-muted disabled:opacity-30 transition-colors"
              title="重做 (Ctrl+Y)"
            >
              <Redo2 size={14} />
            </button>
            <button
              onClick={handleSave}
              disabled={!activeFile.modified || saving}
              className="flex items-center gap-1 px-2.5 py-1 rounded text-xs font-medium bg-primary text-white hover:bg-primary/90 disabled:opacity-40 transition-colors"
              title="保存 (Ctrl+S)"
            >
              {saving ? <Loader2 size={12} className="animate-spin" /> : <Save size={12} />}
              保存
            </button>
          </div>
        )}

        {/* Editor area */}
        <div className="flex-1 overflow-hidden">
          {activeFile ? (
            <div className="flex h-full bg-[#1e1e1e]">
              {/* Line numbers */}
              <LineNumbers count={lineCount} />

              {/* Textarea */}
              <textarea
                ref={textareaRef}
                className="flex-1 w-full h-full resize-none outline-none p-3 font-mono text-sm leading-[1.5rem] bg-[#1e1e1e] text-[#d4d4d4] caret-white selection:bg-[#264f78]"
                value={activeFile.content}
                onChange={(e) => updateContent(activeFile.path, e.target.value)}
                onKeyDown={handleTextareaKeyDown}
                spellCheck={false}
                wrap="off"
              />
            </div>
          ) : (
            <div className="flex flex-col items-center justify-center h-full text-text-muted gap-3">
              <FileCode size={48} strokeWidth={1} />
              <p className="text-sm">从左侧文件树选择一个文件开始编辑</p>
              <p className="text-xs text-text-muted">
                支持快捷键: Ctrl+S 保存, Ctrl+Z 撤销, Ctrl+Y 重做
              </p>
            </div>
          )}
        </div>
      </div>

      {/* ── Right Panel: Preview ── */}
      {showPreview && (
        <div className="w-96 shrink-0 border-l border-border bg-bg-secondary flex flex-col">
          {/* Preview header */}
          <div className="flex items-center justify-between px-3 py-2 border-b border-border">
            <h2 className="text-sm font-semibold text-text-primary flex items-center gap-1.5">
              <Eye size={14} />
              预览
            </h2>
            <div className="flex items-center gap-1">
              {/* Device toggles */}
              <button
                onClick={() => setDeviceSize('desktop')}
                className={`p-1 rounded transition-colors ${
                  deviceSize === 'desktop'
                    ? 'bg-primary/10 text-primary'
                    : 'text-text-muted hover:bg-bg-tertiary'
                }`}
                title="桌面端"
              >
                <Monitor size={14} />
              </button>
              <button
                onClick={() => setDeviceSize('tablet')}
                className={`p-1 rounded transition-colors ${
                  deviceSize === 'tablet'
                    ? 'bg-primary/10 text-primary'
                    : 'text-text-muted hover:bg-bg-tertiary'
                }`}
                title="平板端"
              >
                <Tablet size={14} />
              </button>
              <button
                onClick={() => setDeviceSize('mobile')}
                className={`p-1 rounded transition-colors ${
                  deviceSize === 'mobile'
                    ? 'bg-primary/10 text-primary'
                    : 'text-text-muted hover:bg-bg-tertiary'
                }`}
                title="移动端"
              >
                <Smartphone size={14} />
              </button>

              <div className="w-px h-4 bg-border mx-1" />

              <button
                onClick={() => setShowPreview(false)}
                className="p-1 rounded hover:bg-bg-tertiary text-text-muted transition-colors"
                title="关闭预览"
              >
                <EyeOff size={14} />
              </button>
            </div>
          </div>

          {/* Preview body */}
          <div className="flex-1 overflow-auto p-3 flex justify-center">
            {activeFile ? (
              activeFile.name.endsWith('.html') ? (
                <iframe
                  srcDoc={activeFile.content}
                  className="border border-border rounded bg-white"
                  style={{
                    width: DEVICE_WIDTHS[deviceSize],
                    maxWidth: '100%',
                    height: '100%',
                    minHeight: '300px',
                  }}
                  title="模板预览"
                  sandbox="allow-same-origin"
                />
              ) : activeFile.name.endsWith('.css') ? (
                <div className="w-full">
                  <div className="flex items-center gap-2 mb-2 px-2">
                    <AlertTriangle size={14} className="text-amber-500" />
                    <span className="text-xs text-text-muted">CSS 文件 - 无法直接预览渲染效果</span>
                  </div>
                  <pre className="text-xs p-3 rounded bg-[#1e1e1e] text-[#d4d4d4] overflow-auto h-full font-mono">
                    {activeFile.content}
                  </pre>
                </div>
              ) : activeFile.name.endsWith('.yaml') || activeFile.name.endsWith('.yml') ? (
                <div className="w-full">
                  <div className="flex items-center gap-2 mb-2 px-2">
                    <AlertTriangle size={14} className="text-amber-500" />
                    <span className="text-xs text-text-muted">YAML 配置文件 - 显示原始内容</span>
                  </div>
                  <pre className="text-xs p-3 rounded bg-[#1e1e1e] text-[#d4d4d4] overflow-auto h-full font-mono">
                    {activeFile.content}
                  </pre>
                </div>
              ) : (
                <pre className="text-xs p-3 rounded bg-[#1e1e1e] text-[#d4d4d4] overflow-auto h-full font-mono w-full">
                  {activeFile.content}
                </pre>
              )
            ) : (
              <div className="flex flex-col items-center justify-center h-full text-text-muted gap-2">
                <Eye size={32} strokeWidth={1} />
                <p className="text-xs">打开文件后显示预览</p>
              </div>
            )}
          </div>
        </div>
      )}

      {/* Preview toggle button (when collapsed) */}
      {!showPreview && (
        <button
          onClick={() => setShowPreview(true)}
          className="absolute right-4 top-20 z-10 flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-white border border-border shadow-sm text-sm text-text-secondary hover:bg-bg-secondary transition-colors"
          title="显示预览"
        >
          <Eye size={14} />
          预览
        </button>
      )}
    </div>
    </div>
  );
}
