'use client';

interface LoadingSkeletonProps {
  count?: number;
}

function ArticleCardSkeleton() {
  return (
    <div className="py-6 animate-pulse">
      <div className="flex gap-4">
        {/* Text content */}
        <div className="flex-1 min-w-0">
          {/* Author row */}
          <div className="flex items-center gap-2 mb-3">
            <div className="w-6 h-6 rounded-full bg-bg-tertiary" />
            <div className="h-3 w-20 rounded bg-bg-tertiary" />
            <div className="h-3 w-1 rounded bg-bg-tertiary" />
            <div className="h-3 w-16 rounded bg-bg-tertiary" />
          </div>
          {/* Title */}
          <div className="h-5 w-full rounded bg-bg-tertiary mb-2" />
          <div className="h-5 w-3/4 rounded bg-bg-tertiary mb-3" />
          {/* Excerpt */}
          <div className="hidden sm:block">
            <div className="h-4 w-full rounded bg-bg-tertiary mb-1.5" />
            <div className="h-4 w-2/3 rounded bg-bg-tertiary mb-4" />
          </div>
          {/* Bottom row */}
          <div className="flex items-center gap-3 mt-3">
            <div className="h-5 w-14 rounded-full bg-bg-tertiary" />
            <div className="h-3 w-16 rounded bg-bg-tertiary" />
            <div className="h-3 w-10 rounded bg-bg-tertiary" />
          </div>
        </div>
        {/* Cover image placeholder */}
        <div className="hidden sm:block w-28 h-28 rounded-lg bg-bg-tertiary shrink-0" />
      </div>
    </div>
  );
}

export default function LoadingSkeleton({ count = 5 }: LoadingSkeletonProps) {
  return (
    <div className="divide-y divide-border">
      {Array.from({ length: count }, (_, i) => (
        <ArticleCardSkeleton key={i} />
      ))}
    </div>
  );
}

export { ArticleCardSkeleton };
