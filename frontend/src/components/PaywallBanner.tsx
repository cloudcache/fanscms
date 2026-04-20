'use client';

import { Lock, Zap } from 'lucide-react';
import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { useAuth } from '@/lib/auth-context';

export default function PaywallBanner() {
  const { isLoggedIn } = useAuth();
  const pathname = usePathname();
  const returnUrl = encodeURIComponent(pathname);

  return (
    <div className="paywall-block">
      <div className="flex flex-col items-center gap-4">
        <div className="w-14 h-14 rounded-full bg-bg-tertiary flex items-center justify-center">
          <Lock className="w-7 h-7 text-text-secondary" />
        </div>

        <h3 className="text-xl font-semibold font-sans text-text">
          此内容需要订阅后查看
        </h3>

        {isLoggedIn ? (
          <>
            <p className="text-text-secondary text-sm max-w-md">
              您当前的订阅方案不包含此内容，升级订阅或充值灵后即可解锁。
            </p>
            <div className="flex items-center gap-3 flex-wrap justify-center">
              <Link
                href="/subscribe"
                className="inline-flex items-center px-6 py-2.5 bg-primary text-white rounded-full font-medium text-sm hover:bg-primary-hover transition-colors"
              >
                查看订阅方案
              </Link>
              <Link
                href={`/wallet/recharge?return=${returnUrl}`}
                className="inline-flex items-center gap-1.5 px-6 py-2.5 border border-indigo-300 text-indigo-600 rounded-full font-medium text-sm hover:bg-indigo-50 transition-colors"
              >
                <Zap className="w-4 h-4" /> 充值灵
              </Link>
            </div>
          </>
        ) : (
          <>
            <p className="text-text-secondary text-sm max-w-md">
              登录并订阅后即可查看完整内容。
            </p>
            <div className="flex items-center gap-3">
              <Link
                href="/auth/login"
                className="inline-flex items-center px-6 py-2.5 bg-primary text-white rounded-full font-medium text-sm hover:bg-primary-hover transition-colors"
              >
                登录
              </Link>
              <Link
                href="/auth/register"
                className="inline-flex items-center px-6 py-2.5 border border-border text-text rounded-full font-medium text-sm hover:bg-bg-secondary transition-colors"
              >
                注册
              </Link>
            </div>
          </>
        )}
      </div>
    </div>
  );
}
