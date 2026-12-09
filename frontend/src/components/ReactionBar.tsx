'use client';

import { useState, useEffect } from 'react';
import { Heart, ThumbsDown, Share2, Bookmark, Check } from 'lucide-react';
import { api } from '@/lib/api';
import { useAuth } from '@/lib/auth-context';

interface ReactionBarProps {
  slug: string;
  title?: string;
  initialLikes?: number;
  initialDislikes?: number;
}

export default function ReactionBar({ slug, title, initialLikes = 0, initialDislikes = 0 }: ReactionBarProps) {
  const { isLoggedIn } = useAuth();
  const [likes, setLikes] = useState(initialLikes);
  const [dislikes, setDislikes] = useState(initialDislikes);
  const [myReaction, setMyReaction] = useState<'like' | 'dislike' | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!isLoggedIn) return;
    api.getMyReaction(slug).then((res: any) => {
      // Backend returns {type: "like"|"dislike"|null}
      setMyReaction(res.data?.type ?? null);
    }).catch(() => {});
  }, [slug, isLoggedIn]);

  const handleReaction = async (type: 'like' | 'dislike') => {
    if (!isLoggedIn || isSubmitting) return;

    // Optimistic update
    const prev = myReaction;
    if (prev === type) {
      setMyReaction(null);
      if (type === 'like') setLikes((v) => Math.max(0, v - 1));
      else setDislikes((v) => Math.max(0, v - 1));
    } else {
      if (prev === 'like') setLikes((v) => Math.max(0, v - 1));
      if (prev === 'dislike') setDislikes((v) => Math.max(0, v - 1));
      setMyReaction(type);
      if (type === 'like') setLikes((v) => v + 1);
      else setDislikes((v) => v + 1);
    }

    setIsSubmitting(true);
    try {
      const res: any = await api.toggleReaction(slug, type);
      // Sync authoritative counts from server
      // Backend returns {my_reaction, reaction_counts:{like,dislike}}
      if (res.data?.reaction_counts) {
        setLikes(res.data.reaction_counts.like ?? 0);
        setDislikes(res.data.reaction_counts.dislike ?? 0);
      }
      if (res.data?.my_reaction !== undefined) {
        setMyReaction(res.data.my_reaction ?? null);
      }
    } catch {
      // Revert optimistic update on error
      setMyReaction(prev);
      if (prev === type) {
        if (type === 'like') setLikes((v) => v + 1);
        else setDislikes((v) => v + 1);
      } else {
        if (prev === 'like') setLikes((v) => v + 1);
        if (prev === 'dislike') setDislikes((v) => v + 1);
        if (type === 'like') setLikes((v) => Math.max(0, v - 1));
        else setDislikes((v) => Math.max(0, v - 1));
      }
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleShare = async () => {
    const shareTitle = title || (typeof document !== 'undefined' ? document.title : '');
    const url = typeof window !== 'undefined' ? window.location.href : '';
    if (typeof navigator !== 'undefined' && navigator.share) {
      try {
        await navigator.share({ title: shareTitle, url });
        return;
      } catch (e: any) {
        // User cancelled share — don't fall through to clipboard
        if (e?.name === 'AbortError') return;
      }
    }
    // Fallback: copy link to clipboard
    try {
      await navigator.clipboard?.writeText(url);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {}
  };

  return (
    <div className="sticky bottom-6 z-10 flex justify-center">
      <div className="flex items-center gap-1 bg-white border border-border rounded-full px-4 py-2 shadow-lg">
        {/* Like */}
        <button
          onClick={() => handleReaction('like')}
          disabled={!isLoggedIn}
          className="flex items-center gap-1.5 px-3 py-1.5 rounded-full hover:bg-bg-secondary transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
          title={isLoggedIn ? undefined : '请先登录'}
        >
          <Heart
            className={`w-5 h-5 transition-colors ${
              myReaction === 'like' ? 'fill-red-500 text-red-500' : 'text-text-secondary'
            }`}
          />
          {likes > 0 && (
            <span className={`text-sm font-medium ${myReaction === 'like' ? 'text-red-500' : 'text-text-secondary'}`}>
              {likes}
            </span>
          )}
        </button>

        <div className="w-px h-5 bg-border" />

        {/* Dislike */}
        <button
          onClick={() => handleReaction('dislike')}
          disabled={!isLoggedIn}
          className="flex items-center gap-1.5 px-3 py-1.5 rounded-full hover:bg-bg-secondary transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
          title={isLoggedIn ? undefined : '请先登录'}
        >
          <ThumbsDown
            className={`w-5 h-5 transition-colors ${
              myReaction === 'dislike' ? 'fill-text text-text' : 'text-text-secondary'
            }`}
          />
          {dislikes > 0 && (
            <span className={`text-sm font-medium ${myReaction === 'dislike' ? 'text-text' : 'text-text-secondary'}`}>
              {dislikes}
            </span>
          )}
        </button>

        <div className="w-px h-5 bg-border" />

        {/* Share */}
        <button
          onClick={handleShare}
          className="flex items-center gap-1.5 px-3 py-1.5 rounded-full hover:bg-bg-secondary transition-colors text-text-secondary"
          title={copied ? '链接已复制' : '分享'}
        >
          {copied ? <Check className="w-5 h-5 text-green-500" /> : <Share2 className="w-5 h-5" />}
        </button>

        <div className="w-px h-5 bg-border" />

        {/* Bookmark (placeholder) */}
        <button
          className="flex items-center gap-1.5 px-3 py-1.5 rounded-full hover:bg-bg-secondary transition-colors text-text-secondary"
        >
          <Bookmark className="w-5 h-5" />
        </button>
      </div>
    </div>
  );
}
