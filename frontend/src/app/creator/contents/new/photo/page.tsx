'use client';

import { useState } from 'react';
import type { ClipboardEvent, DragEvent } from 'react';
import { useRouter } from 'next/navigation';
import { ArrowDown, ArrowUp, Image, Loader2, Send, Save, Upload, X } from 'lucide-react';
import { api } from '@/lib/api';
import { filesFromClipboard, filesFromDrop, isImageFile, isSupportedMediaFile } from '@/lib/media-input';
import type { Media } from '@/types';

export default function PhotoComposer() {
  const router = useRouter();
  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const [media, setMedia] = useState<Media[]>([]);
  const [uploading, setUploading] = useState(false);
  const [submitting, setSubmitting] = useState<'draft' | 'published' | null>(null);
  const [error, setError] = useState('');

  async function handleFiles(files: FileList | File[] | null) {
    if (!files || files.length === 0) return;
    const selected = Array.from(files);
    const images = selected.filter(isImageFile);
    if (images.length === 0) {
      if (selected.some(isSupportedMediaFile)) setError('晒照片只支持图片文件');
      return;
    }
    setUploading(true);
    setError('');
    try {
      const uploaded: Media[] = [];
      for (const file of images) {
        const res = await api.creatorUploadMedia(file, { alt_text: title || file.name });
        uploaded.push(res.data);
      }
      setMedia((current) => [...current, ...uploaded]);
      if (images.length !== selected.length) {
        setError('已上传图片；非图片文件已忽略');
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '上传图片失败');
    } finally {
      setUploading(false);
    }
  }

  function move(index: number, direction: -1 | 1) {
    setMedia((current) => {
      const next = [...current];
      const target = index + direction;
      if (target < 0 || target >= next.length) return current;
      [next[index], next[target]] = [next[target], next[index]];
      return next;
    });
  }

  function handlePaste(e: ClipboardEvent<HTMLElement>) {
    const files = filesFromClipboard(e);
    if (files.length > 0) {
      e.preventDefault();
      e.stopPropagation();
      void handleFiles(files);
    }
  }

  function handleDrop(e: DragEvent<HTMLElement>) {
    const files = filesFromDrop(e);
    if (files.length > 0) {
      e.preventDefault();
      e.stopPropagation();
      void handleFiles(files);
    }
  }

  async function submit(status: 'draft' | 'published') {
    if (media.length === 0 || submitting) return;
    setSubmitting(status);
    setError('');
    try {
      const res = await api.creatorComposeContent({
        action: 'photo',
        title: title.trim() || undefined,
        body,
        media_ids: media.map((item) => item.id),
        status,
        visibility: 'public',
      });
      const editURL = res.data?.edit_url || (res.data?.content?.id ? `/creator/contents/${res.data.content.id}/edit` : '/creator/contents');
      router.push(editURL);
    } catch (err) {
      setError(err instanceof Error ? err.message : '发布失败，请重试');
      setSubmitting(null);
    }
  }

  return (
    <div className="max-w-3xl">
      <div className="mb-6 flex items-center gap-3">
        <div className="flex h-11 w-11 items-center justify-center rounded-lg bg-primary/10 text-primary">
          <Image size={22} />
        </div>
        <div>
          <h1 className="text-2xl font-bold text-text">晒照片</h1>
          <p className="text-sm text-text-muted">上传图片或图集并发布</p>
        </div>
      </div>

      <div
        className="space-y-4 rounded-xl border border-border bg-white p-5"
        onPaste={handlePaste}
        onDragOver={(e) => e.preventDefault()}
        onDrop={handleDrop}
      >
        <input
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          placeholder="标题（可选）"
          className="h-10 w-full rounded-lg border border-border bg-white px-3 text-sm text-text outline-none transition focus:border-primary"
        />
        <textarea
          value={body}
          onChange={(e) => setBody(e.target.value)}
          onPaste={handlePaste}
          rows={4}
          placeholder="说明或正文（可选），也可以粘贴图片"
          className="w-full resize-none rounded-lg border border-border bg-white px-3 py-3 text-sm leading-6 text-text outline-none transition focus:border-primary"
        />

        <label
          className="flex min-h-28 cursor-pointer flex-col items-center justify-center gap-2 rounded-lg border border-dashed border-border bg-bg-secondary px-4 py-6 text-sm text-text-secondary transition hover:border-primary/50"
          onDragOver={(e) => e.preventDefault()}
          onDrop={handleDrop}
        >
          {uploading ? <Loader2 size={22} className="animate-spin" /> : <Upload size={22} />}
          <span>{uploading ? '上传中...' : '选择、粘贴或拖入图片'}</span>
          <input
            type="file"
            accept="image/*"
            multiple
            className="hidden"
            disabled={uploading}
            onChange={(e) => handleFiles(e.target.files)}
          />
        </label>

        {media.length > 0 && (
          <div className="grid gap-3 sm:grid-cols-2">
            {media.map((item, index) => (
              <div key={item.id} className="overflow-hidden rounded-lg border border-border bg-white">
                <img src={item.public_url} alt={item.alt_text || item.filename} className="aspect-video w-full object-cover" />
                <div className="flex items-center justify-between gap-2 px-3 py-2">
                  <div className="min-w-0 truncate text-xs text-text-muted">{item.filename}</div>
                  <div className="flex shrink-0 items-center gap-1">
                    <button type="button" onClick={() => move(index, -1)} className="rounded p-1 text-text-muted hover:bg-bg-secondary" title="上移">
                      <ArrowUp size={14} />
                    </button>
                    <button type="button" onClick={() => move(index, 1)} className="rounded p-1 text-text-muted hover:bg-bg-secondary" title="下移">
                      <ArrowDown size={14} />
                    </button>
                    <button type="button" onClick={() => setMedia((current) => current.filter((m) => m.id !== item.id))} className="rounded p-1 text-red-500 hover:bg-red-50" title="移除">
                      <X size={14} />
                    </button>
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}

        {error && <p className="text-sm text-red-600">{error}</p>}
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            onClick={() => submit('published')}
            disabled={media.length === 0 || submitting !== null}
            className="inline-flex h-10 items-center gap-2 rounded-lg bg-primary px-4 text-sm font-medium text-white transition hover:bg-primary-hover disabled:opacity-60"
          >
            {submitting === 'published' ? <Loader2 size={16} className="animate-spin" /> : <Send size={16} />}
            发布
          </button>
          <button
            type="button"
            onClick={() => submit('draft')}
            disabled={media.length === 0 || submitting !== null}
            className="inline-flex h-10 items-center gap-2 rounded-lg border border-border px-4 text-sm font-medium text-text-secondary transition hover:bg-bg-secondary disabled:opacity-60"
          >
            {submitting === 'draft' ? <Loader2 size={16} className="animate-spin" /> : <Save size={16} />}
            保存草稿
          </button>
        </div>
      </div>
    </div>
  );
}
