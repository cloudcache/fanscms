'use client';

import Link from 'next/link';
import { useParams } from 'next/navigation';
import { ArrowLeft, Settings2 } from 'lucide-react';

export default function CreatorPlanCapabilitiesPage() {
  const params = useParams<{ id: string }>();
  const planID = Number(params.id || 0);

  return (
    <div className="max-w-3xl space-y-6">
      <div className="flex items-center gap-3">
        <Link
          href="/admin/creator-plans"
          className="inline-flex items-center gap-1.5 px-3 py-2 text-sm rounded-lg border border-border hover:bg-bg-secondary"
        >
          <ArrowLeft size={14} />
          返回计划列表
        </Link>
      </div>

      <div className="bg-white border border-border rounded-2xl p-8">
        <div className="w-12 h-12 rounded-xl bg-primary/10 text-primary flex items-center justify-center mb-4">
          <Settings2 size={22} />
        </div>
        <h1 className="text-2xl font-bold text-text mb-2">计划能力已经合并到计划编辑里</h1>
        <p className="text-sm text-text-muted leading-6 mb-5">
          现在不用再单独跳到“能力配置”页面了。请回到创作者计划列表，直接编辑计划本身：
          套餐配额、功能开关，以及菜单/操作/数据权限的高级覆盖，都已经放进同一个编辑弹窗里。
        </p>
        <div className="rounded-xl bg-bg-secondary px-4 py-3 text-sm text-text-secondary">
          当前计划 ID: {planID || '未识别'}
        </div>
      </div>
    </div>
  );
}
