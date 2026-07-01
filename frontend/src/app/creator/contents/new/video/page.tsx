'use client';

import { useState } from 'react';
import type { ClipboardEvent, DragEvent } from 'react';
import { useRouter } from 'next/navigation';
import { Loader2, Send, Save, Upload, Video, X } from 'lucide-react';
import { api } from '@/lib/api';
import {
  appendMarkdownBlock,
  filesFromClipboard,
  filesFromDrop,
  isImageFile,
  isSupportedMediaFile,
  isVideoFile,
  markdownForMedia,
} from '@/lib/media-input';
import type { Media } from '@/types';

export default function VideoComposer() {
  const router = useRouter();
  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const [video, setVideo] = useState<Media | null>(null);
  const [bodyMedia, setBodyMedia] = useState<Media[]>([]);
  const [uploading, setUploading] = useState(false);
  const [submitting, setSubmitting] = useState<'draft' | 'published' | null>(null);
  const [error, setError] = useState('');

  async function handleFile(file?: File) {
    if (!file) return;
    await handleFiles([file]);
  }

  async function handleFiles(files: File[]) {
    const selected = files.filter(isSupportedMediaFile);
    if (selected.length === 0) return;
    setUploading(true);
    setError('');
    try {
      let nextVideo = video;
      let nextBody = body;
      const extraMedia: Media[] = [];
      for (const file of selected) {
        const res = await api.creatorUploadMedia(file, { alt_text: title || file.name });
        const uploaded = res.data;
        if (isVideoFile(file) && !nextVideo) {
          nextVideo = uploaded;
        } else {
          nextBody = appendMarkdownBlock(nextBody, markdownForMedia(uploaded, file.name));
          extraMedia.push(uploaded);
        }
      }
      setVideo(nextVideo);
      if (extraMedia.length > 0) setBodyMedia((current) => [...current, ...extraMedia]);
      setBody(nextBody);
      if (!selected.some(isVideoFile) && selected.some(isImageFile)) {
        setError('图片已插入正文；拍视频还需要上传一个视频文件');
      }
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
      void handleFiles(files);
    }
  }

  function handleDrop(e: DragEvent<HTMLElement>) {
    const files = filesFromDrop(e);
    if (files.some(isSupportedMediaFile)) {
      e.preventDefault();
      e.stopPropagation();
      void handleFiles(files);
    }
  }

  async function submit(status: 'draft' | 'published') {
    if (!video || submitting) return;
    setSubmitting(status);
    setError('');
    try {
      const res = await api.creatorComposeContent({
        action: 'video',
        title: title.trim() || undefined,
        body,
        media_ids: [video.id],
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
          <Video size={22} />
        </div>
        <div>
          <h1 className="text-2xl font-bold text-text">拍视频</h1>
          <p className="text-sm text-text-muted">上传 mp4、webm 或 mov 视频</p>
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
          placeholder="说明或正文（可选），可粘贴图片或拖入媒体"
          className="w-full resize-none rounded-lg border border-border bg-white px-3 py-3 text-sm leading-6 text-text outline-none transition focus:border-primary"
        />

        {!video ? (
          <label
            className="flex min-h-36 cursor-pointer flex-col items-center justify-center gap-2 rounded-lg border border-dashed border-border bg-bg-secondary px-4 py-8 text-sm text-text-secondary transition hover:border-primary/50"
            onDragOver={(e) => e.preventDefault()}
            onDrop={handleDrop}
          >
            {uploading ? <Loader2 size={24} className="animate-spin" /> : <Upload size={24} />}
            <span>{uploading ? '上传中...' : '选择、拍摄、粘贴或拖入视频'}</span>
            <input
              type="file"
              accept="video/mp4,video/webm,video/quicktime"
              capture="environment"
              className="hidden"
              disabled={uploading}
              onChange={(e) => handleFile(e.target.files?.[0])}
            />
          </label>
        ) : (
          <div className="overflow-hidden rounded-lg border border-border bg-white">
            <video src={video.public_url} controls className="aspect-video w-full bg-black" />
            <div className="flex items-center justify-between gap-3 px-3 py-2">
              <div className="min-w-0 truncate text-xs text-text-muted">{video.filename}</div>
              <button
                type="button"
                onClick={() => setVideo(null)}
                className="inline-flex shrink-0 items-center gap-1 rounded-lg px-2 py-1 text-xs text-red-500 transition hover:bg-red-50"
              >
                <X size={14} />
                移除
              </button>
            </div>
          </div>
        )}

        {bodyMedia.length > 0 && (
          <div className="flex flex-wrap gap-2">
            {bodyMedia.map((item) => (
              <span key={item.id} className="rounded-full bg-bg-secondary px-2 py-1 text-xs text-text-secondary">
                已插入正文 · {item.filename}
              </span>
            ))}
          </div>
        )}

        {error && <p className="text-sm text-red-600">{error}</p>}
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            onClick={() => submit('published')}
            disabled={!video || submitting !== null}
            className="inline-flex h-10 items-center gap-2 rounded-lg bg-primary px-4 text-sm font-medium text-white transition hover:bg-primary-hover disabled:opacity-60"
          >
            {submitting === 'published' ? <Loader2 size={16} className="animate-spin" /> : <Send size={16} />}
            发布
          </button>
          <button
            type="button"
            onClick={() => submit('draft')}
            disabled={!video || submitting !== null}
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
