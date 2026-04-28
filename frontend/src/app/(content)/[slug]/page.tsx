import type { Metadata } from 'next';
import ArticleContent from './ArticleContent';

interface Props {
  params: Promise<{ slug: string }>;
}

/**
 * generateMetadata runs server-side so the real article title appears in the
 * HTML <title> on the initial response — correct for browser tabs, social
 * sharing previews, and search engine indexing.
 */
export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { slug } = await params;
  try {
    const apiBase =
      process.env.NEXT_PUBLIC_API_BASE?.startsWith('/')
        ? `${process.env.NEXT_PUBLIC_INTERNAL_API_BASE ?? 'http://localhost:8080'}${process.env.NEXT_PUBLIC_API_BASE}`
        : (process.env.NEXT_PUBLIC_API_BASE ?? 'http://localhost:8080/api/v1');

    const res = await fetch(
      `${apiBase}/contents/${slug}`,
      { next: { revalidate: 60 } },
    );
    if (res.ok) {
      const json = await res.json();
      const title: string | undefined = json?.data?.title;
      const excerpt: string | undefined = json?.data?.excerpt;
      const cover: string | undefined = json?.data?.cover_image_url;
      if (title) {
        return {
          title,
          description: excerpt,
          openGraph: {
            title,
            description: excerpt,
            ...(cover ? { images: [cover] } : {}),
          },
          twitter: {
            card: 'summary_large_image',
            title,
            description: excerpt,
            ...(cover ? { images: [cover] } : {}),
          },
        };
      }
    }
  } catch {
    // Fall through to default
  }
  return { title: 'LookingGlass CMS' };
}

export default function Page() {
  return <ArticleContent />;
}
