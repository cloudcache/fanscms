'use client';

import { useState, useEffect } from 'react';
import { useParams } from 'next/navigation';
import { api } from '@/lib/api';
import { format } from 'date-fns';
import { zhCN } from 'date-fns/locale';
import Avatar from '@/components/Avatar';
import MarkdownRenderer from '@/components/MarkdownRenderer';
import ReactionBar from '@/components/ReactionBar';
import CommentSection from '@/components/CommentSection';
import { useAuth } from '@/lib/auth-context';
import type { Content, ApiResponse } from '@/types';

function estimateReadTime(text: string): number {
  // ~400 chars/min for Chinese, ~200 words/min for English
  const chars = text.length;
  return Math.max(1, Math.ceil(chars / 400));
}

function ArticleSkeleton() {
  return (
    <div className="animate-pulse">
      {/* Cover skeleton */}
      <div className="w-full h-[400px] bg-bg-tertiary" />
      <div className="max-w-3xl mx-auto px-6 py-10">
        <div className="h-10 bg-bg-tertiary rounded w-3/4 mb-4" />
        <div className="h-5 bg-bg-tertiary rounded w-1/2 mb-8" />
        <div className="flex items-center gap-3 mb-10">
          <div className="w-10 h-10 rounded-full bg-bg-tertiary" />
          <div>
            <div className="h-4 bg-bg-tertiary rounded w-24 mb-2" />
            <div className="h-3 bg-bg-tertiary rounded w-32" />
          </div>
        </div>
        <div className="space-y-4">
          <div className="h-4 bg-bg-tertiary rounded w-full" />
          <div className="h-4 bg-bg-tertiary rounded w-full" />
          <div className="h-4 bg-bg-tertiary rounded w-5/6" />
          <div className="h-4 bg-bg-tertiary rounded w-full" />
          <div className="h-4 bg-bg-tertiary rounded w-2/3" />
        </div>
      </div>
    </div>
  );
}

function NotFound() {
  return (
    <div className="min-h-screen flex items-center justify-center">
      <div className="text-center">
        <h1 className="text-6xl font-bold text-text-muted mb-4">404</h1>
        <p className="text-lg text-text-secondary mb-6">文章未找到</p>
        <a
          href="/"
          className="inline-flex items-center px-6 py-2.5 bg-primary text-white rounded-full font-medium text-sm hover:bg-primary-hover transition-colors"
        >
          返回首页
        </a>
      </div>
    </div>
  );
}

