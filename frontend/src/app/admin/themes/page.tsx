'use client';

import { useEffect, useState, useCallback, useRef } from 'react';
import { api } from '@/lib/api';
import type { ApiResponse } from '@/types';
import {
  Palette,
  Upload,
  Eye,
  Paintbrush,
  Trash2,
  Check,
  X,
  Hammer,
} from 'lucide-react';

// ─── Local theme type ───────────────────────────────────────────────
interface Theme {
  name: string;
  version: string;
  author: string;
  description: string;
  screenshot_url?: string;
  is_active: boolean;
  // merged fields
  active?: boolean;
  source?: 'platform' | 'marketplace';
  market_id?: number;
  status?: string;
  pricing?: string;
  engine_type?: string;
  installs?: number;
}

// ─── Skeleton loader ────────────────────────────────────────────────
function SkeletonGrid() {
  return (
    <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-6">
      {[...Array(6)].map((_, i) => (
        <div
          key={i}
          className="bg-white rounded-xl border border-border overflow-hidden animate-pulse"
        >
          <div className="aspect-video bg-bg-tertiary" />
          <div className="p-4 space-y-3">
            <div className="h-5 w-32 bg-bg-tertiary rounded" />
            <div className="h-3 w-48 bg-bg-tertiary rounded" />
            <div className="h-3 w-full bg-bg-tertiary rounded" />
            <div className="h-3 w-2/3 bg-bg-tertiary rounded" />
            <div className="flex gap-2 pt-2">
              <div className="h-8 w-16 bg-bg-tertiary rounded-lg" />
              <div className="h-8 w-16 bg-bg-tertiary rounded-lg" />
            </div>
          </div>
        </div>
      ))}
    </div>
  );
}

