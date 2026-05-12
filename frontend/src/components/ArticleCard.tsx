'use client';

import Link from 'next/link';
import { formatDistanceToNow } from 'date-fns';
import { zhCN } from 'date-fns/locale';
import { Heart, MessageCircle } from 'lucide-react';
import Avatar from '@/components/Avatar';
import type { Content } from '@/types';

interface ArticleCardProps {
  content: Content;
  linkPrefix?: string; // e.g. "/u/alice/posts" — defaults to ""
  assetBaseURL?: string;
}

function resolveContentImageURL(rawURL?: string, assetBaseURL?: string): string | undefined {
  if (!rawURL) return undefined;
  const value = rawURL.trim();
  if (!value) return undefined;
  if (/^(data:|blob:)/i.test(value)) return value;
  if (/^https?:\/\//i.test(value)) return value;
  if (/^\/\//.test(value)) {
    if (typeof window !== 'undefined' && window.location.protocol) {
      return `${window.location.protocol}${value}`;
    }
    return `https:${value}`;
  }

  const baseCandidates = [assetBaseURL];
  if (typeof window !== 'undefined') {
    baseCandidates.push(window.location.origin);
  }

  for (const base of baseCandidates) {
    if (!base) continue;
    try {
      return new URL(value, base).toString();
    } catch {
      continue;
    }
  }
  return value;
}

function estimateReadTime(excerpt?: string): number {
  if (!excerpt) return 1;
  const charCount = excerpt.length;
  // Rough estimate: ~400 Chinese characters per minute
  return Math.max(1, Math.ceil(charCount / 100));
}

function formatDate(dateStr?: string): string {
  if (!dateStr) return '';
  try {
    return formatDistanceToNow(new Date(dateStr), {
      addSuffix: true,
      locale: zhCN,
    });
  } catch {
    return '';
  }
}

export default function ArticleCard({ content, linkPrefix, assetBaseURL }: ArticleCardProps) {
  const {
    title,
    slug,
    excerpt,
    cover_image_url,
    author,
    published_at,
    created_at,
    categories,
    reaction_counts,
    comment_count,
  } = content;

  const date = published_at || created_at;
  const readTime = estimateReadTime(excerpt);
  const likeCount = reaction_counts?.like ?? 0;
  const comments = comment_count ?? 0;
  const coverImageSrc = resolveContentImageURL(cover_image_url, assetBaseURL);

  // Build the article link.
  // Priority: explicit linkPrefix > author-derived /u/{username}/posts/{slug}
  // Falling back to /{slug} only when author info is unavailable.
  // Using the full /u/{username}/posts/{slug} path ensures generateMetadata
  // on the target page can call /site/{username}/contents/{slug} and get the
  // real article title for browser tabs and social-sharing previews.
  const href = linkPrefix
    ? `${linkPrefix}/${slug}`
    : author?.username
      ? `/u/${author.username}/posts/${slug}`
      : `/${slug}`;

  return (
    <Link href={href} className="block group">
      <article className="py-6 flex gap-5">
        {/* Text content */}
        <div className="flex-1 min-w-0">
          {/* Author row */}
          {author && (
            <div className="flex items-center gap-2 mb-2">
              <Avatar
                src={author.avatar_url}
                name={author.display_name || author.username}
                size="sm"
                className="!w-5 !h-5"
              />
              <span className="text-sm text-text font-medium truncate">
                {author.display_name || author.username}
              </span>
              <span className="text-text-muted text-sm">·</span>
              <span className="text-sm text-text-secondary">
                {formatDate(date)}
              </span>
            </div>
          )}

          {/* Title */}
          <h2 className="font-serif font-bold text-lg sm:text-xl text-text leading-snug mb-1 group-hover:underline decoration-text/30 underline-offset-2">
            {title}
          </h2>

          {/* Excerpt */}
          {excerpt && (
            <p className="hidden sm:block text-text-secondary text-sm leading-relaxed line-clamp-2 mb-1">
              {excerpt}
            </p>
          )}

          {/* Bottom meta row */}
          <div className="flex items-center gap-3 mt-3 text-text-secondary text-xs">
            {/* Category pills */}
            {categories && categories.length > 0 && (
              <span className="inline-flex items-center px-2.5 py-0.5 rounded-full bg-bg-secondary text-text-secondary text-xs">
                {categories[0].name}
              </span>
            )}
            <span>{readTime} min read</span>
            {likeCount > 0 && (
              <span className="flex items-center gap-1">
                <Heart size={14} />
                {likeCount}
              </span>
            )}
            {comments > 0 && (
              <span className="flex items-center gap-1">
                <MessageCircle size={14} />
                {comments}
              </span>
            )}
          </div>
        </div>

        {/* Cover image */}
        {coverImageSrc && (
          <div className="hidden sm:block shrink-0">
            <img
              src={coverImageSrc}
              alt={title}
              loading="lazy"
              width={112}
              height={112}
              className="w-28 h-28 object-cover rounded-lg"
            />
          </div>
        )}
      </article>
    </Link>
  );
}
