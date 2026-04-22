'use client';

import { useEffect, useState, useCallback, useRef } from 'react';
import { api } from '@/lib/api';
import type { Media, ApiResponse } from '@/types';
import {
  Upload,
  Search,
  Grid3X3,
  List,
  X,
  Trash2,
  Copy,
  Check,
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  FileText,
  FileImage,
  FileVideo,
  FileAudio,
  File,
  ImageIcon,
} from 'lucide-react';

const MIME_FILTERS = [
  { value: '', label: '全部类型' },
  { value: 'image', label: '图片' },
  { value: 'document', label: '文档' },
];

function formatFileSize(bytes: number) {
  if (bytes < 1024) return bytes + ' B';
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
  return (bytes / (1024 * 1024)).toFixed(1) + ' MB';
}

function formatDate(dateStr: string) {
  return new Date(dateStr).toLocaleDateString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function isImage(mimeType: string) {
  return mimeType.startsWith('image/');
}

function isVideo(mimeType: string) {
  return mimeType.startsWith('video/');
}

function isAudio(mimeType: string) {
  return mimeType.startsWith('audio/');
}

function FileTypeIcon({ mimeType, size = 32 }: { mimeType: string; size?: number }) {
  if (isImage(mimeType)) return <FileImage size={size} className="text-blue-500" />;
  if (isVideo(mimeType)) return <FileVideo size={size} className="text-purple-500" />;
  if (isAudio(mimeType)) return <FileAudio size={size} className="text-amber-500" />;
  if (mimeType.includes('pdf') || mimeType.includes('document') || mimeType.includes('text'))
    return <FileText size={size} className="text-red-500" />;
  return <File size={size} className="text-gray-400" />;
}

function SkeletonGrid() {
  return (
    <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 gap-4">
      {[...Array(10)].map((_, i) => (
        <div key={i} className="aspect-square bg-white rounded-xl border border-border animate-pulse">
          <div className="w-full h-full bg-bg-tertiary rounded-xl" />
        </div>
      ))}
    </div>
  );
}

function SkeletonList() {
  return (
    <div className="bg-white rounded-xl border border-border animate-pulse">
      {[...Array(6)].map((_, i) => (
        <div key={i} className="px-4 py-3 border-b border-border-light last:border-0 flex items-center gap-4">
          <div className="w-10 h-10 bg-bg-tertiary rounded" />
          <div className="flex-1">
            <div className="h-4 w-40 bg-bg-tertiary rounded mb-1" />
            <div className="h-3 w-24 bg-bg-tertiary rounded" />
          </div>
        </div>
      ))}
    </div>
  );
}

export default function AdminMediaPage() {
  const [media, setMedia] = useState<Media[]>([]);
  const [loading, setLoading] = useState(true);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [perPage] = useState(20);
  const [viewMode, setViewMode] = useState<'grid' | 'list'>('grid');
  const [mimeFilter, setMimeFilter] = useState('');
  const [keyword, setKeyword] = useState('');
  const [searchInput, setSearchInput] = useState('');
  const [detailMedia, setDetailMedia] = useState<Media | null>(null);
  const [uploading, setUploading] = useState(false);
  const [uploadProgress, setUploadProgress] = useState(0);
  const [dragOver, setDragOver] = useState(false);
  const [copied, setCopied] = useState(false);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [batchMessage, setBatchMessage] = useState('');
  const [batchWorking, setBatchWorking] = useState(false);

  const fetchMedia = useCallback(async () => {
    setLoading(true);
    try {
      const params: Record<string, string> = {
        page: String(page),
        per_page: String(perPage),
      };
      if (mimeFilter) params.mime_type = mimeFilter;
      if (keyword) params.keyword = keyword;

      const res = (await api.adminGetMedia(params)) as ApiResponse<Media[]>;
      setMedia(res.data || []);
      setTotal(res.meta?.total || 0);
    } catch (err) {
      console.error('Failed to load media:', err);
    } finally {
      setLoading(false);
    }
  }, [page, perPage, mimeFilter, keyword]);

  useEffect(() => {
    fetchMedia();
  }, [fetchMedia]);

  useEffect(() => {
    setSelectedIds(new Set());
  }, [page, mimeFilter, keyword]);

  const totalPages = Math.ceil(total / perPage);

  const handleSearch = (e: React.FormEvent) => {
    e.preventDefault();
    setPage(1);
    setKeyword(searchInput);
  };

  const handleUpload = async (files: FileList | null) => {
    if (!files || files.length === 0) return;
    setUploading(true);
    setUploadProgress(0);

    const total = files.length;
    let done = 0;

    try {
      for (let i = 0; i < files.length; i++) {
        await api.adminUploadMedia(files[i]);
        done++;
        setUploadProgress(Math.round((done / total) * 100));
      }
      fetchMedia();
    } catch (err) {
      console.error('Upload failed:', err);
      alert('上传失败，请重试');
    } finally {
      setUploading(false);
      setUploadProgress(0);
      if (fileInputRef.current) fileInputRef.current.value = '';
    }
  };

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault();
    setDragOver(false);
    handleUpload(e.dataTransfer.files);
  };

  const handleDelete = async (media: Media) => {
    if (!confirm(`确定要删除文件 "${media.filename}" 吗？此操作不可撤销。`)) return;
    try {
      await api.adminDeleteMedia(media.id);
      if (detailMedia?.id === media.id) setDetailMedia(null);
      fetchMedia();
    } catch (err) {
      console.error('Failed to delete media:', err);
      alert('删除失败，请重试');
    }
  };

  const toggleSelect = (id: string) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const toggleSelectAll = () => {
    if (selectedIds.size === media.length) {
      setSelectedIds(new Set());
      return;
    }
    setSelectedIds(new Set(media.map((m) => m.id)));
  };

  const handleBatchDelete = async () => {
    if (selectedIds.size === 0) return;
    if (!window.confirm(`确定要批量删除 ${selectedIds.size} 个文件吗？此操作不可撤销。`)) return;
    setBatchWorking(true);
    try {
      const res = await api.adminBatchDeleteMedia(Array.from(selectedIds)) as ApiResponse<{
        total: number;
        success: number;
        failed: Array<{ id: string; error: string }>;
      }>;
      const failed = res.data.failed?.length ?? 0;
      setBatchMessage(`批量删除完成：成功 ${res.data.success}，失败 ${failed}`);
      setSelectedIds(new Set());
      fetchMedia();
    } catch (err) {
      setBatchMessage(`批量删除失败：${err instanceof Error ? err.message : '未知错误'}`);
    } finally {
      setBatchWorking(false);
      setTimeout(() => setBatchMessage(''), 6000);
    }
  };

  const copyUrl = async (url: string) => {
    try {
      await navigator.clipboard.writeText(url);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      // Fallback
      const input = document.createElement('input');
      input.value = url;
      document.body.appendChild(input);
      input.select();
      document.execCommand('copy');
      document.body.removeChild(input);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    }
  };

  return (
    <div className="max-w-6xl">
      <div className="flex items-center justify-between flex-wrap gap-3 mb-6">
        <h1 className="text-2xl font-bold text-text">媒体库</h1>
        <button
          onClick={() => fileInputRef.current?.click()}
          disabled={uploading}
          className="inline-flex items-center gap-2 px-4 py-2 text-sm font-medium text-white bg-primary rounded-lg hover:opacity-90 transition-opacity disabled:opacity-60"
        >
          <Upload size={16} />
          上传文件
        </button>
        <input
          ref={fileInputRef}
          type="file"
          multiple
          className="hidden"
          onChange={(e) => handleUpload(e.target.files)}
        />
      </div>

      {/* Upload drop zone */}
      <div
        onDragOver={(e) => { e.preventDefault(); setDragOver(true); }}
        onDragLeave={() => setDragOver(false)}
        onDrop={handleDrop}
        className={`border-2 border-dashed rounded-xl mb-4 p-6 text-center transition-colors cursor-pointer ${
          dragOver
            ? 'border-primary bg-green-50'
            : 'border-border-light bg-white hover:border-primary/50'
        }`}
        onClick={() => fileInputRef.current?.click()}
      >
        {uploading ? (
          <div className="space-y-2">
            <p className="text-sm text-text-secondary">上传中... {uploadProgress}%</p>
            <div className="w-full max-w-xs mx-auto h-2 bg-bg-tertiary rounded-full overflow-hidden">
              <div
                className="h-full bg-primary rounded-full transition-all duration-300"
                style={{ width: `${uploadProgress}%` }}
              />
            </div>
          </div>
        ) : (
          <div className="space-y-1">
            <Upload size={24} className="mx-auto text-text-muted" />
            <p className="text-sm text-text-secondary">
              拖拽文件到此处，或 <span className="text-primary font-medium">点击选择</span>
            </p>
          </div>
        )}
      </div>

      {/* Filter bar */}
      <div className="flex flex-wrap items-center gap-3 mb-4">
        <div className="relative">
          <select
            value={mimeFilter}
            onChange={(e) => { setMimeFilter(e.target.value); setPage(1); }}
            className="h-9 pl-3 pr-8 rounded-lg border border-border-light bg-white text-sm text-text appearance-none cursor-pointer focus:outline-none focus:border-primary"
          >
            {MIME_FILTERS.map((o) => (
              <option key={o.value} value={o.value}>{o.label}</option>
            ))}
          </select>
          <ChevronDown size={14} className="absolute right-2.5 top-1/2 -translate-y-1/2 text-text-muted pointer-events-none" />
        </div>

        <form onSubmit={handleSearch} className="relative flex-1 min-w-[200px]">
          <Search size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-text-muted" />
          <input
            type="text"
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            placeholder="搜索文件名..."
            className="w-full h-9 pl-9 pr-4 rounded-lg border border-border-light bg-white text-sm text-text placeholder:text-text-muted focus:outline-none focus:border-primary transition-colors"
          />
        </form>

        <div className="flex items-center border border-border-light rounded-lg overflow-hidden">
          <button
            onClick={() => setViewMode('grid')}
            className={`p-2 transition-colors ${
              viewMode === 'grid' ? 'bg-primary text-white' : 'bg-white text-text-secondary hover:bg-bg-secondary'
            }`}
          >
            <Grid3X3 size={16} />
          </button>
          <button
            onClick={() => setViewMode('list')}
            className={`p-2 transition-colors ${
              viewMode === 'list' ? 'bg-primary text-white' : 'bg-white text-text-secondary hover:bg-bg-secondary'
            }`}
          >
            <List size={16} />
          </button>
        </div>
      </div>

      {batchMessage && (
        <div className="mb-4 rounded-lg border border-border bg-white px-4 py-2 text-sm text-text-secondary">
          {batchMessage}
        </div>
      )}

      {!loading && media.length > 0 && (
        <div className="mb-3 flex items-center justify-between rounded-lg border border-border bg-white px-4 py-2">
          <label className="flex items-center gap-2 text-sm text-text-secondary cursor-pointer">
            <input
              type="checkbox"
              checked={selectedIds.size === media.length && media.length > 0}
              onChange={toggleSelectAll}
              className="w-4 h-4 rounded border-border-light text-primary accent-primary"
            />
            全选当页（{selectedIds.size}/{media.length}）
          </label>
          {selectedIds.size > 0 && (
            <div className="flex items-center gap-2">
              <button
                onClick={handleBatchDelete}
                disabled={batchWorking}
                className="px-3 py-1.5 rounded text-xs font-medium bg-red-600 text-white hover:bg-red-700 transition-colors disabled:opacity-60"
              >
                批量删除
              </button>
            </div>
          )}
        </div>
      )}

      <div className="flex flex-col lg:flex-row gap-4">
        {/* Main content */}
        <div className="flex-1 min-w-0">
          {loading ? (
            viewMode === 'grid' ? <SkeletonGrid /> : <SkeletonList />
          ) : media.length === 0 ? (
            <div className="bg-white rounded-xl border border-border py-16 flex flex-col items-center gap-3">
              <ImageIcon size={40} className="text-text-muted" strokeWidth={1} />
              <p className="text-sm text-text-muted">暂无媒体文件</p>
            </div>
          ) : viewMode === 'grid' ? (
            /* Grid view */
            <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 gap-4">
              {media.map((item) => (
                <div
                  key={item.id}
                  onClick={() => setDetailMedia(item)}
                  className={`group relative aspect-square bg-white rounded-xl border overflow-hidden cursor-pointer transition-all hover:shadow-md ${
                    detailMedia?.id === item.id ? 'border-primary ring-2 ring-primary/20' : 'border-border'
                  } ${selectedIds.has(item.id) ? 'ring-2 ring-primary/40' : ''}`}
                >
                  {isImage(item.mime_type) ? (
                    <img
                      src={item.public_url}
                      alt={item.alt_text || item.filename}
                      className="w-full h-full object-cover"
                    />
                  ) : (
                    <div className="w-full h-full flex items-center justify-center bg-bg-secondary">
                      <FileTypeIcon mimeType={item.mime_type} size={40} />
                    </div>
                  )}
                  {/* Checkbox overlay top-left */}
                  <div
                    className="absolute top-2 left-2 z-10"
                    onClick={(e) => { e.stopPropagation(); toggleSelect(item.id); }}
                  >
                    <input
                      type="checkbox"
                      checked={selectedIds.has(item.id)}
                      onChange={() => toggleSelect(item.id)}
                      className="w-4 h-4 rounded border-white bg-white/80 text-primary accent-primary shadow"
                    />
                  </div>
                  {/* Hover overlay */}
                  <div className="absolute inset-0 bg-black/50 opacity-0 group-hover:opacity-100 transition-opacity flex flex-col justify-end p-2.5">
                    <p className="text-xs text-white font-medium truncate">{item.filename}</p>
                    <div className="flex items-center justify-between mt-1">
                      <span className="text-xs text-white/70">{formatFileSize(item.file_size)}</span>
                      <span className="text-xs text-white/70">{formatDate(item.created_at).split(' ')[0]}</span>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          ) : (
            /* List view */
            <div className="bg-white rounded-xl border border-border overflow-hidden overflow-x-auto">
              <table className="w-full text-sm min-w-[540px]">
                <thead>
                  <tr className="border-b border-border bg-bg-secondary">
                    <th className="px-4 py-3 text-left font-medium text-text-secondary w-10">选择</th>
                    <th className="px-4 py-3 text-left font-medium text-text-secondary">文件</th>
                    <th className="px-4 py-3 text-left font-medium text-text-secondary">类型</th>
                    <th className="px-4 py-3 text-left font-medium text-text-secondary">大小</th>
                    <th className="px-4 py-3 text-left font-medium text-text-secondary">上传时间</th>
                    <th className="px-4 py-3 text-left font-medium text-text-secondary w-20">操作</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border-light">
                  {media.map((item) => (
                    <tr
                      key={item.id}
                      className="hover:bg-bg-secondary transition-colors cursor-pointer"
                      onClick={() => setDetailMedia(item)}
                    >
                      <td className="px-4 py-3" onClick={(e) => e.stopPropagation()}>
                        <input
                          type="checkbox"
                          checked={selectedIds.has(item.id)}
                          onChange={() => toggleSelect(item.id)}
                          className="w-4 h-4 rounded border-border-light text-primary accent-primary"
                        />
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-3">
                          {isImage(item.mime_type) ? (
                            <img
                              src={item.public_url}
                              alt={item.alt_text || item.filename}
                              className="w-10 h-10 rounded object-cover shrink-0"
                            />
                          ) : (
                            <div className="w-10 h-10 rounded bg-bg-secondary flex items-center justify-center shrink-0">
                              <FileTypeIcon mimeType={item.mime_type} size={20} />
                            </div>
                          )}
                          <span className="text-text font-medium truncate max-w-[240px]">{item.filename}</span>
                        </div>
                      </td>
                      <td className="px-4 py-3 text-text-secondary text-xs">{item.mime_type}</td>
                      <td className="px-4 py-3 text-text-secondary text-xs whitespace-nowrap">{formatFileSize(item.file_size)}</td>
                      <td className="px-4 py-3 text-text-secondary text-xs whitespace-nowrap">{formatDate(item.created_at)}</td>
                      <td className="px-4 py-3">
                        <button
                          onClick={(e) => { e.stopPropagation(); handleDelete(item); }}
                          className="p-1.5 rounded text-text-muted hover:text-red-600 hover:bg-red-50 transition-colors"
                        >
                          <Trash2 size={15} />
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {/* Pagination */}
          {!loading && totalPages > 1 && (
            <div className="flex items-center justify-between mt-6">
              <p className="text-xs text-text-muted">
                共 {total} 个文件，第 {page}/{totalPages} 页
              </p>
              <div className="flex items-center gap-1">
                <button
                  onClick={() => setPage((p) => Math.max(1, p - 1))}
                  disabled={page === 1}
                  className="p-1.5 rounded hover:bg-bg-secondary disabled:opacity-40 disabled:cursor-not-allowed transition-colors text-text-secondary"
                >
                  <ChevronLeft size={16} />
                </button>
                {Array.from({ length: Math.min(totalPages, 7) }, (_, i) => {
                  let pageNum: number;
                  if (totalPages <= 7) {
                    pageNum = i + 1;
                  } else if (page <= 4) {
                    pageNum = i + 1;
                  } else if (page >= totalPages - 3) {
                    pageNum = totalPages - 6 + i;
                  } else {
                    pageNum = page - 3 + i;
                  }
                  return (
                    <button
                      key={pageNum}
                      onClick={() => setPage(pageNum)}
                      className={`min-w-[32px] h-8 px-2 rounded text-sm font-medium transition-colors ${
                        page === pageNum
                          ? 'bg-primary text-white'
                          : 'text-text-secondary hover:bg-bg-secondary'
                      }`}
                    >
                      {pageNum}
                    </button>
                  );
                })}
                <button
                  onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                  disabled={page === totalPages}
                  className="p-1.5 rounded hover:bg-bg-secondary disabled:opacity-40 disabled:cursor-not-allowed transition-colors text-text-secondary"
                >
                  <ChevronRight size={16} />
                </button>
              </div>
            </div>
          )}
        </div>

        {/* Detail panel */}
        {detailMedia && (
          <div className="w-full lg:w-80 lg:shrink-0 bg-white rounded-xl border border-border overflow-hidden self-start lg:sticky lg:top-20">
            <div className="flex items-center justify-between px-4 py-3 border-b border-border">
              <h3 className="text-sm font-semibold text-text truncate">文件详情</h3>
              <button
                onClick={() => setDetailMedia(null)}
                className="p-1 rounded hover:bg-bg-secondary transition-colors text-text-muted"
              >
                <X size={16} />
              </button>
            </div>

            {/* Preview */}
            <div className="border-b border-border">
              {isImage(detailMedia.mime_type) ? (
                <img
                  src={detailMedia.public_url}
                  alt={detailMedia.alt_text || detailMedia.filename}
                  className="w-full max-h-64 object-contain bg-bg-secondary"
                />
              ) : (
                <div className="w-full h-40 flex items-center justify-center bg-bg-secondary">
                  <FileTypeIcon mimeType={detailMedia.mime_type} size={48} />
                </div>
              )}
            </div>

            {/* Info */}
            <div className="p-4 space-y-3 text-sm">
              <div>
                <p className="text-xs text-text-muted mb-0.5">文件名</p>
                <p className="text-text font-medium break-all">{detailMedia.filename}</p>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <p className="text-xs text-text-muted mb-0.5">大小</p>
                  <p className="text-text">{formatFileSize(detailMedia.file_size)}</p>
                </div>
                <div>
                  <p className="text-xs text-text-muted mb-0.5">类型</p>
                  <p className="text-text text-xs">{detailMedia.mime_type}</p>
                </div>
              </div>
              {detailMedia.width && detailMedia.height && (
                <div>
                  <p className="text-xs text-text-muted mb-0.5">尺寸</p>
                  <p className="text-text">{detailMedia.width} x {detailMedia.height}</p>
                </div>
              )}
              <div>
                <p className="text-xs text-text-muted mb-0.5">上传时间</p>
                <p className="text-text">{formatDate(detailMedia.created_at)}</p>
              </div>
              {detailMedia.alt_text && (
                <div>
                  <p className="text-xs text-text-muted mb-0.5">替代文本</p>
                  <p className="text-text">{detailMedia.alt_text}</p>
                </div>
              )}

              {/* Public URL */}
              <div>
                <p className="text-xs text-text-muted mb-1">公开链接</p>
                <div className="flex items-center gap-2">
                  <input
                    type="text"
                    readOnly
                    value={detailMedia.public_url}
                    className="flex-1 h-8 px-2.5 rounded-lg border border-border-light bg-bg-secondary text-xs text-text truncate focus:outline-none"
                  />
                  <button
                    onClick={() => copyUrl(detailMedia.public_url)}
                    className="shrink-0 p-1.5 rounded-lg border border-border-light hover:bg-bg-secondary transition-colors text-text-secondary"
                  >
                    {copied ? <Check size={14} className="text-green-600" /> : <Copy size={14} />}
                  </button>
                </div>
              </div>

              {/* Delete */}
              <button
                onClick={() => handleDelete(detailMedia)}
                className="w-full flex items-center justify-center gap-2 px-3 py-2 text-sm font-medium text-red-600 border border-red-200 rounded-lg hover:bg-red-50 transition-colors"
              >
                <Trash2 size={15} />
                删除文件
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
