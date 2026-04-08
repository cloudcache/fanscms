'use client';

import { useState, useEffect } from 'react';
import { useRouter } from 'next/navigation';
import Link from 'next/link';
import { useAuth } from '@/lib/auth-context';
import { api } from '@/lib/api';
import type { CreatorApplication, ApiResponse } from '@/types';
import {
  PenLine,
  DollarSign,
  Award,
  Clock,
  CheckCircle2,
  XCircle,
  Sparkles,
  Ticket,
} from 'lucide-react';

const CREATOR_ROLES = ['creator', 'editor', 'admin', 'super_admin'];

export default function BecomeCreatorPage() {
  const { user, isLoading, isLoggedIn } = useAuth();
  const router = useRouter();

  const [application, setApplication] = useState<CreatorApplication | null>(null);
  const [loadingStatus, setLoadingStatus] = useState(true);

  // Application form
  const [applicationText, setApplicationText] = useState('');
  const [portfolioUrls, setPortfolioUrls] = useState('');
  const [applying, setApplying] = useState(false);
  const [applyError, setApplyError] = useState('');
  const [applySuccess, setApplySuccess] = useState(false);

  // Invitation code
  const [inviteCode, setInviteCode] = useState('');
  const [redeeming, setRedeeming] = useState(false);
  const [redeemError, setRedeemError] = useState('');
  const [redeemSuccess, setRedeemSuccess] = useState(false);

  const isCreator = user?.roles?.some((r) => CREATOR_ROLES.includes(r));

  useEffect(() => {
    if (!isLoading && !isLoggedIn) {
      router.replace('/login');
      return;
    }
    if (!isLoading && isLoggedIn && !isCreator) {
      api.creatorGetApplicationStatus()
        .then((res) => {
          const data = res as ApiResponse<CreatorApplication>;
          setApplication(data.data);
        })
        .catch(() => {
          // No application yet, that's fine
        })
        .finally(() => setLoadingStatus(false));
    } else {
      setLoadingStatus(false);
    }
  }, [isLoading, isLoggedIn, isCreator, router]);

  const handleApply = async () => {
    if (!applicationText.trim()) {
      setApplyError('请填写申请理由');
      return;
    }
    setApplying(true);
    setApplyError('');
    try {
      const urls = portfolioUrls
        .split('\n')
        .map((u) => u.trim())
        .filter((u) => u.length > 0);
      await api.creatorApply(applicationText.trim(), urls);
      setApplySuccess(true);
      // Reload status
      const res = (await api.creatorGetApplicationStatus()) as ApiResponse<CreatorApplication>;
      setApplication(res.data);
    } catch (err: any) {
      setApplyError(err.message || '提交失败');
    } finally {
      setApplying(false);
    }
  };

  const handleRedeem = async () => {
    if (!inviteCode.trim()) {
      setRedeemError('请输入邀请码');
      return;
    }
    setRedeeming(true);
    setRedeemError('');
    try {
      await api.creatorRedeemInvitation(inviteCode.trim());
      setRedeemSuccess(true);
      // Redirect after short delay
      setTimeout(() => router.push('/creator'), 1500);
    } catch (err: any) {
      setRedeemError(err.message || '兑换失败');
    } finally {
      setRedeeming(false);
    }
  };

  if (isLoading || loadingStatus) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <div className="w-8 h-8 border-2 border-primary border-t-transparent rounded-full animate-spin" />
      </div>
    );
  }

  // Already a creator
  if (isCreator) {
    return (
      <div className="min-h-screen bg-bg pt-20">
        <div className="max-w-lg mx-auto text-center px-4">
          <CheckCircle2 size={48} className="mx-auto text-green-500 mb-4" />
          <h1 className="text-2xl font-bold text-text mb-2">你已经是创作者了</h1>
          <p className="text-text-secondary mb-6">开始创作你的内容吧</p>
          <Link
            href="/creator"
            className="inline-flex items-center gap-2 px-6 py-3 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary-hover transition-colors"
          >
            进入创作者中心
          </Link>
        </div>
      </div>
    );
  }

  // Pending application
  if (application?.status === 'pending') {
    return (
      <div className="min-h-screen bg-bg pt-20">
        <div className="max-w-lg mx-auto text-center px-4">
          <Clock size={48} className="mx-auto text-amber-500 mb-4" />
          <h1 className="text-2xl font-bold text-text mb-2">申请审核中</h1>
          <p className="text-text-secondary mb-2">你的创作者申请正在审核中，请耐心等待。</p>
          <span className="inline-block px-3 py-1 bg-amber-100 text-amber-700 rounded-full text-sm font-medium">
            审核中...
          </span>
          <p className="text-xs text-text-muted mt-6">
            提交时间: {new Date(application.created_at).toLocaleString('zh-CN')}
          </p>
        </div>
      </div>
    );
  }

  // Rejected
  const wasRejected = application?.status === 'rejected';

  return (
    <div className="min-h-screen bg-bg pt-14">
      <div className="max-w-4xl mx-auto px-4 py-12">
        {/* Hero */}
        <div className="text-center mb-12">
          <Sparkles size={40} className="mx-auto text-primary mb-4" />
          <h1 className="text-3xl font-bold text-text mb-3">成为创作者</h1>
          <p className="text-text-secondary max-w-lg mx-auto">
            在 LookingGlass 上发布原创内容，建立你的读者群体，获得订阅收入。
          </p>
        </div>

        {/* Benefits */}
        <div className="grid grid-cols-1 md:grid-cols-3 gap-6 mb-12">
          <div className="bg-white rounded-xl border border-border p-6 text-center">
            <div className="w-12 h-12 rounded-xl bg-blue-50 flex items-center justify-center mx-auto mb-3">
              <PenLine size={24} className="text-blue-600" />
            </div>
            <h3 className="font-semibold text-text mb-1">发布原创内容</h3>
            <p className="text-sm text-text-secondary">
              使用 Markdown 编辑器创作文章，支持图片上传和版本管理。
            </p>
          </div>
          <div className="bg-white rounded-xl border border-border p-6 text-center">
            <div className="w-12 h-12 rounded-xl bg-green-50 flex items-center justify-center mx-auto mb-3">
              <DollarSign size={24} className="text-green-600" />
            </div>
            <h3 className="font-semibold text-text mb-1">获得订阅收入</h3>
            <p className="text-sm text-text-secondary">
              设置付费内容，通过订阅模式获得持续收入。
            </p>
          </div>
          <div className="bg-white rounded-xl border border-border p-6 text-center">
            <div className="w-12 h-12 rounded-xl bg-purple-50 flex items-center justify-center mx-auto mb-3">
              <Award size={24} className="text-purple-600" />
            </div>
            <h3 className="font-semibold text-text mb-1">建立个人品牌</h3>
            <p className="text-sm text-text-secondary">
              拥有个人主页，积累粉丝，建立你的个人品牌影响力。
            </p>
          </div>
        </div>

        {/* Rejected notice */}
        {wasRejected && (
          <div className="mb-6 px-4 py-3 rounded-lg bg-red-50 border border-red-200 flex items-start gap-3">
            <XCircle size={18} className="text-red-500 mt-0.5 shrink-0" />
            <div>
              <p className="text-sm font-medium text-red-700">上次申请未通过</p>
              {application?.review_note && (
                <p className="text-sm text-red-600 mt-1">{application.review_note}</p>
              )}
              <p className="text-xs text-red-500 mt-1">你可以重新提交申请。</p>
            </div>
          </div>
        )}

        {/* Two paths */}
        <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
          {/* Application path */}
          <div className="bg-white rounded-xl border border-border p-6">
            <div className="flex items-center gap-2 mb-4">
              <PenLine size={18} className="text-primary" />
              <h2 className="text-lg font-semibold text-text">申请通道</h2>
            </div>

            {applySuccess ? (
              <div className="text-center py-8">
                <CheckCircle2 size={32} className="mx-auto text-green-500 mb-2" />
                <p className="text-sm text-text">申请已提交，请等待审核。</p>
              </div>
            ) : (
              <div className="space-y-4">
                <div>
                  <label className="block text-sm font-medium text-text mb-1.5">申请理由</label>
                  <textarea
                    value={applicationText}
                    onChange={(e) => setApplicationText(e.target.value)}
                    placeholder="请介绍你自己，以及你想在平台上创作什么样的内容..."
                    rows={4}
                    className="w-full px-4 py-3 rounded-lg border border-border bg-white text-sm text-text placeholder:text-text-muted focus:outline-none focus:border-primary resize-none transition-colors"
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-text mb-1.5">作品链接（可选，每行一个）</label>
                  <textarea
                    value={portfolioUrls}
                    onChange={(e) => setPortfolioUrls(e.target.value)}
                    placeholder="https://your-blog.com&#10;https://github.com/yourname"
                    rows={3}
                    className="w-full px-4 py-3 rounded-lg border border-border bg-white text-sm text-text placeholder:text-text-muted focus:outline-none focus:border-primary resize-none transition-colors"
                  />
                </div>
                {applyError && (
                  <p className="text-sm text-red-600">{applyError}</p>
                )}
                <button
                  onClick={handleApply}
                  disabled={applying}
                  className="w-full py-2.5 bg-primary text-white text-sm font-medium rounded-lg hover:bg-primary-hover disabled:opacity-50 transition-colors"
                >
                  {applying ? '提交中...' : '提交申请'}
                </button>
              </div>
            )}
          </div>

          {/* Invitation code path */}
          <div className="bg-white rounded-xl border border-border p-6">
            <div className="flex items-center gap-2 mb-4">
              <Ticket size={18} className="text-primary" />
              <h2 className="text-lg font-semibold text-text">邀请码</h2>
            </div>

            {redeemSuccess ? (
              <div className="text-center py-8">
                <CheckCircle2 size={32} className="mx-auto text-green-500 mb-2" />
                <p className="text-sm text-text">邀请码兑换成功！正在跳转...</p>
              </div>
            ) : (
              <div className="space-y-4">
                <p className="text-sm text-text-secondary">
                  如果你已获得邀请码，可以直接输入以激活创作者身份。
                </p>
                <div>
                  <label className="block text-sm font-medium text-text mb-1.5">邀请码</label>
                  <input
                    type="text"
                    value={inviteCode}
                    onChange={(e) => setInviteCode(e.target.value)}
                    placeholder="输入邀请码"
                    className="w-full h-10 px-4 rounded-lg border border-border bg-white text-sm text-text placeholder:text-text-muted focus:outline-none focus:border-primary transition-colors"
                  />
                </div>
                {redeemError && (
                  <p className="text-sm text-red-600">{redeemError}</p>
                )}
                <button
                  onClick={handleRedeem}
                  disabled={redeeming}
                  className="w-full py-2.5 border border-primary text-primary text-sm font-medium rounded-lg hover:bg-primary hover:text-white disabled:opacity-50 transition-colors"
                >
                  {redeeming ? '兑换中...' : '兑换邀请码'}
                </button>
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
