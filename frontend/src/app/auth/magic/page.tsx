'use client';

import { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import Link from 'next/link';
import { api } from '@/lib/api';

export default function MagicLinkPage() {
  const router = useRouter();
  const [status, setStatus] = useState<'loading' | 'error'>('loading');
  const [message, setMessage] = useState('正在验证登录链接…');

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const token = params.get('token') || '';
    const returnTo = params.get('return_to') || '/';
    if (!token) {
      setStatus('error');
      setMessage('登录链接无效或已过期');
      return;
    }
    (async () => {
      try {
        const res = await api.verifyMagicLink(token);
        const data = res.data;
        api.setToken(data.access_token);
        if (typeof window !== 'undefined') {
          window.localStorage.setItem('refresh_token', data.refresh_token);
        }
        router.replace(returnTo.startsWith('/') ? returnTo : '/');
      } catch (err: unknown) {
        setStatus('error');
        setMessage(err instanceof Error ? err.message : '登录链接无效或已过期');
      }
    })();
  }, [router]);

  return (
    <div className="min-h-screen flex items-center justify-center bg-bg px-4">
      <div className="w-full max-w-md bg-bg border border-border rounded-2xl p-8 text-center">
        {status === 'loading' ? (
          <div className="flex flex-col items-center gap-4">
            <span className="w-8 h-8 border-2 border-primary border-t-transparent rounded-full animate-spin" />
            <p className="text-sm text-text-secondary">{message}</p>
          </div>
        ) : (
          <div className="flex flex-col items-center gap-4">
            <p className="text-sm text-red-600">{message}</p>
            <Link href="/login" className="text-sm text-primary hover:text-primary-hover font-medium">
              返回登录
            </Link>
          </div>
        )}
      </div>
    </div>
  );
}
