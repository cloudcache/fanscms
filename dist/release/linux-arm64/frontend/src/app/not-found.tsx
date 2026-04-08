'use client';

import Link from 'next/link';
import Header from '@/components/Header';
import Footer from '@/components/Footer';
import { Home, ArrowLeft, Search } from 'lucide-react';

export default function NotFound() {
  return (
    <div className="min-h-screen flex flex-col bg-bg">
      <Header />
      <main className="flex-1 flex items-center justify-center px-4">
        <div className="text-center max-w-md">
          {/* Large 404 */}
          <h1 className="text-8xl font-bold text-text-muted/30 mb-4">404</h1>
          <h2 className="text-2xl font-bold text-text mb-3">页面未找到</h2>
          <p className="text-text-secondary mb-8">
            你访问的页面不存在或已被移除。请检查链接是否正确。
          </p>

          {/* Action buttons */}
          <div className="flex flex-col sm:flex-row gap-3 justify-center">
            <Link
              href="/"
              className="inline-flex items-center justify-center gap-2 px-6 py-2.5 bg-primary text-white rounded-full text-sm font-medium hover:opacity-90 transition-opacity"
            >
              <Home size={16} />
              返回首页
            </Link>
            <button
              onClick={() => window.history.back()}
              className="inline-flex items-center justify-center gap-2 px-6 py-2.5 border border-border rounded-full text-sm font-medium text-text-secondary hover:bg-bg-secondary transition-colors"
            >
              <ArrowLeft size={16} />
              返回上一页
            </button>
          </div>
        </div>
      </main>
      <Footer />
    </div>
  );
}
