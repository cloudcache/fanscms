import type { Metadata } from 'next';
import SitePostContent from './SitePostContent';

interface Props {
  params: Promise<{ username: string; slug: string }>;
}

/**
 * generateMetadata runs server-side before the page renders, so the real
 * article title appears in the HTML <title> tag on the initial response.
 * This makes the title correct for:
 *   - Browser tab (shown immediately, no hydration wait)
 *   - Social sharing / Open Graph previews
 *   - Search engine indexing
 */
export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { username, slug } = await params;
  try {
    // Server-side fetch — Next.js rewrites (/api/* → localhost:8080) do NOT
    // apply here.  We build an absolute URL using explicit env vars.
    //   BACKEND_ORIGIN          — preferred: the backend's internal origin
    //                             e.g. "http://backend:8080" in Docker deployments
    //   NEXT_PUBLIC_INTERNAL_API_BASE — legacy alias (same purpose)
    //   fallback                — http://localhost:8080 (single-server setups)
    const backendBase =
      process.env.BACKEND_ORIGIN ??
      process.env.NEXT_PUBLIC_INTERNAL_API_BASE ??
      'http://localhost:8080';
    const apiPath = process.env.NEXT_PUBLIC_API_BASE?.startsWith('/')
      ? process.env.NEXT_PUBLIC_API_BASE
      : '/api/v1';
    const apiBase = `${backendBase}${apiPath}`;

    const res = await fetch(
      `${apiBase}/site/${username}/contents/${slug}`,
      { next: { revalidate: 60 } }, // cache for 60 s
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
  // The client component handles all data fetching and interactivity.
  // It reads username and slug from useParams() internally.
  return <SitePostContent />;
}
