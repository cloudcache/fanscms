'use client';

import { useState, useEffect, useCallback } from 'react';
import Link from 'next/link';
import { useAuth } from '@/lib/auth-context';
import { api } from '@/lib/api';
import type { Subscription, UserAccessInfo, ApiResponse, AuthTokens } from '@/types';
import Header from '@/components/Header';
import Footer from '@/components/Footer';
import ProtectedRoute from '@/components/ProtectedRoute';
import Avatar from '@/components/Avatar';

function tierBadgeColor(tier: string): string {
  switch (tier.toLowerCase()) {
    case 'premium':
      return 'bg-amber-100 text-amber-800';
    case 'pro':
      return 'bg-purple-100 text-purple-800';
    case 'basic':
      return 'bg-blue-100 text-blue-800';
    default:
      return 'bg-bg-tertiary text-text-secondary';
  }
}

function statusLabel(status: string): { text: string; className: string } {
  switch (status) {
    case 'active':
      return { text: '生效中', className: 'text-primary' };
    case 'expired':
      return { text: '已过期', className: 'text-text-muted' };
    case 'cancelled':
      return { text: '已取消', className: 'text-red-500' };
    default:
      return { text: status, className: 'text-text-secondary' };
  }
}

function ProfileContent() {
  const { user } = useAuth();
  const [editing, setEditing] = useState(false);
  const [displayName, setDisplayName] = useState('');
  const [avatarUrl, setAvatarUrl] = useState('');
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState('');

  const [subscriptions, setSubscriptions] = useState<Subscription[]>([]);
  const [accessInfo, setAccessInfo] = useState<UserAccessInfo | null>(null);
  const [loadingSubs, setLoadingSubs] = useState(true);

  // Change password state
  const [showPasswordForm, setShowPasswordForm] = useState(false);
  const [oldPassword, setOldPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [passwordSaving, setPasswordSaving] = useState(false);
  const [passwordError, setPasswordError] = useState('');
  const [passwordSuccess, setPasswordSuccess] = useState('');
  const [becomeCreatorLoading, setBecomeCreatorLoading] = useState(false);
  const [closingAccount, setClosingAccount] = useState(false);
  const [closeError, setCloseError] = useState('');

  const fetchSubscriptionData = useCallback(async () => {
    setLoadingSubs(true);
    try {
      const [subsRes, accessRes] = await Promise.all([
        api.getMySubscriptions() as Promise<ApiResponse<Subscription[]>>,
        api.getMyAccess() as Promise<ApiResponse<UserAccessInfo>>,
      ]);
      setSubscriptions(subsRes.data || []);
      setAccessInfo(accessRes.data || null);
    } catch {
      // silently fail, sections will show empty state
    } finally {
      setLoadingSubs(false);
    }
  }, []);

  useEffect(() => {
    fetchSubscriptionData();
  }, [fetchSubscriptionData]);

  useEffect(() => {
    if (user) {
      setDisplayName(user.display_name || '');
      setAvatarUrl(user.avatar_url || '');
    }
  }, [user]);

  const handleSave = async () => {
    setSaveError('');
    setSaving(true);
    try {
      await api.updateMe({ display_name: displayName, avatar_url: avatarUrl });
      setEditing(false);
      // Reload page to refresh user context
      window.location.reload();
    } catch (err: any) {
      setSaveError(err.message || '保存失败');
    } finally {
      setSaving(false);
    }
  };

  const handleBecomeCreator = async () => {
    setBecomeCreatorLoading(true);
    try {
      const res = (await api.becomeCreator()) as ApiResponse<AuthTokens>;
      api.setToken(res.data.access_token);
      if (typeof window !== 'undefined') localStorage.setItem('refresh_token', res.data.refresh_token);
      window.location.href = '/creator';
    } catch (err: any) {
      alert(err?.message || '开通创作者站点失败');
    } finally {
      setBecomeCreatorLoading(false);
    }
  };

  const handleCancel = () => {
    setDisplayName(user?.display_name || '');
    setAvatarUrl(user?.avatar_url || '');
    setEditing(false);
    setSaveError('');
  };

  const handleChangePassword = async () => {
    setPasswordError('');
    setPasswordSuccess('');

    if (newPassword.length < 6) {
      setPasswordError('新密码长度不能少于6位');
      return;
    }
    if (newPassword !== confirmPassword) {
      setPasswordError('两次输入的新密码不一致');
      return;
    }

    setPasswordSaving(true);
    try {
      await api.changeMyPassword(oldPassword, newPassword);
      setPasswordSuccess('密码修改成功');
      setOldPassword('');
      setNewPassword('');
      setConfirmPassword('');
      setTimeout(() => {
        setShowPasswordForm(false);
        setPasswordSuccess('');
      }, 2000);
    } catch (err: any) {
      const msg = err?.message || '';
      if (msg.includes('incorrect') || msg.includes('当前密码')) {
        setPasswordError('当前密码不正确');
      } else {
        setPasswordError(msg || '修改密码失败，请重试');
      }
    } finally {
      setPasswordSaving(false);
    }
  };

  const cancelPasswordChange = () => {
    setShowPasswordForm(false);
    setOldPassword('');
    setNewPassword('');
    setConfirmPassword('');
    setPasswordError('');
    setPasswordSuccess('');
  };

  const handleCloseAccount = async () => {
    if (!window.confirm('确定要注销账户吗？账户将立即停用，并在保留期后永久删除。')) return;
    setCloseError('');
    setClosingAccount(true);
    try {
      await api.closeAccount();
      api.setToken(null);
      if (typeof window !== 'undefined') {
        localStorage.removeItem('refresh_token');
      }
      window.location.href = '/login';
    } catch (err: any) {
      setCloseError(err?.message || '注销失败，请稍后重试');
    } finally {
      setClosingAccount(false);
    }
  };

  if (!user) return null;

  return (
    <div className="min-h-screen flex flex-col bg-bg">
      <Header />
      <main className="flex-1 pt-14">
        <div className="max-w-2xl mx-auto px-4 py-8">
          {/* Profile Header */}
          <div className="bg-bg border border-border rounded-2xl p-6 mb-6">
            <div className="flex flex-col sm:flex-row items-center sm:items-start gap-5">
              {/* Avatar */}
              <div className="relative group">
                <div className="w-24 h-24 rounded-full overflow-hidden">
                  {user.avatar_url ? (
                    <img
                      src={user.avatar_url}
                      alt={user.display_name || user.username}
                      className="w-full h-full object-cover"
                    />
                  ) : (
                    <Avatar
                      name={user.display_name || user.username}
                      className="!w-24 !h-24 !text-2xl"
                    />
                  )}
                </div>
                {!editing && (
                  <button
                    onClick={() => setEditing(true)}
                    className="absolute inset-0 rounded-full bg-black/40 opacity-0 group-hover:opacity-100 transition-opacity flex items-center justify-center"
                  >
                    <span className="text-white text-xs font-medium">编辑</span>
                  </button>
                )}
              </div>

              {/* Info */}
              <div className="flex-1 text-center sm:text-left">
                <h1 className="text-xl font-bold text-text">
                  {user.display_name || user.username}
                </h1>
                <p className="text-text-secondary text-sm mt-0.5">@{user.username}</p>
                <p className="text-text-muted text-sm mt-1">{user.email}</p>
                {!editing && (
                  <button
                    onClick={() => setEditing(true)}
                    className="mt-3 px-4 py-1.5 text-sm border border-border rounded-full text-text-secondary hover:text-text hover:border-text-secondary transition-colors"
                  >
                    编辑资料
                  </button>
                )}
              </div>
            </div>

            {/* Edit Mode */}
            {editing && (
              <div className="mt-6 pt-6 border-t border-border space-y-4">
                {saveError && (
                  <div className="p-3 rounded-lg bg-red-50 text-red-600 text-sm">
                    {saveError}
                  </div>
                )}
                <div>
                  <label className="block text-sm font-medium text-text mb-1.5">
                    显示名称
                  </label>
                  <input
                    type="text"
                    value={displayName}
                    onChange={(e) => setDisplayName(e.target.value)}
                    placeholder="输入显示名称"
                    className="w-full px-4 py-2.5 rounded-lg border border-border bg-bg text-text placeholder:text-text-muted text-sm outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary transition-all"
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-text mb-1.5">
                    头像链接
                  </label>
                  <input
                    type="url"
                    value={avatarUrl}
                    onChange={(e) => setAvatarUrl(e.target.value)}
                    placeholder="https://example.com/avatar.jpg"
                    className="w-full px-4 py-2.5 rounded-lg border border-border bg-bg text-text placeholder:text-text-muted text-sm outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary transition-all"
                  />
                </div>
                <div className="flex gap-3">
                  <button
                    onClick={handleSave}
                    disabled={saving}
                    className="px-5 py-2 bg-primary text-white rounded-full text-sm font-medium hover:bg-primary-hover transition-colors disabled:opacity-60"
                  >
                    {saving ? '保存中...' : '保存'}
                  </button>
                  <button
                    onClick={handleCancel}
                    className="px-5 py-2 border border-border rounded-full text-sm text-text-secondary hover:text-text hover:border-text-secondary transition-colors"
                  >
                    取消
                  </button>
                </div>
              </div>
            )}
          </div>

          {user && !(user.roles || []).includes('creator') && (
            <div className="bg-bg border border-border rounded-2xl p-6 mb-6">
              <h2 className="text-lg font-semibold text-text mb-2">开通创作者站点</h2>
              <p className="text-sm text-text-secondary mb-4">注册账号默认是会员。如果你要发布内容、开通独立站点并变现，可以一键开通创作者站点。</p>
              <button
                onClick={handleBecomeCreator}
                disabled={becomeCreatorLoading}
                className="px-5 py-2 bg-primary text-white rounded-full text-sm font-medium hover:bg-primary-hover transition-colors disabled:opacity-60"
              >
                {becomeCreatorLoading ? '开通中...' : '开通创作者站点'}
              </button>
            </div>
          )}

          {/* Subscriptions Section */}
          <div className="bg-bg border border-border rounded-2xl p-6 mb-6">
            <h2 className="text-lg font-semibold text-text mb-4">我的订阅</h2>
            {loadingSubs ? (
              <div className="flex justify-center py-6">
                <div className="w-6 h-6 border-2 border-primary border-t-transparent rounded-full animate-spin" />
              </div>
            ) : subscriptions.length > 0 ? (
              <div className="space-y-3">
                {subscriptions.map((sub) => {
                  const status = statusLabel(sub.status);
                  return (
                    <div
                      key={sub.id}
                      className="flex items-center justify-between p-4 rounded-xl bg-bg-secondary"
                    >
                      <div className="flex-1 min-w-0">
                        <div className="flex items-center gap-2 mb-1">
                          <span className="font-medium text-text text-sm truncate">
                            {sub.product.name}
                          </span>
                          <span
                            className={`px-2 py-0.5 rounded-full text-xs font-medium ${tierBadgeColor(sub.tier)}`}
                          >
                            {sub.tier}
                          </span>
                        </div>
                        <div className="flex items-center gap-3 text-xs text-text-muted">
                          <span className={status.className}>{status.text}</span>
                          {sub.expires_at && (
                            <span>
                              到期: {new Date(sub.expires_at).toLocaleDateString('zh-CN')}
                            </span>
                          )}
                        </div>
                      </div>
                    </div>
                  );
                })}
              </div>
            ) : (
              <div className="text-center py-6">
                <p className="text-text-muted text-sm mb-3">尚未订阅</p>
                <Link
                  href="/pricing"
                  className="inline-block px-5 py-2 bg-primary text-white rounded-full text-sm font-medium hover:bg-primary-hover transition-colors"
                >
                  查看订阅方案
                </Link>
              </div>
            )}
          </div>

          {/* Access Info Section */}
          <div className="bg-bg border border-border rounded-2xl p-6 mb-6">
            <h2 className="text-lg font-semibold text-text mb-4">访问权限</h2>
            {loadingSubs ? (
              <div className="flex justify-center py-6">
                <div className="w-6 h-6 border-2 border-primary border-t-transparent rounded-full animate-spin" />
              </div>
            ) : accessInfo ? (
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
                <div className="p-4 rounded-xl bg-bg-secondary text-center">
                  <p className="text-xs text-text-muted mb-1">当前等级</p>
                  <p className="text-lg font-semibold text-text">{accessInfo.tier || '--'}</p>
                </div>
                <div className="p-4 rounded-xl bg-bg-secondary text-center">
                  <p className="text-xs text-text-muted mb-1">订阅类型</p>
                  <p className="text-sm font-medium text-text">
                    {accessInfo.has_recurring
                      ? '周期订阅'
                      : accessInfo.has_one_time
                        ? '一次性'
                        : '无'}
                  </p>
                </div>
                <div className="p-4 rounded-xl bg-bg-secondary text-center">
                  <p className="text-xs text-text-muted mb-1">剩余天数</p>
                  <p className="text-lg font-semibold text-text">
                    {accessInfo.remaining_days > 0 ? `${accessInfo.remaining_days} 天` : '--'}
                  </p>
                </div>
              </div>
            ) : (
              <p className="text-text-muted text-sm text-center py-4">暂无访问权限信息</p>
            )}
          </div>

          {/* Account Security Section */}
          <div className="bg-bg border border-border rounded-2xl p-6">
            <h2 className="text-lg font-semibold text-text mb-4">账号安全</h2>
            {!showPasswordForm ? (
              <div className="flex items-center justify-between p-4 rounded-xl bg-bg-secondary">
                <div>
                  <p className="text-sm font-medium text-text">修改密码</p>
                  <p className="text-xs text-text-muted mt-0.5">定期修改密码以保护账号安全</p>
                </div>
                <button
                  onClick={() => setShowPasswordForm(true)}
                  className="px-4 py-1.5 text-sm border border-border rounded-full text-text-secondary hover:text-text hover:border-text-secondary transition-colors"
                >
                  修改
                </button>
              </div>
            ) : (
              <div className="space-y-4">
                {passwordError && (
                  <div className="p-3 rounded-lg bg-red-50 text-red-600 text-sm">
                    {passwordError}
                  </div>
                )}
                {passwordSuccess && (
                  <div className="p-3 rounded-lg bg-green-50 text-green-600 text-sm">
                    {passwordSuccess}
                  </div>
                )}
                <div>
                  <label className="block text-sm font-medium text-text mb-1.5">当前密码</label>
                  <input
                    type="password"
                    value={oldPassword}
                    onChange={(e) => setOldPassword(e.target.value)}
                    placeholder="输入当前密码"
                    className="w-full px-4 py-2.5 rounded-lg border border-border bg-bg text-text placeholder:text-text-muted text-sm outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary transition-all"
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-text mb-1.5">新密码</label>
                  <input
                    type="password"
                    value={newPassword}
                    onChange={(e) => setNewPassword(e.target.value)}
                    placeholder="至少6位字符"
                    className="w-full px-4 py-2.5 rounded-lg border border-border bg-bg text-text placeholder:text-text-muted text-sm outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary transition-all"
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-text mb-1.5">确认新密码</label>
                  <input
                    type="password"
                    value={confirmPassword}
                    onChange={(e) => setConfirmPassword(e.target.value)}
                    placeholder="再次输入新密码"
                    className="w-full px-4 py-2.5 rounded-lg border border-border bg-bg text-text placeholder:text-text-muted text-sm outline-none focus:ring-2 focus:ring-primary/30 focus:border-primary transition-all"
                  />
                </div>
                <div className="flex gap-3">
                  <button
                    onClick={handleChangePassword}
                    disabled={passwordSaving || !oldPassword || !newPassword || !confirmPassword}
                    className="px-5 py-2 bg-primary text-white rounded-full text-sm font-medium hover:bg-primary-hover transition-colors disabled:opacity-60"
                  >
                    {passwordSaving ? '提交中...' : '确认修改'}
                  </button>
                  <button
                    onClick={cancelPasswordChange}
                    className="px-5 py-2 border border-border rounded-full text-sm text-text-secondary hover:text-text hover:border-text-secondary transition-colors"
                  >
                    取消
                  </button>
                </div>
              </div>
            )}
          </div>
          {/* Danger Zone */}
          <div className="bg-bg border border-red-200 rounded-2xl p-6">
            <h2 className="text-lg font-semibold text-red-600 mb-2">注销账户</h2>
            <p className="text-sm text-text-secondary mb-4">
              注销后账户会立即停用并退出登录，保留期结束后数据将被永久删除。此操作不可自助撤销。
            </p>
            {closeError && (
              <div className="mb-3 p-3 rounded-lg bg-red-50 text-red-600 text-sm">{closeError}</div>
            )}
            <button
              onClick={handleCloseAccount}
              disabled={closingAccount}
              className="px-5 py-2 bg-red-600 text-white rounded-full text-sm font-medium hover:bg-red-700 transition-colors disabled:opacity-60"
            >
              {closingAccount ? '处理中...' : '注销账户'}
            </button>
          </div>
        </div>
      </main>
      <Footer />
    </div>
  );
}

export default function ProfilePage() {
  return (
    <ProtectedRoute>
      <ProfileContent />
    </ProtectedRoute>
  );
}
