'use client';

import { useMemo, useState, useEffect } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import rehypeRaw from 'rehype-raw';
import PaywallBanner from '@/components/PaywallBanner';

interface MarkdownRendererProps {
  content: string;
}

const PAYWALL_COMMENT = '<!-- 此内容需要订阅后查看 -->';

// Lazy load rehype-highlight to avoid OOM during build
// rehype-highlight v7 loads all highlight.js languages at once, causing memory issues
function useRehypeHighlight() {
  const [plugin, setPlugin] = useState<any>(null);

  useEffect(() => {
    import('rehype-highlight').then((mod) => {
      setPlugin(() => mod.default);
    });
  }, []);

  return plugin;
}

export default function MarkdownRenderer({ content }: MarkdownRendererProps) {
  const rehypeHighlight = useRehypeHighlight();

  // Memoize rehype plugins to avoid recreating on every render
  const rehypePlugins = useMemo(() => {
    return rehypeHighlight ? [rehypeRaw, rehypeHighlight] : [rehypeRaw];
  }, [rehypeHighlight]);

  // Split content around paywall placeholder
  const paywallIndex = content.indexOf(PAYWALL_COMMENT);

  if (paywallIndex === -1) {
    return (
      <div className="article-content">
        <ReactMarkdown
          remarkPlugins={[remarkGfm]}
          rehypePlugins={rehypePlugins}
        >
          {content}
        </ReactMarkdown>
      </div>
    );
  }

  const before = content.slice(0, paywallIndex);
  const after = content.slice(paywallIndex + PAYWALL_COMMENT.length);

  return (
    <div className="article-content">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        rehypePlugins={rehypePlugins}
      >
        {before}
      </ReactMarkdown>
      <PaywallBanner />
      {after.trim() && (
        <div className="blur-sm select-none pointer-events-none" aria-hidden>
          <ReactMarkdown
            remarkPlugins={[remarkGfm]}
            rehypePlugins={rehypePlugins}
          >
            {after}
          </ReactMarkdown>
        </div>
      )}
    </div>
  );
}
