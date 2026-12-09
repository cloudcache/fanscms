'use client';

import Link from 'next/link';
import { FileText, Image, MessageSquareText, Video } from 'lucide-react';

const ACTIONS = [
  {
    href: '/creator/contents/new/article',
    label: '写文章',
    description: '完整编辑器，适合长文、页面和结构化内容',
    icon: FileText,
  },
  {
    href: '/creator/contents/new/post',
    label: '发帖子',
    description: '280 字以内的短内容',
    icon: MessageSquareText,
  },
  {
    href: '/creator/contents/new/photo',
    label: '晒照片',
    description: '上传图片或图集并发布',
    icon: Image,
  },
  {
    href: '/creator/contents/new/video',
    label: '拍视频',
    description: '上传或拍摄视频内容',
    icon: Video,
  },
];

export default function CreatorNewContentPage() {
  return (
    <div className="max-w-4xl">
      <div className="mb-6">
        <h1 className="text-2xl font-bold text-text">新建内容</h1>
        <p className="mt-1 text-sm text-text-muted">选择这次要发布的内容形态</p>
      </div>

      <div className="grid gap-4 sm:grid-cols-2">
        {ACTIONS.map((action) => {
          const Icon = action.icon;
          return (
            <Link
              key={action.href}
              href={action.href}
              className="group rounded-xl border border-border bg-white p-5 transition hover:border-primary/40 hover:shadow-sm"
            >
              <div className="mb-4 flex h-11 w-11 items-center justify-center rounded-lg bg-primary/10 text-primary">
                <Icon size={22} />
              </div>
              <div className="text-base font-semibold text-text group-hover:text-primary">{action.label}</div>
              <div className="mt-1 text-sm leading-6 text-text-muted">{action.description}</div>
            </Link>
          );
        })}
      </div>
    </div>
  );
}
