'use client';

import { useState, useEffect } from 'react';
import { useParams } from 'next/navigation';
import Link from 'next/link';
import { api } from '@/lib/api';
import type { Content, ApiResponse } from '@/types';
import MarkdownRenderer from '@/components/MarkdownRenderer';
import ReactionBar from '@/components/ReactionBar';
import { ArrowLeft, Calendar, Clock, Tag } from 'lucide-react';

interface SiteInfo {
  id: number;
  slug: string;
  name: string;
  settings?: string;
}

interface NavigationItem {
  label: string;
  url: string;
}

export default function SitePostPage() {
  const params = useParams();
  const username = params.username as string;
  const slug = params.slug as string;

  const [content, setContent] = useState<Content | null>(null);
  const [site, setSite] = useState<SiteInfo | null>(null);
  const [markdown, setMarkdown] = useState('');
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    async function fetchContent() {
      try {
        const [contentRes, markdownRes, siteRes] = await Promise.all([
          api.getPublicSiteContent(username, slug) as Promise<ApiResponse<Content>>,
          api.getPublicSiteContentMarkdown(username, slug) as Promise<ApiResponse<{ content: string }>>,
          api.getPublicSite(username) as Promise<ApiResponse<SiteInfo>>,
        ]);
        setContent(contentRes.data);
        setMarkdown(markdownRes.data?.content || '');
        setSite(siteRes.data || null);
        // Set page title for share / browser tab
        if (contentRes.data?.title) {
          document.title = contentRes.data.title;
        }
      } catch (err) {
        console.error('Failed to load content:', err);
      } finally {
        setLoading(false);
      }
    }
    fetchContent();
  }, [slug, username]);

  const navigation = parseNavigation(site?.settings);

  if (loading) {
    return (
      <div className="min-h-screen bg-bg pt-14">
        <div className="max-w-3xl mx-auto px-4 py-12">
          <div className="animate-pulse">
            <div className="h-8 w-3/4 bg-bg-tertiary rounded mb-4" />
            <div className="h-4 w-1/4 bg-bg-tertiary rounded mb-8" />
            <div className="space-y-3">
              {[...Array(8)].map((_, i) => (
                <div key={i} className="h-4 bg-bg-tertiary rounded" style={{ width: `${70 + Math.random() * 30}%` }} />
              ))}
            </div>
          </div>
        </div>
      </div>
    );
  }

  if (!content) {
    return (
      <div className="min-h-screen bg-bg pt-14">
        <div className="max-w-3xl mx-auto px-4 py-20 text-center">
          <h1 className="text-xl font-bold text-text mb-2">文章不存在</h1>
          <p className="text-text-secondary mb-4">该文章可能已被删除或地址有误。</p>
          <Link href={`/u/${username}`} className="text-primary hover:underline text-sm">
            返回主页
          </Link>
        </div>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-bg pt-14">
      <article className="max-w-3xl mx-auto px-4 py-12">
        {/* Back link */}
        <Link
          href={`/u/${username}`}
          className="inline-flex items-center gap-1.5 text-sm text-text-secondary hover:text-primary mb-6 transition-colors"
        >
          <ArrowLeft size={14} />
          返回
        </Link>

        {/* Cover image */}
        {content.cover_image_url && (
          <div className="mb-8 rounded-xl overflow-hidden">
            <img
              src={content.cover_image_url}
              alt={content.title}
              className="w-full h-auto max-h-[400px] object-cover"
            />
          </div>
        )}

        {/* Title */}
        <h1 className="text-3xl font-bold text-text mb-4 leading-tight">{content.title}</h1>

        {navigation.length > 0 && (
          <nav className="flex flex-wrap items-center gap-3 text-sm mb-5">
            {navigation.map((item, idx) => (
              <Link
                key={`${item.url}-${idx}`}
                href={item.url}
                className="text-primary hover:underline"
              >
                {item.label}
              </Link>
            ))}
          </nav>
        )}

        {/* Meta */}
        <div className="flex flex-wrap items-center gap-4 text-sm text-text-secondary mb-8 pb-6 border-b border-border-light">
          <span className="flex items-center gap-1">
            <Calendar size={14} />
            {new Date(content.published_at || content.created_at).toLocaleDateString('zh-CN')}
          </span>
          {content.reading_time && (
            <span className="flex items-center gap-1">
              <Clock size={14} />
              {content.reading_time} 分钟阅读
            </span>
          )}
          {content.tags && content.tags.length > 0 && (
            <div className="flex items-center gap-1.5">
              <Tag size={14} />
              {content.tags.map((tag) => (
                <Link
                  key={tag.id}
                  href={`/u/${username}/tags/${tag.slug}`}
                  className="text-primary hover:underline"
                >
                  {tag.name}
                </Link>
              ))}
            </div>
          )}
        </div>

        {/* Body */}
        <div className="prose prose-lg max-w-none">
          <MarkdownRenderer content={markdown || content.excerpt || ''} />
        </div>

        {/* Reaction bar */}
        <div className="mt-10">
          <ReactionBar
            slug={slug}
            title={content.title}
            initialLikes={content.reaction_counts?.like ?? 0}
            initialDislikes={content.reaction_counts?.dislike ?? 0}
          />
        </div>
      </article>
    </div>
  );
}

function parseNavigation(settings?: string): NavigationItem[] {
  if (!settings) return [];
  try {
    const parsed = JSON.parse(settings) as { navigation?: NavigationItem[] };
    if (!Array.isArray(parsed.navigation)) return [];
    return parsed.navigation.filter((i) => i && i.label && i.url);
  } catch {
    return [];
  }
}
