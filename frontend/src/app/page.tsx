'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import {
  ArrowRight,
  Bookmark,
  Compass,
  MessageCircle,
  PenLine,
  Search,
  Sparkles,
  Users,
} from 'lucide-react';
import Header from '@/components/Header';
import Footer from '@/components/Footer';
import ArticleCard from '@/components/ArticleCard';
import LoadingSkeleton from '@/components/LoadingSkeleton';
import { api } from '@/lib/api';
import type { ApiResponse, Category, Content } from '@/types';

const FALLBACK_TOPICS = ['技术', '生活', '影像', '产品', '成长', '城市', 'AI', '独立创作'];

function flattenCategories(items: Category[]): Category[] {
  const out: Category[] = [];
  const walk = (list: Category[]) => {
    list.forEach((item) => {
      out.push(item);
      if (item.children?.length) walk(item.children);
    });
  };
  walk(items);
  return out;
}

function uniqueCategoriesBySlug(items: Category[]): Category[] {
  const seen = new Set<string>();
  return items.filter((item) => {
    if (!item.slug || seen.has(item.slug)) return false;
    seen.add(item.slug);
    return true;
  });
}

function formatDate(value?: string): string {
  if (!value) return '';
  try {
    return new Date(value).toLocaleDateString('zh-CN', {
      month: 'short',
      day: 'numeric',
    });
  } catch {
    return '';
  }
}

function heroImage(content?: Content): string | undefined {
  return content?.cover_image_url || content?.media?.find((item) => item.mime_type.startsWith('image/'))?.public_url || undefined;
}

