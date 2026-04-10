'use client';

import { useState, useEffect, useCallback, useRef } from 'react';
import Header from '@/components/Header';
import Footer from '@/components/Footer';
import Sidebar from '@/components/Sidebar';
import ArticleCard from '@/components/ArticleCard';
import LoadingSkeleton from '@/components/LoadingSkeleton';
import { api } from '@/lib/api';
import type { Content, Category, ApiResponse } from '@/types';

export default function HomePage() {
  const [contents, setContents] = useState<Content[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [activeCategory, setActiveCategory] = useState<string>('');
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [page, setPage] = useState(1);
  const [hasMore, setHasMore] = useState(true);
  const tabsRef = useRef<HTMLDivElement>(null);

  // Fetch categories on mount
  useEffect(() => {
    api.getCategories()
      .then((res) => {
        const data = res as ApiResponse<Category[]>;
        setCategories(data.data || []);
      })
      .catch(() => {});
  }, []);

  // Fetch contents when category or page changes
  const fetchContents = useCallback(
    async (pageNum: number, categorySlug: string, append = false) => {
      if (!append) setLoading(true);
      else setLoadingMore(true);

      try {
        const params: Record<string, string> = {
          page: String(pageNum),
          per_page: '10',
        };
        if (categorySlug) {
          params.category = categorySlug;
        }

        const res = (await api.getContents(params)) as ApiResponse<Content[]>;
        const newContents = res.data || [];

        if (append) {
          setContents((prev) => [...prev, ...newContents]);
        } else {
          setContents(newContents);
        }

        const meta = res.meta;
        if (meta) {
          setHasMore(meta.page * meta.per_page < meta.total);
        } else {
          setHasMore(newContents.length >= 10);
        }
      } catch {
        if (!append) setContents([]);
        setHasMore(false);
      } finally {
        setLoading(false);
        setLoadingMore(false);
      }
    },
    []
  );

  useEffect(() => {
    setPage(1);
    fetchContents(1, activeCategory);
  }, [activeCategory, fetchContents]);

  const handleLoadMore = () => {
    const nextPage = page + 1;
    setPage(nextPage);
    fetchContents(nextPage, activeCategory, true);
  };

  const handleCategoryClick = (slug: string) => {
    setActiveCategory(slug);
  };

  return (
    <div className="min-h-screen flex flex-col bg-bg">
      <Header />

      <main className="flex-1 w-full max-w-6xl mx-auto px-4 sm:px-6 lg:px-8 pt-6 pb-12 mt-10">
        {/* Category tabs */}
        <div className="border-b border-border mb-6">
          <div
            ref={tabsRef}
            className="flex gap-1 overflow-x-auto scrollbar-hide -mb-px"
          >
            <button
              onClick={() => handleCategoryClick('')}
              className={`px-4 py-2.5 text-sm font-medium whitespace-nowrap transition-colors shrink-0 ${
                activeCategory === ''
                  ? 'text-text border-b-2 border-primary'
                  : 'text-text-secondary hover:text-text'
              }`}
            >
              全部
            </button>
            {categories.map((cat) => (
              <button
                key={cat.id}
                onClick={() => handleCategoryClick(cat.slug)}
                className={`px-4 py-2.5 text-sm font-medium whitespace-nowrap transition-colors shrink-0 ${
                  activeCategory === cat.slug
                    ? 'text-text border-b-2 border-primary'
                    : 'text-text-secondary hover:text-text'
                }`}
              >
                {cat.name}
              </button>
            ))}
          </div>
        </div>

        {/* Two-column layout */}
        <div className="flex gap-10">
          {/* Main feed */}
          <div className="flex-1 min-w-0 max-w-2xl">
            {loading ? (
              <LoadingSkeleton count={5} />
            ) : contents.length === 0 ? (
              /* Empty state */
              <div className="flex flex-col items-center justify-center py-20 text-center">
                <svg
                  className="w-24 h-24 text-text-muted mb-4"
                  fill="none"
                  viewBox="0 0 96 96"
                  stroke="currentColor"
                  strokeWidth={1}
                >
                  <rect x="16" y="20" width="64" height="56" rx="4" />
                  <line x1="28" y1="36" x2="56" y2="36" />
                  <line x1="28" y1="48" x2="68" y2="48" />
                  <line x1="28" y1="60" x2="50" y2="60" />
                </svg>
                <p className="text-text-secondary text-lg">暂无文章</p>
                <p className="text-text-muted text-sm mt-1">
                  当前分类下还没有发布的文章
                </p>
              </div>
            ) : (
              <>
                <div className="divide-y divide-border">
                  {contents.map((content) => (
                    <ArticleCard key={content.id} content={content} />
                  ))}
                </div>

                {/* Load more */}
                {hasMore && (
                  <div className="flex justify-center py-8">
                    <button
                      onClick={handleLoadMore}
                      disabled={loadingMore}
                      className="px-6 py-2.5 text-sm font-medium text-primary border border-primary rounded-full hover:bg-primary hover:text-white transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
                    >
                      {loadingMore ? '加载中...' : '加载更多'}
                    </button>
                  </div>
                )}
              </>
            )}
          </div>

          {/* Right sidebar - hidden on mobile */}
          <aside className="hidden lg:block w-80 shrink-0">
            <Sidebar />
          </aside>
        </div>
      </main>

      <Footer />
    </div>
  );
}
