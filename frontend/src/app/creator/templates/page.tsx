'use client';

import { useState, useEffect, useCallback } from 'react';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/lib/auth-context';
import { api } from '@/lib/api';
import { FileCode, Save, RotateCcw, ChevronRight, FolderOpen, File } from 'lucide-react';

export default function CreatorTemplatesPage() {
  const { user, isLoading: authLoading } = useAuth();
  const router = useRouter();

  const [files, setFiles] = useState<string[]>([]);
  const [selectedFile, setSelectedFile] = useState<string | null>(null);
  const [content, setContent] = useState('');
  const [originalContent, setOriginalContent] = useState('');
  const [saving, setSaving] = useState(false);
  const [loadingTree, setLoadingTree] = useState(true);
  const [loadingFile, setLoadingFile] = useState(false);
  const [message, setMessage] = useState<{ type: 'success' | 'error'; text: string } | null>(null);

  useEffect(() => {
    if (!authLoading && !user) router.push('/login');
  }, [user, authLoading, router]);

  // Load file tree
  useEffect(() => {
    async function loadTree() {
      try {
        const res = await api.creatorGetTemplateTree();
        if (res.code === 0) {
          setFiles(res.data || []);
        }
      } catch {
        setMessage({ type: 'error', text: '加载模板文件列表失败' });
      } finally {
        setLoadingTree(false);
      }
    }
    if (user) loadTree();
  }, [user]);

  // Load file content
  const loadFile = useCallback(async (path: string) => {
    setLoadingFile(true);
    setMessage(null);
    try {
      const res = await api.creatorReadTemplate(path);
      if (res.code === 0) {
        setContent(res.data.content);
        setOriginalContent(res.data.content);
        setSelectedFile(path);
      }
    } catch {
      setMessage({ type: 'error', text: '加载模板文件失败' });
    } finally {
      setLoadingFile(false);
    }
  }, []);

  // Save file
  const saveFile = async () => {
    if (!selectedFile) return;
    setSaving(true);
    setMessage(null);
    try {
      const res = await api.creatorWriteTemplate(selectedFile, content);
      if (res.code === 0) {
        setOriginalContent(content);
        setMessage({ type: 'success', text: '保存成功' });
        setTimeout(() => setMessage(null), 3000);
      }
    } catch {
      setMessage({ type: 'error', text: '保存失败' });
    } finally {
      setSaving(false);
    }
  };

  // Revert
  const revert = () => {
    setContent(originalContent);
  };

  const hasChanges = content !== originalContent;

  // Group files by directory
  const groupedFiles = files.reduce<Record<string, string[]>>((acc, f) => {
    const dir = f.includes('/') ? f.substring(0, f.lastIndexOf('/')) : '.';
    if (!acc[dir]) acc[dir] = [];
    acc[dir].push(f);
    return acc;
  }, {});

  // Keyboard shortcut
  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === 's') {
        e.preventDefault();
        if (hasChanges && selectedFile) saveFile();
      }
    };
    window.addEventListener('keydown', handler);
    return () => window.removeEventListener('keydown', handler);
  });

  if (authLoading) return null;

  return (
    <div className="min-h-screen bg-gray-50">
      {/* Header */}
      <div className="bg-white border-b px-6 py-4 flex items-center justify-between">
        <div className="flex items-center gap-3">
          <FileCode className="w-5 h-5 text-gray-600" />
          <div className="flex flex-col">
            <h1 className="text-lg font-semibold leading-tight">模板编辑</h1>
            <span className="text-xs text-amber-600">⚠️ 进阶功能：直接编辑主题模板文件，改动会影响整站渲染。如不熟悉模板语法，请在「主题管理」中切换主题。</span>
          </div>
          {selectedFile && (
            <span className="text-sm text-gray-500 flex items-center gap-1">
              <ChevronRight className="w-4 h-4" />
              {selectedFile}
              {hasChanges && <span className="text-orange-500 ml-1">(unsaved)</span>}
            </span>
          )}
        </div>
        <div className="flex items-center gap-3">
          {message && (
            <span className={`text-sm ${message.type === 'success' ? 'text-green-600' : 'text-red-600'}`}>
              {message.text}
            </span>
          )}
          <button
            onClick={revert}
            disabled={!hasChanges}
            className="px-3 py-1.5 text-sm border rounded-md hover:bg-gray-50 disabled:opacity-40 flex items-center gap-1.5"
          >
            <RotateCcw className="w-3.5 h-3.5" />
            Revert
          </button>
          <button
            onClick={saveFile}
            disabled={!hasChanges || saving}
            className="px-4 py-1.5 text-sm bg-blue-600 text-white rounded-md hover:bg-blue-700 disabled:opacity-40 flex items-center gap-1.5"
          >
            <Save className="w-3.5 h-3.5" />
            {saving ? 'Saving...' : 'Save'}
          </button>
        </div>
      </div>

      <div className="flex" style={{ height: 'calc(100vh - 65px)' }}>
        {/* Sidebar: File Tree */}
        <div className="w-64 bg-white border-r overflow-y-auto flex-shrink-0">
          <div className="p-3">
            <h2 className="text-xs font-semibold text-gray-500 uppercase tracking-wider mb-2">Templates</h2>
            {loadingTree ? (
              <div className="space-y-2">
                {[1, 2, 3, 4, 5].map(i => (
                  <div key={i} className="h-6 bg-gray-100 rounded animate-pulse" />
                ))}
              </div>
            ) : (
              <div className="space-y-1">
                {Object.entries(groupedFiles).sort(([a], [b]) => a.localeCompare(b)).map(([dir, dirFiles]) => (
                  <div key={dir}>
                    <div className="flex items-center gap-1.5 px-2 py-1 text-xs font-medium text-gray-500 uppercase">
                      <FolderOpen className="w-3.5 h-3.5" />
                      {dir === '.' ? 'root' : dir}
                    </div>
                    {dirFiles.sort().map(f => {
                      const fileName = f.includes('/') ? f.substring(f.lastIndexOf('/') + 1) : f;
                      return (
                        <button
                          key={f}
                          onClick={() => loadFile(f)}
                          className={`w-full text-left px-2 py-1 pl-6 text-sm rounded flex items-center gap-1.5 truncate ${
                            selectedFile === f
                              ? 'bg-blue-50 text-blue-700 font-medium'
                              : 'text-gray-700 hover:bg-gray-50'
                          }`}
                        >
                          <File className="w-3.5 h-3.5 flex-shrink-0" />
                          {fileName}
                        </button>
                      );
                    })}
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>

        {/* Editor */}
        <div className="flex-1 flex flex-col">
          {selectedFile ? (
            loadingFile ? (
              <div className="flex-1 flex items-center justify-center text-gray-400">Loading...</div>
            ) : (
              <textarea
                value={content}
                onChange={e => setContent(e.target.value)}
                className="flex-1 w-full p-4 font-mono text-sm leading-relaxed bg-gray-900 text-gray-100 resize-none focus:outline-none"
                spellCheck={false}
                placeholder="Template content..."
              />
            )
          ) : (
            <div className="flex-1 flex items-center justify-center text-gray-400">
              <div className="text-center">
                <FileCode className="w-12 h-12 mx-auto mb-3 opacity-30" />
                <p className="text-sm">Select a template file from the sidebar to edit</p>
                <p className="text-xs mt-1">Supports Go html/template syntax</p>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
