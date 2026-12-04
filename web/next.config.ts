import type { NextConfig } from "next";

const internalApiUrl = process.env.INTERNAL_API_URL || "http://127.0.0.1:8080";

const nextConfig: NextConfig = {
  output: "standalone",
  async rewrites() {
    return [
      {
        source: "/api/:path*",
        destination: `${internalApiUrl}/api/:path*`,
      },
      {
        source: "/uploads/:path*",
        destination: `${internalApiUrl}/uploads/:path*`,
      },
      {
        source: "/backend-healthz",
        destination: `${internalApiUrl}/healthz`,
      },
      {
        source: "/backend-readyz",
        destination: `${internalApiUrl}/readyz`,
      },
    ];
  },
};

export default nextConfig;
