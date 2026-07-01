'use client';

import { useEffect, useRef, useState } from 'react';
import { useRouter } from 'next/navigation';
import { ArrowRight, FileText } from 'lucide-react';
import { api } from '@/lib/api';
import type { ApiResponse, Content } from '@/types';

export default function NewArticlePage() {
  const router = useRouter();
  const titleRef = useRef<HTMLInputElement>(null);
  const [title, setTitle] = useState('');
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    titleRef.current?.focus();
  }, []);

  async function handleCreate() {
    setCreating(true);
    setError('');
    try {
      const res = (await api.creatorCreateContent({
        title: title.trim() || '未命名文章',
        type: 'page',
        content_kind: 'article',
        visibility: 'public',
      })) as ApiResponse<Content>;
      router.push(res.data?.id ? `/creator/contents/${res.data.id}/edit` : '/creator/contents');
    } catch (err) {
      setCreating(false);
      setError(err instanceof Error ? err.message : '创建失败，请重试');
    }
  }

  return (
    <div className="max-w-2xl">
      <div className="mb-6 flex items-center gap-3">
        <div className="flex h-11 w-11 items-center justify-center rounded-lg bg-primary/10 text-primary">
          <FileText size={22} />
        </div>
        <div>
          <h1 className="text-2xl font-bold text-text">写文章</h1>
          <p className="text-sm text-text-muted">创建后进入完整编辑器</p>
        </div>
      </div>

      <div className="space-y-4 rounded-xl border border-border bg-white p-5">
        <input
          ref={titleRef}
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && handleCreate()}
          disabled={creating}
          placeholder="文章标题（可留空）"
          className="h-12 w-full rounded-lg border border-border bg-white px-3 text-base font-medium text-text outline-none transition focus:border-primary disabled:opacity-60"
        />
        {error && <p className="text-sm text-red-600">{error}</p>}
        <button
          type="button"
          onClick={handleCreate}
          disabled={creating}
          className="inline-flex h-10 items-center gap-2 rounded-lg bg-primary px-4 text-sm font-medium text-white transition hover:bg-primary-hover disabled:opacity-60"
        >
          {creating ? '创建中...' : '进入编辑器'}
          <ArrowRight size={16} />
        </button>
      </div>
    </div>
  );
}
