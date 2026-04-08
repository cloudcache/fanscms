'use client';

import { useState, useEffect } from 'react';
import { api } from '@/lib/api';
import { useAuth } from '@/lib/auth-context';
import Avatar from '@/components/Avatar';
import { formatDistanceToNow } from 'date-fns';
import { zhCN } from 'date-fns/locale';
import type { Comment, ApiResponse } from '@/types';
import Link from 'next/link';

interface CommentSectionProps {
  slug: string;
  commentCount?: number;
}

export default function CommentSection({ slug, commentCount = 0 }: CommentSectionProps) {
  const { user, isLoggedIn } = useAuth();
  const [comments, setComments] = useState<Comment[]>([]);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(commentCount);
  const [hasMore, setHasMore] = useState(false);
  const [loading, setLoading] = useState(false);
  const [body, setBody] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const fetchComments = async (p: number, append = false) => {
    setLoading(true);
    try {
      const res = (await api.getComments(slug, p)) as ApiResponse<Comment[]>;
      const list = res.data ?? [];
      setComments((prev) => (append ? [...prev, ...list] : list));
      if (res.meta) {
        setTotal(res.meta.total);
        setHasMore(p * res.meta.per_page < res.meta.total);
      }
    } catch {
      // silent
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchComments(1);
  }, [slug]);

  const handleLoadMore = () => {
    const next = page + 1;
    setPage(next);
    fetchComments(next, true);
  };

  const handleSubmit = async () => {
    if (!body.trim() || submitting || !isLoggedIn) return;
    setSubmitting(true);
    try {
      const res = (await api.postComment(slug, body.trim())) as ApiResponse<Comment>;
      setComments((prev) => [res.data, ...prev]);
      setTotal((v) => v + 1);
      setBody('');
    } catch {
      // silent
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <section className="mt-12">
      <h2 className="text-xl font-bold font-sans text-text mb-6">
        评论 {total > 0 && <span className="text-text-secondary font-normal">({total})</span>}
      </h2>

      {/* Comment input */}
      {isLoggedIn ? (
        <div className="flex gap-3 mb-8">
          <Avatar
            src={user?.avatar_url}
            name={user?.display_name || user?.username}
            size="md"
          />
          <div className="flex-1">
            <textarea
              value={body}
              onChange={(e) => setBody(e.target.value)}
              placeholder="写下你的想法..."
              rows={3}
              className="w-full border border-border rounded-lg px-4 py-3 text-sm text-text placeholder:text-text-muted resize-none focus:outline-none focus:ring-2 focus:ring-primary/20 focus:border-primary transition-colors"
            />
            <div className="flex justify-end mt-2">
              <button
                onClick={handleSubmit}
                disabled={!body.trim() || submitting}
                className="px-5 py-2 bg-primary text-white text-sm font-medium rounded-full hover:bg-primary-hover disabled:opacity-50 disabled:cursor-not-allowed transition-colors"
              >
                {submitting ? '发送中...' : '发表评论'}
              </button>
            </div>
          </div>
        </div>
      ) : (
        <div className="bg-bg-secondary border border-border rounded-lg p-6 text-center mb-8">
          <p className="text-text-secondary text-sm mb-3">登录后即可发表评论</p>
          <Link
            href="/auth/login"
            className="inline-flex items-center px-5 py-2 bg-primary text-white text-sm font-medium rounded-full hover:bg-primary-hover transition-colors"
          >
            登录后评论
          </Link>
        </div>
      )}

      {/* Comment list */}
      <div className="space-y-6">
        {comments.map((comment) => (
          <div key={comment.id} className="flex gap-3">
            <Avatar
              src={comment.author?.avatar_url}
              name={comment.author?.display_name || comment.guest_name || '匿名'}
              size="md"
            />
            <div className="flex-1 min-w-0">
              <div className="flex items-center gap-2 mb-1">
                <span className="text-sm font-semibold text-text">
                  {comment.author?.display_name || comment.guest_name || '匿名'}
                </span>
                <span className="text-xs text-text-muted">
                  {formatDistanceToNow(new Date(comment.created_at), {
                    addSuffix: true,
                    locale: zhCN,
                  })}
                </span>
              </div>
              <p className="text-sm text-text leading-relaxed whitespace-pre-wrap">
                {comment.body}
              </p>
            </div>
          </div>
        ))}
      </div>

      {/* Empty state */}
      {!loading && comments.length === 0 && (
        <p className="text-center text-text-muted text-sm py-8">
          暂无评论，来发表第一条评论吧
        </p>
      )}

      {/* Load more */}
      {hasMore && (
        <div className="flex justify-center mt-8">
          <button
            onClick={handleLoadMore}
            disabled={loading}
            className="px-6 py-2.5 border border-border text-text-secondary text-sm font-medium rounded-full hover:bg-bg-secondary disabled:opacity-50 transition-colors"
          >
            {loading ? '加载中...' : '加载更多评论'}
          </button>
        </div>
      )}
    </section>
  );
}
