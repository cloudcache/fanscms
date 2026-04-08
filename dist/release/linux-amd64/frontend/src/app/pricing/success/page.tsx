'use client';

import { useSearchParams } from 'next/navigation';
import { Suspense } from 'react';
import Link from 'next/link';
import { Check } from 'lucide-react';
import Header from '@/components/Header';
import Footer from '@/components/Footer';

function SuccessContent() {
  const searchParams = useSearchParams();
  const orderNo = searchParams.get('order_no') || '';
  const productName = searchParams.get('product') || '';
  const price = searchParams.get('price') || '';
  const currency = searchParams.get('currency') || 'CNY';

  const currencySymbol = currency === 'CNY' ? '¥' : currency;

  return (
    <div className="min-h-screen flex flex-col bg-bg">
      <Header />

      <main className="flex-1 pt-14 flex items-center justify-center">
        <div className="max-w-md w-full mx-auto px-4 py-16 text-center">
          {/* Checkmark animation */}
          <div className="relative mx-auto w-20 h-20 mb-8">
            <div className="absolute inset-0 rounded-full bg-green-100 animate-ping opacity-20" />
            <div className="relative flex items-center justify-center w-20 h-20 rounded-full bg-green-500 shadow-lg shadow-green-500/25">
              <Check className="w-10 h-10 text-white" strokeWidth={3} />
            </div>
          </div>

          <h1 className="text-3xl font-extrabold text-text mb-2 tracking-tight">
            订阅成功！
          </h1>
          <p className="text-text-secondary mb-8">
            感谢你的支持，你已解锁全部会员权益
          </p>

          {/* Order details */}
          {(orderNo || productName) && (
            <div className="rounded-xl border border-border bg-bg-secondary p-6 mb-8 text-left">
              <h2 className="text-sm font-semibold text-text-muted uppercase tracking-wider mb-4">
                订单详情
              </h2>
              <dl className="space-y-3">
                {orderNo && (
                  <div className="flex justify-between">
                    <dt className="text-sm text-text-secondary">订单编号</dt>
                    <dd className="text-sm font-mono text-text">{orderNo}</dd>
                  </div>
                )}
                {productName && (
                  <div className="flex justify-between">
                    <dt className="text-sm text-text-secondary">订阅方案</dt>
                    <dd className="text-sm font-medium text-text">{productName}</dd>
                  </div>
                )}
                {price && (
                  <div className="flex justify-between">
                    <dt className="text-sm text-text-secondary">支付金额</dt>
                    <dd className="text-sm font-semibold text-text">
                      {currencySymbol}{price}
                    </dd>
                  </div>
                )}
              </dl>
            </div>
          )}

          {/* Actions */}
          <div className="flex flex-col gap-3">
            <Link
              href="/"
              className="inline-flex items-center justify-center py-3 px-6 rounded-full bg-primary text-white text-sm font-semibold hover:bg-primary-hover transition-colors"
            >
              返回首页
            </Link>
            <Link
              href="/pricing"
              className="inline-flex items-center justify-center py-3 px-6 rounded-full border border-border text-text text-sm font-medium hover:bg-bg-secondary transition-colors"
            >
              查看方案
            </Link>
          </div>
        </div>
      </main>

      <Footer />
    </div>
  );
}

export default function PricingSuccessPage() {
  return (
    <Suspense fallback={
      <div className="min-h-screen flex items-center justify-center bg-bg">
        <div className="animate-pulse text-text-muted">加载中...</div>
      </div>
    }>
      <SuccessContent />
    </Suspense>
  );
}
