'use client';

import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import rehypeRaw from 'rehype-raw';
import rehypeHighlight from 'rehype-highlight';
import PaywallBanner from '@/components/PaywallBanner';

interface MarkdownRendererProps {
  content: string;
}

const PAYWALL_COMMENT = '<!-- 此内容需要订阅后查看 -->';

export default function MarkdownRenderer({ content }: MarkdownRendererProps) {
  // Split content around paywall placeholder
  const paywallIndex = content.indexOf(PAYWALL_COMMENT);

  if (paywallIndex === -1) {
    return (
      <div className="article-content">
        <ReactMarkdown
          remarkPlugins={[remarkGfm]}
          rehypePlugins={[rehypeRaw, rehypeHighlight]}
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
        rehypePlugins={[rehypeRaw, rehypeHighlight]}
      >
        {before}
      </ReactMarkdown>
      <PaywallBanner />
      {after.trim() && (
        <div className="blur-sm select-none pointer-events-none" aria-hidden>
          <ReactMarkdown
            remarkPlugins={[remarkGfm]}
            rehypePlugins={[rehypeRaw, rehypeHighlight]}
          >
            {after}
          </ReactMarkdown>
        </div>
      )}
    </div>
  );
}
