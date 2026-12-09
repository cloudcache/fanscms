'use client';

import { useState, useEffect, Suspense } from 'react';
import { useSearchParams } from 'next/navigation';
import Link from 'next/link';
import { api } from '@/lib/api';
import Header from '@/components/Header';
import Footer from '@/components/Footer';

function VerifyEmailInner() {
  const params = useSearchParams();
  const token = params.get('token') || '';

  const [status, setStatus] = useState<'idle' | 'verifying' | 'done' | 'error'>(
    token ? 'verifying' : 'idle'
  );
  const [message, setMessage] = useState('');

  const [email, setEmail] = useState('');
  const [resending, setResending] = useState(false);
  const [resendMsg, setResendMsg] = useState('');
  const [resendErr, setResendErr] = useState('');

  useEffect(() => {
    if (!token) return;
    let cancelled = false;
    (async () => {
      try {
        await api.verifyEmail(token);
        if (!cancelled) {
          setStatus('done');
          setMessage('邮箱验证成功，现在可以发布内容了。');
        }
      } catch (err) {
        if (!cancelled) {
          setStatus('error');
          setMessage(err instanceof Error ? err.message : '验证链接无效或已过期');
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [token]);

  const handleResend = async (e: React.FormEvent) => {
    e.preventDefault();
    setResendErr('');
    setResendMsg('');
    if (!email.trim()) {
      setResendErr('请输入注册邮箱');
      return;
    }
    setResending(true);
    try {
      await api.resendVerification(email.trim());
      setResendMsg('如果该邮箱已注册且未验证，我们已重新发送验证邮件。');
    } catch (err) {
      setResendErr(err instanceof Error ? err.message : '发送失败，请稍后重试');
    } finally {
      setResending(false);
    }
  };

  return (
    <div className="w-full max-w-md">
      <div className="bg-bg border border-border rounded-2xl p-8 shadow-sm">
        <h1 className="text-2xl font-bold text-text text-center mb-2">邮箱验证</h1>
        <p className="text-text-secondary text-sm text-center mb-8">验证邮箱后即可发布内容</p>

        {status === 'verifying' && (
          <div className="flex flex-col items-center gap-4 py-2">
            <span className="w-8 h-8 border-2 border-primary border-t-transparent rounded-full animate-spin" />
            <p className="text-sm text-text-secondary">正在验证邮箱…</p>
          </div>
        )}

        {status === 'done' && (
          <div className="mb-6 p-3 rounded-lg bg-green-50 text-green-700 text-sm text-center">
            {message}
          </div>
        )}

        {status === 'error' && (
          <div className="mb-6 p-3 rounded-lg bg-red-50 text-red-600 text-sm text-center">{message}</div>
        )}

        {status === 'idle' && (
          <div className="mb-6 p-3 rounded-lg bg-amber-50 text-amber-700 text-sm text-center">
            验证链接缺少令牌，请在下方重新发送验证邮件。
          </div>
        )}

        <form onSubmit={handleResend} className="space-y-4">
          <div>
            <label htmlFor="email" className="block text-sm font-medium text-text mb-1.5">
              重新发送验证邮件
            </label>
            <input
              id="email"
              type="email"
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="你的注册邮箱"
              className="w-full px-4 py-2.5 rounded-lg border border-border bg-bg text-text placeholder:text-text-muted text-sm outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary transition-all"
            />
          </div>
          {resendErr && <div className="p-3 rounded-lg bg-red-50 text-red-600 text-sm">{resendErr}</div>}
          {resendMsg && <div className="p-3 rounded-lg bg-green-50 text-green-700 text-sm">{resendMsg}</div>}
          <button
            type="submit"
            disabled={resending}
            className="w-full py-2.5 bg-primary text-white rounded-full text-sm font-medium hover:bg-primary-hover transition-colors disabled:opacity-60 disabled:cursor-not-allowed"
          >
            {resending ? '发送中...' : '发送验证邮件'}
          </button>
        </form>

        <p className="mt-6 text-center text-sm text-text-secondary">
          <Link href="/login" className="text-primary hover:text-primary-hover font-medium transition-colors">
            返回登录
          </Link>
        </p>
      </div>
    </div>
  );
}

export default function VerifyEmailPage() {
  return (
    <div className="min-h-screen flex flex-col bg-bg">
      <Header />
      <main className="flex-1 flex items-center justify-center px-4 pt-14">
        <Suspense
          fallback={<div className="w-8 h-8 border-2 border-primary border-t-transparent rounded-full animate-spin" />}
        >
          <VerifyEmailInner />
        </Suspense>
      </main>
      <Footer />
    </div>
  );
}
