// The browser talks only to this origin. /api/* is proxied to the Go stand-in (or the real backend), so cookies are
// same-origin and the stand-in's Origin check (LAB_ORIGIN, default http://localhost:3000) passes.
const backend = process.env.LAB_BACKEND_URL ?? "http://127.0.0.1:8081";

/** @type {import('next').NextConfig} */
export default {
  reactStrictMode: true,
  compress: false, // server-sent events must not be buffered
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${backend}/:path*` }];
  },
};
