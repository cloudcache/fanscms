'use client';

import { useState } from 'react';
import Link from 'next/link';
import { api } from '@/lib/api';
import Header from '@/components/Header';
import Footer from '@/components/Footer';

export default function ForgotPasswordPage() {
  const [email, setEmail] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [done, setDone] = useState(false);
  const [error, setError] = useState('');

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSubmitting(true);
    try {
      await api.forgotPassword(email);
      // Always show the same generic confirmation (no account enumeration).
      setDone(true);
    } catch (err: any) {
      setError(err.message || '提交失败，请稍后再试');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="min-h-screen flex flex-col bg-bg">
      <Header />
      <main className="flex-1 flex items-center justify-center px-4 pt-14">
        <div className="w-full max-w-md">
          <div className="bg-bg border border-border rounded-2xl p-8 shadow-sm">
            <h1 className="text-2xl font-bold text-text text-center mb-2">找回密码</h1>
            <p className="text-text-secondary text-sm text-center mb-8">
              输入注册邮箱，我们将发送重置链接
            </p>

            {done ? (
              <div className="text-center">
                <div className="mb-4 p-3 rounded-lg bg-green-50 text-green-700 text-sm">
                  如果该邮箱已注册，我们已发送密码重置链接，请查收邮件。
                </div>
                <Link href="/login" className="text-primary hover:text-primary-hover font-medium text-sm">
                  返回登录
                </Link>
              </div>
            ) : (
              <>
                {error && (
                  <div className="mb-4 p-3 rounded-lg bg-red-50 text-red-600 text-sm">{error}</div>
                )}
                <form onSubmit={handleSubmit} className="space-y-4">
                  <div>
                    <label htmlFor="email" className="block text-sm font-medium text-text mb-1.5">邮箱</label>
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
                  <button
                    type="submit"
                    disabled={submitting}
                    className="w-full py-2.5 bg-primary text-white rounded-full text-sm font-medium hover:bg-primary-hover transition-colors disabled:opacity-60 disabled:cursor-not-allowed"
                  >
                    {submitting ? '提交中...' : '发送重置链接'}
                  </button>
                </form>
                <p className="mt-6 text-center text-sm text-text-secondary">
                  想起来了？{' '}
                  <Link href="/login" className="text-primary hover:text-primary-hover font-medium transition-colors">返回登录</Link>
                </p>
              </>
            )}
          </div>
        </div>
      </main>
      <Footer />
    </div>
  );
}
