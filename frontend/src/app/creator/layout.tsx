'use client';

import { useEffect, useState, useRef } from 'react';
import { useRouter, usePathname } from 'next/navigation';
import Link from 'next/link';
import { useAuth } from '@/lib/auth-context';
import SiteSwitcher from '@/components/SiteSwitcher';
import { api } from '@/lib/api';
import Avatar from '@/components/Avatar';
import type { ApiResponse, CreatorPermissions } from '@/types';
import {
  BarChart3,
  FileText,
  Image,
  MessageSquareText,
  PenLine,
  TrendingUp,
  Settings,
  Bell,
  LogOut,
  ExternalLink,
  User,
  ChevronDown,
  Shield,
  Palette,
  Navigation,
  Globe,
  Store,
  Share2,
  Plug,
  CreditCard,
  FileCode,
  Users,
  FolderTree,
  Wallet,
  FileUp,
  Menu,
  X,
  Zap,
  Hammer,
  PanelLeftClose,
  PanelLeftOpen,
  LayoutDashboard,
  GitBranch,
  Video,
  Mail,
} from 'lucide-react';

const CREATOR_ROLES = ['creator', 'editor', 'admin', 'super_admin'];
const ADMIN_ROLES = ['admin', 'super_admin'];

type NavItem =
  | {
      type?: undefined;
      href: string;
      label: string;
      icon: React.ComponentType<{ size?: number; strokeWidth?: number; className?: string }>;
      permissionCode?: string;
      isCta?: boolean;
      composeTone?: 'article' | 'post' | 'photo' | 'video';
    }
  | { type: 'divider'; label: string };

// ── Three main lines, then site utilities ─────────────────────────────────────
//
//  发布中心  — content creation closed loop (write → set → publish → preview)
//  变现中心  — subscription plans + earnings + withdrawal + payment settings
//  成长中心  — traffic analytics + content performance + plan status / upgrade
//  ──────────
//  站点外观  — themes, marketplace, templates
//  站点设置  — all settings (domain, seo, social …)
//
// Three closed-loop architecture (see docs/platform-theme-review-and-creator-strategy.md):
//
//   发布闭环  Write  → Set metadata → Publish → Visit live site
//   变现闭环  Plans  → Earnings → Withdraw → Payment settings
//   成长闭环  Stats  → SEO tuning → Plan upgrade → Higher capabilities
//
// Settings/integrations was redundant with stats (analytics integration is
// the same data path), so it's been folded into the data center. Settings/
// design duplicated theme management and was removed. SEO moved into 成长
// because it's a growth lever, not a one-shot config. Imports moved into
// 发布 because it IS a way to publish.
const NAV_ITEMS: NavItem[] = [
  { href: '/creator', label: '概览', icon: LayoutDashboard },

  // ── 发布闭环 ──────────────────────────────────────────────────────────────
  { type: 'divider', label: '发布' },
  { href: '/creator/contents/new/article', label: '写文章', icon: PenLine, isCta: true, composeTone: 'article' },
  { href: '/creator/contents/new/post', label: '发帖子', icon: MessageSquareText, isCta: true, composeTone: 'post' },
  { href: '/creator/contents/new/photo', label: '晒照片', icon: Image, isCta: true, composeTone: 'photo' },
  { href: '/creator/contents/new/video', label: '拍视频', icon: Video, isCta: true, composeTone: 'video' },
  { href: '/creator/contents', label: '全部内容', icon: FileText, permissionCode: 'menu.creator.contents.list' },
  { href: '/creator/taxonomy', label: '分类与标签', icon: FolderTree, permissionCode: 'menu.creator.taxonomy' },
  { href: '/creator/imports', label: '内容导入', icon: FileUp, permissionCode: 'menu.creator.imports' },

  // ── 变现闭环 ──────────────────────────────────────────────────────────────
  { type: 'divider', label: '变现' },
  { href: '/creator/visitor-plans', label: '订阅方案', icon: Users, permissionCode: 'menu.creator.visitor_plans' },
  { href: '/creator/earnings', label: '收益中心', icon: Wallet },
  { href: '/creator/settings/payment', label: '收款设置', icon: CreditCard },

  // ── 成长闭环 ──────────────────────────────────────────────────────────────
  { type: 'divider', label: '成长' },
  { href: '/creator/stats', label: '数据中心', icon: BarChart3 },
  { href: '/creator/newsletters', label: '会员邮件', icon: Mail },
  { href: '/creator/settings/seo', label: 'GEO/SEO', icon: TrendingUp },
  { href: '/creator/settings/billing', label: '套餐管理', icon: Zap, permissionCode: 'menu.creator.settings.billing' },

  // ── 站点外观 ──────────────────────────────────────────────────────────────
  { type: 'divider', label: '外观' },
  { href: '/creator/themes', label: '主题管理', icon: Palette },
  { href: '/creator/themes/marketplace', label: '主题市场', icon: Store, permissionCode: 'menu.creator.themes.marketplace' },
  { href: '/creator/templates', label: '模板编辑', icon: FileCode, permissionCode: 'menu.creator.templates' },

  // ── 站点设置 ──────────────────────────────────────────────────────────────
  { type: 'divider', label: '设置' },
  { href: '/creator/team', label: '团队协作', icon: Users, permissionCode: 'menu.creator.members' },
  { href: '/creator/builds', label: '构建记录', icon: Hammer },
  { href: '/creator/settings', label: '基本设置', icon: Settings },
  { href: '/creator/settings/navigation', label: '导航菜单', icon: Navigation },
  { href: '/creator/settings/domain', label: '域名管理', icon: Globe, permissionCode: 'menu.creator.settings.domain' },
  { href: '/creator/settings/git', label: 'Git 同步', icon: GitBranch, permissionCode: 'menu.creator.settings.git' },
  { href: '/creator/settings/social', label: '社交链接', icon: Share2 },
];