// ─── Confirmation Dialog ────────────────────────────────────────────
function ConfirmDialog({
  open,
  title,
  message,
  confirmLabel,
  confirmVariant = 'primary',
  onConfirm,
  onCancel,
}: {
  open: boolean;
  title: string;
  message: string;
  confirmLabel: string;
  confirmVariant?: 'primary' | 'danger';
  onConfirm: () => void;
  onCancel: () => void;
}) {
  if (!open) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center">
      <div className="absolute inset-0 bg-black/40" onClick={onCancel} />
      <div className="relative bg-white rounded-xl shadow-xl max-w-md w-full mx-4 p-6">
        <h3 className="text-lg font-semibold text-text mb-2">{title}</h3>
        <p className="text-sm text-text-secondary mb-6">{message}</p>
        <div className="flex items-center justify-end gap-3">
          <button
            onClick={onCancel}
            className="px-4 py-2 text-sm font-medium text-text-secondary rounded-lg border border-border-light hover:bg-bg-secondary transition-colors"
          >
            取消
          </button>
          <button
            onClick={onConfirm}
            className={`px-4 py-2 text-sm font-medium text-white rounded-lg transition-opacity hover:opacity-90 ${
              confirmVariant === 'danger' ? 'bg-red-600' : 'bg-primary'
            }`}
          >
            {confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}

// ─── Upload Modal ───────────────────────────────────────────────────
function UploadModal({
  open,
  onClose,
  onUploaded,
}: {
  open: boolean;
  onClose: () => void;
  onUploaded: () => void;
}) {
  const [dragOver, setDragOver] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const [uploading, setUploading] = useState(false);
  const [progress, setProgress] = useState(0);
  const [error, setError] = useState('');
  const inputRef = useRef<HTMLInputElement>(null);

  const reset = () => {
    setFile(null);
    setUploading(false);
    setProgress(0);
    setError('');
    setDragOver(false);
  };

  const handleClose = () => {
    if (uploading) return;
    reset();
    onClose();
  };

  const acceptFile = (f: File) => {
    setError('');
    if (!f.name.endsWith('.zip')) {
      setError('仅支持 .zip 格式的主题包');
      return;
    }
    setFile(f);
  };

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault();
    setDragOver(false);
    if (e.dataTransfer.files.length > 0) {
      acceptFile(e.dataTransfer.files[0]);
    }
  };

  const handleUpload = async () => {
    if (!file) return;
    setUploading(true);
    setProgress(0);
    setError('');

    // Simulate progress since we can't track real upload progress with fetch
    const progressTimer = setInterval(() => {
      setProgress((p) => Math.min(p + 8, 90));
    }, 200);

    try {
      await api.adminUploadTheme(file);
      setProgress(100);
      clearInterval(progressTimer);
      setTimeout(() => {
        reset();
        onClose();
        onUploaded();
      }, 500);
    } catch (err) {
      clearInterval(progressTimer);
      console.error('Theme upload failed:', err);
      setError('上传失败，请检查主题包格式后重试');
      setUploading(false);
      setProgress(0);
    }
  };

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center">
      <div className="absolute inset-0 bg-black/40" onClick={handleClose} />
      <div className="relative bg-white rounded-xl shadow-xl max-w-lg w-full mx-4">
        {/* Header */}
        <div className="flex items-center justify-between px-6 py-4 border-b border-border">
          <h3 className="text-lg font-semibold text-text">上传主题</h3>
          <button
            onClick={handleClose}
            disabled={uploading}
            className="p-1 rounded hover:bg-bg-secondary transition-colors text-text-muted disabled:opacity-40"
          >
            <X size={18} />
          </button>
        </div>

        {/* Body */}
        <div className="p-6">
          {/* Drop zone */}
          <div
            onDragOver={(e) => {
              e.preventDefault();
              setDragOver(true);
            }}
            onDragLeave={() => setDragOver(false)}
            onDrop={handleDrop}
            onClick={() => !uploading && inputRef.current?.click()}
            className={`border-2 border-dashed rounded-xl p-10 text-center transition-colors cursor-pointer ${
              dragOver
                ? 'border-primary bg-green-50'
                : 'border-border-light hover:border-primary/50'
            }`}
          >
            <Upload
              size={32}
              className="mx-auto mb-3 text-text-muted"
            />
            {file ? (
              <div className="space-y-1">
                <p className="text-sm font-medium text-text">{file.name}</p>
                <p className="text-xs text-text-muted">
                  {(file.size / (1024 * 1024)).toFixed(2)} MB
                </p>
              </div>
            ) : (
              <div className="space-y-1">
                <p className="text-sm text-text-secondary">
                  拖拽 <span className="font-medium text-text">.zip</span> 主题包到此处
                </p>
                <p className="text-xs text-text-muted">
                  或 <span className="text-primary font-medium">点击选择文件</span>
                </p>
              </div>
            )}
            <input
              ref={inputRef}
              type="file"
              accept=".zip"
              className="hidden"
              onChange={(e) => {
                if (e.target.files?.[0]) acceptFile(e.target.files[0]);
              }}
            />
          </div>

          {/* Progress */}
          {uploading && (
            <div className="mt-4 space-y-2">
              <div className="flex items-center justify-between text-xs">
                <span className="text-text-secondary">上传中...</span>
                <span className="text-text font-medium">{progress}%</span>
              </div>
              <div className="w-full h-2 bg-bg-tertiary rounded-full overflow-hidden">
                <div
                  className="h-full bg-primary rounded-full transition-all duration-300"
                  style={{ width: `${progress}%` }}
                />
              </div>
            </div>
          )}

          {/* Error */}
          {error && (
            <p className="mt-3 text-sm text-red-600">{error}</p>
          )}
        </div>

        {/* Footer */}
        <div className="flex items-center justify-end gap-3 px-6 py-4 border-t border-border">
          <button
            onClick={handleClose}
            disabled={uploading}
            className="px-4 py-2 text-sm font-medium text-text-secondary rounded-lg border border-border-light hover:bg-bg-secondary transition-colors disabled:opacity-40"
          >
            取消
          </button>
          <button
            onClick={handleUpload}
            disabled={!file || uploading}
            className="inline-flex items-center gap-2 px-4 py-2 text-sm font-medium text-white bg-primary rounded-lg hover:opacity-90 transition-opacity disabled:opacity-50 disabled:cursor-not-allowed"
          >
            <Upload size={15} />
            {uploading ? '上传中...' : '开始上传'}
          </button>
        </div>
      </div>
    </div>
  );
}

