'use client';

import { useState, useRef, useEffect } from 'react';
import { useRouter } from 'next/navigation';
import { api } from '@/lib/api';
import type { ApiResponse } from '@/types';
import { PenLine, ArrowRight } from 'lucide-react';

// ── Quick-create page ─────────────────────────────────────────────────────────
//
// Goal: get the creator into the editor in ONE click.
// Enter a title → press Enter or click "开始写作" → content is created as a
// draft → immediately redirected to the editor.
//
// All other metadata (excerpt, cover, categories, tags, visibility, paid tier)
// is handled inside the editor's right-hand sidebar — no need to fill them out
// before you've written a single word.

export default function CreatorNewContentPage() {
  const router = useRouter();
  const [title, setTitle] = useState('');
  const [type, setType] = useState('post');
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState('');
  const titleRef = useRef<HTMLInputElement>(null);

  // Autofocus title on mount
  useEffect(() => {
    titleRef.current?.focus();
  }, []);

  const handleCreate = async () => {
    const trimmed = title.trim() || '未命名文章';
    setCreating(true);
    setError('');
    try {
      const res = (await api.creatorCreateContent({
        title: trimmed,
        type,
        visibility: 'public',
      })) as ApiResponse<{ id: string }>;
      const newId = res.data?.id;
      if (newId) {
        router.push(`/creator/contents/${newId}/edit`);
      } else {
        router.push('/creator/contents');
      }
    } catch (err: unknown) {
      setCreating(false);
      setError(err instanceof Error ? err.message : '创建失败，请重试');
    }
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter') handleCreate();
  };

  return (
    <div className="max-w-2xl mx-auto mt-16 px-4">
      {/* Icon */}
      <div className="flex justify-center mb-6">
        <div className="w-14 h-14 rounded-2xl bg-primary/10 flex items-center justify-center">
          <PenLine size={28} className="text-primary" />
        </div>
      </div>

      {/* Heading */}
      <h1 className="text-2xl font-bold text-text text-center mb-2">开始写作</h1>
      <p className="text-sm text-text-muted text-center mb-8">
        给文章起个名字，其他信息可以在编辑器里随时填写
      </p>

      {/* Title input */}
      <div className="bg-white rounded-xl border border-border p-6 space-y-4">
        <div>
          <input
            ref={titleRef}
            type="text"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            onKeyDown={handleKeyDown}
            placeholder="文章标题（可留空，后续在编辑器修改）"
            disabled={creating}
            className="w-full h-14 px-4 text-lg font-medium text-text placeholder:text-text-muted bg-bg-secondary rounded-lg border border-transparent focus:border-primary focus:bg-white outline-none transition-colors disabled:opacity-50"
          />
        </div>

        {/* Type selector — minimal, not prominent */}
        <div className="flex items-center gap-3">
          <span className="text-sm text-text-muted shrink-0">内容类型</span>
          <div className="flex gap-2">
            {[
              { value: 'post', label: '博文' },
              { value: 'article', label: '文章' },
              { value: 'page', label: '页面' },
            ].map((opt) => (
              <button
                key={opt.value}
                type="button"
                onClick={() => setType(opt.value)}
                className={`px-3 py-1 rounded-full text-xs font-medium border transition-colors ${
                  type === opt.value
                    ? 'bg-primary text-white border-primary'
                    : 'bg-white text-text-secondary border-border hover:border-primary hover:text-primary'
                }`}
              >
                {opt.label}
              </button>
            ))}
          </div>
        </div>

        {error && (
          <p className="text-sm text-red-600">{error}</p>
        )}

        {/* CTA */}
        <button
          onClick={handleCreate}
          disabled={creating}
          className="w-full flex items-center justify-center gap-2 h-12 bg-primary text-white text-base font-semibold rounded-lg hover:bg-primary-hover disabled:opacity-60 transition-colors"
        >
          {creating ? (
            <>
              <span className="w-4 h-4 border-2 border-white border-t-transparent rounded-full animate-spin" />
              创建中…
            </>
          ) : (
            <>
              开始写作
              <ArrowRight size={18} />
            </>
          )}
        </button>
      </div>

      <p className="text-center text-xs text-text-muted mt-4">
        按 <kbd className="px-1.5 py-0.5 rounded border border-border text-text-secondary font-mono text-xs">Enter</kbd> 快速开始
      </p>
    </div>
  );
}
