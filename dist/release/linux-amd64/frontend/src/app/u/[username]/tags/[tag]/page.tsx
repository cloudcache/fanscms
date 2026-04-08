'use client';

import { useState, useEffect } from 'react';
import { useParams } from 'next/navigation';
import Link from 'next/link';
import { api } from '@/lib/api';
import type { Content, ApiResponse } from '@/types';
import ArticleCard from '@/components/ArticleCard';
import { ArrowLeft, Tag, FileText } from 'lucide-react';

export default function SiteTagPage() {
  const params = useParams();
  const username = params.username as string;
  const tag = decodeURIComponent(params.tag as string);

  const [contents, setContents] = useState<Content[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    async function fetchTagContents() {
      try {
        // Use public search with tag filter
        const res = (await api.getContents({ tag, per_page: '50' })) as ApiResponse<Content[]>;
        setContents(res.data || []);
      } catch (err) {
        console.error('Failed to load tag contents:', err);
      } finally {
        setLoading(false);
      }
    }
    fetchTagContents();
  }, [tag]);

  return (
    <div className="min-h-screen bg-bg pt-14">
      <div className="max-w-3xl mx-auto px-4 py-12">
        {/* Back link */}
        <Link
          href={`/u/${username}`}
          className="inline-flex items-center gap-1.5 text-sm text-text-secondary hover:text-primary mb-6 transition-colors"
        >
          <ArrowLeft size={14} />
          返回
        </Link>

        {/* Tag header */}
        <div className="flex items-center gap-2 mb-8">
          <Tag size={20} className="text-primary" />
          <h1 className="text-2xl font-bold text-text">{tag}</h1>
          <span className="text-sm text-text-muted ml-2">
            {loading ? '...' : `${contents.length} 篇文章`}
          </span>
        </div>

        {/* Content list */}
        {loading ? (
          <div className="space-y-6">
            {[...Array(3)].map((_, i) => (
              <div key={i} className="py-6 border-b border-border-light animate-pulse">
                <div className="h-5 w-3/4 bg-bg-tertiary rounded mb-2" />
                <div className="h-4 w-full bg-bg-tertiary rounded mb-1" />
                <div className="h-4 w-2/3 bg-bg-tertiary rounded" />
              </div>
            ))}
          </div>
        ) : contents.length === 0 ? (
          <div className="py-16 text-center">
            <FileText size={32} className="mx-auto text-text-muted mb-2" />
            <p className="text-sm text-text-muted">该标签下暂无文章</p>
          </div>
        ) : (
          <div className="divide-y divide-border-light">
            {contents.map((content) => (
              <ArticleCard key={content.id} content={content} />
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