// ─── Theme Card ─────────────────────────────────────────────────────
function ThemeCard({
  theme,
  onActivate,
  onPreview,
  onCustomize,
  onDelete,
}: {
  theme: Theme;
  onActivate: (theme: Theme) => void;
  onPreview: (theme: Theme) => void;
  onCustomize: (theme: Theme) => void;
  onDelete: (theme: Theme) => void;
}) {
  return (
    <div
      className={`group bg-white rounded-xl border overflow-hidden transition-shadow hover:shadow-md ${
        theme.is_active
          ? 'border-primary ring-2 ring-primary/20'
          : 'border-border'
      }`}
    >
      {/* Preview image */}
      <div className="relative aspect-video overflow-hidden bg-bg-secondary">
        {theme.screenshot_url ? (
          <img
            src={theme.screenshot_url}
            alt={`${theme.name} preview`}
            className="w-full h-full object-cover"
          />
        ) : (
          <div className="w-full h-full bg-gradient-to-br from-slate-100 via-slate-200 to-slate-300 flex flex-col items-center justify-center gap-2">
            <Palette size={36} className="text-slate-400" strokeWidth={1.5} />
            <span className="text-sm font-medium text-slate-500">
              {theme.name}
            </span>
          </div>
        )}

        {/* Active badge */}
        {theme.is_active && (
          <div className="absolute top-3 right-3 inline-flex items-center gap-1.5 px-2.5 py-1 text-xs font-semibold text-white bg-green-600 rounded-full shadow-sm">
            <Check size={12} />
            当前使用
          </div>
        )}
      </div>

      {/* Content */}
      <div className="p-4">
        <div className="flex items-start justify-between gap-2 mb-1">
          <h3 className="text-base font-semibold text-text truncate">
            {theme.name}
          </h3>
          <div className="flex items-center gap-1.5 shrink-0">
            <span className={`text-xs px-2 py-0.5 rounded-full font-medium ${
              theme.source === 'marketplace'
                ? 'bg-purple-50 text-purple-700'
                : 'bg-blue-50 text-blue-700'
            }`}>
              {theme.source === 'marketplace' ? '市场' : '平台'}
            </span>
            <span className="text-xs text-text-muted bg-bg-secondary px-2 py-0.5 rounded-full">
              v{theme.version || '-'}
            </span>
          </div>
        </div>

        <div className="flex items-center gap-2 text-xs text-text-muted mb-2">
          <span>by {theme.author || '未知'}</span>
          {theme.source === 'marketplace' && (
            <>
              <span>·</span>
              <span>{theme.installs ?? 0} 安装</span>
              {theme.pricing && <><span>·</span><span>{theme.pricing === 'free' ? '免费' : theme.pricing}</span></>}
              {theme.status && theme.status !== 'published' && (
                <span className="px-1.5 py-0.5 bg-yellow-50 text-yellow-700 rounded">{theme.status}</span>
              )}
            </>
          )}
        </div>

        {theme.description && (
          <p className="text-sm text-text-secondary leading-relaxed line-clamp-2 mb-4">
            {theme.description}
          </p>
        )}

        {/* Actions */}
        <div className="flex items-center gap-2 pt-2 border-t border-border-light">
          {!theme.is_active && (
            <button
              onClick={() => onActivate(theme)}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-white bg-primary rounded-lg hover:opacity-90 transition-opacity"
            >
              <Check size={13} />
              激活
            </button>
          )}
          <button
            onClick={() => onPreview(theme)}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-text-secondary border border-border-light rounded-lg hover:bg-bg-secondary transition-colors"
          >
            <Eye size={13} />
            预览
          </button>
          <button
            onClick={() => onCustomize(theme)}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-text-secondary border border-border-light rounded-lg hover:bg-bg-secondary transition-colors"
          >
            <Paintbrush size={13} />
            自定义
          </button>
          {!theme.is_active && (
            <button
              onClick={() => onDelete(theme)}
              className="ml-auto p-1.5 rounded-lg text-text-muted hover:text-red-600 hover:bg-red-50 transition-colors"
              title="删除主题"
            >
              <Trash2 size={14} />
            </button>
          )}
        </div>
      </div>
    </div>
  );
}

