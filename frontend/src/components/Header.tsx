'use client';

import { useState, useRef, useEffect } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { Search, PenLine, Bell, Menu, X, LogOut, User, Settings, Shield, LayoutDashboard, Sparkles, Wallet } from 'lucide-react';
import { useAuth } from '@/lib/auth-context';
import Avatar from './Avatar';

const CREATOR_ROLES = ['creator', 'editor', 'admin', 'super_admin'];
const ADMIN_ROLES = ['admin', 'super_admin'];

export default function Header() {
  const { user, isLoggedIn, logout } = useAuth();
  const isCreator = user?.roles?.some((r) => CREATOR_ROLES.includes(r));
  const isAdmin = user?.roles?.some((r) => ADMIN_ROLES.includes(r));
  const router = useRouter();
  const [menuOpen, setMenuOpen] = useState(false);
  const [dropdownOpen, setDropdownOpen] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');
  const dropdownRef = useRef<HTMLDivElement>(null);

  // Close dropdown on outside click
  useEffect(() => {
    function handleClick(e: MouseEvent) {
      if (dropdownRef.current && !dropdownRef.current.contains(e.target as Node)) {
        setDropdownOpen(false);
      }
    }
    document.addEventListener('mousedown', handleClick);
    return () => document.removeEventListener('mousedown', handleClick);
  }, []);

  const handleSearch = (e: React.FormEvent) => {
    e.preventDefault();
    if (searchQuery.trim()) {
      router.push(`/search?q=${encodeURIComponent(searchQuery.trim())}`);
      setSearchQuery('');
    }
  };

  const handleLogout = async () => {
    setDropdownOpen(false);
    await logout();
    router.push('/');
  };

  return (
    <header className="fixed top-0 left-0 right-0 z-50 bg-bg border-b border-border">
      <div className="max-w-7xl mx-auto px-4 h-14 flex items-center justify-between gap-4">
        {/* Left: Logo */}
        <Link href="/" className="text-xl font-bold text-text shrink-0 tracking-tight">
          263X
        </Link>

        {/* Center: Search (hidden on mobile) */}
        <form onSubmit={handleSearch} className="hidden md:flex flex-1 max-w-md mx-auto">
          <div className="relative w-full">
            <Search className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-text-muted" />
            <input
              type="text"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="搜索"
              className="w-full pl-10 pr-4 py-2 rounded-full bg-bg-tertiary text-sm text-text placeholder:text-text-muted border-none outline-none focus:ring-2 focus:ring-primary/30 transition-all"
            />
          </div>
        </form>

        {/* Right: Actions */}
        <div className="hidden md:flex items-center gap-3">
          {isLoggedIn ? (
            <>
              {isCreator ? (
                <Link
                  href="/creator/contents/new/article"
                  className="flex items-center gap-1.5 text-text-secondary hover:text-text transition-colors text-sm"
                >
                  <PenLine className="w-5 h-5" />
                  <span>写文章</span>
                </Link>
              ) : (
                <Link
                  href="/become-creator"
                  className="text-sm text-text-secondary hover:text-text transition-colors"
                >
                  <span className="flex items-center gap-1">
                    <Sparkles className="w-4 h-4" />
                    成为创作者
                  </span>
                </Link>
              )}
              <button className="relative p-2 text-text-secondary hover:text-text transition-colors">
                <Bell className="w-5 h-5" />
              </button>
              {/* Avatar Dropdown */}
              <div className="relative" ref={dropdownRef}>
                <button
                  onClick={() => setDropdownOpen(!dropdownOpen)}
                  className="cursor-pointer"
                >
                  <Avatar
                    src={user?.avatar_url}
                    name={user?.display_name || user?.username}
                    size="sm"
                  />
                </button>
                {/* Dropdown Menu */}
                <div
                  className={`absolute right-0 top-full mt-2 w-56 bg-bg rounded-lg shadow-lg border border-border py-1 transition-all origin-top-right ${
                    dropdownOpen
                      ? 'opacity-100 scale-100'
                      : 'opacity-0 scale-95 pointer-events-none'
                  }`}
                >
                  <div className="px-4 py-3 border-b border-border">
                    <p className="text-sm font-medium text-text truncate">
                      {user?.display_name || user?.username}
                    </p>
                    <p className="text-xs text-text-muted truncate">{user?.email}</p>
                  </div>
                  <Link
                    href={`/u/${user?.username}`}
                    onClick={() => setDropdownOpen(false)}
                    className="flex items-center gap-2 px-4 py-2.5 text-sm text-text-secondary hover:bg-bg-secondary transition-colors"
                  >
                    <User className="w-4 h-4" />
                    个人主页
                  </Link>
                  <Link
                    href="/profile"
                    onClick={() => setDropdownOpen(false)}
                    className="flex items-center gap-2 px-4 py-2.5 text-sm text-text-secondary hover:bg-bg-secondary transition-colors"
                  >
                    <Settings className="w-4 h-4" />
                    设置
                  </Link>
                  <Link
                    href="/wallet"
                    onClick={() => setDropdownOpen(false)}
                    className="flex items-center gap-2 px-4 py-2.5 text-sm text-text-secondary hover:bg-bg-secondary transition-colors"
                  >
                    <Wallet className="w-4 h-4" />
                    我的钱包
                  </Link>
                  {isCreator && (
                    <Link
                      href="/creator"
                      onClick={() => setDropdownOpen(false)}
                      className="flex items-center gap-2 px-4 py-2.5 text-sm text-text-secondary hover:bg-bg-secondary transition-colors"
                    >
                      <LayoutDashboard className="w-4 h-4" />
                      创作者中心
                    </Link>
                  )}
                  {isAdmin && (
                    <Link
                      href="/admin"
                      onClick={() => setDropdownOpen(false)}
                      className="flex items-center gap-2 px-4 py-2.5 text-sm text-text-secondary hover:bg-bg-secondary transition-colors"
                    >
                      <Shield className="w-4 h-4" />
                      管理后台
                    </Link>
                  )}
                  <div className="border-t border-border">
                    <button
                      onClick={handleLogout}
                      className="flex items-center gap-2 w-full px-4 py-2.5 text-sm text-text-secondary hover:bg-bg-secondary transition-colors"
                    >
                      <LogOut className="w-4 h-4" />
                      退出登录
                    </button>
                  </div>
                </div>
              </div>
            </>
          ) : (
            <>
              <Link
                href="/login"
                className="text-sm text-text-secondary hover:text-text transition-colors"
              >
                登录
              </Link>
              <Link
                href="/register"
                className="text-sm px-4 py-2 bg-primary text-white rounded-full hover:bg-primary-hover transition-colors"
              >
                开始写作
              </Link>
            </>
          )}
        </div>

        {/* Mobile: Hamburger */}
        <button
          onClick={() => setMenuOpen(!menuOpen)}
          className="md:hidden p-2 text-text-secondary hover:text-text transition-colors"
        >
          {menuOpen ? <X className="w-5 h-5" /> : <Menu className="w-5 h-5" />}
        </button>
      </div>

      {/* Mobile Menu */}
      {menuOpen && (
        <div className="md:hidden border-t border-border bg-bg">
          <div className="px-4 py-3">
            <form onSubmit={handleSearch}>
              <div className="relative">
                <Search className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-text-muted" />
                <input
                  type="text"
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  placeholder="搜索"
                  className="w-full pl-10 pr-4 py-2 rounded-full bg-bg-tertiary text-sm text-text placeholder:text-text-muted border-none outline-none"
                />
              </div>
            </form>
          </div>
          <nav className="px-4 pb-4 space-y-1">
            {isLoggedIn ? (
              <>
                {isCreator ? (
                  <Link
                    href="/creator/contents/new/article"
                    onClick={() => setMenuOpen(false)}
                    className="flex items-center gap-2 py-2.5 text-sm text-text-secondary hover:text-text"
                  >
                    <PenLine className="w-4 h-4" />
                    写文章
                  </Link>
                ) : (
                  <Link
                    href="/become-creator"
                    onClick={() => setMenuOpen(false)}
                    className="flex items-center gap-2 py-2.5 text-sm text-text-secondary hover:text-text"
                  >
                    <Sparkles className="w-4 h-4" />
                    成为创作者
                  </Link>
                )}
                <Link
                  href={`/u/${user?.username}`}
                  onClick={() => setMenuOpen(false)}
                  className="flex items-center gap-2 py-2.5 text-sm text-text-secondary hover:text-text"
                >
                  <User className="w-4 h-4" />
                  个人主页
                </Link>
                {isCreator && (
                  <Link
                    href="/creator"
                    onClick={() => setMenuOpen(false)}
                    className="flex items-center gap-2 py-2.5 text-sm text-text-secondary hover:text-text"
                  >
                    <LayoutDashboard className="w-4 h-4" />
                    创作者中心
                  </Link>
                )}
                {isAdmin && (
                  <Link
                    href="/admin"
                    onClick={() => setMenuOpen(false)}
                    className="flex items-center gap-2 py-2.5 text-sm text-text-secondary hover:text-text"
                  >
                    <Shield className="w-4 h-4" />
                    管理后台
                  </Link>
                )}
                <Link
                  href="/profile"
                  onClick={() => setMenuOpen(false)}
                  className="flex items-center gap-2 py-2.5 text-sm text-text-secondary hover:text-text"
                >
                  <Settings className="w-4 h-4" />
                  设置
                </Link>
                <Link
                  href="/wallet"
                  onClick={() => setMenuOpen(false)}
                  className="flex items-center gap-2 py-2.5 text-sm text-text-secondary hover:text-text"
                >
                  <Wallet className="w-4 h-4" />
                  我的钱包
                </Link>
                <button
                  onClick={async () => {
                    setMenuOpen(false);
                    await handleLogout();
                  }}
                  className="flex items-center gap-2 w-full py-2.5 text-sm text-text-secondary hover:text-text"
                >
                  <LogOut className="w-4 h-4" />
                  退出登录
                </button>
              </>
            ) : (
              <>
                <Link
                  href="/login"
                  onClick={() => setMenuOpen(false)}
                  className="block py-2.5 text-sm text-text-secondary hover:text-text"
                >
                  登录
                </Link>
                <Link
                  href="/register"
                  onClick={() => setMenuOpen(false)}
                  className="block py-2.5 text-sm text-primary font-medium"
                >
                  开始写作
                </Link>
              </>
            )}
          </nav>
        </div>
      )}
    </header>
  );
}