export default function HomePage() {
  const [contents, setContents] = useState<Content[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [activeCategory, setActiveCategory] = useState('');
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [page, setPage] = useState(1);
  const [hasMore, setHasMore] = useState(true);

  const flatCategories = useMemo(() => uniqueCategoriesBySlug(flattenCategories(categories)), [categories]);
  const lead = contents[0];
  const secondary = contents.slice(1, 4);
  const feed = contents.slice(lead ? 4 : 0);
  const topics = flatCategories.length > 0 ? flatCategories.slice(0, 10).map((item) => item.name) : FALLBACK_TOPICS;

  useEffect(() => {
    api.getCategories()
      .then((res) => {
        const data = res as ApiResponse<Category[]>;
        setCategories(data.data || []);
      })
      .catch(() => {});
  }, []);

  const fetchContents = useCallback(async (pageNum: number, categorySlug: string, append = false) => {
    if (append) setLoadingMore(true);
    else setLoading(true);

    try {
      const params: Record<string, string> = {
        page: String(pageNum),
        per_page: '12',
      };
      if (categorySlug) params.category = categorySlug;

      const res = (await api.getContents(params)) as ApiResponse<Content[]>;
      const next = res.data || [];
      setContents((prev) => (append ? [...prev, ...next] : next));

      const meta = res.meta;
      setHasMore(meta ? meta.page * meta.per_page < meta.total : next.length >= 12);
    } catch {
      if (!append) setContents([]);
      setHasMore(false);
    } finally {
      setLoading(false);
      setLoadingMore(false);
    }
  }, []);

  useEffect(() => {
    setPage(1);
    fetchContents(1, activeCategory);
  }, [activeCategory, fetchContents]);

  const loadMore = () => {
    const nextPage = page + 1;
    setPage(nextPage);
    fetchContents(nextPage, activeCategory, true);
  };

  return (
    <div className="min-h-screen bg-[#f7f8fb] text-[#171c2a]">
      <Header />

      <main className="mx-auto mt-14 w-full max-w-7xl px-4 pb-16 pt-8 sm:px-6 lg:px-8">
        <section className="grid gap-6 border-b border-[#e5e7eb] pb-8 lg:grid-cols-[1.2fr_0.8fr]">
          <div className="rounded-[8px] border border-[#e5e7eb] bg-white p-5 shadow-[0_12px_30px_rgba(42,53,71,0.08)] sm:p-7">
            <div className="mb-6 flex flex-wrap items-center gap-2">
              <span className="inline-flex items-center gap-1.5 rounded-full bg-[#edf2ff] px-3 py-1 text-xs font-semibold text-[#315efb]">
                <Sparkles size={14} />
                编辑置顶
              </span>
              <span className="text-sm text-[#6b7280]">
                {activeCategory ? `分类：${flatCategories.find((item) => item.slug === activeCategory)?.name || activeCategory}` : '全站精选'}
              </span>
            </div>

            {loading ? (
              <LoadingSkeleton count={1} />
            ) : lead ? (
              <Link href={lead.author?.username ? `/u/${lead.author.username}/posts/${lead.slug}` : `/${lead.slug}`} className="group grid gap-6 md:grid-cols-[1fr_280px]">
                <div className="min-w-0">
                  <p className="mb-3 text-sm font-medium text-[#5D87FF]">
                    {lead.author?.display_name || lead.author?.username || '263X 创作者'} · {formatDate(lead.published_at || lead.created_at)}
                  </p>
                  <h1 className="text-3xl font-bold leading-tight tracking-normal text-[#171c2a] sm:text-4xl">
                    {lead.title}
                  </h1>
                  {lead.excerpt && (
                    <p className="mt-4 line-clamp-3 text-base leading-7 text-[#5f6b7a]">
                      {lead.excerpt}
                    </p>
                  )}
                  <div className="mt-6 inline-flex items-center gap-2 text-sm font-semibold text-[#315efb]">
                    阅读推荐
                    <ArrowRight size={16} className="transition-transform group-hover:translate-x-1" />
                  </div>
                </div>
                <div className="aspect-[4/3] overflow-hidden rounded-[8px] bg-[#edf2ff]">
                  {heroImage(lead) ? (
                    <img src={heroImage(lead)} alt={lead.title} className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-[1.03]" />
                  ) : (
                    <div className="flex h-full w-full items-center justify-center text-[#5D87FF]">
                      <Compass size={54} />
                    </div>
                  )}
                </div>
              </Link>
            ) : (
              <div className="py-14 text-center">
                <p className="text-lg font-semibold text-[#171c2a]">暂无内容</p>
                <p className="mt-2 text-sm text-[#7b8494]">当前范围还没有发布内容</p>
              </div>
            )}
          </div>

          <aside className="grid gap-4">
            <Link href="/creator/contents/new/article" className="rounded-[8px] border border-[#dbe4ff] bg-white p-5 transition hover:border-[#5D87FF] hover:shadow-[0_12px_26px_rgba(93,135,255,0.18)]">
              <div className="mb-6 flex h-11 w-11 items-center justify-center rounded-[8px] bg-[#edf2ff] text-[#315efb]">
                <PenLine size={22} />
              </div>
              <h2 className="text-xl font-bold text-[#171c2a]">开始创作</h2>
              <p className="mt-2 text-sm leading-6 text-[#6b7280]">
                发布文章、帖子、照片或视频，进入多租户创作者网络。
              </p>
            </Link>

            <div className="rounded-[8px] border border-[#e5e7eb] bg-white p-5">
              <div className="mb-4 flex items-center gap-2 text-sm font-semibold text-[#171c2a]">
                <Search size={16} className="text-[#5D87FF]" />
                发现话题
              </div>
              <div className="flex flex-wrap gap-2">
                {topics.map((topic) => (
                  <span key={topic} className="rounded-full bg-[#f1f4f9] px-3 py-1.5 text-sm text-[#5f6b7a]">
                    {topic}
                  </span>
                ))}
              </div>
            </div>

            <div className="rounded-[8px] border border-[#e5e7eb] bg-white p-5">
              <div className="mb-3 flex items-center gap-2 text-sm font-semibold text-[#171c2a]">
                <Users size={16} className="text-[#ffb900]" />
                多租户创作者平台
              </div>
              <p className="text-sm leading-6 text-[#6b7280]">
                每个创作者拥有独立站点、订阅关系和内容资产，平台编辑可跨作者推荐优质内容。
              </p>
            </div>
          </aside>
        </section>

        <section className="py-6">
          <div className="flex gap-2 overflow-x-auto pb-2">
            <button
              onClick={() => setActiveCategory('')}
              className={`shrink-0 rounded-full px-4 py-2 text-sm font-semibold transition ${
                activeCategory === '' ? 'bg-[#171c2a] text-white' : 'bg-white text-[#5f6b7a] hover:text-[#171c2a]'
              }`}
            >
              全部
            </button>
            {flatCategories.slice(0, 16).map((category) => (
              <button
                key={`${category.tenant_id || 0}-${category.id}`}
                onClick={() => setActiveCategory(category.slug)}
                className={`shrink-0 rounded-full px-4 py-2 text-sm font-semibold transition ${
                  activeCategory === category.slug ? 'bg-[#171c2a] text-white' : 'bg-white text-[#5f6b7a] hover:text-[#171c2a]'
                }`}
              >
                {category.name}
              </button>
            ))}
          </div>
        </section>

        {!loading && secondary.length > 0 && (
          <section className="grid gap-4 pb-8 md:grid-cols-3">
            {secondary.map((item) => (
              <Link key={item.id} href={item.author?.username ? `/u/${item.author.username}/posts/${item.slug}` : `/${item.slug}`} className="rounded-[8px] border border-[#e5e7eb] bg-white p-5 transition hover:border-[#5D87FF]">
                <div className="mb-4 flex items-center gap-2 text-xs font-semibold text-[#5D87FF]">
                  <Bookmark size={14} />
                  编辑推荐
                </div>
                <h3 className="line-clamp-2 text-lg font-bold leading-snug text-[#171c2a]">{item.title}</h3>
                {item.excerpt && <p className="mt-3 line-clamp-2 text-sm leading-6 text-[#6b7280]">{item.excerpt}</p>}
              </Link>
            ))}
          </section>
        )}

        <section className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_320px]">
          <div className="rounded-[8px] border border-[#e5e7eb] bg-white px-5">
            <div className="flex items-center justify-between border-b border-[#eef1f5] py-4">
              <h2 className="text-lg font-bold text-[#171c2a]">最新发布</h2>
              <span className="text-sm text-[#7b8494]">{activeCategory ? '分类内容流' : '全站内容流'}</span>
            </div>

            {loading ? (
              <LoadingSkeleton count={5} />
            ) : feed.length > 0 ? (
              <div className="divide-y divide-[#eef1f5]">
                {feed.map((content) => (
                  <ArticleCard key={content.id} content={content} />
                ))}
              </div>
            ) : (
              <div className="py-14 text-center">
                <MessageCircle className="mx-auto mb-3 text-[#b6bfcc]" size={36} />
                <p className="text-sm text-[#7b8494]">还没有更多内容</p>
              </div>
            )}

            {hasMore && (
              <div className="flex justify-center border-t border-[#eef1f5] py-6">
                <button
                  onClick={loadMore}
                  disabled={loadingMore}
                  className="rounded-full border border-[#5D87FF] px-6 py-2.5 text-sm font-semibold text-[#315efb] transition hover:bg-[#5D87FF] hover:text-white disabled:cursor-not-allowed disabled:opacity-50"
                >
                  {loadingMore ? '加载中...' : '加载更多'}
                </button>
              </div>
            )}
          </div>

          <aside className="hidden lg:block">
            <div className="sticky top-20 space-y-4">
              <div className="rounded-[8px] border border-[#e5e7eb] bg-white p-5">
                <h3 className="mb-4 text-sm font-bold text-[#171c2a]">平台能力</h3>
                <div className="space-y-3 text-sm text-[#5f6b7a]">
                  <p>独立站点与绑定域名</p>
                  <p>内容订阅与付费阅读</p>
                  <p>跨作者编辑推荐与置顶</p>
                </div>
              </div>
              <div className="rounded-[8px] border border-[#e5e7eb] bg-white p-5">
                <h3 className="mb-4 text-sm font-bold text-[#171c2a]">推荐分类</h3>
                <div className="space-y-2">
                  {flatCategories.slice(0, 8).map((category) => (
                    <button
                      key={`side-${category.tenant_id || 0}-${category.id}`}
                      onClick={() => setActiveCategory(category.slug)}
                      className="block w-full rounded-[8px] px-3 py-2 text-left text-sm text-[#5f6b7a] transition hover:bg-[#f1f4f9] hover:text-[#171c2a]"
                    >
                      {category.name}
                    </button>
                  ))}
                </div>
              </div>
            </div>
          </aside>
        </section>
      </main>

      <Footer />
    </div>
  );
}
