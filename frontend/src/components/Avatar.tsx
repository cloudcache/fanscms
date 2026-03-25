'use client';

interface AvatarProps {
  src?: string;
  name?: string;
  size?: 'sm' | 'md' | 'lg';
  className?: string;
}

const sizeMap = {
  sm: 32,
  md: 40,
  lg: 48,
};

function getInitials(name: string): string {
  const parts = name.trim().split(/\s+/);
  if (parts.length >= 2) {
    return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
  }
  return name.slice(0, 2).toUpperCase();
}

function hashColor(name: string): string {
  let hash = 0;
  for (let i = 0; i < name.length; i++) {
    hash = name.charCodeAt(i) + ((hash << 5) - hash);
  }
  const colors = [
    '#1a8917', '#e74c3c', '#3498db', '#9b59b6',
    '#f39c12', '#1abc9c', '#e67e22', '#2ecc71',
    '#e91e63', '#00bcd4', '#ff5722', '#607d8b',
  ];
  return colors[Math.abs(hash) % colors.length];
}

export default function Avatar({ src, name, size = 'md', className = '' }: AvatarProps) {
  const px = sizeMap[size];
  const fontSize = size === 'sm' ? '0.75rem' : size === 'md' ? '0.875rem' : '1rem';

  if (src) {
    return (
      <img
        src={src}
        alt={name || 'Avatar'}
        width={px}
        height={px}
        className={`rounded-full object-cover shrink-0 ${className}`}
        style={{ width: px, height: px }}
      />
    );
  }

  const initials = name ? getInitials(name) : '?';
  const bgColor = name ? hashColor(name) : '#9ca3af';

  return (
    <div
      className={`rounded-full flex items-center justify-center text-white font-semibold shrink-0 ${className}`}
      style={{
        width: px,
        height: px,
        backgroundColor: bgColor,
        fontSize,
      }}
    >
      {initials}
    </div>
  );
}