export default function ArticlePage() {
  const params = useParams();
  const slug = params.slug as string;
  const { isLoggedIn, user } = useAuth();

  const [content, setContent] = useState<Content | null>(null);
  const [markdown, setMarkdown] = useState<string>('');
  const [loading, setLoading] = useState(true);
  const [notFound, setNotFound] = useState(false);
  const [isFollowing, setIsFollowing] = useState(false);
  const [followLoading, setFollowLoading] = useState(false);

  useEffect(() => {
    if (!slug) return;

    const fetchData = async () => {
      setLoading(true);
      try {
        const [metaRes, mdRes] = await Promise.all([
          api.getContent(slug) as Promise<ApiResponse<Content>>,
          api.getContentMarkdown(slug) as Promise<ApiResponse<{ content: string }>>,
        ]);
        setContent(metaRes.data);
        setMarkdown(mdRes.data?.content ?? '');
        // Set page title for sharing
        if (metaRes.data?.title) {
          document.title = metaRes.data.title;
        }
      } catch (err: any) {
        if (err?.code === 404 || err?.code === 40400) {
          setNotFound(true);
        }
      } finally {
        setLoading(false);
      }
    };

    fetchData();
  }, [slug]);

  // Check follow status once content and auth are both ready
  useEffect(() => {
    if (!isLoggedIn || !content?.author?.id) return;
    // Don't show follow button for own content
    if (user?.id === content.author.id) return;
    api.isFollowing(String(content.author.id))
      .then((res: any) => setIsFollowing(res.data?.following ?? false))
      .catch(() => {});
  }, [isLoggedIn, content?.author?.id, user?.id]);

  const handleFollow = async () => {
    if (!isLoggedIn || !content?.author?.id || followLoading) return;
    setFollowLoading(true);
    try {
      if (isFollowing) {
        await api.unfollowUser(String(content.author.id));
        setIsFollowing(false);
      } else {
        await api.followUser(String(content.author.id));
        setIsFollowing(true);
      }
    } catch {
      // silent
    } finally {
      setFollowLoading(false);
    }
  };

  if (loading) return <ArticleSkeleton />;
  if (notFound || !content) return <NotFound />;

  const publishedDate = content.published_at || content.created_at;
  const readTime = estimateReadTime(markdown);

  return (
    <article className="min-h-screen bg-bg">
      {/* Cover image */}
      {content.cover_image_url && (
        <div className="relative w-full h-[420px] md:h-[520px]">
          <img
            src={content.cover_image_url}
            alt={content.title}
            className="w-full h-full object-cover"
          />
          <div className="absolute inset-0 bg-gradient-to-t from-black/60 via-black/20 to-transparent" />
        </div>
      )}

      <div className="max-w-3xl mx-auto px-6">
        {/* Article header */}
        <header className={content.cover_image_url ? '-mt-32 relative z-10' : 'pt-10'}>
          <h1
            className={`font-serif font-bold leading-tight tracking-tight mb-4 ${
              content.cover_image_url
                ? 'text-3xl md:text-[2.75rem] text-white drop-shadow-lg'
                : 'text-3xl md:text-[2.75rem] text-text'
            }`}
          >
            {content.title}
          </h1>

          {content.excerpt && (
            <p
              className={`text-lg leading-relaxed mb-6 ${
                content.cover_image_url
                  ? 'text-white/80'
                  : 'text-text-secondary'
              }`}
            >
              {content.excerpt}
            </p>
          )}

          {/* Author info */}
          <div className={`flex items-center gap-3 ${content.cover_image_url ? 'mb-10' : 'mb-8 mt-6'}`}>
            <Avatar
              src={content.author?.avatar_url}
              name={content.author?.display_name || content.author?.username}
              size="md"
            />
            <div>
              <p className={`text-sm font-semibold ${content.cover_image_url ? 'text-white' : 'text-text'}`}>
                {content.author?.display_name || content.author?.username}
              </p>
              <p className={`text-xs ${content.cover_image_url ? 'text-white/70' : 'text-text-muted'}`}>
                {publishedDate &&
                  format(new Date(publishedDate), 'yyyy年M月d日', { locale: zhCN })}
                {' \u00b7 '}
                {readTime} 分钟阅读
              </p>
            </div>
          </div>
        </header>

        {/* Article body */}
        <div className="mb-10">
          <MarkdownRenderer content={markdown} />
        </div>

        {/* Tags */}
        {content.tags && content.tags.length > 0 && (
          <div className="flex flex-wrap gap-2 mb-8">
            {content.tags.map((tag) => (
              <span
                key={tag.id}
                className="px-3 py-1 bg-bg-secondary text-text-secondary text-sm rounded-full border border-border hover:bg-bg-tertiary transition-colors cursor-pointer"
              >
                {tag.name}
              </span>
            ))}
          </div>
        )}

        {/* Reaction bar */}
        <ReactionBar
          slug={slug}
          title={content.title}
          initialLikes={content.reaction_counts?.like ?? 0}
          initialDislikes={content.reaction_counts?.dislike ?? 0}
        />

        {/* Divider */}
        <hr className="border-border my-10" />

        {/* Author card */}
        {content.author && (
          <div className="flex items-start gap-4 p-6 bg-bg-secondary rounded-xl mb-10">
            <Avatar
              src={content.author.avatar_url}
              name={content.author.display_name || content.author.username}
              size="lg"
            />
            <div className="flex-1 min-w-0">
              <div className="flex items-center justify-between mb-1">
                <h3 className="text-base font-semibold text-text">
                  {content.author.display_name || content.author.username}
                </h3>
                {isLoggedIn && user?.id !== content.author.id && (
                  <button
                    onClick={handleFollow}
                    disabled={followLoading}
                    className={`px-4 py-1.5 text-sm font-medium rounded-full transition-colors disabled:opacity-50 ${
                      isFollowing
                        ? 'bg-bg-secondary text-text-secondary border border-border hover:bg-bg-tertiary'
                        : 'bg-primary text-white hover:bg-primary-hover'
                    }`}
                  >
                    {followLoading ? '...' : isFollowing ? '已关注' : '关注'}
                  </button>
                )}
              </div>
              <p className="text-sm text-text-secondary line-clamp-2">
                @{content.author.username}
              </p>
            </div>
          </div>
        )}

        {/* Comments */}
        <CommentSection slug={slug} commentCount={content.comment_count} />

        {/* Bottom padding */}
        <div className="h-20" />
      </div>
    </article>
  );
}
