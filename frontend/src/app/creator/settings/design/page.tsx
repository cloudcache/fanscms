'use client';

// Design settings duplicated theme management. Removed from nav and now
// redirects to the unified theme manager.

import { useEffect } from 'react';
import { useRouter } from 'next/navigation';

export default function DesignRedirect() {
  const router = useRouter();
  useEffect(() => {
    router.replace('/creator/themes');
  }, [router]);
  return (
    <div className="flex items-center justify-center h-64 text-text-muted text-sm">
      正在跳转到主题管理 …
    </div>
  );
}