export default function CreatorLayout({ children }: { children: React.ReactNode }) {
  const { user, isLoading, isLoggedIn, logout } = useAuth();
  const router = useRouter();
  const pathname = usePathname();
  const [dropdownOpen, setDropdownOpen] = useState(false);
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [desktopSidebarCollapsed, setDesktopSidebarCollapsed] = useState(false);
  const [sidebarPrefReady, setSidebarPrefReady] = useState(false);
  const [menuPermissions, setMenuPermissions] = useState<Set<string> | null>(null);
  const dropdownRef = useRef<HTMLDivElement>(null);

  const closeSidebar = () => setSidebarOpen(false);

  useEffect(() => {
    if (!isLoading && !isLoggedIn) {
      router.replace('/login');
    }
  }, [isLoading, isLoggedIn, router]);

  useEffect(() => {
    if (!isLoading && user && !user.roles?.some((r) => CREATOR_ROLES.includes(r))) {
      router.replace('/become-creator');
    }
  }, [isLoading, user, router]);

  useEffect(() => {
    closeSidebar();
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pathname]);

  useEffect(() => {
    const storageKey = 'creator-shell-sidebar-collapsed';
    try {
      const saved = window.localStorage.getItem(storageKey);
      if (saved === '1' || saved === '0') {
        setDesktopSidebarCollapsed(saved === '1');
      }
    } catch {}
    setSidebarPrefReady(true);
  }, []);

  useEffect(() => {
    if (!sidebarPrefReady) return;
    try {
      window.localStorage.setItem('creator-shell-sidebar-collapsed', desktopSidebarCollapsed ? '1' : '0');
    } catch {}
  }, [desktopSidebarCollapsed, sidebarPrefReady]);

  useEffect(() => {
    function handleClickOutside(e: MouseEvent) {
      if (dropdownRef.current && !dropdownRef.current.contains(e.target as Node)) {
        setDropdownOpen(false);
      }
    }
    document.addEventListener('mousedown', handleClickOutside);
    return () => document.removeEventListener('mousedown', handleClickOutside);
  }, []);

  useEffect(() => {
    if (isLoading || !user?.roles?.some((r) => CREATOR_ROLES.includes(r))) return;
    let active = true;
    api
      .creatorGetPermissions()
      .then((res: ApiResponse<CreatorPermissions>) => {
        if (!active) return;
        setMenuPermissions(new Set(res.data.menus || []));
      })
      .catch(() => {
        if (!active) return;
        setMenuPermissions(null);
      });
    return () => {
      active = false;
    };
  }, [isLoading, user?.roles]);

  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <div className="w-8 h-8 border-2 border-primary border-t-transparent rounded-full animate-spin" />
      </div>
    );
  }

  if (!isLoggedIn || !user?.roles?.some((r) => CREATOR_ROLES.includes(r))) {
    return null;
  }

  const isAdmin = user.roles?.some((r) => ADMIN_ROLES.includes(r));

  const navForRender: NavItem[] = [];
  for (let i = 0; i < NAV_ITEMS.length; i++) {
    const item = NAV_ITEMS[i];
    if (item.type === 'divider') {
      let hasVisibleAfter = false;
      for (let j = i + 1; j < NAV_ITEMS.length; j++) {
        const next = NAV_ITEMS[j];
        if (next.type === 'divider') break;
        if (!next.permissionCode || menuPermissions === null || menuPermissions.has(next.permissionCode)) {
          hasVisibleAfter = true;
          break;
        }
      }
      if (hasVisibleAfter) navForRender.push(item);
      continue;
    }
    if (item.permissionCode && menuPermissions !== null && !menuPermissions.has(item.permissionCode)) {
      continue;
    }
    navForRender.push(item);
  }

  function isActive(href: string) {
    if (href.startsWith('/creator/contents/new/')) return pathname === href;
    // content list: match /creator/contents but not /new
    if (href === '/creator/contents') {
      return pathname.startsWith('/creator/contents') && !pathname.startsWith('/creator/contents/new');
    }
    if (href === '/creator') return pathname === '/creator';
    return pathname.startsWith(href);
  }

  const handleLogout = async () => {
    await logout();
    router.replace('/login');
  };

  const composeNavTone: Record<NonNullable<Extract<NavItem, { href: string }>['composeTone']>, string> = {
    article: 'bg-primary/10 text-primary hover:bg-primary hover:text-white',
    post: 'bg-sky-50 text-sky-700 hover:bg-sky-600 hover:text-white',
    photo: 'bg-rose-50 text-rose-700 hover:bg-rose-600 hover:text-white',
    video: 'bg-violet-50 text-violet-700 hover:bg-violet-600 hover:text-white',
  };

  return (
    <div className="min-h-screen bg-bg-secondary">
      {/* Mobile backdrop */}
      {sidebarOpen && (
        <div
          className="fixed inset-0 bg-black/40 z-20 lg:hidden"
          onClick={closeSidebar}
        />
      )}

      {/* Sidebar */}
      <aside
        className={`fixed top-0 left-0 bottom-0 w-56 bg-white border-r border-border flex flex-col z-30 transition-all duration-200 ease-in-out ${
          desktopSidebarCollapsed ? 'lg:w-16' : 'lg:w-56'
        } ${
          sidebarOpen ? 'translate-x-0' : '-translate-x-full lg:translate-x-0'
        }`}
      >
        {/* Brand */}
        <div className={`h-14 flex items-center justify-between border-b border-border shrink-0 ${desktopSidebarCollapsed ? 'px-3 lg:px-2' : 'px-5'}`}>
          <Link href="/creator" className="text-lg font-bold text-text tracking-tight" onClick={closeSidebar}>
            <span className={desktopSidebarCollapsed ? 'hidden lg:inline' : ''}>创</span>
            <span className={desktopSidebarCollapsed ? 'lg:hidden' : ''}>创作者中心</span>
          </Link>
          <button
            className="hidden lg:inline-flex p-1 rounded-lg hover:bg-bg-secondary transition-colors text-text-muted"
            onClick={() => setDesktopSidebarCollapsed((v) => !v)}
            aria-label={desktopSidebarCollapsed ? '展开菜单栏' : '收起菜单栏'}
          >
            {desktopSidebarCollapsed ? <PanelLeftOpen size={16} /> : <PanelLeftClose size={16} />}
          </button>
          <button
            className="lg:hidden p-1 rounded-lg hover:bg-bg-secondary transition-colors text-text-muted"
            onClick={closeSidebar}
            aria-label="关闭菜单"
          >
            <X size={18} />
          </button>
        </div>

        <nav className={`flex-1 overflow-y-auto py-3 ${desktopSidebarCollapsed ? 'px-2' : 'px-3'}`}>
          {navForRender.map((item) => {
            if (item.type === 'divider') {
              return (
                <div key={`divider-${item.label}`} className="mt-4 mb-1.5">
                  <span className={`block text-xs font-semibold text-text-muted uppercase tracking-wider ${desktopSidebarCollapsed ? 'px-1 text-center lg:hidden' : 'px-3'}`}>
                    {item.label}
                  </span>
                  {desktopSidebarCollapsed && <div className="hidden lg:block h-px bg-border mx-1" />}
                </div>
              );
            }

            const Icon = item.icon;
            const active = isActive(item.href);

            if (item.isCta) {
              const idleTone = item.composeTone ? composeNavTone[item.composeTone] : 'bg-primary/10 text-primary hover:bg-primary hover:text-white';
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  onClick={closeSidebar}
                  className={`flex items-center rounded-lg text-sm font-semibold mb-1.5 transition-colors ${
                    desktopSidebarCollapsed ? 'justify-center px-2 py-2.5' : 'gap-2.5 px-3 py-2.5'
                  } ${
                    active
                      ? 'bg-primary text-white shadow-sm'
                      : idleTone
                  }`}
                  title={desktopSidebarCollapsed ? item.label : undefined}
                >
                  <Icon size={16} strokeWidth={2.5} />
                  <span className={desktopSidebarCollapsed ? 'lg:hidden' : ''}>{item.label}</span>
                </Link>
              );
            }

            return (
              <Link
                key={item.href}
                href={item.href}
                onClick={closeSidebar}
                className={`flex items-center rounded-lg text-sm font-medium transition-colors mb-0.5 ${
                  desktopSidebarCollapsed ? 'justify-center px-2 py-2' : 'gap-3 px-3 py-1.5'
                } ${
                  active
                    ? 'bg-bg-secondary text-primary border-l-2 border-primary -ml-0.5'
                    : 'text-text-secondary hover:bg-bg-secondary hover:text-text'
                }`}
                title={desktopSidebarCollapsed ? item.label : undefined}
              >
                <Icon size={16} strokeWidth={active ? 2 : 1.5} />
                <span className={desktopSidebarCollapsed ? 'lg:hidden' : ''}>{item.label}</span>
              </Link>
            );
          })}

          {isAdmin && (
            <>
              <div className="mt-4 mb-1.5">
                <span className="block px-3 text-xs font-semibold text-text-muted uppercase tracking-wider">
                  管理
                </span>
              </div>
              <Link
                href="/admin"
                onClick={closeSidebar}
                className={`flex items-center rounded-lg text-sm font-medium text-text-secondary hover:bg-bg-secondary hover:text-text transition-colors ${
                  desktopSidebarCollapsed ? 'justify-center px-2 py-2' : 'gap-3 px-3 py-1.5'
                }`}
                title={desktopSidebarCollapsed ? '管理后台' : undefined}
              >
                <Shield size={16} strokeWidth={1.5} />
                <span className={desktopSidebarCollapsed ? 'lg:hidden' : ''}>管理后台</span>
              </Link>
            </>
          )}
        </nav>
      </aside>

      {/* Top bar */}
      <header className={`fixed top-0 left-0 right-0 h-14 bg-white border-b border-border flex items-center justify-between px-4 lg:px-6 z-20 ${
        desktopSidebarCollapsed ? 'lg:left-16' : 'lg:left-56'
      }`}>
        {/* Hamburger — mobile only */}
        <button
          className="lg:hidden p-2 rounded-lg hover:bg-bg-secondary transition-colors text-text-secondary"
          onClick={() => setSidebarOpen((v) => !v)}
          aria-label="打开菜单"
        >
          <Menu size={20} />
        </button>

        <button
          className="hidden lg:inline-flex p-2 rounded-lg hover:bg-bg-secondary transition-colors text-text-secondary"
          onClick={() => setDesktopSidebarCollapsed((v) => !v)}
          aria-label={desktopSidebarCollapsed ? '展开菜单栏' : '收起菜单栏'}
          title={desktopSidebarCollapsed ? '展开菜单栏' : '收起菜单栏'}
        >
          {desktopSidebarCollapsed ? <PanelLeftOpen size={18} /> : <PanelLeftClose size={18} />}
        </button>

        <div className="flex items-center gap-2 sm:gap-4 ml-auto">
          <SiteSwitcher />
          <Link
            href="/"
            className="hidden sm:flex text-sm text-text-secondary hover:text-text transition-colors items-center gap-1"
          >
            <ExternalLink size={14} />
            返回前台
          </Link>

          <button className="relative p-2 rounded-lg hover:bg-bg-secondary transition-colors text-text-secondary">
            <Bell size={18} />
          </button>

          <div className="relative" ref={dropdownRef}>
            <button
              onClick={() => setDropdownOpen(!dropdownOpen)}
              className="flex items-center gap-2 p-1.5 rounded-lg hover:bg-bg-secondary transition-colors"
            >
              <Avatar src={user.avatar_url} name={user.display_name || user.username} size="sm" />
              <span className="hidden sm:inline text-sm font-medium text-text max-w-[120px] truncate">
                {user.display_name || user.username}
              </span>
              <ChevronDown size={14} className="hidden sm:inline text-text-muted" />
            </button>

            {dropdownOpen && (
              <div className="absolute right-0 top-full mt-1 w-48 bg-white rounded-lg shadow-lg border border-border py-1 z-50">
                <Link
                  href="/profile"
                  onClick={() => setDropdownOpen(false)}
                  className="flex items-center gap-2 px-4 py-2 text-sm text-text-secondary hover:bg-bg-secondary transition-colors"
                >
                  <User size={16} />
                  个人资料
                </Link>
                <Link
                  href="/"
                  onClick={() => setDropdownOpen(false)}
                  className="flex items-center gap-2 px-4 py-2 text-sm text-text-secondary hover:bg-bg-secondary transition-colors"
                >
                  <ExternalLink size={16} />
                  返回前台
                </Link>
                <div className="border-t border-border my-1" />
                <button
                  onClick={handleLogout}
                  className="flex items-center gap-2 px-4 py-2 text-sm text-red-600 hover:bg-bg-secondary transition-colors w-full text-left"
                >
                  <LogOut size={16} />
                  退出登录
                </button>
              </div>
            )}
          </div>
        </div>
      </header>

      {/* Main content */}
      <main className={`pt-14 min-h-screen ${desktopSidebarCollapsed ? 'lg:pl-16' : 'lg:pl-56'}`}>
        <div className="p-4 lg:p-6">{children}</div>
      </main>
    </div>
  );
}
