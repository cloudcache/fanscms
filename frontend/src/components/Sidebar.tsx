'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { api } from '@/lib/api';
import type { Tag } from '@/types';
import Avatar from './Avatar';

const mockAuthors = [
  { id: '1', name: '张三', bio: '科技与创业观察者', username: 'zhangsan' },
  { id: '2', name: '李思', bio: '深度阅读与写作爱好者', username: 'lisi' },
  { id: '3', name: '王小明', bio: '产品设计与用户体验', username: 'wangxm' },
];

export default function Sidebar() {
  const [tags, setTags] = useState<Tag[]>([]);

  useEffect(() => {
    api
      .getTags()
      .then((res: any) => {
        setTags(res.data || []);
      })
      .catch(() => {});
  }, []);

  return (
    <aside className="hidden lg:block w-80 shrink-0">
      <div className="sticky top-20 space-y-8">
        {/* Recommended Topics */}
        <section>
          <h3 className="text-sm font-semibold text-text mb-3">推荐话题</h3>
          <div className="flex flex-wrap gap-2">
            {tags.length > 0
              ? tags.slice(0, 12).map((tag) => (
                  <Link
                    key={tag.id}
                    href={`/tag/${tag.slug}`}
                    className="inline-block px-3 py-1.5 text-sm text-text-secondary bg-bg-tertiary rounded-full hover:bg-border transition-colors"
                  >
                    {tag.name}
                  </Link>
                ))
              : ['技术', '产品', '设计', '创业', '人工智能', '编程', '阅读', '写作'].map(
                  (name) => (
                    <span
                      key={name}
                      className="inline-block px-3 py-1.5 text-sm text-text-secondary bg-bg-tertiary rounded-full"
                    >
                      {name}
                    </span>
                  )
                )}
          </div>
        </section>

        {/* Recommended Authors */}
        <section>
          <h3 className="text-sm font-semibold text-text mb-3">推荐关注</h3>
          <div className="space-y-4">
            {mockAuthors.map((author) => (
              <div key={author.id} className="flex items-start gap-3">
                <Avatar name={author.name} size="sm" />
                <div className="flex-1 min-w-0">
                  <Link
                    href={`/u/${author.username}`}
                    className="text-sm font-medium text-text hover:underline block truncate"
                  >
                    {author.name}
                  </Link>
                  <p className="text-xs text-text-muted truncate">{author.bio}</p>
                </div>
                <button className="shrink-0 text-xs text-primary border border-primary rounded-full px-3 py-1 hover:bg-primary hover:text-white transition-colors">
                  关注
                </button>
              </div>
            ))}
          </div>
        </section>

        {/* Read More Links */}
        <section>
          <h3 className="text-sm font-semibold text-text mb-3">阅读更多</h3>
          <nav className="space-y-2">
            <Link
              href="/about"
              className="block text-sm text-text-muted hover:text-text-secondary transition-colors"
            >
              关于 LookingGlass
            </Link>
            <Link
              href="/help"
              className="block text-sm text-text-muted hover:text-text-secondary transition-colors"
            >
              帮助中心
            </Link>
            <Link
              href="/terms"
              className="block text-sm text-text-muted hover:text-text-secondary transition-colors"
            >
              服务条款
            </Link>
            <Link
              href="/privacy"
              className="block text-sm text-text-muted hover:text-text-secondary transition-colors"
            >
              隐私政策
            </Link>
          </nav>
        </section>
      </div>
    </aside>
  );
}
