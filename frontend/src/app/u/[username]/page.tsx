'use client';

import { useState, useEffect } from 'react';
import { useParams } from 'next/navigation';
import { useAuth } from '@/lib/auth-context';
import { api } from '@/lib/api';
import type { UserProfile, Content, ApiResponse } from '@/types';
import Avatar from '@/components/Avatar';
import ArticleCard from '@/components/ArticleCard';
import {
  Users,
  UserPlus,
  UserMinus,
  Calendar,
  FileText,
} from 'lucide-react';

export default function CreatorProfilePage() {
  const params = useParams();
  const username = params.username as string;
  const { user: currentUser, isLoggedIn } = useAuth();

  const [profile, setProfile] = useState<UserProfile | null>(null);
  const [contents, setContents] = useState<Content[]>([]);
  const [loading, setLoading] = useState(true);
  const [isFollowing, setIsFollowing] = useState(false);
  const [followLoading, setFollowLoading] = useState(false);
  const [activeTab, setActiveTab] = useState<'articles' | 'about'>('articles');

  const isSelf = currentUser?.username === username;

  useEffect(() => {
    let cancelled = false;
    async function fetchProfile() {
      try {
        const [profileRes, contentsRes] = await Promise.all([
          api.getUserProfile(username) as Promise<ApiResponse<UserProfile>>,
          api.getUserContents(username) as Promise<ApiResponse<Content[]>>,
        ]);
        if (cancelled) return;
        setProfile(profileRes.data);
        setContents(contentsRes.data || []);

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
        console.error('Failed to load profile:', err);
      } finally {
        if (!cancelled) setLoading(false);
      }
    }
    fetchProfile();
    return () => { cancelled = true; };
  }, [username, isLoggedIn, isSelf]);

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
            <div className="flex items-center gap-5 mb-8">
              <div className="w-20 h-20 rounded-full bg-bg-tertiary" />
              <div className="flex-1">
                <div className="h-6 w-40 bg-bg-tertiary rounded mb-2" />
                <div className="h-4 w-24 bg-bg-tertiary rounded mb-2" />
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

  return (
    <div className="min-h-screen bg-bg pt-14">
      <div className="max-w-3xl mx-auto px-4 py-12">
        {/* Profile header */}
        <div className="flex items-start gap-5 mb-8">
          <Avatar
            src={profile.avatar_url}
            name={profile.display_name || profile.username}
            size="lg"
            className="!w-20 !h-20"
          />
          <div className="flex-1 min-w-0">
            <h1 className="text-2xl font-bold text-text">{profile.display_name || profile.username}</h1>
            <p className="text-text-secondary text-sm">@{profile.username}</p>
            {profile.bio && (
              <p className="text-text-secondary text-sm mt-2">{profile.bio}</p>
            )}
            <div className="flex items-center gap-4 mt-3 text-sm text-text-secondary">
              <span className="flex items-center gap-1">
                <Users size={14} />
                <strong className="text-text">{profile.follower_count}</strong> 粉丝
              </span>
              <span>
                <strong className="text-text">{profile.following_count}</strong> 关注
              </span>
              <span className="flex items-center gap-1">
                <FileText size={14} />
                <strong className="text-text">{profile.post_count}</strong> 文章
              </span>
            </div>
          </div>

          {/* Follow button */}
          {isLoggedIn && !isSelf && (
            <button
              onClick={handleFollowToggle}
              disabled={followLoading}
              className={`inline-flex items-center gap-1.5 px-4 py-2 text-sm font-medium rounded-full transition-colors ${
                isFollowing
                  ? 'border border-border text-text-secondary hover:border-red-300 hover:text-red-500'
                  : 'bg-primary text-white hover:bg-primary-hover'
              }`}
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

        {/* Tab bar */}
        <div className="border-b border-border mb-6">
          <div className="flex gap-6">
            <button
              onClick={() => setActiveTab('articles')}
              className={`pb-3 text-sm font-medium transition-colors border-b-2 ${
                activeTab === 'articles'
                  ? 'border-primary text-text'
                  : 'border-transparent text-text-secondary hover:text-text'
              }`}
            >
              文章
            </button>
            <button
              onClick={() => setActiveTab('about')}
              className={`pb-3 text-sm font-medium transition-colors border-b-2 ${
                activeTab === 'about'
                  ? 'border-primary text-text'
                  : 'border-transparent text-text-secondary hover:text-text'
              }`}
            >
              关于
            </button>
          </div>
        </div>

        {/* Tab content */}
        {activeTab === 'articles' ? (
          <div>
            {contents.length === 0 ? (
              <div className="py-16 text-center">
                <FileText size={32} className="mx-auto text-text-muted mb-2" />
                <p className="text-sm text-text-muted">还没有发布文章</p>
              </div>
            ) : (
              <div className="divide-y divide-border-light">
                {contents.map((content) => (
                  <ArticleCard key={content.id} content={content} />
                ))}
              </div>
            )}
          </div>
        ) : (
          <div className="py-8">
            {profile.bio ? (
              <p className="text-text leading-relaxed">{profile.bio}</p>
            ) : (
              <p className="text-text-muted text-sm">这位创作者还没有填写个人简介。</p>
            )}
            <div className="mt-6 text-sm text-text-muted flex items-center gap-1">
              <Calendar size={14} />
              加入于 {new Date(profile.created_at).toLocaleDateString('zh-CN', { year: 'numeric', month: 'long' })}
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
