'use client';

import { useState } from 'react';
import type { ClipboardEvent, DragEvent } from 'react';
import { useRouter } from 'next/navigation';
import { Loader2, MessageSquareText, Send, Save, Upload, X } from 'lucide-react';
import { api } from '@/lib/api';
import {
  appendMarkdownBlock,
  countTextPostRunes,
  filesFromClipboard,
  filesFromDrop,
  isSupportedMediaFile,
  markdownForMedia,
} from '@/lib/media-input';
import type { Media } from '@/types';

const MAX_POST_CHARS = 280;

export default function TextPostComposer() {
  const router = useRouter();
  const [body, setBody] = useState('');
  const [title, setTitle] = useState('');
  const [media, setMedia] = useState<Media[]>([]);
  const [uploading, setUploading] = useState(false);
  const [submitting, setSubmitting] = useState<'draft' | 'published' | null>(null);
  const [error, setError] = useState('');
  const count = countTextPostRunes(body);
  const overLimit = count > MAX_POST_CHARS;

  async function uploadAndInsert(files: File[]) {
    const mediaFiles = files.filter(isSupportedMediaFile);
    if (mediaFiles.length === 0) return;
    setUploading(true);
    setError('');
    try {
      const uploaded: Media[] = [];
      let nextBody = body;
      for (const file of mediaFiles) {
        const res = await api.creatorUploadMedia(file, { alt_text: title || file.name });
        uploaded.push(res.data);
        nextBody = appendMarkdownBlock(nextBody, markdownForMedia(res.data, file.name));
      }
      setMedia((current) => [...current, ...uploaded]);
      setBody(nextBody);
    } catch (err) {
      setError(err instanceof Error ? err.message : '上传媒体失败');
    } finally {
      setUploading(false);
    }
  }

  function handlePaste(e: ClipboardEvent<HTMLElement>) {
    const files = filesFromClipboard(e);
    if (files.some(isSupportedMediaFile)) {
      e.preventDefault();
      e.stopPropagation();
      void uploadAndInsert(files);
    }
  }

  function handleDrop(e: DragEvent<HTMLElement>) {
    const files = filesFromDrop(e);
    if (files.some(isSupportedMediaFile)) {
      e.preventDefault();
      e.stopPropagation();
      void uploadAndInsert(files);
    }
  }

  async function submit(status: 'draft' | 'published') {
    if (!body.trim() || overLimit || submitting) return;
    setSubmitting(status);
    setError('');
    try {
      const res = await api.creatorComposeContent({
        action: 'text_post',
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
    <div className="max-w-2xl">
      <div className="mb-6 flex items-center gap-3">
        <div className="flex h-11 w-11 items-center justify-center rounded-lg bg-primary/10 text-primary">
          <MessageSquareText size={22} />
        </div>
        <div>
          <h1 className="text-2xl font-bold text-text">发帖子</h1>
          <p className="text-sm text-text-muted">280 字以内，适合快速更新</p>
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
        <div>
          <textarea
            value={body}
            onChange={(e) => setBody(e.target.value)}
            onPaste={handlePaste}
            rows={8}
            placeholder="写点什么... 可粘贴或拖入图片/视频"
            className="w-full resize-none rounded-lg border border-border bg-white px-3 py-3 text-sm leading-6 text-text outline-none transition focus:border-primary"
          />
          <div className="mt-2 flex items-center justify-between gap-3 text-xs">
            <div className="flex items-center gap-1 text-text-muted">
              {uploading ? <Loader2 size={13} className="animate-spin" /> : <Upload size={13} />}
              <span>{uploading ? '媒体上传中...' : '支持粘贴/拖拽图片或视频'}</span>
            </div>
            <div className={overLimit ? 'text-red-600' : 'text-text-muted'}>
              {count}/{MAX_POST_CHARS}
            </div>
          </div>
        </div>
        {media.length > 0 && (
          <div className="flex flex-wrap gap-2">
            {media.map((item) => (
              <span key={item.id} className="inline-flex items-center gap-1 rounded-full bg-bg-secondary px-2 py-1 text-xs text-text-secondary">
                {item.mime_type.startsWith('video/') ? '视频' : '图片'} · {item.filename}
                <button
                  type="button"
                  onClick={() => setMedia((current) => current.filter((m) => m.id !== item.id))}
                  className="rounded-full p-0.5 text-text-muted hover:bg-white hover:text-red-500"
                  title="取消关联"
                >
                  <X size={12} />
                </button>
              </span>
            ))}
          </div>
        )}
        {error && <p className="text-sm text-red-600">{error}</p>}
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            onClick={() => submit('published')}
            disabled={!body.trim() || overLimit || submitting !== null}
            className="inline-flex h-10 items-center gap-2 rounded-lg bg-primary px-4 text-sm font-medium text-white transition hover:bg-primary-hover disabled:opacity-60"
          >
            {submitting === 'published' ? <Loader2 size={16} className="animate-spin" /> : <Send size={16} />}
            发布
          </button>
          <button
            type="button"
            onClick={() => submit('draft')}
            disabled={!body.trim() || overLimit || submitting !== null}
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
