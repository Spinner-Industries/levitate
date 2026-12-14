import type { NextConfig } from "next";

const apiBase = process.env.API_BASE_URL ?? "http://localhost:8080";

const nextConfig: NextConfig = {
  output: "standalone",
  async rewrites() {
    return [
      {
        // Proxy /api/* → Go backend /levitate/v1/*
        // Keeps auth cookies same-origin and avoids browser CORS preflight.
        source: "/api/:path*",
        destination: `${apiBase}/levitate/v1/:path*`,
      },
    ];
  },
};

export default nextConfig;