// ─── Main Page ──────────────────────────────────────────────────────
export default function AdminThemesPage() {
  const [themes, setThemes] = useState<Theme[]>([]);
  const [loading, setLoading] = useState(true);
  const [uploadOpen, setUploadOpen] = useState(false);

  // Confirm activation dialog
  const [activateTarget, setActivateTarget] = useState<Theme | null>(null);
  const [activating, setActivating] = useState(false);

  // Build prompt dialog
  const [showBuildPrompt, setShowBuildPrompt] = useState(false);

  // Delete dialog
  const [deleteTarget, setDeleteTarget] = useState<Theme | null>(null);
  const [deleting, setDeleting] = useState(false);

  const fetchThemes = useCallback(async () => {
    setLoading(true);
    try {
      const res = (await api.adminGetThemes()) as ApiResponse<Theme[]>;
      // Backend returns "active" field; normalize to "is_active" for UI
      const list = (res.data || []).map((t: any) => ({
        ...t,
        is_active: t.is_active ?? t.active ?? false,
      }));
      setThemes(list);
    } catch (err) {
      console.error('Failed to load themes:', err);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchThemes();
  }, [fetchThemes]);

  // ── Activate flow ─────────────────────────────────────────────────
  const handleActivateConfirm = async () => {
    if (!activateTarget) return;
    setActivating(true);
    try {
      await api.adminSetActiveTheme(activateTarget.name);
      setActivateTarget(null);
      await fetchThemes();
      // Show build prompt after successful activation
      setShowBuildPrompt(true);
    } catch (err) {
      console.error('Failed to activate theme:', err);
      alert('激活主题失败，请重试');
    } finally {
      setActivating(false);
    }
  };

  const handleTriggerBuild = async () => {
    setShowBuildPrompt(false);
    try {
      await api.adminTriggerBuild(true);
      console.log('Full build triggered successfully');
    } catch (err) {
      console.error('Failed to trigger build:', err);
      alert('触发构建失败，请稍后重试');
    }
  };

  // ── Delete flow ───────────────────────────────────────────────────
  const handleDeleteConfirm = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await api.adminDeleteTheme(deleteTarget.name);
      setDeleteTarget(null);
      fetchThemes();
    } catch (err) {
      console.error('Failed to delete theme:', err);
      alert('删除主题失败，请重试');
    } finally {
      setDeleting(false);
    }
  };

  // ── Preview / Customize (placeholder) ─────────────────────────────
  const handlePreview = (theme: Theme) => {
    console.log('Preview theme:', theme.name);
    // TODO: open preview in new tab or modal
    window.open(`/?theme_preview=${encodeURIComponent(theme.name)}`, '_blank');
  };

  const handleCustomize = (theme: Theme) => {
    console.log('Customize theme:', theme.name);
    // TODO: navigate to theme customization page
    alert(`主题 "${theme.name}" 的自定义功能即将上线`);
  };

  return (
    <div className="max-w-6xl">
      {/* Header */}
      <div className="flex items-center justify-between mb-6">
        <h1 className="text-2xl font-bold text-text">主题管理</h1>
        <button
          onClick={() => setUploadOpen(true)}
          className="inline-flex items-center gap-2 px-4 py-2 text-sm font-medium text-white bg-primary rounded-lg hover:opacity-90 transition-opacity"
        >
          <Upload size={16} />
          上传主题
        </button>
      </div>

      {/* Content */}
      {loading ? (
        <SkeletonGrid />
      ) : themes.length === 0 ? (
        <div className="bg-white rounded-xl border border-border py-20 flex flex-col items-center gap-4">
          <Palette size={48} className="text-text-muted" strokeWidth={1} />
          <div className="text-center">
            <p className="text-base font-medium text-text-secondary mb-1">
              暂无已安装的主题
            </p>
            <p className="text-sm text-text-muted">
              点击"上传主题"安装你的第一个主题包
            </p>
          </div>
          <button
            onClick={() => setUploadOpen(true)}
            className="inline-flex items-center gap-2 px-4 py-2 text-sm font-medium text-white bg-primary rounded-lg hover:opacity-90 transition-opacity"
          >
            <Upload size={16} />
            上传主题
          </button>
        </div>
      ) : (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-6">
          {/* Active theme first, then rest */}
          {[...themes]
            .sort((a, b) => (a.is_active === b.is_active ? 0 : a.is_active ? -1 : 1))
            .map((theme) => (
              <ThemeCard
                key={theme.name}
                theme={theme}
                onActivate={setActivateTarget}
                onPreview={handlePreview}
                onCustomize={handleCustomize}
                onDelete={setDeleteTarget}
              />
            ))}
        </div>
      )}

      {/* Upload Modal */}
      <UploadModal
        open={uploadOpen}
        onClose={() => setUploadOpen(false)}
        onUploaded={fetchThemes}
      />

      {/* Activate Confirmation Dialog */}
      <ConfirmDialog
        open={!!activateTarget}
        title="确认切换主题"
        message={`切换主题后需重新构建，是否继续？即将激活主题 "${activateTarget?.name ?? ''}"。`}
        confirmLabel={activating ? '切换中...' : '确认切换'}
        onConfirm={handleActivateConfirm}
        onCancel={() => !activating && setActivateTarget(null)}
      />

      {/* Build Prompt Dialog */}
      <ConfirmDialog
        open={showBuildPrompt}
        title="主题已激活"
        message="是否立即触发全量构建？构建完成后新主题将在前台生效。"
        confirmLabel="立即构建"
        onConfirm={handleTriggerBuild}
        onCancel={() => setShowBuildPrompt(false)}
      />

      {/* Delete Confirmation Dialog */}
      <ConfirmDialog
        open={!!deleteTarget}
        title="确认删除主题"
        message={`确定要删除主题 "${deleteTarget?.name ?? ''}" 吗？此操作不可撤销。`}
        confirmLabel={deleting ? '删除中...' : '确认删除'}
        confirmVariant="danger"
        onConfirm={handleDeleteConfirm}
        onCancel={() => !deleting && setDeleteTarget(null)}
      />
    </div>
  );
}
