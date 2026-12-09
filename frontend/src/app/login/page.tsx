'use client';

import { useState, useEffect } from 'react';
import { useRouter } from 'next/navigation';
import Link from 'next/link';
import { useAuth } from '@/lib/auth-context';
import { api } from '@/lib/api';
import Header from '@/components/Header';
import Footer from '@/components/Footer';

export default function LoginPage() {
  const { login, isLoggedIn, isLoading } = useAuth();
  const router = useRouter();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [magicLoading, setMagicLoading] = useState(false);
  const [magicMsg, setMagicMsg] = useState('');

  useEffect(() => {
    if (!isLoading && isLoggedIn) {
      router.replace('/');
    }
  }, [isLoading, isLoggedIn, router]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSubmitting(true);

    try {
      await login(email, password);
      router.push('/');
    } catch (err: any) {
      setError(err.message || '登录失败，请检查邮箱和密码');
    } finally {
      setSubmitting(false);
    }
  };

  const handleMagicLink = async () => {
    setError('');
    setMagicMsg('');
    if (!email.trim()) { setError('请先填写邮箱'); return; }
    setMagicLoading(true);
    try {
      await api.requestMagicLink(email.trim());
      setMagicMsg('如果该邮箱已注册，登录链接已发送，请查收邮箱（15 分钟内有效）。');
    } catch (err: any) {
      setError(err.message || '发送失败，请稍后再试');
    } finally {
      setMagicLoading(false);
    }
  };

  if (isLoading || isLoggedIn) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <div className="w-8 h-8 border-2 border-primary border-t-transparent rounded-full animate-spin" />
      </div>
    );
  }

  return (
    <div className="min-h-screen flex flex-col bg-bg">
      <Header />
      <main className="flex-1 flex items-center justify-center px-4 pt-14">
        <div className="w-full max-w-md">
          <div className="bg-bg border border-border rounded-2xl p-8 shadow-sm">
            <h1 className="text-2xl font-bold text-text text-center mb-2">
              欢迎回来
            </h1>
            <p className="text-text-secondary text-sm text-center mb-8">
              登录你的 LookingGlass 账号
            </p>

            {error && (
              <div className="mb-4 p-3 rounded-lg bg-red-50 text-red-600 text-sm">
                {error}
              </div>
            )}

            <form onSubmit={handleSubmit} className="space-y-4">
              <div>
                <label htmlFor="email" className="block text-sm font-medium text-text mb-1.5">
                  邮箱
                </label>
                <input
                  id="email"
                  type="email"
                  required
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="your@email.com"
                  className="w-full px-4 py-2.5 rounded-lg border border-border bg-bg text-text placeholder:text-text-muted text-sm outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary transition-all"
                />
              </div>

              <div>
                <label htmlFor="password" className="block text-sm font-medium text-text mb-1.5">
                  密码
                </label>
                <input
                  id="password"
                  type="password"
                  required
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="输入密码"
                  className="w-full px-4 py-2.5 rounded-lg border border-border bg-bg text-text placeholder:text-text-muted text-sm outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary transition-all"
                />
              </div>

              <button
                type="submit"
                disabled={submitting}
                className="w-full py-2.5 bg-primary text-white rounded-full text-sm font-medium hover:bg-primary-hover transition-colors disabled:opacity-60 disabled:cursor-not-allowed"
              >
                {submitting ? (
                  <span className="flex items-center justify-center gap-2">
                    <span className="w-4 h-4 border-2 border-white/30 border-t-white rounded-full animate-spin" />
                    登录中...
                  </span>
                ) : (
                  '登录'
                )}
              </button>
            </form>

            <button
              type="button"
              onClick={handleMagicLink}
              disabled={magicLoading}
              className="w-full mt-3 py-2.5 border border-border rounded-full text-sm font-medium text-text hover:bg-bg-secondary transition-colors disabled:opacity-60"
            >
              {magicLoading ? '发送中...' : '使用邮箱免密登录'}
            </button>
            {magicMsg && (
              <div className="mt-3 p-3 rounded-lg bg-green-50 text-green-700 text-sm">{magicMsg}</div>
            )}

            <p className="mt-4 text-center text-sm">
              <Link href="/forgot-password" className="text-text-secondary hover:text-primary transition-colors">
                忘记密码？
              </Link>
            </p>

            <p className="mt-2 text-center text-sm text-text-secondary">
              没有账号？{' '}
              <Link href="/register" className="text-primary hover:text-primary-hover font-medium transition-colors">
                注册
              </Link>
            </p>
          </div>
        </div>
      </main>
      <Footer />
    </div>
  );
}
