'use client';

// This page used to host analytics & newsletter integration settings.
// It's been folded into the Growth Center's "站点流量" section so that
// configuration lives where the data is consumed (closed-loop UX).
//
// Old bookmarks redirect there.

import { useEffect } from 'react';
import { useRouter } from 'next/navigation';

export default function IntegrationsRedirect() {
  const router = useRouter();
  useEffect(() => {
    router.replace('/creator/stats');
  }, [router]);
  return (
    <div className="flex items-center justify-center h-64 text-text-muted text-sm">
      正在跳转到数据中心 …
    </div>
  );
}
