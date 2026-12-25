import type { NextConfig } from "next";

const apiMode = process.env.NEXT_PUBLIC_API_MODE;
if (apiMode !== undefined && apiMode !== "mock" && apiMode !== "real") {
  throw new Error(
    `NEXT_PUBLIC_API_MODE must be "mock" or "real", got "${apiMode}"`,
  );
}

// Mock data is for local work and demos: a production build shows it only when
// asked explicitly.
const resolvedApiMode =
  apiMode ?? (process.env.NODE_ENV === "production" ? "real" : "mock");

const devApiUrl = process.env.WOZNIAK_DEV_API_URL ?? "http://localhost:8080";

const nextConfig: NextConfig = {
  output: "standalone",
  env: { NEXT_PUBLIC_API_MODE: resolvedApiMode },
  cacheComponents: true,
  partialPrefetching: true,
  allowedDevOrigins: ["127.0.0.1"],
  async rewrites() {
    if (process.env.NODE_ENV !== "development") {
      return [];
    }
    return [{ source: "/api/:path*", destination: `${devApiUrl}/api/:path*` }];
  },
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
