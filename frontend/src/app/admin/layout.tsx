'use client';

import { useEffect, useState, useRef } from 'react';
import { useRouter, usePathname } from 'next/navigation';
import Link from 'next/link';
import { useAuth } from '@/lib/auth-context';
import Avatar from '@/components/Avatar';
import {
  LayoutDashboard,
  FileText,
  FolderTree,
  Tags,
  MessageSquare,
  Users,
  Image,
  CreditCard,
  ShoppingCart,
  Settings,
  Shield,
  Bell,
  Search,
  LogOut,
  ExternalLink,
  User,
  ChevronDown,
  Palette,
  Code2,
  Hammer,
  ClipboardList,
  Ticket,
  Globe,
  Crown,
  Wallet,
  KeyRound,
  Menu,
  X,
  PanelLeftClose,
  PanelLeftOpen,
} from 'lucide-react';

const ALLOWED_ROLES = ['admin', 'editor', 'super_admin', 'finance'];

type NavItem =
  | { type?: undefined; href: string; label: string; icon: React.ComponentType<{ size?: number; strokeWidth?: number }> }
  | { type: 'divider'; label: string };

const NAV_ITEMS: NavItem[] = [
  { href: '/admin', label: 'Dashboard', icon: LayoutDashboard },
  { href: '/admin/contents', label: '内容管理', icon: FileText },
  { href: '/admin/categories', label: '分类管理', icon: FolderTree },
  { href: '/admin/tags', label: '标签管理', icon: Tags },
  { href: '/admin/comments', label: '评论审核', icon: MessageSquare },
  { href: '/admin/users', label: '用户管理', icon: Users },
  { type: 'divider', label: '创作者管理' },
  { href: '/admin/creator-applications', label: '申请审批', icon: ClipboardList },
  { href: '/admin/creator-invitations', label: '邀请码', icon: Ticket },
  { href: '/admin/tenants', label: '站点管理', icon: Globe },
  { href: '/admin/creator-plans', label: '创作者计划', icon: Crown },
  { href: '/admin/capabilities', label: '能力权限', icon: KeyRound },
  { href: '/admin/media', label: '媒体库', icon: Image },
  { href: '/admin/products', label: '订阅产品', icon: CreditCard },
  { href: '/admin/orders', label: '订单管理', icon: ShoppingCart },
  { href: '/admin/payment', label: '支付设置', icon: Wallet },
  { type: 'divider', label: '灵钱包' },
  { href: '/admin/ling-config', label: '灵配置', icon: Settings },
  { href: '/admin/wallets', label: '用户钱包', icon: Wallet },
  { href: '/admin/recharge-orders', label: '充值订单', icon: CreditCard },
  { href: '/admin/withdrawals', label: '提现审核', icon: Bell },
  { href: '/admin/configs', label: '站点配置', icon: Settings },
  { type: 'divider', label: '外观与构建' },
  { href: '/admin/themes', label: '主题管理', icon: Palette },
  { href: '/admin/templates', label: '模板编辑', icon: Code2 },
  { href: '/admin/build', label: '静态构建', icon: Hammer },
  { href: '/admin/audit-logs', label: '审计日志', icon: Shield },
];

// Finance role sees only money-related pages (backend enforces the same via
// admin.action.finance.* capabilities — report 11 §A).
const FINANCE_NAV: NavItem[] = [
  { href: '/admin/orders', label: '订单管理', icon: ShoppingCart },
  { type: 'divider', label: '灵钱包' },
  { href: '/admin/wallets', label: '用户钱包', icon: Wallet },
  { href: '/admin/recharge-orders', label: '充值订单', icon: CreditCard },
  { href: '/admin/withdrawals', label: '提现审核', icon: Bell },
];

function navItemsForRoles(roles: string[]): NavItem[] {
  const isFinanceOnly =
    roles.includes('finance') &&
    !roles.some((r) => ['admin', 'super_admin', 'editor'].includes(r));
  return isFinanceOnly ? FINANCE_NAV : NAV_ITEMS;
}

