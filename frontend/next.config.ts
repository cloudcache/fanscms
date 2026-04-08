import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  images: {
    remotePatterns: [
      {
        protocol: "http",
        hostname: "localhost",
        port: "8080",
      },
    ],
  },
  async rewrites() {
    return [
      {
        source: "/api/:path*",
        destination: "http://localhost:8080/api/:path*",
      },
    ];
  },
  // Optimize build memory usage
  experimental: {
    // Optimize package imports to reduce memory usage during build
    optimizePackageImports: [
      'lucide-react',
      'date-fns',
      'react-markdown',
      'remark-gfm',
      'rehype-raw',
    ],
  },
  // Reduce source map memory in production
  productionBrowserSourceMaps: false,
  output: 'standalone',
  eslint: {
    ignoreDuringBuilds: true,
  },
  typescript: {
    ignoreBuildErrors: true,
  },
};

export default nextConfig;
