'use client';

import { useState, useEffect } from 'react';
import { useParams } from 'next/navigation';
import Link from 'next/link';
import { useAuth } from '@/lib/auth-context';
import { api } from '@/lib/api';
import type { UserProfile, Content, ApiResponse } from '@/types';
import { ApiError } from '@/lib/api';
import Avatar from '@/components/Avatar';
import ArticleCard from '@/components/ArticleCard';
import {
  Users,
  UserPlus,
  UserMinus,
  Calendar,
  FileText,
  Globe,
  ExternalLink,
  ShieldOff,
} from 'lucide-react';

interface SiteInfo {
  id: number;
  slug: string;
  name: string;
  tagline?: string;
  description?: string;
  logo_url?: string;
  cover_url?: string;
  accent_color?: string;
  language?: string;
  creator_id: number;
  settings?: string;
  default_site_url?: string;
}

interface NavigationItem {
  label: string;
  url: string;
}

export default function CreatorSitePage() {
  const params = useParams();
  const username = params.username as string;
  const { user: currentUser, isLoggedIn } = useAuth();

  const [profile, setProfile] = useState<UserProfile | null>(null);
  const [site, setSite] = useState<SiteInfo | null>(null);
  const [contents, setContents] = useState<Content[]>([]);
  const [loading, setLoading] = useState(true);
  const [suspended, setSuspended] = useState<{ message: string } | null>(null);
  const [isFollowing, setIsFollowing] = useState(false);
  const [followLoading, setFollowLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const perPage = 20;

  const isSelf = currentUser?.username === username;

  useEffect(() => {
    let cancelled = false;
    async function fetchData() {
      try {
        // Load profile and site info in parallel
        const [profileRes, siteRes, contentsRes] = await Promise.all([
          api.getUserProfile(username) as Promise<ApiResponse<UserProfile>>,
          api.getPublicSite(username).catch((err: unknown) => {
            // Check if this is a 403 suspended response
            if (err instanceof ApiError && err.code === 40301) {
              return { suspended: true, message: err.message || '该站点已暂停服务' };
            }
            return null;
          }) as Promise<ApiResponse<SiteInfo> | { suspended: true; message: string } | null>,
          api.getPublicSiteContents(username, 1, perPage).catch(() => ({ data: [], meta: { total: 0 } })) as Promise<ApiResponse<Content[]> & { meta?: { total: number } }>,
        ]);
        if (cancelled) return;

        // Check if site is suspended
        if (siteRes && 'suspended' in siteRes && siteRes.suspended) {
          setSuspended({ message: siteRes.message });
          setProfile(profileRes.data);
          setLoading(false);
          return;
        }

        setProfile(profileRes.data);
        if (siteRes && 'data' in siteRes && (siteRes as ApiResponse<SiteInfo>).data) {
          setSite((siteRes as ApiResponse<SiteInfo>).data);
        }
        setContents(contentsRes.data || []);
        setTotal((contentsRes as ApiResponse<Content[]> & { meta?: { total: number } }).meta?.total || 0);

        // Check follow status
        if (isLoggedIn && profileRes.data?.id && !isSelf) {
          try {
            const followRes = (await api.isFollowing(profileRes.data.id)) as ApiResponse<{ following: boolean }>;
            setIsFollowing(followRes.data?.following || false);
          } catch {
            // ignore
          }
        }
      } catch (err) {
        console.error('Failed to load site:', err);
      } finally {
        if (!cancelled) setLoading(false);
      }
    }
    fetchData();
    return () => { cancelled = true; };
  }, [username, isLoggedIn, isSelf]);

  // Load more
  const loadMore = async () => {
    const nextPage = page + 1;
    try {
      const res = (await api.getPublicSiteContents(username, nextPage, perPage)) as ApiResponse<Content[]>;
      setContents((prev) => [...prev, ...(res.data || [])]);
      setPage(nextPage);
    } catch (err) {
      console.error('Failed to load more:', err);
    }
  };

  const handleFollowToggle = async () => {
    if (!profile?.id || !isLoggedIn) return;
    setFollowLoading(true);
    try {
      if (isFollowing) {
        await api.unfollowUser(profile.id);
        setIsFollowing(false);
        setProfile((prev) => prev ? { ...prev, follower_count: Math.max(0, prev.follower_count - 1) } : prev);
      } else {
        await api.followUser(profile.id);
        setIsFollowing(true);
        setProfile((prev) => prev ? { ...prev, follower_count: prev.follower_count + 1 } : prev);
      }
    } catch (err) {
      console.error('Failed to toggle follow:', err);
    } finally {
      setFollowLoading(false);
    }
  };

  if (loading) {
    return (
      <div className="min-h-screen bg-bg pt-14">
        <div className="max-w-3xl mx-auto px-4 py-12">
          <div className="animate-pulse">
            <div className="h-40 w-full bg-bg-tertiary rounded-xl mb-6" />
            <div className="flex items-center gap-5 mb-8">
              <div className="w-20 h-20 rounded-full bg-bg-tertiary" />
              <div className="flex-1">
                <div className="h-6 w-40 bg-bg-tertiary rounded mb-2" />
                <div className="h-4 w-60 bg-bg-tertiary rounded" />
              </div>
            </div>
            {[...Array(3)].map((_, i) => (
              <div key={i} className="py-6 border-b border-border-light">
                <div className="h-5 w-3/4 bg-bg-tertiary rounded mb-2" />
                <div className="h-4 w-full bg-bg-tertiary rounded mb-1" />
                <div className="h-4 w-2/3 bg-bg-tertiary rounded" />
              </div>
            ))}
          </div>
        </div>
      </div>
    );
  }

  if (suspended) {
    return (
      <div className="min-h-screen bg-bg pt-14">
        <div className="max-w-3xl mx-auto px-4 py-20 text-center">
          <ShieldOff size={48} className="mx-auto text-red-400 mb-4" />
          <h1 className="text-xl font-bold text-text mb-3">站点已暂停</h1>
          <p className="text-text-secondary">{suspended.message}</p>
        </div>
      </div>
    );
  }

  if (!profile) {
    return (
      <div className="min-h-screen bg-bg pt-14">
        <div className="max-w-3xl mx-auto px-4 py-20 text-center">
          <Users size={40} className="mx-auto text-text-muted mb-3" />
          <h1 className="text-xl font-bold text-text mb-2">用户不存在</h1>
          <p className="text-text-secondary">无法找到该用户的主页。</p>
        </div>
      </div>
    );
  }

  const siteName = site?.name || profile.display_name || profile.username;
  const siteTagline = site?.tagline || profile.bio || '';
  const accentColor = site?.accent_color || '#3b82f6';
  const navigation = parseNavigation(site?.settings);

  return (
    <div className="min-h-screen bg-bg pt-14">
      {/* Cover image */}
      {site?.cover_url && (
        <div className="w-full h-48 md:h-64 overflow-hidden">
          <img
            src={site.cover_url}
            alt={siteName}
            className="w-full h-full object-cover"
          />
        </div>
      )}

      <div className="max-w-3xl mx-auto px-4 py-8">
        {/* Profile header */}
        <div className="flex items-start gap-5 mb-2">
          <Avatar
            src={site?.logo_url || profile.avatar_url}
            name={siteName}
            size="lg"
            className="!w-20 !h-20 -mt-10 border-4 border-bg rounded-full"
          />
          <div className="flex-1 min-w-0 pt-1">
            <h1 className="text-2xl font-bold text-text">{siteName}</h1>
            <p className="text-text-secondary text-sm">@{profile.username}</p>
          </div>

          {/* Follow button */}
          {isLoggedIn && !isSelf && (
            <button
              onClick={handleFollowToggle}
              disabled={followLoading}
              className={`inline-flex items-center gap-1.5 px-4 py-2 text-sm font-medium rounded-full transition-colors ${
                isFollowing
                  ? 'border border-border text-text-secondary hover:border-red-300 hover:text-red-500'
                  : 'text-white hover:opacity-90'
              }`}
              style={isFollowing ? {} : { backgroundColor: accentColor }}
            >
              {isFollowing ? (
                <>
                  <UserMinus size={15} />
                  已关注
                </>
              ) : (
                <>
                  <UserPlus size={15} />
                  关注
                </>
              )}
            </button>
          )}
        </div>

        {/* Tagline */}
        {siteTagline && (
          <p className="text-text-secondary text-sm mb-4 ml-[100px]">{siteTagline}</p>
        )}

        {/* Stats bar */}
        <div className="flex items-center gap-4 text-sm text-text-secondary mb-8 pb-6 border-b border-border-light">
          <span className="flex items-center gap-1">
            <Users size={14} />
            <strong className="text-text">{profile.follower_count}</strong> 粉丝
          </span>
          <span>
            <strong className="text-text">{profile.following_count}</strong> 关注
          </span>
          <span className="flex items-center gap-1">
            <FileText size={14} />
            <strong className="text-text">{total || profile.post_count}</strong> 文章
          </span>
          <span className="flex items-center gap-1 ml-auto">
            <Calendar size={14} />
            加入于 {new Date(profile.created_at).toLocaleDateString('zh-CN', { year: 'numeric', month: 'long' })}
          </span>
        </div>

        {navigation.length > 0 && (
          <nav className="flex flex-wrap items-center gap-4 mb-8 pb-6 border-b border-border-light">
            {navigation.map((item, idx) => (
              <Link
                key={`${item.url}-${idx}`}
                href={item.url}
                className="text-sm text-primary hover:underline"
              >
                {item.label}
              </Link>
            ))}
          </nav>
        )}

        {/* Content list */}
        {contents.length === 0 ? (
          <div className="py-16 text-center">
            <FileText size={32} className="mx-auto text-text-muted mb-2" />
            <p className="text-sm text-text-muted">还没有发布文章</p>
          </div>
        ) : (
          <>
            <div className="divide-y divide-border-light">
              {contents.map((content) => (
                <ArticleCard
                  key={content.id}
                  content={content}
                  linkPrefix={`/u/${username}/posts`}
                  assetBaseURL={site?.default_site_url}
                />
              ))}
            </div>

            {/* Load more */}
            {contents.length < total && (
              <div className="text-center mt-8">
                <button
                  onClick={loadMore}
                  className="px-6 py-2 text-sm font-medium border border-border rounded-full text-text-secondary hover:bg-bg-secondary transition-colors"
                >
                  加载更多
                </button>
              </div>
            )}
          </>
        )}
      </div>
    </div>
  );
}

function parseNavigation(settings?: string): NavigationItem[] {
  if (!settings) return [];
  try {
    const parsed = JSON.parse(settings) as { navigation?: NavigationItem[] };
    if (!Array.isArray(parsed.navigation)) return [];
    return parsed.navigation.filter((i) => i && i.label && i.url);
  } catch {
    return [];
  }
}