export default function AdminLayout({ children }: { children: React.ReactNode }) {
  const { user, isLoading, isLoggedIn, logout } = useAuth();
  const router = useRouter();
  const pathname = usePathname();
  const [dropdownOpen, setDropdownOpen] = useState(false);
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [desktopSidebarCollapsed, setDesktopSidebarCollapsed] = useState(false);
  const [sidebarPrefReady, setSidebarPrefReady] = useState(false);
  const dropdownRef = useRef<HTMLDivElement>(null);

  const closeSidebar = () => setSidebarOpen(false);

  useEffect(() => {
    if (!isLoading && !isLoggedIn) {
      router.replace('/login');
    }
  }, [isLoading, isLoggedIn, router]);

  useEffect(() => {
    if (!isLoading && user && !user.roles?.some((r) => ALLOWED_ROLES.includes(r))) {
      router.replace('/');
    }
  }, [isLoading, user, router]);

  // Close sidebar on route change
  useEffect(() => {
    closeSidebar();
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pathname]);

  useEffect(() => {
    const storageKey = 'admin-shell-sidebar-collapsed';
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
      window.localStorage.setItem('admin-shell-sidebar-collapsed', desktopSidebarCollapsed ? '1' : '0');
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

  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <div className="w-8 h-8 border-2 border-primary border-t-transparent rounded-full animate-spin" />
      </div>
    );
  }

  if (!isLoggedIn || !user?.roles?.some((r) => ALLOWED_ROLES.includes(r))) {
    return null;
  }

  function isActive(href: string) {
    if (href === '/admin') return pathname === '/admin';
    return pathname.startsWith(href);
  }

  const handleLogout = async () => {
    await logout();
    router.replace('/login');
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
        className={`fixed top-0 left-0 bottom-0 w-64 bg-white border-r border-border flex flex-col z-30 transition-all duration-200 ease-in-out ${
          desktopSidebarCollapsed ? 'lg:w-16' : 'lg:w-64'
        } ${
          sidebarOpen ? 'translate-x-0' : '-translate-x-full lg:translate-x-0'
        }`}
      >
        <div className={`h-14 flex items-center justify-between border-b border-border shrink-0 ${desktopSidebarCollapsed ? 'px-3 lg:px-2' : 'px-5'}`}>
          <Link href="/admin" className="text-lg font-bold text-text tracking-tight" onClick={closeSidebar}>
            <span className={desktopSidebarCollapsed ? 'hidden lg:inline' : ''}>LG</span>
            <span className={desktopSidebarCollapsed ? 'lg:hidden' : ''}>LookingGlass</span>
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
          {navItemsForRoles(user?.roles ?? []).map((item, idx) => {
            if (item.type === 'divider') {
              return (
                <div key={`divider-${item.label}`} className="mt-3 mb-2">
                  <div className={`border-t border-border ${desktopSidebarCollapsed ? 'mx-1' : ''}`} />
                  <span className={`block pt-2 text-xs font-semibold text-text-muted uppercase tracking-wider ${desktopSidebarCollapsed ? 'lg:hidden' : 'px-3'}`}>
                    {item.label}
                  </span>
                </div>
              );
            }
            const Icon = item.icon;
            const active = isActive(item.href);
            return (
              <Link
                key={item.href}
                href={item.href}
                onClick={closeSidebar}
                className={`flex items-center rounded-lg text-sm font-medium transition-colors mb-0.5 ${
                  desktopSidebarCollapsed ? 'justify-center px-2 py-2.5' : 'gap-3 px-3 py-2'
                } ${
                  active
                    ? 'bg-bg-secondary text-primary border-l-2 border-primary -ml-0.5'
                    : 'text-text-secondary hover:bg-bg-secondary hover:text-text'
                }`}
                title={desktopSidebarCollapsed ? item.label : undefined}
              >
                <Icon size={18} strokeWidth={active ? 2 : 1.5} />
                <span className={desktopSidebarCollapsed ? 'lg:hidden' : ''}>{item.label}</span>
              </Link>
            );
          })}
        </nav>
      </aside>

      {/* Top bar */}
      <header className={`fixed top-0 left-0 right-0 h-14 bg-white border-b border-border flex items-center justify-between px-4 lg:px-6 z-20 ${
        desktopSidebarCollapsed ? 'lg:left-16' : 'lg:left-64'
      }`}>
        <div className="flex items-center gap-3">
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

          <div className="relative w-40 sm:w-72">
            <Search size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-text-muted" />
            <input
              type="text"
              placeholder="搜索..."
              className="w-full h-9 pl-9 pr-4 rounded-lg bg-bg-secondary border border-border-light text-sm text-text placeholder:text-text-muted focus:outline-none focus:border-primary transition-colors"
            />
          </div>
        </div>

        <div className="flex items-center gap-2 sm:gap-4">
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
                  href={`/u/${user.username}`}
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
      <main className={`pt-14 min-h-screen ${desktopSidebarCollapsed ? 'lg:pl-16' : 'lg:pl-64'}`}>
        <div className="p-4 lg:p-6">{children}</div>
      </main>
    </div>
  );
}
