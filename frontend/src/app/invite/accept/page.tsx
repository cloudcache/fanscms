'use client';

import { Suspense, useEffect, useState } from 'react';
import { useRouter, useSearchParams } from 'next/navigation';
import Link from 'next/link';
import { api } from '@/lib/api';
import { useAuth } from '@/lib/auth-context';
import type { ApiResponse, InviteInfo } from '@/types';

const ROLE_LABEL: Record<string, string> = { admin: '管理员', editor: '编辑', author: '作者' };

function AcceptInner() {
  const params = useSearchParams();
  const router = useRouter();
  const token = params.get('token') || '';
  const { isLoggedIn, isLoading, user } = useAuth();

  const [info, setInfo] = useState<InviteInfo | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [accepting, setAccepting] = useState(false);

  useEffect(() => {
    if (!token) { setError('缺少邀请令牌'); setLoading(false); return; }
    api.getInviteInfo(token)
      .then((res: ApiResponse<InviteInfo>) => {
        if (res.code !== 0 || !res.data) { setError('邀请不存在或已失效'); return; }
        setInfo(res.data);
      })
      .catch(() => setError('邀请不存在或已失效'))
      .finally(() => setLoading(false));
  }, [token]);

  const accept = async () => {
    setAccepting(true);
    setError('');
    try {
      const res = (await api.acceptInvite(token)) as ApiResponse<unknown>;
      if (res.code !== 0) { setError(res.message || '接受失败'); return; }
      router.replace('/creator');
    } catch {
      setError('接受失败');
    } finally {
      setAccepting(false);
    }
  };

  if (loading || isLoading) {
    return <p className="text-center text-sm text-text-muted py-20">加载中…</p>;
  }

  if (error && !info) {
    return <p className="text-center text-sm text-red-500 py-20">{error}</p>;
  }

  const next = `/invite/accept?token=${encodeURIComponent(token)}`;
  const emailMismatch = isLoggedIn && info && user?.email && user.email.toLowerCase() !== info.email.toLowerCase();

  return (
    <div className="max-w-md mx-auto px-4 py-16">
      <div className="bg-white rounded-2xl border border-border p-6 space-y-4 text-center">
        <h1 className="text-lg font-semibold text-text">加入站点邀请</h1>
        {info && (
          <p className="text-sm text-text-secondary">
            你被邀请以 <span className="font-medium text-text">{ROLE_LABEL[info.role] || info.role}</span> 身份加入
            <span className="font-medium text-text"> {info.site_name}</span>
          </p>
        )}
        {info && <p className="text-xs text-text-muted">邀请邮箱：{info.email}</p>}

        {info && !info.valid && (
          <p className="text-sm text-red-500">该邀请已过期或已被处理。</p>
        )}

        {info && info.valid && !isLoggedIn && (
          <div className="space-y-2">
            <p className="text-sm text-text-muted">请先登录或注册（请使用邀请邮箱 {info.email}）后接受邀请。</p>
            <div className="flex gap-2 justify-center">
              <Link href={`/login?redirect=${encodeURIComponent(next)}`} className="rounded-lg bg-primary px-4 py-2 text-sm text-white">登录</Link>
              <Link href={`/register?redirect=${encodeURIComponent(next)}&email=${encodeURIComponent(info.email)}`} className="rounded-lg border border-border px-4 py-2 text-sm">注册</Link>
            </div>
          </div>
        )}

        {info && info.valid && isLoggedIn && emailMismatch && (
          <p className="text-sm text-red-500">
            当前账号邮箱（{user?.email}）与邀请邮箱不一致，请使用 {info.email} 登录后接受。
          </p>
        )}

        {info && info.valid && isLoggedIn && !emailMismatch && (
          <button
            onClick={accept}
            disabled={accepting}
            className="w-full rounded-lg bg-primary px-4 py-2 text-sm font-medium text-white hover:bg-primary/90 disabled:opacity-50"
          >
            {accepting ? '处理中…' : '接受邀请'}
          </button>
        )}

        {error && <p className="text-xs text-red-500">{error}</p>}
      </div>
    </div>
  );
}

export default function AcceptInvitePage() {
  return (
    <Suspense fallback={<p className="text-center text-sm text-text-muted py-20">加载中…</p>}>
      <AcceptInner />
    </Suspense>
  );
}
