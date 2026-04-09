import Link from 'next/link';

export default function Footer() {
  return (
    <footer className="border-t border-border bg-bg">
      <div className="max-w-7xl mx-auto px-4 py-6 flex flex-col sm:flex-row items-center justify-between gap-4">
        <nav className="flex items-center gap-6 text-sm text-text-secondary">
          <Link href="/about" className="hover:text-text transition-colors">
            关于
          </Link>
          <Link href="/help" className="hover:text-text transition-colors">
            帮助
          </Link>
          <Link href="/terms" className="hover:text-text transition-colors">
            条款
          </Link>
          <Link href="/privacy" className="hover:text-text transition-colors">
            隐私
          </Link>
        </nav>
        <p className="text-sm text-text-muted">
          &copy; 2024 LookingGlass
        </p>
      </div>
    </footer>
  );
}
