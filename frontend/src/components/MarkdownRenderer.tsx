'use client';

import { useMemo, useState, useEffect } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import remarkMath from 'remark-math';
import rehypeKatex from 'rehype-katex';
import rehypeRaw from 'rehype-raw';
import PaywallBanner from '@/components/PaywallBanner';
import { rehypeSanitizeLite } from '@/lib/sanitize';

interface MarkdownRendererProps {
  content: string;
}

const PAYWALL_COMMENT = '<!-- 此内容需要订阅后查看 -->';

function normalizePreviewMarkdown(source: string) {
  return source
    .split('\n')
    .map((line) => {
      const trimmed = line.trim();
      if (trimmed.startsWith('**|') && trimmed.endsWith('|**')) {
        return line.replace(/\*\*\s*\|/, '|').replace(/\|\s*\*\*$/, '|');
      }
      if (trimmed.startsWith('__|') && trimmed.endsWith('|__')) {
        return line.replace(/__\s*\|/, '|').replace(/\|\s*__$/, '|');
      }
      return line;
    })
    .join('\n');
}

function useRehypeHighlightLite() {
  const [plugin, setPlugin] = useState<any>(null);
  useEffect(() => {
    import('@/lib/rehype-highlight-lite').then((mod) => {
      setPlugin(() => mod.default);
    });
  }, []);
  return plugin;
}

export default function MarkdownRenderer({ content }: MarkdownRendererProps) {
  const rehypeHighlightLite = useRehypeHighlightLite();
  const rehypePlugins = useMemo(
    () => (rehypeHighlightLite ? [rehypeRaw, rehypeSanitizeLite(), rehypeKatex, rehypeHighlightLite] : [rehypeRaw, rehypeSanitizeLite(), rehypeKatex]),
    [rehypeHighlightLite]
  );
  const remarkPlugins = useMemo(() => [remarkMath, remarkGfm], []);
  const normalizedContent = useMemo(() => normalizePreviewMarkdown(content), [content]);

  // Split content around paywall placeholder
  const paywallIndex = normalizedContent.indexOf(PAYWALL_COMMENT);

  if (paywallIndex === -1) {
    return (
      <div className="article-content">
        <ReactMarkdown
          remarkPlugins={remarkPlugins}
          rehypePlugins={rehypePlugins}
        >
          {normalizedContent}
        </ReactMarkdown>
      </div>
    );
  }

  const before = normalizedContent.slice(0, paywallIndex);
  const after = normalizedContent.slice(paywallIndex + PAYWALL_COMMENT.length);

  return (
    <div className="article-content">
      <ReactMarkdown
        remarkPlugins={remarkPlugins}
        rehypePlugins={rehypePlugins}
      >
        {before}
      </ReactMarkdown>
      <PaywallBanner />
      {after.trim() && (
        <div className="blur-sm select-none pointer-events-none" aria-hidden>
          <ReactMarkdown
            remarkPlugins={remarkPlugins}
            rehypePlugins={rehypePlugins}
          >
            {after}
          </ReactMarkdown>
        </div>
      )}
    </div>
  );
}
